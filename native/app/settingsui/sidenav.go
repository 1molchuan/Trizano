package settingsui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/hubupdate"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/settingsui/sections"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The navigation: w-64, a line at its right, bg-sidebar.
	aside = s.Of(s.Width(navWidth), s.NoShrink(true), s.MinHeight(0), s.BorderWidth(0, 1, 0, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar))
	// The search: mx-3 mt-3 h-9 rounded-lg border-input bg-background px-2.5
	// gap-2, text-sm.
	searchBox   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Margin(12, 12, 0, 12), s.Height(36), s.NoShrink(true), s.Gap(8), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background), theme.TextSM)
	searchInput = s.Of(s.Grow(1), s.MinWidth(0), s.PlaceholderColor(s.Palette.TextMuted))
	// What lists the pages or the results: px-3 pb-3.
	navList = s.Of(s.Grow(1), s.MinHeight(0))
	navPad  = s.Padding(0, 12, 12, 12)
	// A group: gap-0.5, pt-3 when it has no title; its title px-2.5 pt-4
	// pb-1, font-medium text-xs muted.
	navGroup      = s.Gap(2)
	navGroupBare  = s.Of(s.Gap(2), s.Padding(12, 0, 0, 0))
	navGroupTitle = s.Of(s.Padding(16, 10, 4, 10), s.FontWeight(s.Medium), theme.TextXS, muted)
	// A page or a result: h-8 rounded-md px-2.5 gap-2.5, text-sm in
	// sidebar-foreground/80, on bg-sidebar-accent hovered; the one shown or
	// highlighted on bg-sidebar-selected in sidebar-foreground. Its icon
	// size-4.
	navItem = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Start), s.Height(32), s.Gap(10), s.Padding(0, 10), s.Radius(theme.RadiusMD),
		s.BorderWidth(0), s.Background(s.Transparent), theme.TextSM, s.FontWeight(s.Regular), s.TextColor(theme.SidebarForeground.Alpha(0.8)), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.SidebarAccent)), s.Pressed(s.Background(theme.SidebarAccent)))
	navActive = s.Of(s.Background(theme.SidebarSelected), s.TextColor(theme.SidebarForeground), s.Hover(s.Background(theme.SidebarSelected)))
	navTitle  = s.Of(s.Grow(1), s.SingleLine(true), s.MinWidth(0))
	// The dot of the about page while the hub wants upgrading: size-1.5
	// bg-clay.
	aboutDot = s.Of(theme.Dot, s.Background(theme.Clay))
	// No result: px-2 py-6, text-xs muted, centered.
	noneBox  = s.Of(s.Padding(24, 8), s.Align(s.Center))
	noneText = s.Of(theme.TextXS, muted)
	// The words of a result that match, font-semibold in the foreground.
	match = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
)

// result is a line of the search's results: a page's title, or a row of
// it, at index among the results.
type result struct {
	page  sections.Section
	entry sections.Entry
	index int
}

func (r result) key() string {
	if r.entry.ID == "" {
		return "page:" + r.page.ID
	}
	return r.entry.ID
}

// nav is the pages by group or, while searching, the matching rows by
// page (SettingsNav). It hides under md.
func (sh *shell) nav() {
	query := ui.NewSignal("")
	active := ui.NewSignal(0)
	q := func() string { return strings.TrimSpace(query.Get()) }
	found := ui.NewMemoFunc(func() []sections.Entry { return sections.Search(q()) }, nil)
	current := ui.NewMemo(func() int { return min(active.Get(), len(found.Get())-1) })
	ui.Watch(query.Get, func(string, string) { active.Set(0) })
	// The page follows the result highlighted; choosing one then goes to its row.
	ui.Watch(func() string {
		if q() == "" || current.Get() < 0 {
			return ""
		}
		return found.Get()[current.Get()].Section
	}, func(sec, _ string) {
		if sec != "" && sec != sh.section.Peek().ID {
			sections.Open(sh.n, sec, "")
		}
	})
	pick := func(e sections.Entry) {
		query.Set("")
		sections.Open(sh.n, e.Section, e.ID)
	}
	ui.Column().Style(aside).Hidden(func() bool { return !sh.md() }).Children(func() {
		ui.Row().Style(searchBox).Children(func() {
			icon.Of(icon.Search, 16).Style(muted)
			sh.search = ui.TextInputBase(query).Placeholder("搜索").OnSubmit(func() {
				if i := current.Peek(); q() != "" && i >= 0 {
					pick(found.Peek()[i])
				}
			}).Label("搜索设置").Style(searchInput)
			palette.Kbd("/")
		}).OnKey(func(k ui.KeyEvent) bool {
			n := len(found.Peek())
			if q() == "" || n == 0 || k.Mods != 0 || k.Key != ui.KeyDown && k.Key != ui.KeyUp {
				return false
			}
			by := 1
			if k.Key == ui.KeyUp {
				by = n - 1
			}
			active.Set((current.Peek() + by) % n)
			return true
		})
		ui.Show(func() bool { return q() != "" }, func() {
			sh.results(found, current, active, q, pick)
		}, func() {
			ui.ScrollView().Style(navList, navPad).Label("设置").Children(sh.groups)
		})
	})
}

// groups are the pages by group, the one shown lit.
func (sh *shell) groups() {
	for _, g := range sections.Groups {
		look := navGroup
		if g.Title == "" {
			look = navGroupBare
		}
		ui.Column().Style(look).Children(func() {
			if g.Title != "" {
				ui.Text(g.Title).Style(navGroupTitle)
			}
			for _, sec := range g.Sections {
				ui.Button("").Label(sec.Title).Style(navItem, s.When(func() bool { return sh.section.Get().ID == sec.ID }, navActive)).
					OnClick(func() { sections.Open(sh.n, sec.ID, "") }).Children(func() {
					icon.Of(sec.Icon, 16)
					ui.Text(sec.Title).Style(navTitle)
					if sec.ID == "about" {
						ui.Box().Style(aboutDot).Hidden(func() bool { return !upgradeDue(sh.m, sh.hooks) })
					}
				})
			}
		})
	}
}

// upgradeDue is the dot of the about page (showAboutDot): the hub upgrades,
// or wants upgrading, or is older than the desktop app.
func upgradeDue(m *state.App, hooks Hooks) bool {
	version, mode := "", hubupdate.Browser
	if hooks.DesktopVersion != nil {
		version, mode = hooks.DesktopVersion()
	}
	return hubupdate.Derive(hubupdate.Snapshot{HubUpdate: m.HubUpdate.Get(), HubTooOld: m.HubTooOld.Get(), Stream: m.Stream.Get(), UpgradingTo: m.UpgradingTo.Get(),
		DesktopVersion: version, DesktopMode: mode}).ShowAboutDot
}

// results are the rows found, by page in the navigation's order, each
// with its words that match the query in bold; the highlighted one lit,
// as the pointer moves over one too.
func (sh *shell) results(found *ui.Memo[[]sections.Entry], current *ui.Memo[int], active *ui.Signal[int], q func() string, pick func(sections.Entry)) {
	lines := ui.NewMemoFunc(func() []result {
		var out []result
		for _, sec := range sections.All {
			head := false
			for i, e := range found.Get() {
				if e.Section != sec.ID {
					continue
				}
				if !head {
					out = append(out, result{page: sec})
					head = true
				}
				out = append(out, result{page: sec, entry: e, index: i})
			}
		}
		return out
	}, nil)
	lit := ui.NewSelector(current)
	ui.Show(func() bool { return len(lines.Get()) == 0 }, func() {
		ui.Column().Style(noneBox).Children(func() { ui.Text("没有匹配的设置").Style(noneText) })
	}, func() {
		ui.List(lines, result.key, func(r result, _ ui.ListRow) {
			if r.entry.ID == "" {
				ui.Text(r.page.Title).Style(navGroupTitle)
				return
			}
			ui.Button("").Label(r.entry.Title).Style(navItem, s.When(func() bool { return lit.Is(r.index) }, navActive)).
				OnPointerMove(func(float32, float32) {
					if active.Peek() != r.index {
						active.Set(r.index)
					}
				}).
				OnClick(func() { pick(r.entry) }).Children(func() {
				icon.Of(r.page.Icon, 16)
				highlight(r.entry.Title, q)
			})
		}).Label("搜索结果").EstimatedRowHeight(32).Style(navList, navPad, s.Gap(2))
	})
}

// highlight is text with its first match of the query in bold.
func highlight(text string, q func() string) {
	ui.Spans(func() []ui.Span {
		lower, needle := strings.ToLower(text), strings.ToLower(q())
		at := strings.Index(lower, needle)
		if at < 0 {
			return []ui.Span{{Text: text}}
		}
		end := at + len(needle)
		return []ui.Span{{Text: text[:at]}, {Text: text[at:end], Style: match}, {Text: text[end:]}}
	}).Style(navTitle)
}
