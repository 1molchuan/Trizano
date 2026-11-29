package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/durationpb"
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
	turnStart    time.Time
	interrupting bool
	// restart tells Send to start the agent again before the next turn, as
	// settings it took need.
	restart bool
	// tasks are by the agent's own id.
	tasks    map[string]*nodev1.Task
	commands []*nodev1.SlashCommand
}

func newSession(m *Manager, data *nodev1.Session, handle string, items []*nodev1.Item, tasks []*nodev1.Task) *Session {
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
		tasks:   make(map[string]*nodev1.Task, len(tasks)),
	}
	for i, it := range items {
		s.index[it.Id] = i
	}
	for _, t := range tasks {
		s.tasks[taskID(t.Name)] = t
	}
	return s
}

// recover settles what a previous node process left running. It runs
// before the session's goroutine starts.
func (s *Session) recover() {
	s.endTasks()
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
				s.closeConn()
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
		view = &nodev1.GetSessionViewResponse{
			Session:  proto.Clone(s.data).(*nodev1.Session),
			Commands: cloneCommands(s.commands),
		}
		for _, it := range s.items {
			view.Items = append(view.Items, proto.Clone(it).(*nodev1.Item))
		}
		return nil
	})
	return view, err
}

func (s *Session) Send(ctx context.Context, text string, attachmentIDs []string) error {
	if text == "" && len(attachmentIDs) == 0 {
		return connect.NewError(connect.CodeInvalidArgument, "消息不能为空")
	}
	resolved, err := s.mgr.resolveAttachments(attachmentIDs)
	if err != nil {
		return err
	}
	return s.sendResolved(ctx, text, resolved)
}

func (s *Session) sendResolved(ctx context.Context, text string, resolved []driver.Attachment) error {
	return s.do(ctx, func() error {
		if s.data.State == nodev1.SessionState_SESSION_STATE_RUNNING {
			return connect.NewError(connect.CodeFailedPrecondition, "上一轮对话还没有结束")
		}
		if s.restart && s.conn != nil {
			s.closeConn()
		}
		s.restart = false
		if s.conn == nil {
			if err := s.startConn(ctx); err != nil {
				s.setState(nodev1.SessionState_SESSION_STATE_FAILED, err.Error())
				return connect.NewError(connect.CodeFailedPrecondition, err.Error())
			}
		}
		s.turn, s.turnStart = ids.New(), time.Now()
		s.interrupting = false
		var pbAttachments []*nodev1.Attachment
		for _, a := range resolved {
			pbAttachments = append(pbAttachments, &nodev1.Attachment{
				Id:       a.ID,
				Name:     a.Name,
				MimeType: a.MimeType,
				Size:     a.Size,
			})
		}
		s.upsert(&nodev1.Item{Id: "user-" + ids.New(), Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: text, Attachments: pbAttachments}}})
		// Talking on brings an archived session back.
		s.data.ArchiveTime = nil
		if err := s.conn.Send(driver.Input{Text: text, Attachments: resolved}); err != nil {
			s.setState(nodev1.SessionState_SESSION_STATE_FAILED, err.Error())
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
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return err
	}
	conn, err := s.mgr.driver(s.data.Agent).Start(ctx, driver.Spec{
		Cwd:      cwd,
		Resume:   s.handle,
		Settings: effective(agent, settings(s.data)),
	})
	if err != nil {
		return err
	}
	s.conn = conn
	return nil
}

// closeConn stops the agent process and drops what it still reports.
func (s *Session) closeConn() {
	s.conn.Close()
	for range s.conn.Events() {
	}
	s.conn = nil
	s.endTasks()
}

func settings(d *nodev1.Session) driver.Settings {
	return driver.Settings{Model: d.Model, Mode: d.Mode, Plan: d.Plan, Options: d.Options}
}

func sameSettings(a, b *nodev1.Session) bool {
	return a.Model == b.Model && a.Mode == b.Mode && a.Plan == b.Plan && maps.Equal(a.Options, b.Options)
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

// replyTimeout bounds how long the session waits for the agent to answer a
// request: to take settings, to stop a task, to tell its output.
const replyTimeout = 15 * time.Second

// Update changes the fields that are set; an empty option value clears the
// option. A running agent must take the new settings first, which Update
// waits for off the session's goroutine so that the agent's events keep
// flowing meanwhile. Pinning and archiving are the node's alone and leave
// the conversation's update time.
func (s *Session) Update(ctx context.Context, req *nodev1.UpdateSessionRequest) (*nodev1.Session, error) {
	agent, err := s.mgr.agent(s.data.Agent)
	if err != nil {
		return nil, err
	}
	var from string // the model the change starts from
	var next *nodev1.Session
	var applied <-chan error
	err = s.do(ctx, func() error {
		from = s.data.Model
		next = withChanges(s.data, agent, from, req)
		if err := validate(agent, settings(s.data), settings(next)); err != nil {
			return err
		}
		if s.conn != nil && !sameSettings(s.data, next) {
			applied = s.conn.Apply(effective(agent, settings(next)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var restart bool
	if applied != nil {
		refused, err := await(ctx, applied, "智能体没有确认新设置")
		if err != nil {
			return nil, err
		}
		if restart = errors.Is(refused, driver.ErrRestart); refused != nil && !restart {
			return nil, refused
		}
	}
	var out *nodev1.Session
	err = s.do(ctx, func() error {
		s.restart = s.restart || restart
		// Applied again on top of what the agent reported while it applied,
		// which may already be the new model.
		next = withChanges(s.data, agent, from, req)
		s.data.Title, s.data.Model, s.data.Mode = next.Title, next.Model, next.Mode
		s.data.Plan, s.data.Options = next.Plan, next.Options
		s.data.Pinned, s.data.ArchiveTime = next.Pinned, next.ArchiveTime
		if talks(req) {
			s.changed()
		} else {
			s.publish()
		}
		out = proto.Clone(s.data).(*nodev1.Session)
		return nil
	})
	return out, err
}

// talks tells whether the request changes the conversation, not only where
// clients list it.
func talks(req *nodev1.UpdateSessionRequest) bool {
	return req.Title != nil || req.Model != nil || req.Mode != nil || req.Plan != nil || len(req.Options) > 0
}

// withChanges returns a copy of data with the fields that are set. A model
// other than from keeps only the options it has too.
func withChanges(data *nodev1.Session, agent *nodev1.Agent, from string, req *nodev1.UpdateSessionRequest) *nodev1.Session {
	next := proto.Clone(data).(*nodev1.Session)
	if req.Title != nil {
		next.Title = *req.Title
	}
	if req.Model != nil && *req.Model != from {
		next.Model = *req.Model
		next.Options = prune(agent, next.Model, next.Options)
	}
	if req.Mode != nil {
		next.Mode = *req.Mode
	}
	if req.Plan != nil {
		next.Plan = *req.Plan
	}
	if req.Pinned != nil {
		next.Pinned = *req.Pinned
	}
	if req.Archived != nil {
		next.ArchiveTime = nil
		if *req.Archived {
			next.ArchiveTime = timestamppb.Now()
		}
	}
	for id, v := range req.Options {
		if v == "" {
			delete(next.Options, id)
			continue
		}
		if next.Options == nil {
			next.Options = make(map[string]string)
		}
		next.Options[id] = v
	}
	return next
}

// await waits for the agent's reply, at most replyTimeout; what says what
// is missing when it does not come.
func await[T any](ctx context.Context, reply <-chan T, what string) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, replyTimeout)
	defer cancel()
	select {
	case v := <-reply:
		return v, nil
	case <-ctx.Done():
		var none T
		return none, fmt.Errorf("%s：%w", what, ctx.Err())
	}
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
		s.turnEnded(ev.Err, ev.Usage)
	case driver.Catalog:
		s.mgr.learn(s.data.Agent, ev)
	case driver.Selection:
		if s.selected(ev) {
			s.changed()
		}
	case driver.Context:
		usage := s.usage()
		usage.UsedTokens, usage.WindowTokens = ev.UsedTokens, ev.WindowTokens
		usage.Categories, usage.CompactThreshold = ev.Categories, ev.CompactThreshold
		s.changed()
	case driver.TaskUpdate:
		s.taskUpdated(ev.Task)
	case driver.Commands:
		s.commandsChanged(ev.List)
	}
}

// selected takes what the agent says the conversation runs with and tells
// whether that changed anything.
func (s *Session) selected(sel driver.Selection) bool {
	before := proto.Clone(s.data)
	d := s.data
	d.Model = firstNonEmpty(sel.Model, d.Model)
	d.ResolvedModel = firstNonEmpty(sel.ResolvedModel, d.ResolvedModel)
	d.Mode = firstNonEmpty(sel.Mode, d.Mode)
	if sel.Plan != nil {
		d.Plan = *sel.Plan
	}
	if len(sel.Options) > 0 {
		if d.Options == nil {
			d.Options = make(map[string]string)
		}
		maps.Copy(d.Options, sel.Options)
	}
	return !proto.Equal(before, d)
}

// usage returns the session's context usage, which older sessions lack.
func (s *Session) usage() *nodev1.ContextUsage {
	if s.data.Context == nil {
		s.data.Context = new(nodev1.ContextUsage)
	}
	return s.data.Context
}

// turnEnded closes the turn with a TurnEnd item. A failed turn also gets a
// notice that carries the error.
func (s *Session) turnEnded(err error, usage driver.Usage) {
	s.cancelPrompts()
	end := &nodev1.TurnEnd{
		Outcome:      nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED,
		Duration:     durationpb.New(time.Since(s.turnStart)),
		InputTokens:  usage.InputTokens,
		OutputTokens: usage.OutputTokens,
		CostUsd:      usage.CostUSD,
	}
	state, errMsg := nodev1.SessionState_SESSION_STATE_IDLE, ""
	switch {
	case s.interrupting:
		end.Outcome = nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED
	case err != nil:
		end.Outcome = nodev1.TurnOutcome_TURN_OUTCOME_FAILED
		state, errMsg = nodev1.SessionState_SESSION_STATE_FAILED, err.Error()
		s.upsert(notice(nodev1.NoticeLevel_NOTICE_LEVEL_ERROR, errMsg))
	}
	s.upsert(&nodev1.Item{Id: "end-" + s.turn, Body: &nodev1.Item_TurnEnd{TurnEnd: end}})
	s.usage().CostUsd += usage.CostUSD
	s.setState(state, errMsg)
	s.interrupting = false
}

// connExited handles the agent process ending. It is started again on the
// next message, resuming the conversation by its handle.
func (s *Session) connExited() {
	err := s.conn.Err()
	s.conn = nil
	s.endTasks()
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
	s.turnEnded(errors.New(msg), driver.Usage{})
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

// changed records activity in the conversation, then persists and
// publishes the session.
func (s *Session) changed() {
	s.data.UpdateTime = timestamppb.Now()
	s.publish()
}

// publish persists the session and publishes it.
func (s *Session) publish() {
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
