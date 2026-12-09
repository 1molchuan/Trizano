// Package palette is the command palette, the web client's
// web/src/components/CommandPalette.tsx: one keystroke (mod+k, or / outside a
// field) to the sessions of every machine, actions, places to start a
// session and the rows of the settings, found by typing. With a session
// shown, its own actions, panes and scripts join them; in the IDE, its
// menus' commands do.
//
// Where the web's palette reaches into parts of the client that are not
// here yet (a session's actions, its scripts, the panes, the IDE's
// commands), it asks through Hooks, which the window fills.
//
// Differences from the web: the session whose actions show is the one the
// route shows, where the web's is the focused pane of the split; and a
// command nothing handles yet does nothing, as in the web it would with its
// handler gone.
package palette

import (
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/seen"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// Action is something to do to a session, of the web's SessionAction.
type Action struct {
	ID, Label string
	Icon      *ui.SVG
	Disabled  bool
	Run       func()
}

// Script is a project script of a session's workspace that a row runs.
type Script struct {
	ID, Name, Command string
	// Source is where it comes from, "仓库" or "本机": a tag on its row.
	Source string
	Icon   *ui.SVG
	Run    func()
}

// Hooks are what the palette asks of the rest of the client. The window
// fills them as the parts come.
type Hooks struct {
	// SessionActions is what can be done to the session (useSessionActions,
	// which the title menu and the sidebar's menu list too). rename starts
	// renaming in the palette: the action with the id "rename" calls it.
	SessionActions func(key state.SessionKey, rename func()) []Action
	// Rename sets the title of the session; an empty or unchanged one does
	// nothing (renameSession).
	Rename func(key state.SessionKey, title string)
	// Scripts are the scripts of the session's workspace that run in
	// terminals and apply to the whole workspace, none while it is gone.
	Scripts func(key state.SessionKey) []Script
	// OpenPane shows a pane of the session; ToggleArea shows or folds its
	// pane area; CloseAllPanes closes its panes.
	OpenPane      func(key state.SessionKey, kind layout.Kind)
	ToggleArea    func(key state.SessionKey)
	CloseAllPanes func(key state.SessionKey)
	// ShowContext shows the session's context (environment, branch,
	// tokens).
	ShowContext func(key state.SessionKey)
	// IDE are the commands of the IDE's menus for the IDE route shown.
	IDE func(r nav.Route) []keys.IdeCommand
}

// The palette's look: top-[12dvh], w-[min(640px,92vw)], rounded-2xl, over
// bg-black/16 (bg-black/32 dark); its results at most 60dvh high.
const (
	topShare, widthShare, listShare = 0.12, 0.92, 0.6
	maxWidth                        = 640
)

var (
	// The panel grows from 98% in 150 ms over its scrim fading in, and goes
	// at once as the scrim fades out (data-starting-style:scale-98; the web
	// fades the panel too, which a window drawn on the CPU would draw in a
	// layer as large as the window).
	box = s.Of(s.MinHeight(0), s.Radius(theme.Radius2XL), s.Background(theme.Popover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.ShadowLG, s.Overflow(s.Clip),
		ui.Animate(theme.Fade(150*time.Millisecond, ui.Transition{Pose: true})), s.Enter(s.Scale(0.98)))
	// The field: h-12 border-b px-4 gap-2.5, text-[15px]; its icon size-4,
	// muted.
	field = s.Of(s.Height(48), s.NoShrink(true), s.Gap(10), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.FontSize(15))
	input = s.Of(s.Grow(1), s.MinWidth(0), s.PlaceholderColor(s.Palette.TextMuted))
	// A group's name: px-2.5 pt-2 pb-1, text-xs muted. A row: h-9 gap-2.5
	// rounded-lg px-2.5, text-sm; the active one on bg-accent.
	groupName = s.Of(s.Padding(8, 10, 4, 10), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	rowBox    = s.Of(s.Height(36), s.Gap(10), s.Padding(0, 10), s.Radius(theme.RadiusLG), theme.TextSM)
	rowActive = s.Background(s.Palette.SurfaceHover)
	rowOff    = s.Opacity(0.5)
	title     = s.Of(s.SingleLine(true), s.MinWidth(0))
	hintText  = s.Of(s.Grow(1), s.SingleLine(true), s.MinWidth(0), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	tail      = s.Of(s.Gap(8), s.NoShrink(true))
	// No results: py-10, text-sm muted, centered.
	none = s.Of(s.Padding(40, 0), s.Align(s.Center), s.TextColor(s.Palette.TextMuted), theme.TextSM)
	// Its words, which a text cannot center itself.
	nothing = s.Of(s.TextColor(s.Palette.TextMuted), theme.TextSM)
	// The results: p-2, a row inset by it at its sides.
	results = s.Of(s.Padding(8), s.MinHeight(0))
	// What the renaming shows under its field: px-4 py-2.5, text-xs muted.
	renameHelp = s.Of(s.Padding(10, 16), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// recent is how many sessions the palette lists before anything is typed,
// and limit how many of a group it lists after.
const recent, limit = 8, 20

// palette is the palette of a window.
type palette struct {
	c     *ui.Context
	m     *state.App
	h     Hooks
	n     *nav.Nav
	set   *settings.Settings
	sn    *seen.Seen
	split *layout.Split
	open  *ui.Signal[bool]
	// route is where the window was as the palette opened, and focused the
	// session it showed, none off a session's page.
	route   nav.Route
	focused state.SessionKey
	// pending is what an item chosen does once the palette has closed.
	pending func()
}

// View makes the palette, which mod+k shows over the window. Call it once in
// the window's view.
func View(m *state.App, _ state.Actions, h Hooks) {
	p := &palette{c: ui.Current(), m: m, h: h, n: nav.Use(), open: ui.NewSignal(false)}
	keys.Handle(keys.PaletteToggle, func() {
		if !p.open.Peek() {
			// What loads from the store as it is first used is asked for here,
			// not as the view is made, which may not write signals.
			p.set, p.sn, p.split = settings.Use(), seen.Use(), layout.UseSplit()
			p.route = p.n.Current()
			p.focused = p.route.Key()
			// An item chosen just before reopening runs only if the palette
			// closes for it, not at the next close.
			p.pending = nil
		}
		p.open.Set(!p.open.Peek())
	})
	ui.DialogBase(p.open, p.dialog)
}

func (p *palette) dialog(backdrop, panel ui.Element) {
	overlay.Cover()
	ui.OnCleanup(func() {
		if run := p.pending; run != nil {
			p.pending = nil
			p.c.Post(run)
		}
	})
	size := p.c.Size()
	backdrop.Style(theme.ScrimMotion(theme.CommandScrim, theme.Fade(150*time.Millisecond, ui.Transition{}).Animation), s.Justify(s.Start), s.Dynamic(func() s.Attr { return s.Padding(size.Get().Height*topShare, 0, 0, 0) }))
	panel.Label("命令面板").Style(box, s.Dynamic(func() s.Attr { return s.Width(min(maxWidth, size.Get().Width*widthShare)) })).
		// The page's shortcuts are off under a dialog, so its own one closes it here.
		OnKey(func(k ui.KeyEvent) bool {
			if !keys.Match(k, keys.KeysOf(keys.PaletteToggle)) {
				return false
			}
			p.open.Set(false)
			return true
		})
	inStage := p.route.Page == nav.Home || p.route.Page == nav.Session
	if p.route.Page == nav.IDE {
		p.results(func() []*item { return p.ideItems(p.route) }, true)
		return
	}
	var se *state.Session
	if inStage {
		se = p.m.Session(p.focused)
	}
	if se == nil {
		p.results(func() []*item {
			if inStage {
				return p.splitItems()
			}
			return nil
		}, false)
		return
	}
	renaming := ui.NewSignal(false)
	rename := func() { renaming.Set(true) }
	ui.Show(renaming, func() { p.renameView(se) }, func() {
		p.results(func() []*item { return p.sessionHere(se, p.splitItems(), rename) }, false)
	})
}

// run runs an item once the palette has closed and given the focus back.
func (p *palette) run(action func()) {
	p.pending = action
	p.open.Set(false)
}

// execute runs what an item does; renaming goes on in the palette.
func (p *palette) execute(it *item) {
	switch {
	case it.disabled:
	case it.id == "session:rename":
		it.run()
	default:
		p.run(it.run)
	}
}

// row is a line of the results: a group's name, or an item that matched.
type row struct {
	group string
	hit   hit
	// index counts the items only, as the keys step through them, and at
	// counts the rows.
	index, at int
}

// key is what names the row in the list: its group, or its item.
func (r *row) key() string {
	if r.group != "" {
		return "group:" + r.group
	}
	return r.hit.id
}

// same reports whether o shows what r does.
func (r *row) same(o *row) bool {
	if r.group != "" || o.group != "" {
		return r.group == o.group && r.at == o.at
	}
	a, b := r.hit, o.hit
	return r.index == o.index && r.at == o.at && slices.Equal(a.positions, b.positions) && a.disabled == b.disabled && a.keys == b.keys &&
		(a.live != nil || a.title == b.title) && a.hint == b.hint
}

// results shows the field and what the query finds among the items of the
// page: the sessions, workspaces and settings, and here, the page's own
// actions.
func (p *palette) results(here func() []*item, omitSettingsShortcuts bool) {
	query := ui.NewSignal("")
	active := ui.NewSignal(0)
	// A row is kept while what it shows is, so that a session that changes
	// makes its own row new, not the list's.
	var old map[string]*row
	rows := ui.NewMemoFunc(func() []*row {
		next := p.rowsOf(strings.TrimSpace(query.Get()), here, omitSettingsShortcuts)
		kept := map[string]*row{}
		for i, r := range next {
			if o, ok := old[r.key()]; ok && o.same(r) {
				next[i] = o
			}
			kept[r.key()] = next[i]
		}
		old = kept
		return next
	}, slices.Equal[[]*row])
	hits := ui.NewMemoFunc(func() []*row {
		return slices.DeleteFunc(slices.Clone(rows.Get()), func(r *row) bool { return r.group != "" })
	}, nil)
	current := ui.NewMemo(func() int { return min(active.Get(), len(hits.Get())-1) })
	chosen := ui.NewSelector(current)
	var list *ui.ListElement[*row, string]
	// A new query starts from the first result, at the top.
	ui.Watch(query.Get, func(string, string) {
		active.Set(0)
		p.c.Post(func() {
			if list != nil {
				list.ScrollTo(0, s.Start)
			}
		})
	})
	move := func(by int) {
		if n := len(hits.Peek()); n > 0 {
			active.Set((current.Peek() + by + n) % n)
			list.ScrollTo(hits.Peek()[current.Peek()].at, 0)
		}
	}
	ui.Row().Style(field).Children(func() {
		icon.Of(icon.Search, 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.TextInputBase(query).Placeholder("搜索会话、操作和设置…").OnSubmit(func() {
			if n := hits.Peek(); len(n) > 0 {
				p.execute(n[current.Peek()].hit.item)
			}
		}).Label("搜索会话、操作和设置").Style(input).Focus()
	}).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			move(1)
		case ui.KeyUp:
			move(-1)
		default:
			return false
		}
		return true
	})
	size := p.c.Size()
	ui.Column().Style(results, s.Dynamic(func() s.Attr { return s.MaxHeight(size.Get().Height * listShare) })).Children(func() {
		ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
			ui.Column().Style(none).Children(func() { ui.Text("没有匹配的结果").Style(nothing) })
		}, func() {
			list = ui.List(rows, (*row).key, func(r *row, _ ui.ListRow) {
				if r.group != "" {
					ui.Text(r.group).Style(groupName)
					return
				}
				p.line(r, chosen, active)
			}).Label("结果").EstimatedRowHeight(36).Style(s.MinHeight(0))
		})
	})
}

// line is an item's row.
func (p *palette) line(r *row, chosen *ui.Selector[int], active *ui.Signal[int]) {
	it := r.hit.item
	ui.Row().Label(it.name).Style(rowBox, s.Dynamic(func() s.Attr {
		look := s.Of()
		if chosen.Is(r.index) {
			look = s.Of(look, rowActive)
		}
		if it.disabled {
			look = s.Of(look, rowOff)
		}
		return look
	})).OnClick(func() { p.execute(it) }).OnPointerMove(func(float32, float32) {
		if !chosen.Is(r.index) {
			active.Set(r.index)
		}
	}).Children(func() {
		it.icon()
		switch {
		case len(r.hit.positions) > 0:
			ui.Spans(func() []ui.Span { return highlight(it.name(), r.hit.positions) }).Style(title)
		default:
			ui.Text(it.name).Style(title)
		}
		if it.hint != "" {
			ui.Text(it.hint).Style(hintText)
		} else {
			ui.Spacer()
		}
		if it.trailing != nil || it.keys != "" {
			ui.Row().Style(tail).Children(func() {
				if it.trailing != nil {
					it.trailing()
				}
				if it.keys != "" {
					Kbd(it.keys)
				}
			})
		}
	})
}

// rowsOf are the groups the query finds, with their items: the recent
// sessions and the actions before anything is typed, then sessions, actions,
// workspaces and settings, the empty groups left out.
func (p *palette) rowsOf(q string, here func() []*item, omitSettingsShortcuts bool) []*row {
	nodes := model.Snapshot(p.m.Nodes.Get())
	actions := p.generalItems()
	if omitSettingsShortcuts {
		actions = slices.DeleteFunc(actions, func(it *item) bool { return it.id == "command:settings.open" || it.id == "command:shortcuts.show" })
	}
	actions = append(actions, here()...)
	sessions := p.sessionItems(nodes)
	type group struct {
		name string
		hits []hit
	}
	var groups []group
	if q == "" {
		groups = []group{{"最近会话", search(sessions[:min(recent, len(sessions))], "")}, {"操作", search(actions, "")}}
	} else {
		groups = []group{
			{"会话", limited(search(sessions, q))}, {"操作", search(actions, q)},
			{"工作区", limited(search(p.workspaceItems(nodes), q))}, {"设置", limited(search(p.settingItems(), q))},
		}
	}
	var out []*row
	index := 0
	for _, g := range groups {
		if len(g.hits) == 0 {
			continue
		}
		out = append(out, &row{group: g.name})
		for _, h := range g.hits {
			out = append(out, &row{hit: h, index: index, at: len(out)})
			index++
		}
	}
	return out
}

// limited is the best of a group's hits.
func limited(hits []hit) []hit { return hits[:min(limit, len(hits))] }

// renameView is the palette renaming the session in place of the results:
// Enter saves, Escape leaves.
func (p *palette) renameView(se *state.Session) {
	current := se.Info.Peek().Title
	text := ui.NewSignal(current)
	ui.Row().Style(field).Children(func() {
		icon.Of(icon.Pencil, 16).Style(s.TextColor(s.Palette.TextMuted))
		in := ui.TextInputBase(text).OnSubmit(func() {
			title := strings.TrimSpace(text.Peek())
			p.run(func() { p.h.Rename(se.Key, title) })
		})
		in.SetTextSelection(0, len([]rune(current)))
		in.Label("会话标题").Style(s.Grow(1), s.MinWidth(0)).Focus()
	})
	ui.Text("重命名「" + current + "」：回车保存，Esc 取消").Style(renameHelp)
}
