package composer

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// searchDelay is SEARCH_DELAY_MS: an @ word waits this long for more
	// before the workspace's files are searched.
	searchDelay = 80 * time.Millisecond
	// searchLimit is the files an @ word lists, as the web asks.
	searchLimit = 20
	// maxSessions and maxDelegates are the sessions and options in all a #
	// word lists, as useDelegateOptions does.
	maxSessions, maxDelegates = 6, 24
)

// optionKind is what an option of the menus is.
type optionKind uint8

const (
	commandOption optionKind = iota
	localAgentOption
	remoteAgentOption
	sessionOption
	participantOption
	fileOption
)

// option is a row of the /, @ and # menus: what it inserts, and what it
// shows.
type option struct {
	kind        optionKind
	key, insert string
	// title is the row's name; hint the words after it (a command's
	// argument hint, a node's title, a participant's role); desc a
	// command's description; agent the agent of its icon.
	title, hint, desc, agent string
	// bold are the runes of a file's path that matched.
	bold []int
}

var (
	menuBox = s.Of(s.Attach(s.AnchorTopStart, s.AnchorBottomStart), s.Top(-8), s.Width(s.Fill), s.MaxHeight(288), s.ZIndex(30),
		s.Padding(4), s.Radius(theme.RadiusMenu), theme.PanelBox)
	menuLabel = s.Of(s.Padding(4, 10, 6, 10), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Medium), muted)
	optionRow = s.Of(s.Gap(10), s.Padding(6, 10), s.Radius(theme.RadiusLG), s.Align(s.Center), theme.TextSM, s.Cursor(s.CursorDefault))
	optionOn  = s.Of(optionRow, s.Background(s.Palette.SurfaceHover))
	fill      = s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
	small     = s.Of(theme.TextXS, muted, s.NoShrink(true), s.SingleLine(true))
	nodeChip  = s.Of(s.Gap(4), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), theme.TextXS, muted, s.NoShrink(true), s.Align(s.Center))
	roleChip  = s.Of(s.Padding(2, 6), s.Radius(999), s.Background(theme.Clay.Alpha(0.1)), s.FontSize(11), s.FixedLineHeight(16), s.TextColor(theme.Clay), s.NoShrink(true))
	mono      = s.Of(theme.Mono, s.NoShrink(true))
)

// menu is the /, @ and # menus over the composer (useCommandMenu).
type menu struct {
	k     *composer
	shown *ui.Memo[*trigger]
	// dismissed is the start of the word Escape closed the menu on, until
	// the caret leaves that word; -1 for none.
	dismissed *ui.Signal[int]
	options   *ui.Memo[[]option]
	// chosen is the option made active; active is it in range.
	chosen *ui.Signal[int]
	list   *ui.ListElement[option, string]
}

func sameTrigger(a, b *trigger) bool { return a == b || a != nil && b != nil && *a == *b }

func newMenu(k *composer) *menu {
	mn := &menu{k: k, dismissed: ui.NewSignal(-1), chosen: ui.NewSignal(0)}
	found := ui.NewMemoFunc(func() *trigger { r := k.raw.Get(); return detectTrigger(r.text, r.caret) }, sameTrigger)
	ui.Watch(func() int {
		if t := found.Get(); t != nil {
			return t.start
		}
		return -1
	}, func(start, _ int) {
		if start != mn.dismissed.Peek() {
			mn.dismissed.Set(-1)
		}
	})
	mn.shown = ui.NewMemoFunc(func() *trigger {
		if t := found.Get(); t != nil && t.start != mn.dismissed.Get() {
			return t
		}
		return nil
	}, sameTrigger)
	matches := mn.files()
	skills := mn.skills()
	mn.options = ui.NewMemoFunc(func() []option {
		t := mn.shown.Get()
		if t == nil {
			return nil
		}
		switch t.kind {
		case slashMenu:
			var out []option
			for _, c := range rankCommands(mergeSkillCommands(mn.commands(), skills.Get()), t.query) {
				out = append(out, option{kind: commandOption, key: c.GetName(), insert: "/" + c.GetName() + " ", title: "/" + c.GetName(), hint: c.GetArgumentHint(), desc: c.GetDescription()})
			}
			return out
		case delegateMenu:
			return mn.delegates(strings.ToLower(t.query))
		}
		out := mn.participants(strings.ToLower(t.query))
		for _, f := range matches.Get() {
			out = append(out, option{kind: fileOption, key: f.GetPath(), insert: "@" + f.GetPath() + " ", title: f.GetPath(), bold: boldRunes(f)})
		}
		return out
	}, func(a, b []option) bool {
		return slices.EqualFunc(a, b, func(x, y option) bool { return reflect.DeepEqual(x, y) })
	})
	// The first option is active for each new query.
	ui.Watch(func() string {
		if t := mn.shown.Get(); t != nil {
			return fmt.Sprint(t.kind, ":", t.query)
		}
		return ""
	}, func(string, string) { mn.chosen.Set(0) })
	ui.Watch(mn.active, func(i, _ int) {
		if mn.list != nil && i >= 0 {
			mn.list.ScrollTo(i, 0)
		}
	})
	return mn
}

// active is the option active, -1 with none.
func (mn *menu) active() int { return min(mn.chosen.Get(), len(mn.options.Get())-1) }

// commands are the session's slash commands as its agent last told them,
// its agent's before it told (useCommands).
func (mn *menu) commands() []*nodev1.SlashCommand {
	if told := mn.k.m.Timeline(mn.k.se.Key).Commands.Get(); len(told) > 0 {
		return told
	}
	agent := mn.k.se.Info.Get().GetAgent()
	for _, a := range mn.node().Agents.Get() {
		if a.GetId() == agent {
			return a.GetCommands()
		}
	}
	return nil
}

// node is the session's node.
func (mn *menu) node() *state.Node {
	nodes := mn.k.m.Nodes.Get()
	return nodes[slices.IndexFunc(nodes, func(n *state.Node) bool { return n.ID == mn.k.se.Key.Node })]
}

// skillsCache are the skills of each node's workspace, as the web's
// skillCache: shown at once while they load again.
var skillsCache = map[string][]*nodev1.Skill{}

// skills loads the SKILL.md skills of the session's workspace.
func (mn *menu) skills() *ui.Signal[[]*nodev1.Skill] {
	k := mn.k
	sig := ui.NewSignalFunc[[]*nodev1.Skill](nil, nil)
	ps := panes.Use()
	ui.Watch(func() string { return ps.SessionWorkspace(k.scopeKey, k.se.Info.Get().GetWorkspace()) }, func(ws, _ string) {
		at := k.se.Key.Node + "/" + ws
		sig.Set(skillsCache[at])
		// A page of a new session may have no machine or workspace yet.
		if k.se.Key.Node == "" || ws == "" {
			return
		}
		var res *nodev1.ListSkillsResponse
		k.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = k.act.Node(k.se.Key.Node).Sessions.ListSkills(ctx, &nodev1.ListSkillsRequest{Workspace: ws})
			return err
		}, func(err error) {
			if err != nil {
				k.m.Report(err)
				return
			}
			skillsCache[at] = res.GetSkills()
			sig.Set(res.GetSkills())
		})
	})
	return sig
}

// files searches the workspace's files for the @ word, a moment after it
// stops changing; the last answer stays while the next is on its way.
func (mn *menu) files() *ui.Signal[[]*nodev1.FileMatch] {
	k := mn.k
	matches := ui.NewSignalFunc[[]*nodev1.FileMatch](nil, nil)
	// stop stops the search waiting or on its way.
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	ui.Watch(func() string {
		if t := mn.shown.Get(); t != nil && t.kind == mentionMenu {
			return "@" + t.query
		}
		return ""
	}, func(q, _ string) {
		stop()
		stop = func() {}
		if q == "" {
			matches.Set(nil)
			return
		}
		stop = k.c.After(searchDelay, func() {
			var res *nodev1.SearchFilesResponse
			ws := panes.Use().SessionWorkspace(k.scopeKey, k.se.Info.Peek().GetWorkspace())
			stop = k.scope.Do(func(ctx context.Context) error {
				var err error
				res, err = k.act.Node(k.se.Key.Node).Files.SearchFiles(ctx, &nodev1.SearchFilesRequest{
					Workspace: ws, Query: q[1:], Limit: searchLimit,
				})
				return err
			}, func(err error) {
				if err != nil {
					k.fail("无法搜索文件", err)
					return
				}
				matches.Set(res.GetMatches())
			})
		})
	})
	return matches
}

// boldRunes are the runes of a match's path that matched.
func boldRunes(f *nodev1.FileMatch) []int {
	var out []int
	for i := range charPositions(f.GetPath(), f.GetPositions()) {
		out = append(out, i)
	}
	slices.Sort(out)
	return out
}

// delegates are the options of a # word: the enabled agents of the
// session's node, those of the other nodes online, and sessions to refer
// to (useDelegateOptions).
func (mn *menu) delegates(q string) []option {
	var out []option
	here := mn.k.se.Key.Node
	nodes := mn.k.m.Nodes.Get()
	local := mn.node()
	for _, a := range local.Agents.Get() {
		if a.GetUnavailableReason() != "" || q != "" && !strings.Contains(strings.ToLower(a.GetId()+" "+a.GetTitle()), q) {
			continue
		}
		out = append(out, option{kind: localAgentOption, key: "agent:local:" + a.GetId(), insert: fmt.Sprintf("[#%s](trizano-delegate://local-self/%s) ", a.GetTitle(), a.GetId()),
			title: a.GetTitle(), hint: "本机委派", agent: a.GetId()})
	}
	for _, n := range nodes {
		info := n.Info.Get()
		if n.ID == here || info.GetState() != hubv1.NodeState_NODE_STATE_ONLINE {
			continue
		}
		for _, a := range n.Agents.Get() {
			if a.GetUnavailableReason() != "" || q != "" && !strings.Contains(strings.ToLower(n.ID+" "+info.GetTitle()+" "+a.GetId()+" "+a.GetTitle()), q) {
				continue
			}
			out = append(out, option{kind: remoteAgentOption, key: "agent:" + n.ID + ":" + a.GetId(),
				insert: fmt.Sprintf("[#%s · %s](trizano-delegate://%s/%s) ", a.GetTitle(), info.GetTitle(), n.ID, a.GetId()),
				title:  a.GetTitle(), hint: info.GetTitle(), agent: a.GetId()})
		}
	}
	count := 0
	ordered := append([]*state.Node{local}, slices.DeleteFunc(slices.Clone(nodes), func(n *state.Node) bool { return n.ID == here })...)
	for _, n := range ordered {
		for _, se := range n.Sessions.Get() {
			i := se.Info.Get()
			if i.GetArchiveTime() != nil || i.GetSideSessionOf() != "" || q != "" && !strings.Contains(strings.ToLower(i.GetTitle()+" "+i.GetAgent()+" "+n.Info.Get().GetTitle()), q) {
				continue
			}
			hint := n.Info.Get().GetTitle()
			if n.ID == here {
				hint = "引用会话"
			}
			out = append(out, option{kind: sessionOption, key: "session:" + n.ID + "/" + i.GetName(),
				insert: fmt.Sprintf("[@%s](trizano-session://%s/%s) ", cleanTitle(i.GetTitle()), n.ID, i.GetName()),
				title:  i.GetTitle(), hint: hint, agent: i.GetAgent()})
			if count++; count >= maxSessions {
				break
			}
		}
		if count >= maxSessions {
			break
		}
	}
	return out[:min(len(out), maxDelegates)]
}

// participants are a discussion's participants matching an @ word.
func (mn *menu) participants(q string) []option {
	d := mn.k.se.Info.Get().GetDiscussion()
	var out []option
	for _, p := range d.GetParticipants() {
		if q != "" && !strings.Contains(strings.ToLower(p.GetName()+" "+p.GetId()+" "+p.GetAgent()+" "+p.GetRole()), q) {
			continue
		}
		label := p.GetName()
		if label == "" {
			label = p.GetId()
		}
		out = append(out, option{kind: participantOption, key: "participant:" + p.GetId(), insert: "@" + label + " ", title: label,
			hint: roleLabel(d.GetModeSnapshot(), p.GetRole()), agent: p.GetAgent()})
	}
	return out
}

// roleLabel is the title the discussion's mode gives a role, as the web's
// lib/discussion.ts roleLabel.
func roleLabel(mode *nodev1.DiscussionMode, role string) string {
	for _, r := range mode.GetRoles() {
		if r.GetId() == role && r.GetLabel() != "" {
			return r.GetLabel()
		}
	}
	return role
}

// label is what the open menu lists.
func (mn *menu) label() string {
	switch t := mn.shown.Get(); {
	case t.kind == slashMenu:
		return "命令"
	case t.kind == delegateMenu:
		return "委派智能体与引用会话"
	case len(mn.k.se.Info.Get().GetDiscussion().GetParticipants()) > 0:
		return "参与者与文件"
	}
	return "文件"
}

// key takes the keys of the open menu (menuKey): the arrows move, Enter and
// Tab pick, Escape closes it for the word.
func (mn *menu) key(key ui.Key) bool {
	opts := mn.options.Peek()
	n := len(opts)
	if n == 0 {
		return false
	}
	switch key {
	case ui.KeyDown:
		mn.chosen.Set((mn.active() + 1) % n)
	case ui.KeyUp:
		mn.chosen.Set((mn.active() - 1 + n) % n)
	case ui.KeyEnter, ui.KeyTab:
		mn.pick(opts[mn.active()])
	case ui.KeyEscape:
		mn.dismissed.Set(mn.shown.Peek().start)
	default:
		return false
	}
	return true
}

// pick puts an option in place of the trigger's word, the caret after it.
func (mn *menu) pick(o option) {
	k := mn.k
	r := k.raw.Peek()
	a, z := completionSpan(r.text, mn.shown.Peek(), o.insert)
	t := k.doc.Text()
	pa, pz := rawToPos(t, a), rawToPos(t, z)
	ins := rawToText(o.insert)
	k.doc.Edit(func(e *richtext.Edit) {
		e.Replace(pa, pz, ins)
		e.Select(pa+ins.Len(), pa+ins.Len())
	})
	k.ed.Focus()
}

// popup is the open menu over the composer, as wide as it; a press in it
// leaves the focus in the input.
func (mn *menu) popup() {
	ui.Show(func() bool { return len(mn.options.Get()) > 0 }, func() {
		activeKey := ui.NewMemo(func() string {
			if i := mn.active(); i >= 0 {
				return mn.options.Get()[i].key
			}
			return ""
		})
		isActive := ui.NewSelector(activeKey)
		box := ui.Column().Style(menuBox).KeepFocus().Role(ui.RoleListBox).Label(mn.label)
		// A command's argument hint takes at most max-w-[40%] of its row,
		// inside p-1 and px-2.5.
		size := box.Size()
		hintMax := func() float32 { return 0.4 * (size.Get().Width - 2*4 - 2*10) }
		box.Children(func() {
			ui.Text(mn.label).Style(menuLabel)
			mn.list = ui.List(mn.options, func(o option) string { return o.key }, func(o option, r ui.ListRow) {
				ui.Row().Style(s.Dynamic(func() s.Attr {
					if isActive.Is(o.key) {
						return optionOn
					}
					return optionRow
				})).Role(ui.RoleOption).Label(o.title).
					OnHover(func(in bool) {
						if in {
							mn.chosen.Set(r.Index())
						}
					}).
					OnClick(func() { mn.pick(o) }).
					Children(func() { optionContent(o, hintMax) })
			}).Style(s.MinHeight(0))
		})
		ui.OnCleanup(func() { mn.list = nil })
	})
}

// optionContent is what a row of the menus shows, as each kind of option
// of CommandMenu.tsx draws it; hintMax is the widest a command's argument
// hint is.
func optionContent(o option, hintMax func() float32) {
	switch o.kind {
	case commandOption:
		ui.Text(o.title).Style(mono)
		if o.hint != "" {
			ui.Text(o.hint).Style(theme.TextXS, muted, s.SingleLine(true), s.MinWidth(0), s.MaxWidth(hintMax))
		}
		ui.Text(o.desc).Style(fill, theme.TextXS, muted, s.TextAlign(s.End))
	case localAgentOption:
		icon.Agent(o.agent, 16)
		ui.Text(o.title).Style(fill, s.FontWeight(s.Medium))
		ui.Text(o.hint).Style(small)
	case remoteAgentOption:
		icon.Agent(o.agent, 16)
		ui.Text(o.title).Style(fill)
		ui.Row().Style(nodeChip).Children(func() {
			icon.Of(icon.Server, 12)
			ui.Text(o.hint)
		})
	case sessionOption:
		icon.Of(icon.MessageSquare, 14).Style(muted)
		icon.Agent(o.agent, 14)
		ui.Text(o.title).Style(fill)
		ui.Text(o.hint).Style(small)
	case participantOption:
		icon.Agent(o.agent, 16)
		ui.Text(o.title).Style(fill, s.FontWeight(s.Medium))
		ui.Text(o.hint).Style(roleChip)
	case fileOption:
		icon.Seti(o.title, 16, 14)
		ui.Spans(boldSpans(o.title, o.bold)).Style(s.MinWidth(0), s.SingleLine(true))
	}
}

// boldSpans are a path with the runes at bold in semibold.
func boldSpans(path string, bold []int) []ui.Span {
	var out []ui.Span
	for i, r := range []rune(path) {
		st := s.Attr{}
		if slices.Contains(bold, i) {
			st = s.FontWeight(s.Semibold)
		}
		out = append(out, ui.Span{Text: string(r), Style: st})
	}
	return out
}
