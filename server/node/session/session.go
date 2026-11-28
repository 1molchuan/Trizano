package session

import (
	"context"
	"errors"
	"log/slog"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/internal/ids"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

var errStopped = connect.NewError(connect.CodeNotFound, "session was deleted")

// Session is one conversation. Its fields after mgr are owned by the run
// goroutine; every other goroutine goes through do.
type Session struct {
	mgr     *Manager
	id      string
	cmds    chan func()
	quit    chan struct{}
	stopped chan struct{}

	data         *nodev1.Session
	handle       string
	items        []*nodev1.Item
	index        map[string]int
	conn         driver.Conn
	turn         string
	interrupting bool
}

func newSession(m *Manager, data *nodev1.Session, handle string, items []*nodev1.Item) *Session {
	s := &Session{
		mgr:     m,
		id:      idOf(data.Name),
		cmds:    make(chan func()),
		quit:    make(chan struct{}),
		stopped: make(chan struct{}),
		data:    data,
		handle:  handle,
		items:   items,
		index:   make(map[string]int, len(items)),
	}
	for i, it := range items {
		s.index[it.Id] = i
	}
	return s
}

// recover settles what a previous node process left running. It runs
// before the session's goroutine starts.
func (s *Session) recover() {
	if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
		return
	}
	s.cancelPrompts()
	s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "节点重启，上一轮对话已中断"))
	s.setState(nodev1.SessionState_SESSION_STATE_IDLE, "")
}

func (s *Session) run() {
	defer close(s.stopped)
	for {
		var events <-chan driver.Event
		if s.conn != nil {
			events = s.conn.Events()
		}
		select {
		case f := <-s.cmds:
			f()
		case ev, ok := <-events:
			if !ok {
				s.connExited()
				continue
			}
			s.apply(ev)
		case <-s.quit:
			if s.conn != nil {
				s.conn.Close()
				for range s.conn.Events() {
				}
			}
			return
		}
	}
}

func (s *Session) stop() {
	close(s.quit)
	<-s.stopped
}

// do runs f on the session's goroutine and returns its error.
func (s *Session) do(ctx context.Context, f func() error) error {
	done := make(chan error, 1)
	select {
	case s.cmds <- func() { done <- f() }:
	case <-s.stopped:
		return errStopped
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Session) snapshot() *nodev1.Session {
	var out *nodev1.Session
	s.do(context.Background(), func() error {
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out
}

// View returns the session and its whole timeline at one revision.
func (s *Session) View(ctx context.Context) (*nodev1.GetSessionViewResponse, error) {
	var view *nodev1.GetSessionViewResponse
	err := s.do(ctx, func() error {
		view = &nodev1.GetSessionViewResponse{Session: proto.Clone(s.data).(*nodev1.Session)}
		for _, it := range s.items {
			view.Items = append(view.Items, proto.Clone(it).(*nodev1.Item))
		}
		return nil
	})
	return view, err
}

func (s *Session) Send(ctx context.Context, text string) error {
	return s.do(ctx, func() error {
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "上一轮对话还没有结束")
		}
		if s.conn == nil {
			if err := s.startConn(ctx); err != nil {
				s.setState(nodev1.SessionState_SESSION_STATE_FAILED, err.Error())
				return connect.NewError(connect.CodeFailedPrecondition, err.Error())
			}
		}
		s.turn = ids.New()
		s.interrupting = false
		s.upsert(&nodev1.Item{Id: "user-" + ids.New(), Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: text}}})
		if err := s.conn.Send(text); err != nil {
			return err
		}
		s.setState(nodev1.SessionState_SESSION_STATE_RUNNING, "")
		return nil
	})
}

func (s *Session) startConn(ctx context.Context) error {
	cwd, err := s.mgr.workspaces.Path(s.data.Workspace)
	if err != nil {
		return err
	}
	conn, err := s.mgr.drivers[s.data.Agent].Start(ctx, driver.Spec{
		Cwd:    cwd,
		Model:  s.data.Model,
		Mode:   s.data.Mode,
		Resume: s.handle,
	})
	if err != nil {
		return err
	}
	s.conn = conn
	return nil
}

func (s *Session) Interrupt(ctx context.Context) error {
	return s.do(ctx, func() error {
		if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "没有正在进行的对话")
		}
		s.interrupting = true
		return s.conn.Interrupt()
	})
}

// Answer settles a pending prompt. Questions are answered together, one
// answer each, with the prompt's ALLOW_ONCE option.
func (s *Session) Answer(ctx context.Context, itemID, option, text string, answers []*nodev1.QuestionAnswer) error {
	return s.do(ctx, func() error {
		i, ok := s.index[itemID]
		if !ok {
			return connect.Errorf(connect.CodeNotFound, "item %s not found", itemID)
		}
		prompt := s.items[i].GetPrompt()
		switch {
		case prompt == nil:
			return connect.Errorf(connect.CodeInvalidArgument, "item %s is not a prompt", itemID)
		case prompt.State != nodev1.PromptState_PROMPT_STATE_PENDING:
			return connect.NewError(connect.CodeFailedPrecondition, "这个请求已经处理过了")
		case !hasID(prompt.Options, option, (*nodev1.PromptOption).GetId):
			return connect.Errorf(connect.CodeInvalidArgument, "prompt has no option %q", option)
		}
		answered := proto.Clone(s.items[i]).(*nodev1.Item)
		p := answered.GetPrompt()
		if answering(p, option) {
			if len(answers) != len(p.Questions) {
				return connect.Errorf(connect.CodeInvalidArgument, "%d questions need %d answers", len(p.Questions), len(answers))
			}
			for i, q := range p.Questions {
				q.Answer = answers[i].Answer
			}
		}
		if err := s.conn.Answer(answered, option, text); err != nil {
			return err
		}
		p.State, p.AnswerOption, p.AnswerText = nodev1.PromptState_PROMPT_STATE_ANSWERED, option, text
		s.upsert(answered)
		return nil
	})
}

// answering tells whether option answers the prompt's questions.
func answering(p *nodev1.Prompt, option string) bool {
	for _, o := range p.Options {
		if o.Id == option {
			return len(p.Questions) > 0 && o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE
		}
	}
	return false
}

// Update changes the fields that are set.
func (s *Session) Update(ctx context.Context, title, model, mode *string) (*nodev1.Session, error) {
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return nil, err
	}
	var out *nodev1.Session
	err = s.do(ctx, func() error {
		next := proto.Clone(s.data).(*nodev1.Session)
		if title != nil {
			next.Title = *title
		}
		if model != nil {
			next.Model = *model
		}
		if mode != nil {
			next.Mode = *mode
		}
		if err := validate(agent, next.Model, next.Mode); err != nil {
			return err
		}
		if s.conn != nil && next.Model != s.data.Model {
			if err := s.conn.SetModel(next.Model); err != nil {
				return err
			}
		}
		if s.conn != nil && next.Mode != s.data.Mode {
			if err := s.conn.SetMode(next.Mode); err != nil {
				return err
			}
		}
		s.data.Title, s.data.Model, s.data.Mode = next.Title, next.Model, next.Mode
		s.changed()
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

func (s *Session) apply(ev driver.Event) {
	switch ev := ev.(type) {
	case driver.Upsert:
		s.upsert(ev.Item)
	case driver.Delta:
		s.delta(ev.Item, ev.Text)
	case driver.Handle:
		s.handle = ev.Value
		s.mgr.persistSession(s.id, s.data, s.handle)
	case driver.TurnEnded:
		s.turnEnded(ev.Err)
	case driver.Options:
		s.mgr.learn(s.data.Agent, ev.Models, ev.Modes)
		if (ev.Model != "" && ev.Model != s.data.Model) || (ev.Mode != "" && ev.Mode != s.data.Mode) {
			s.data.Model = firstNonEmpty(ev.Model, s.data.Model)
			s.data.Mode = firstNonEmpty(ev.Mode, s.data.Mode)
			s.changed()
		}
	}
}

func (s *Session) turnEnded(err error) {
	s.cancelPrompts()
	switch {
	case s.interrupting:
		s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_INFO, "已中断"))
		s.setState(nodev1.SessionState_SESSION_STATE_IDLE, "")
	case err != nil:
		s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, err.Error()))
		s.setState(nodev1.SessionState_SESSION_STATE_FAILED, err.Error())
	default:
		s.setState(nodev1.SessionState_SESSION_STATE_IDLE, "")
	}
	s.interrupting = false
}

// connExited handles the agent process ending. It is started again on the
// next message, resuming the conversation by its handle.
func (s *Session) connExited() {
	err := s.conn.Err()
	s.conn = nil
	if s.data.State != nodev1.SessionState_SESSION_STATE_RUNNING {
		if err != nil {
			slog.Warn("agent exited", "session", s.id, "err", err)
		}
		return
	}
	msg := "智能体进程退出了"
	if err != nil {
		msg += "：" + err.Error()
	}
	s.turnEnded(errors.New(msg))
}

func (s *Session) cancelPrompts() {
	for _, it := range s.items {
		if p := it.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			canceled := proto.Clone(it).(*nodev1.Item)
			canceled.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
			s.upsert(canceled)
		}
	}
}

// upsert puts the item into the timeline, keeping its place and creation
// time when it replaces one, and publishes the change.
func (s *Session) upsert(it *nodev1.Item) {
	i, exists := s.index[it.Id]
	if exists {
		it.Turn, it.CreateTime = s.items[i].Turn, s.items[i].CreateTime
		s.items[i] = it
	} else {
		it.Turn, it.CreateTime = s.turn, timestamppb.Now()
		i = len(s.items)
		s.index[it.Id] = i
		s.items = append(s.items, it)
	}
	s.mgr.persistItem(s.id, i, it)
	s.data.Rev++
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Items{Items: &nodev1.ItemsChanged{
		Session: s.data.Name,
		Rev:     s.data.Rev,
		Upsert:  []*nodev1.Item{proto.Clone(it).(*nodev1.Item)},
	}}})
	if attention := s.pendingPrompt(); attention != s.data.Attention {
		s.data.Attention = attention
		s.changed()
	}
}

func (s *Session) delta(itemID, text string) {
	i, ok := s.index[itemID]
	if !ok {
		slog.Error("driver streamed into an unknown item", "session", s.id, "item", itemID)
		return
	}
	switch body := s.items[i].Body.(type) {
	case *nodev1.Item_Text:
		body.Text.Text += text
	case *nodev1.Item_Reasoning:
		body.Reasoning.Text += text
	case *nodev1.Item_Tool:
		body.Tool.Output += text
	}
	s.data.Rev++
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Delta{Delta: &nodev1.ItemDelta{
		Session: s.data.Name,
		Rev:     s.data.Rev,
		Item:    itemID,
		Text:    text,
	}}})
}

func (s *Session) pendingPrompt() bool {
	for _, it := range s.items {
		if p := it.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
			return true
		}
	}
	return false
}

func (s *Session) setState(state nodev1.SessionState, errMsg string) {
	s.data.State, s.data.Error = state, errMsg
	s.changed()
}

// changed persists the session and publishes it.
func (s *Session) changed() {
	s.data.UpdateTime = timestamppb.Now()
	s.mgr.persistSession(s.id, s.data, s.handle)
	s.mgr.publish(&nodev1.Event{Kind: &nodev1.Event_Session{Session: &nodev1.SessionChanged{
		Session: proto.Clone(s.data).(*nodev1.Session),
	}}})
}

func notice(level nodev1.NoticeLevel, text string) *nodev1.Item {
	return &nodev1.Item{
		Id:   "notice-" + ids.New(),
		Body: &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: text}},
	}
}
