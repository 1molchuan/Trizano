// Package sidechat is the side chat pane (web/src/components/panes/sidechat):
// a lightweight chat with an agent of its own beside the session, to ask
// something or branch off a quick parallel thread without filling the
// session's context. The session it talks to is made with the first
// question, or forked from the session; the pane remembers it for this
// window.
package sidechat

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Prompt is the panel over the input of what the side agent asks or wants
// approved (usePromptSlots): the composer's, still to come.
type Prompt struct {
	// Pending says whether the side session has something to answer.
	Pending func(side *state.Session) bool
	// Attached makes the panel, whose answers go through the draft of
	// draftScope.
	Attached func(side *state.Session, draftScope string)
}

// Hooks are what the pane's Markdown and prompts ask of the panes and
// dialogs still to come; each is given the pane's session, whose panes the
// files and commands the side chat names open in.
type Hooks struct {
	OpenFile   func(p panes.Props, path string, line int)
	RunCommand func(p panes.Props, command string, insert bool)
	Media      func(p panes.Props, path string, download bool) string
	Prompt     Prompt
}

// Install registers the pane, with the hooks the shell makes.
func Install(h Hooks) {
	panes.Register(layout.Sidechat, func(p panes.Props) { view(p, h) })
}

// sideKey is where a window keeps the side session of a session's scope, as
// the web keeps it in the tab's session storage.
func sideKey(scope string) string { return "trizano:sidechat:" + scope }

// draftScope is where the question being written waits.
func draftScope(scope string) string { return "sidechat:" + scope }

// unsentText is what stays in the input once sent went: nothing when it
// still holds just that, what was typed after it while it was on its way,
// and all of it when it was edited meanwhile.
func unsentText(now, sent string) string {
	if now == sent {
		return ""
	}
	if rest, ok := strings.CutPrefix(now, sent); ok {
		return strings.TrimLeft(rest, " \t\r\n")
	}
	return now
}

var (
	pane   = s.Of(s.Grow(1), s.MinHeight(0))
	scroll = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(12))
	muted  = s.TextColor(s.Palette.TextMuted)
	// The first screen is centered, gap-3, px-4.
	intro      = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12), s.Padding(0, 16))
	introTitle = s.Of(theme.TextSM, s.FontWeight(s.Medium), s.TextAlign(s.Center))
	introText  = s.Of(theme.TextXS, muted, s.TextAlign(s.Center))
	outline    = s.Of(theme.Outline, theme.ButtonXS, s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorDefault)))
	wait       = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center))
)

// shown is what the body shows: the first screen, a timeline not loaded
// yet, or the messages.
type shown struct {
	name string
	kind uint8
}

const (
	first uint8 = iota
	loading
	messages
)

func view(p panes.Props, hooks Hooks) {
	c := ui.Current()
	ps, st, drafts, sn := panes.Use(), store.Use(), composer.UseDrafts(), seen.Use()
	rpc, n, node := p.Act.Scope(), nav.Use(), p.Key.Node
	scope, dscope := p.Scope, draftScope(p.Scope)
	quotes := UseQuotes()

	name := ui.NewSignal("")
	if v, ok := st.Session.Get(sideKey(scope)); ok {
		name.Set(v)
	}
	// The input's text, in step with the draft, which is where a message
	// taken back comes to.
	text := ui.NewSignal(drafts.Of(dscope).Text)
	ui.Watch(func() string { return drafts.Signal(dscope).Get().Text }, func(t, _ string) {
		if t != text.Peek() {
			text.Set(t)
		}
	})
	ui.Watch(text.Get, func(t, _ string) {
		if t != drafts.Of(dscope).Text {
			drafts.Update(dscope, func(d composer.Draft) composer.Draft { d.Text = t; return d })
		}
	})

	side := ui.NewMemo(func() *state.Session {
		if name.Get() == "" {
			return nil
		}
		return p.M.Session(state.KeyOf(node, name.Get()))
	})
	keyOf := func() state.SessionKey { return state.KeyOf(node, name.Peek()) }
	running := ui.NewMemo(func() bool {
		return side.Get() != nil && side.Get().Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
	})
	info := func() *nodev1.Session { return side.Get().Info.Get() }
	busy, stops := ui.NewSignal(false), ui.NewSignal(0)
	inFlight := false
	end := func() {}

	// The timeline of the side session is watched while it is bound, and what
	// it says counts as seen, as in the session's view.
	ui.DynamicOn(name.Get, func(nm string) {
		if nm != "" {
			ui.OnCleanup(p.Act.Watch(state.KeyOf(node, nm)))
		}
	})
	ui.Watch(func() uint64 {
		if side.Get() == nil {
			return 0
		}
		return info().GetRev()
	}, func(rev, _ uint64) {
		if side.Peek() != nil {
			sn.Mark(keyOf(), rev)
		}
	})
	bind := func(nm string) {
		st.Session.Set(sideKey(scope), nm)
		name.Set(nm)
	}
	fail := func(title string, err error) {
		toast.Show(c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
	}
	fork := func() {
		busy.Set(true)
		var res *nodev1.ForkSessionResponse
		rpc.Do(func(ctx context.Context) error {
			var err error
			res, err = p.Act.Node(node).Sessions.ForkSession(ctx, &nodev1.ForkSessionRequest{
				Session: p.Session.Info.Peek().GetName(), Title: p.Session.Info.Peek().GetTitle() + " · 侧栏追问",
			})
			return err
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				fail("无法创建侧栏追问", err)
				return
			}
			p.Act.PutSession(node, res.GetSession())
			bind(res.GetSession().GetName())
		})
	}
	// send sends once at a time, and not while the side agent works: the
	// button stops it then. The excerpts go with the question; those picked
	// while it is on its way stay for the next one.
	send := func() {
		draft := text.Peek()
		if strings.TrimSpace(draft) == "" || inFlight || running.Peek() {
			return
		}
		sent := quotes.Of(scope)
		body := format(sent, draft)
		inFlight = true
		busy.Set(true)
		finish := func(title string, err error) {
			inFlight = false
			busy.Set(false)
			if err != nil {
				fail(title, err)
				return
			}
			end()
			text.Set(unsentText(text.Peek(), draft))
			for _, q := range sent {
				quotes.Remove(scope, q.ID)
			}
		}
		me := p.Session.Info.Peek()
		if side.Peek() == nil {
			var res *nodev1.CreateSessionResponse
			rpc.Do(func(ctx context.Context) error {
				var err error
				res, err = p.Act.Node(node).Sessions.CreateSession(ctx, &nodev1.CreateSessionRequest{
					Workspace: p.Workspace.Peek().GetName(), Agent: me.GetAgent(), Model: me.GetModel(), Mode: me.GetMode(),
					Title: me.GetTitle() + " · 侧栏", Text: body,
				})
				return err
			}, func(err error) {
				if err == nil {
					p.Act.PutSession(node, res.GetSession())
					bind(res.GetSession().GetName())
				}
				finish("无法创建侧栏对话", err)
			})
			return
		}
		rpc.Do(func(ctx context.Context) error {
			_, err := p.Act.Node(node).Sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: "sessions/" + keyOf().Session, Text: body})
			return err
		}, func(err error) { finish("发送失败", err) })
	}
	// stop stops the side agent, and takes back the message when it held
	// nothing but thinking.
	stop := func() {
		stops.Set(stops.Peek() + 1)
		var withdrawn *nodev1.UserMessage
		rpc.Do(func(ctx context.Context) error {
			res, err := p.Act.Node(node).Sessions.Interrupt(ctx, &nodev1.InterruptRequest{Session: "sessions/" + keyOf().Session, WithdrawIfOnlyThinking: true})
			withdrawn = res.GetWithdrawnMessage()
			return err
		}, func(err error) {
			stops.Set(stops.Peek() - 1)
			if err != nil {
				fail("无法停止", err)
			} else if withdrawn != nil {
				drafts.PrependWithdrawn(dscope, withdrawn)
			}
		})
	}

	panes.Frame(p, layout.Sidechat, panes.FrameOptions{Actions: func() {
		ui.Show(func() bool { return side.Get() != nil }, func() {
			panes.Button(icon.ExternalLink, "在主视图打开").OnClick(func() { n.Go(nav.SessionOf(keyOf())) })
		})
		panes.Button(icon.Plus, "新建空白侧栏对话").OnClick(func() {
			st.Session.Remove(sideKey(scope))
			name.Set("")
		})
	}}, func() {
		ui.Column().Style(pane).Children(func() {
			ui.Box().Style(pane).Children(func() {
				ui.DynamicOn(func() shown {
					switch {
					case side.Get() == nil:
						return shown{kind: first}
					case !p.M.Timeline(state.KeyOf(node, name.Get())).Loaded.Get():
						return shown{name.Get(), loading}
					}
					return shown{name.Get(), messages}
				}, func(sh shown) {
					switch sh.kind {
					case first:
						ui.Column().Style(intro).Children(func() {
							icon.Of(icon.MessageCircle, 28).Style(s.Opacity(0.5), muted)
							ui.Column().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
								ui.Text("不污染主会话上下文的独立追问").Style(introTitle)
								ui.Text("在下方直接提问会新建独立会话，也可以一键从当前会话上下文分叉出来追问细节。").Style(introText)
							})
							ui.Button("").Label("基于当前上下文分叉追问").Style(outline).Disabled(func() bool {
								return busy.Get() || p.Session.Info.Get().GetState() == nodev1.SessionState_SESSION_STATE_RUNNING
							}).OnClick(fork).Children(func() {
								icon.Of(icon.GitFork, 14)
								ui.Text("基于当前上下文分叉追问")
							})
						})
					case loading:
						ui.Box().Style(wait).Children(func() { icon.Spinner(16, "加载中") })
					default:
						md := &markdown.Options{
							OpenFile:   func(path string, line int) { hooks.OpenFile(p, path, line) },
							RunCommand: func(command string, insert bool) { hooks.RunCommand(p, command, insert) },
							Media:      func(path string, download bool) string { return hooks.Media(p, path, download) },
							App:        p.M, Act: p.Act,
						}
						end = timelineView(p, state.KeyOf(node, sh.name), md, running, func() bool { return hooks.Prompt.Pending(side.Get()) })
					}
				})
			})
			(&chat{p: p, hooks: hooks, ps: ps, quotes: quotes, text: text, busy: busy, stops: stops, running: running, side: side, name: name, send: send, stop: stop, dscope: dscope}).footer()
		})
	})
}

// chat is a view of the pane, whose footer the input and the excerpts are.
type chat struct {
	p       panes.Props
	hooks   Hooks
	ps      *layout.Panes
	quotes  *Quotes
	text    *ui.Signal[string]
	busy    *ui.Signal[bool]
	stops   *ui.Signal[int]
	running *ui.Memo[bool]
	side    *ui.Memo[*state.Session]
	name    *ui.Signal[string]
	send    func()
	stop    func()
	dscope  string
}

// format is the question with the excerpts it is about ahead of it
// (formatAnnotationsForPrompt): each quoted, numbered when there are
// several.
func format(quotes []Quote, ask string) string {
	ask = strings.TrimSpace(ask)
	if len(quotes) == 0 {
		return ask
	}
	var blocks []string
	for i, q := range quotes {
		head := "[引用]"
		if len(quotes) > 1 {
			head = "[引用 #" + itoa(i+1) + "]"
		}
		var b strings.Builder
		for _, line := range strings.Split(strings.TrimSpace(q.Text), "\n") {
			b.WriteString("> " + line + "\n")
		}
		blocks = append(blocks, head+"\n"+strings.TrimSuffix(b.String(), "\n"))
	}
	body := strings.Join(blocks, "\n\n")
	if ask == "" {
		return body
	}
	return body + "\n\n" + ask
}
