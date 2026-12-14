// Package timeline shows the timeline of a session as the web's
// components/session/timeline do: the rows worklog derives from the items,
// in a list that makes only the rows in view.
//
// A row of the list is a slot: the row of a key (worklog.Key), whose value
// changes as the items do while the slot, and what the list made of it,
// stays. Streamed text is no part of the rows, so a delta changes no row;
// the views of a reply or an output read its item's Text themselves.
//
// Over the rows are the interactions: the search in the conversation
// (search.go), the rail of turns (minimap.go), the overlay of a subagent
// (overlay.go), the menu of text selected in a reply (selection.go), the
// jumps to an item (jump.go), and the edits of the person's messages,
// which the composer sends through Editor (edit.go); Dock is the quotes
// taken, over the composer.
package timeline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/details"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the timeline asks of the panes and dialogs around it.
type Hooks struct {
	SideScope   string
	SearchOpen  *ui.Signal[bool]
	QuoteToMain func(item, quote string)
	// OpenFile opens a file of the session's workspace in the files pane,
	// at a line, 0 for none.
	OpenFile func(path string, line int)
	// RunCommand runs a command in the workspace's terminal, or puts it
	// there unrun when insert.
	RunCommand func(command string, insert bool)
	// OpenURL shows a loopback address, a server of the node's, where the
	// session previews them; nil opens them in the system's browser as any
	// other.
	OpenURL func(url string)
	// Media is the address an image the text names by path loads from, its
	// download's when download (resolveMediaUrl); nil shows none.
	Media func(path string, download bool) string
	// Fork forks the session from a turn, Handoff hands its context off
	// from one; turns count from 1.
	Fork, Handoff func(turn int)
	// ShowChanges shows the session's changes in the Git pane.
	ShowChanges func()
	// ShowPrompt brings the pending prompt of an item to the composer.
	ShowPrompt func(item string)
	// OpenGraph opens a discussion's tree in its dialog.
	OpenGraph func(*nodev1.DiscussionGraph)
	// OpenPlan shows a plan of a workspace's knowledge.
	OpenPlan func(workspace, plan string)
	// Edit opens a person's message, the first of the turn numbered turn,
	// in the composer of a session to edit it; Editing is the message the
	// composer edits, empty for none. Nil, no message is edited.
	Edit    func(key state.SessionKey, item string, turn int, msg *nodev1.UserMessage)
	Editing func(key state.SessionKey) string
	// AskSide asks about a quote of an item in the side chat; nil, the
	// selection menu does not offer it.
	AskSide func(item, quote string)
}

// Subagent is what the overlay over the conversation shows: the steps
// under the tool call Tool of the session Key, or, with no Tool, the
// delegated session Key.
type Subagent struct {
	Tool string
	Key  state.SessionKey
}

// overlays are the subagents shown over the sessions' conversations.
var overlays = map[state.SessionKey]*ui.Signal[*Subagent]{}

// Overlay is the subagent shown over the conversation of a session, nil
// for none: the composer under it is the subagent's (SubagentComposers).
// Call it on the main thread.
func Overlay(key state.SessionKey) *ui.Signal[*Subagent] {
	sig, ok := overlays[key]
	if !ok {
		sig = ui.NewSignalFunc[*Subagent](nil, nil)
		overlays[key] = sig
	}
	return sig
}

// End is where the conversation of a session shows: Away while it is away
// from its end, and ToEnd brings it back there. No conversation showing,
// it is not away and ToEnd does nothing.
type End struct {
	Away  *ui.Signal[bool]
	ToEnd func()
}

// ends are where the sessions' conversations show.
var ends = map[state.SessionKey]*End{}

// EndOf is where the conversation of a session shows, for the composer
// under it, whose pending prompt folds while it is away from its end. Call
// it on the main thread.
func EndOf(key state.SessionKey) *End {
	e, ok := ends[key]
	if !ok {
		e = &End{Away: ui.NewSignal(false), ToEnd: func() {}}
		ends[key] = e
	}
	return e
}

// overlayEnds are where the conversations of the subagent overlays show, by
// the session whose page the overlay is over.
var overlayEnds = map[state.SessionKey]*End{}

// OverlayEndOf is where the conversation in the subagent overlay over a
// session's page shows, for the composer under the overlay.
func OverlayEndOf(key state.SessionKey) *End {
	e, ok := overlayEnds[key]
	if !ok {
		e = &End{Away: ui.NewSignal(false), ToEnd: func() {}}
		overlayEnds[key] = e
	}
	return e
}

// discussionAgent is the agent of discussion rooms, whose messages are not
// edited and whose quotes are not asked about aside.
const discussionAgent = "discussion"

// opts are how a timeline shows: in the session's page, or in the
// subagent overlay over it.
type opts struct {
	// inner is a timeline in the overlay: no message sticks, and no rail,
	// quotes, forks or handoffs; its lanes are narrow.
	inner bool
	// info is the session the timeline shows, as made up of a subagent's
	// call; nil for the model's.
	info func() *nodev1.Session
	// sub is the subagent the page's overlay shows; focused says the
	// page's pane takes the keys.
	sub     *ui.Signal[*Subagent]
	focused func() bool
	// end is where an overlay's timeline tells it shows, nil for the page's.
	end *End
}

const (
	// estimate is the height of a row not yet measured: a work line with
	// the room below it, the most common row.
	estimate = 32
	// tick is how often relative times are told again, as RelativeTime's
	// interval.
	tick = time.Minute
	// freshFor is how young a message pops in, older ones being history
	// loaded (UserRow's FRESH_MS).
	freshFor = 5 * time.Second
	// listBottom is the room below the last row: the scroller's 16 under
	// its content.
	listBottom = 16
)

var (
	pane    = s.Of(s.Grow(1), s.MinHeight(0))
	loading = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted))
	// The rows keep to the chat's column, centered in the lane's gutters,
	// with 16 below the last; the head has pt-2 above it, inside the list,
	// so that nothing shows above a message stuck at the top.
	list   = s.Of(s.Grow(1), s.Padding(0, 0, listBottom, 0))
	rowBox = s.Align(s.Center)
	column = s.Of(s.Width(s.Fill), s.MaxWidth(theme.ChatMax))
	// earlier is the button that loads the turns before: a pill of text-xs.
	earlier = s.Of(s.AlignSelf(s.Center), s.Margin(0, 0, 12, 0), s.Height(26), s.Padding(0, 12), s.Gap(6), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Transparent), theme.TextXS, s.FontWeight(s.Regular), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Pressed(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Cursor(s.CursorDefault), s.Background(s.Transparent), s.TextColor(s.Palette.TextMuted)))
	// back is the pill that goes back to the end, centered 14 over the
	// bottom: size-7, or h-7 px-3 with words while the agent waits.
	back = s.Of(s.Position(s.Absolute), s.Attach(s.AnchorBottom, s.AnchorBottom), s.Bottom(14), s.Height(28), s.MinWidth(28), s.Gap(6),
		s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card.Alpha(0.95)), theme.PanelSM,
		s.TextColor(s.Palette.Text.Alpha(0.8)), theme.TextXS, s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.Card), s.TextColor(s.Palette.Text)))
	backWords = s.Padding(0, 12)
	muted     = s.TextColor(s.Palette.TextMuted)
	subtle    = s.TextColor(theme.Subtle)
	danger    = s.TextColor(theme.DestructiveForeground)
	strong    = s.FontWeight(s.Medium)
	sticky    = s.Background(s.Palette.Background)
	// arrive is animate-user-bubble-enter but its fade: from smaller and
	// lower, over 0.45 s with a little overshoot. Faded, the bubble would
	// paint as a group, into a layer, which a window drawn on the CPU keeps
	// a scratch image as large for.
	arrive = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 450 * time.Millisecond, Ease: ui.CubicBezier(0.34, 1.3, 0.64, 1)}, Pose: true}),
		s.Enter(s.Scale(0.92), s.Y(6)))

	// below is the room under each kind of row (Timeline.tsx's spacing).
	below = map[worklog.Kind]float32{
		worklog.KindUser: 8, worklog.KindSubagentsFinished: 8, worklog.KindAssistant: 12, worklog.KindPlan: 12,
		worklog.KindSubagent: 8, worklog.KindWork: 4, worklog.KindApproval: 8, worklog.KindAnswered: 4,
		worklog.KindTodos: 12, worklog.KindNotice: 12, worklog.KindDiscussionEntry: 14, worklog.KindDiscussionProg: 12,
		worklog.KindDiscussionGraph: 12, worklog.KindTurnFold: 8, worklog.KindStopped: 8, worklog.KindWorking: 4,
	}
)

// slot is a row of the timeline as the list keeps it. sub are the slots of
// the rows a fold holds.
type slot struct {
	key string
	row *ui.Signal[*worklog.Row]
	sub *ui.Signal[[]*slot]
}

// derived is what rows read of the timeline besides their own, worked out
// with them as the items change.
type derived struct {
	byID     map[string]*state.Item
	children map[string][]*state.Item
	tasks    map[string]*nodev1.Task
	indices  map[string]int
	stats    map[*nodev1.TurnEnd]worklog.Stat
	latest   map[string]string
	runnable string
	// top is the row of the list holding each item, folded or not;
	// editable the messages that may be edited.
	top      map[string]int
	editable map[string]bool
	kids     map[string][]*nodev1.Item
}

// view is one timeline being shown.
type view struct {
	historyOpen *ui.Signal[bool]
	m           *state.App
	act         state.Actions
	key         state.SessionKey
	t           *state.Timeline
	h           Hooks
	c           *ui.Context
	set         *settings.Settings
	det         *details.Details
	info        *ui.Memo[*nodev1.Session]
	// taskList are the session's tasks; running, its delegated sessions
	// that run, as "node/session".
	taskList *ui.Memo[[]*nodev1.Task]
	running  *ui.Memo[map[string]bool]
	// head heads the list with the handoff and the turns not loaded.
	head  *slot
	slots map[string]*slot
	rows  *ui.Signal[[]*slot]
	ctx   *ui.Signal[*derived]
	list  *ui.ListElement[*slot, *slot]
	// hold is the row kept in place as the turns not loaded come above it.
	hold *slot
	// folds are the open states of what opens, by what it is, which outlive
	// the rows the list makes and drops.
	folds map[string]*ui.Signal[bool]
	lane  *ui.Memo[float32]
	now   *ui.Signal[time.Time]
	md    map[look]*markdown.Options
	// box shows the attached images large.
	box *markdown.Lightbox
	// scope makes the calls of the timeline's own.
	scope state.Scope
	// images are the attachments' images loaded, by URL.
	images map[string]*ui.Signal[ui.ImageSource]
	o      opts
	// els are the elements of the rows made, those folds hold too, which
	// a jump scrolls to; aim is the row a jump waits to be made, to scroll
	// it in place as start says, and flash the row flashing.
	els   map[*slot]ui.Element
	aim   *slot
	start bool
	flash *ui.Signal[*slot]
	// scroll is where the list is scrolled; hovered the item whose quote
	// the pointer is on in the composer's dock.
	scroll  *ui.ScrollState
	hovered *ui.Signal[string]
	// focused says the page's pane takes the keys; area is the timeline's
	// box.
	focused func() bool
	area    ui.Element
	// picked is the text selected of a reply that the selection menu
	// offers to quote, annotating that its note is being written;
	// lastDown and lastUp are where the pointer last pressed and went up,
	// coarse whether a finger did, ups how many times.
	picked     *ui.Signal[*picked]
	annotating *ui.Signal[bool]
	lastDown   ui.Point
	lastUp     ui.Point
	coarse     bool
	ups        *ui.Signal[int]
}

// View makes the timeline of a session, which it watches while it lasts,
// with its search, its rail of turns, and the overlay of the subagent
// opened over it.
func View(m *state.App, act state.Actions, key state.SessionKey, hooks Hooks) {
	sub := Overlay(key)
	ui.OnCleanup(func() { sub.Set(nil) })
	n := nav.Use()
	focus := keys.SideFocus()
	o := opts{sub: sub, focused: func() bool {
		return focus.Get() == hooks.SideScope && (hooks.SideScope != "" || n.Current().Key() == key)
	}}
	ui.Column().Style(pane).Children(func() {
		frame(m, act, key, hooks, o)
		subagentOverlay(m, act, key, hooks, o)
	})
}

// frame shows the timeline of a session once loaded, which it watches.
func frame(m *state.App, act state.Actions, key state.SessionKey, hooks Hooks, o opts) {
	ui.OnCleanup(act.Watch(key))
	t := m.Timeline(key)
	ui.Show(t.Loaded, func() { show(m, act, t, hooks, o) }, func() {
		ui.Column().Style(loading).Children(func() { icon.Spinner(16, "加载中") })
	})
}

func show(m *state.App, act state.Actions, t *state.Timeline, hooks Hooks, o opts) {
	c := ui.Current()
	size := c.Size()
	v := &view{
		historyOpen: ui.NewSignal(false),
		m:           m, act: act, key: t.Key, t: t, h: hooks, c: c, set: settings.Use(), det: details.For(m, act),
		head: &slot{key: "head"}, slots: map[string]*slot{},
		rows: ui.NewSignalFunc[[]*slot](nil, slices.Equal), ctx: ui.NewSignalFunc(&derived{}, nil),
		folds: map[string]*ui.Signal[bool]{}, now: ui.NewSignal(c.Now()),
		images: map[string]*ui.Signal[ui.ImageSource]{}, scope: act.Scope(),
		o: o, els: map[*slot]ui.Element{}, flash: ui.NewSignalFunc[*slot](nil, nil), scroll: ui.NewScrollState(),
		hovered: annotations.Hovered(scopeOf(t.Key)), focused: o.focused,
		picked: ui.NewSignalFunc[*picked](nil, nil), annotating: ui.NewSignal(false), ups: ui.NewSignal(0),
	}
	// The timeline's Markdown opens what it names through the hooks, and
	// subagents in the overlay.
	md := markdown.Options{
		OpenFile: hooks.OpenFile, RunCommand: hooks.RunCommand, OpenURL: hooks.OpenURL, Media: hooks.Media, App: m, Act: act,
		OpenSubagent: func(key state.SessionKey) { o.sub.Set(&Subagent{Key: key}) },
	}
	xs, muted := md, md
	xs.Size, xs.LineHeight = 12, 16
	muted.Size, muted.LineHeight, muted.Color = 14, 20, s.Palette.TextMuted
	v.md = map[look]*markdown.Options{lookReply: &md, lookXS: &xs, lookMuted: &muted}
	v.box = markdown.NewLightbox(act)
	v.info = ui.NewMemo(func() *nodev1.Session {
		if o.info != nil {
			return o.info()
		}
		if se := m.Session(t.Key); se != nil {
			return se.Info.Get()
		}
		return nil
	})
	v.taskList = ui.NewMemoFunc(v.tasks, slices.Equal)
	v.running = ui.NewMemoFunc(v.runningChildren, maps.Equal)
	v.area = ui.Box().Style(s.Grow(1), s.MinHeight(0))
	areaSize := v.area.Size()
	v.lane = ui.NewMemo(func() float32 {
		switch {
		case o.inner && areaSize.Get().Width >= innerWide:
			return innerLane
		case o.inner:
			return theme.LaneNarrow
		case hooks.SideScope == "" && size.Get().Width >= theme.LaneBreak:
			return theme.LaneWide
		}
		return theme.LaneNarrow
	})
	var stop func()
	var every func()
	every = func() { stop = c.After(tick, func() { v.now.Set(c.Now()); every() }) }
	every()
	ui.OnCleanup(func() { stop() })

	v.area.Children(func() {
		v.list = ui.List(v.rows, func(sl *slot) *slot { return sl }, v.top).
			FollowEnd().EstimatedRowHeight(estimate).Style(list).Label("时间线").Header(v.stuck).
			HoldRow(func() (int, float32, bool) {
				i := slices.Index(v.rows.Peek(), v.hold)
				return i, 0, i >= 0
			})
		v.list.TrackScroll(v.scroll)
		v.backToBottom()
		end := o.end
		if !o.inner {
			end = EndOf(t.Key)
		}
		end.ToEnd = v.toEnd
		ui.Watch(func() bool { return !v.list.AtEnd() }, func(away, _ bool) { end.Away.Set(away) })
		ui.OnCleanup(func() {
			end.ToEnd = func() {}
			end.Away.Set(false)
		})
		if !o.inner {
			v.minimap()
			v.selectionMenu()
			open := hooks.SearchOpen
			if open == nil {
				open = ui.NewSignal(false)
			}
			v.searchBar(open)
		}
	})

	ui.WatchFunc(v.derive, v.apply, nil)
	if !o.inner {
		v.restore()
		v.paneJumps()
	}
}

const (
	// innerLane is the overlay's gutter from a card 32rem wide (px-4);
	// below, px-3.
	innerLane, innerWide = 16, 512
)

// scopeOf is a session's key in the stores of the views, "<node>/sessions/<id>".
func scopeOf(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }

// derive is the rows of the items as they are, which only their values
// change: the streamed text is not in them.
func (v *view) derive() []*worklog.Row {
	// The turns are numbered after those not loaded.
	v.t.Earlier.Get()
	items := v.t.Items.Get()
	values := make([]*nodev1.Item, len(items))
	for i, it := range items {
		values[i] = it.Value.Get()
	}
	if v.hideInherited() {
		indices := worklog.TurnIndices(values, v.t.Earlier.Get())
		cutoff := int(v.info.Get().GetForkedAtTurn())
		first := slices.IndexFunc(values, func(it *nodev1.Item) bool { return indices[turnOf(it)] > cutoff })
		if first < 0 {
			values = nil
		} else {
			values = values[first:]
		}
	}
	info := v.info.Get()
	session := &nodev1.Session{State: info.GetState(), Attention: info.GetAttention(), Agent: info.GetAgent()}
	return worklog.Derive(values, session, v.taskList.Get(), worklog.Options{
		NodeID: v.key.Node, RunningDelegated: v.running.Get(), ShowReasoning: v.set.ShowReasoning.Get(),
	})
}

// tasks are the session's tasks.
func (v *view) tasks() []*nodev1.Task {
	// A native subagent shares its owner's session key. Its own task and
	// its siblings must not make it appear to be waiting on itself.
	var nested map[string]bool
	if v.o.info != nil {
		nested = map[string]bool{}
		for _, item := range v.t.Items.Get() {
			nested[item.ID] = true
		}
	}
	var out []*nodev1.Task
	for _, n := range v.m.Nodes.Get() {
		if n.ID != v.key.Node {
			continue
		}
		for _, t := range n.Tasks.Get() {
			if strings.HasPrefix(t.Name, "sessions/"+v.key.Session+"/tasks/") && (nested == nil || nested[t.Info.Get().GetToolItem()]) {
				out = append(out, t.Info.Get())
			}
		}
	}
	return out
}

// runningChildren are the delegated sessions of this one that run, as
// "node/session".
func (v *view) runningChildren() map[string]bool {
	if v.o.info != nil {
		return nil
	}
	out := map[string]bool{}
	for _, n := range v.m.Nodes.Get() {
		for _, se := range n.Sessions.Get() {
			info := se.Info.Get()
			p := info.GetParent()
			if info.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING && p.GetSession() == "sessions/"+v.key.Session && (p.GetNodeId() == v.key.Node || p.GetNodeId() == "" && n.ID == v.key.Node) {
				out[n.ID+"/"+info.GetName()] = true
			}
		}
	}
	return out
}

// same says two rows of a key show the same: a row of the same values,
// items being replaced, not changed, as they change.
func same(a, b *worklog.Row) bool {
	return a.Kind == b.Kind && a.Item == b.Item && a.Final == b.Final && a.Turn == b.Turn && a.FinishedCount == b.FinishedCount &&
		slices.Equal(a.Callbacks, b.Callbacks) && a.End == b.End && a.ID == b.ID && a.Bucket == b.Bucket &&
		slices.Equal(a.Entries, b.Entries) && a.Live == b.Live && a.Digest == b.Digest && a.Phase == b.Phase &&
		slices.EqualFunc(a.Rows, b.Rows, same)
}

// apply puts the rows in their slots, making those of new keys, and works
// out what the rows read besides.
func (v *view) apply(rows, _ []*worklog.Row) {
	items := v.t.Items.Peek()
	d := &derived{byID: make(map[string]*state.Item, len(items)), children: map[string][]*state.Item{}, tasks: map[string]*nodev1.Task{},
		top: map[string]int{}, kids: map[string][]*nodev1.Item{}}
	values := make([]*nodev1.Item, len(items))
	for i, it := range items {
		d.byID[it.ID] = it
		values[i] = it.Value.Peek()
		if p := values[i].GetParentToolId(); p != "" {
			d.children[p] = append(d.children[p], it)
			d.kids[p] = append(d.kids[p], values[i])
		}
	}
	// Only a real session's messages are edited, and never a discussion's.
	if v.h.Edit != nil && v.o.info == nil && v.info.Peek().GetAgent() != discussionAgent {
		d.editable = worklog.EditableUserIDs(values)
	}
	for _, t := range v.taskList.Peek() {
		if t.GetToolItem() != "" && d.tasks[t.GetToolItem()] == nil {
			d.tasks[t.GetToolItem()] = t
		}
	}
	d.indices = worklog.TurnIndices(values, v.t.Earlier.Peek())
	d.stats = worklog.TurnStats(values)
	d.latest = worklog.LatestNeedsInput(values, v.key.Node)
	if info := v.info.Peek(); info.GetPlan() && info.GetState() != nodev1.SessionState_SESSION_STATE_RUNNING {
		for _, it := range values {
			if it.GetText().GetPlan() {
				d.runnable = it.GetId()
			}
		}
	}
	v.ctx.Set(d)

	seen := map[string]*slot{}
	var place func(rows []*worklog.Row) []*slot
	place = func(rows []*worklog.Row) []*slot {
		out := make([]*slot, len(rows))
		for i, r := range rows {
			k := worklog.Key(r, i)
			sl := v.slots[k]
			if sl == nil {
				sl = &slot{key: k, row: ui.NewSignalFunc(r, same), sub: ui.NewSignalFunc[[]*slot](nil, slices.Equal)}
			}
			sl.row.Set(r)
			sl.sub.Set(place(r.Rows))
			seen[k] = sl
			out[i] = sl
		}
		return out
	}
	top := place(rows)
	v.slots = seen
	// The rows hold their items as worklog.Contains says, the list's head
	// before them.
	var mark func(r *worklog.Row, i int)
	mark = func(r *worklog.Row, i int) {
		if id := r.Item.GetId(); id != "" {
			d.top[id] = i
			if r.Kind == worklog.KindSubagent {
				for _, c := range d.kids[id] {
					d.top[c.GetId()] = i
				}
			}
		}
		for _, e := range r.Entries {
			d.top[e.GetId()] = i
		}
		for _, sub := range r.Rows {
			mark(sub, i)
		}
	}
	for i, r := range rows {
		mark(r, i+1)
	}
	v.rows.Set(append([]*slot{v.head}, top...))
}

// byID is the item of an id, as the rows were last worked out.
func (v *view) byID(id string) *state.Item { return v.ctx.Peek().byID[id] }

// fold is the open state of what opens, named by key, opening as open says
// the first time.
func (v *view) fold(key string, open bool) *ui.Signal[bool] {
	f, ok := v.folds[key]
	if !ok {
		f = ui.NewSignal(open)
		v.folds[key] = f
	}
	return f
}

// toggled keeps the place of the line clicked, rather than follow the
// list's end or hold the row the turns not loaded came above, as a fold
// opens or closes.
func (v *view) toggled() {
	v.hold = nil
	v.list.HoldPlace()
}

// hover is whether the pointer hovers: without, what shows on hover shows
// as the web's touch screens show it.
func (v *view) hover() bool { return v.c.Preferences().Hover() }

// stuck says a row stays at the top while the rows of its turn scroll under
// it: a person's message, not opened, but in a subagent's session. The list
// asks as it lays out.
func (v *view) stuck(sl *slot) bool {
	open, ok := v.folds["user:"+sl.key]
	return sl != v.head && sl.row.Peek().Kind == worklog.KindUser && v.sticks() && !(ok && open.Peek())
}

// sticks says the person's messages stick atop their turns: not in a
// subagent's session, nor in the overlay.
func (v *view) sticks() bool { return !v.o.inner && v.info.Get().GetParent() == nil }

// top makes a row of the list.
func (v *view) top(sl *slot, lr ui.ListRow) {
	if sl == v.head {
		ui.Column().Style(rowBox, s.Padding(func() s.Edges { return s.Pad(8, v.lane.Get(), 0, v.lane.Get()) })).Children(func() {
			ui.Column().Style(column).Children(v.headView)
		})
		return
	}
	// A person's message just sent pops in (animate-user-bubble-enter).
	if r := sl.row.Peek(); r.Kind == worklog.KindUser && v.c.Now().Sub(r.Item.GetCreateTime().AsTime()) < freshFor {
		lr.Element().Style(arrive)
	}
	// A person's message has pt-2 above it, and sticks on the background
	// while not opened.
	open := v.fold("user:"+sl.key, false)
	isUser := func() bool { return sl.row.Get().Kind == worklog.KindUser && v.sticks() }
	isSticky := func() bool { return isUser() && !open.Get() }
	// The rows after the message being edited fade, as what the edit drops.
	dimmed := func() bool { e := v.editRow(); return e > 0 && lr.Index() > e }
	ui.Column().Style(rowBox, s.Padding(func() s.Edges { return s.Pad(0, v.lane.Get()) }), s.When(isSticky, sticky)).Children(func() {
		ui.Column().Style(column, s.When(isUser, s.PaddingTop(8))).Children(func() { v.row(sl) })
		ui.Show(dimmed, func() { ui.Box().Style(faded).PassThrough(true) })
	})
}

// row makes a row of a kind, with the room below it.
func (v *view) row(sl *slot) {
	kind := func() worklog.Kind { return sl.row.Get().Kind }
	el := ui.Column().Style(s.MinWidth(0), s.PaddingBottom(func() float32 { return below[kind()] }))
	v.made(sl, el)
	el.Children(func() {
		ui.Show(func() bool { return v.flash.Get() == sl }, flashing)
		ui.DynamicOn(kind, func(k worklog.Kind) {
			r := sl.row.Peek()
			switch k {
			case worklog.KindUser:
				v.user(sl)
			case worklog.KindSubagentsFinished:
				v.watchTurn(sl)
			case worklog.KindAssistant:
				v.assistant(sl)
			case worklog.KindPlan:
				v.planRow(sl)
			case worklog.KindSubagent:
				v.subagent(v.byID(r.Item.GetId()))
			case worklog.KindWork:
				v.work(sl)
			case worklog.KindApproval:
				v.approval(v.byID(r.Item.GetId()))
			case worklog.KindAnswered:
				v.answered(v.byID(r.Item.GetId()))
			case worklog.KindTodos:
				v.todosCard(v.byID(r.Item.GetId()))
			case worklog.KindNotice:
				v.notice(v.byID(r.Item.GetId()))
			case worklog.KindDiscussionEntry:
				v.discussionEntry(v.byID(r.Item.GetId()))
			case worklog.KindDiscussionProg:
				v.discussionProgress(v.byID(r.Item.GetId()))
			case worklog.KindDiscussionGraph:
				v.discussionGraph(v.byID(r.Item.GetId()))
			case worklog.KindTurnFold:
				v.turnFold(sl)
			case worklog.KindStopped:
				stopped(r.End)
			case worklog.KindWorking:
				working(sl)
			}
		})
	})
}

// rowsOf makes the rows a fold holds.
func (v *view) rowsOf(sl *slot) {
	ui.Column().Style(s.PaddingTop(8)).Children(func() {
		ui.For(sl.sub, func(sl *slot) *slot { return sl }, v.row)
	})
}

// A side fork starts at the boundary. Keep the full index for search and edit.
func (v *view) hideInherited() bool {
	return !v.o.inner && v.h.SideScope != "" && !v.historyOpen.Get() && int(v.info.Get().GetForkedAtTurn()) > v.t.Earlier.Get()
}

// headView heads the list: the handoff the session came of, and the button
// that loads the turns before.
func (v *view) headView() {
	ui.Show(func() bool {
		info := v.info.Get()
		return info.GetHandoff() != nil && info.GetSideSessionOf() == ""
	}, func() { v.handoff() })
	busy := ui.NewSignal(false)
	// The load settles as the turns come, or fail to.
	ui.WatchFunc(func() any { return [2]any{v.t.Earlier.Get(), v.m.Failure.Get()} }, func(any, any) { busy.Set(false) }, nil)
	ui.Show(v.hideInherited, func() {
		ui.Button("").Label("展开主会话历史").Style(earlier).OnClick(func() { v.historyOpen.Set(true) }).Children(func() {
			ui.Text(func() string {
				return fmt.Sprintf("展开主会话历史（前 %d 轮）", v.info.Get().GetForkedAtTurn())
			})
		})
	})
	ui.Show(func() bool { return !v.hideInherited() && v.t.Earlier.Get() > 0 }, func() {
		ui.Button("").Style(earlier).Disabled(busy).OnClick(func() {
			// The list holds a row where it is as rows come above it, but
			// for a view at its very top, which this one is: a hair below,
			// it holds the row.
			if rows := v.rows.Peek(); len(rows) > 1 {
				v.hold = rows[1]
				v.list.ScrollBy(1)
			}
			busy.Set(true)
			v.act.LoadEarlier(v.key)
		}).Children(func() {
			ui.Show(busy, func() {
				icon.Spinner(12, "加载中")
				ui.Text("正在加载更早的对话…")
			}, func() {
				ui.Textf("显示更早的 %d 轮对话", v.t.Earlier)
			})
		})
	})
}

// toEnd brings the list back to its end, holding no row.
func (v *view) toEnd() {
	v.hold = nil
	v.list.ScrollToEnd()
}

// backToBottom is the pill that goes back to the end while the list is
// away from it, saying so while the agent waits on the person.
func (v *view) backToBottom() {
	attention := func() bool { return v.info.Get().GetAttention() }
	ui.ButtonBase().Style(back, s.When(attention, backWords)).Label("回到底部").Hidden(v.list.AtEnd).
		OnClick(v.toEnd).
		Children(func() {
			ui.Show(attention, func() {
				ui.Box().Style(theme.Dot, s.Background(theme.Statuses[theme.Waiting].Dot))
				ui.Text("需要你的决定")
			})
			icon.Of(icon.ArrowDown, 14)
		})
}

// anchors are where the reader left each conversation, by the key of the
// row at the top of the view, the least recently left dropped past 50 (the
// web's MAX_ANCHORS); one left at its end keeps none.
var anchors struct {
	keys []state.SessionKey
	rows map[state.SessionKey]string
}

// restore shows the conversation where the reader left it, and keeps where
// they leave it.
func (v *view) restore() {
	if anchors.rows == nil {
		anchors.rows = map[state.SessionKey]string{}
	}
	if at, ok := anchors.rows[v.key]; ok {
		v.c.Post(func() {
			if i := slices.IndexFunc(v.rows.Peek(), func(sl *slot) bool { return sl.key == at }); i >= 0 {
				v.list.ScrollTo(i, s.Start)
			}
		})
	}
	ui.OnCleanup(func() {
		anchors.keys = slices.DeleteFunc(anchors.keys, func(k state.SessionKey) bool { return k == v.key })
		delete(anchors.rows, v.key)
		first, _ := v.list.Visible()
		if rows := v.rows.Peek(); v.list.AtEnd() || first >= len(rows) {
			return
		}
		anchors.keys = append(anchors.keys, v.key)
		anchors.rows[v.key] = v.rows.Peek()[first].key
		if len(anchors.keys) > maxAnchors {
			delete(anchors.rows, anchors.keys[0])
			anchors.keys = anchors.keys[1:]
		}
	})
}

// maxAnchors is how many conversations' places are kept, the web's
// MAX_ANCHORS.
const maxAnchors = 50

// look is how a view of Markdown in the timeline looks.
type look uint8

const (
	// lookReply is .chat-markdown, 0.9375rem on 1.3125rem; lookXS is
	// text-xs, as a prompt's body; lookMuted is text-sm in the muted color,
	// as a thought.
	lookReply look = iota
	lookXS
	lookMuted
)

// markdown shows Markdown, finished or, of a signal, streaming while
// streaming says so (nil for a finished document). All of the timeline's
// Markdown goes through it.
func (v *view) markdown(src any, streaming func() bool, l look) ui.Element {
	return v.markdownWith(src, streaming, v.md[l])
}

// pans lets a finger scroll the timeline from text that can be selected. A
// finger that rests on such text before it moves would select instead, where
// the text is taller than wide: a long message on a phone. Told that it only
// follows fingers going sideways, the text leaves the others to the list.
func pans(el ui.Element) ui.Element { return el.DragAxis(s.Horizontal) }
