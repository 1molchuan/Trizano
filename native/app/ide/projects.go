package ide

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// project is a workspace of a machine, which the IDE window can open.
type project struct {
	node *state.Node
	ws   *nodev1.Workspace
	// active is when a session of it was last active, or else when it was
	// added, in ms.
	active int64
}

func (p project) key() string { return p.node.ID + "/" + p.ws.GetName() }

func (p project) title() string { return p.ws.GetTitle() }

func (p project) nodeTitle() string { return p.node.Info.Peek().GetTitle() }

func (p project) route() nav.Route {
	return Link(p.node.ID, p.ws.GetName(), "")
}

// projects are every workspace of every machine, the one with the latest
// session activity first (projectsByRecency), following the model.
func projects(m *state.App) *ui.Memo[[]project] {
	return ui.NewMemoFunc(func() []project {
		var out []project
		for _, n := range m.Nodes.Get() {
			latest := map[string]int64{}
			for _, se := range n.Sessions.Get() {
				if i := se.Info.Get(); model.Listed(i) {
					latest[i.GetWorkspace()] = max(latest[i.GetWorkspace()], i.GetUpdateTime().AsTime().UnixMilli())
				}
			}
			for _, w := range n.Workspaces.Get() {
				at, ok := latest[w.GetName()]
				if !ok {
					at = w.GetCreateTime().AsTime().UnixMilli()
				}
				out = append(out, project{n, w, at})
			}
		}
		slices.SortStableFunc(out, func(a, b project) int { return int(b.active - a.active) })
		return out
	}, slices.Equal[[]project])
}

var (
	// The title bar's "repo · 节点名" button: h-6 rounded-md px-2 text-[13px]
	// at 90% of the text color, the accent hovered or open.
	pickerButton = s.Of(bare, s.Height(24), s.MinWidth(0), s.Gap(4), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(s.Palette.Text.Alpha(0.9)), hoverable)
	// The popover's search row: h-10 px-3 text-[13px], a line below.
	pickerField = s.Of(row, s.Height(40), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.FontSize(13), s.FixedLineHeight(20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	pickerInput = s.Of(s.Grow(1), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), s.PlaceholderColor(s.Palette.TextMuted))
	// A project's row: rounded-md px-2 py-1.5 text-[13px], bg-accent while
	// it is the one the keys are on.
	pickerRow = s.Of(row, s.Width(s.Fill), s.Gap(8), s.Padding(6, 8), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), s.Cursor(s.CursorPointer))
	pickerOn  = s.Background(s.Palette.SurfaceHover)
	pickerEnd = s.Of(row, s.Height(36), s.NoShrink(true), s.Padding(4), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider))
	pickerAdd = s.Of(bare, s.Width(s.Fill), s.Height(28), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), muted,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Focused(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// The path, cut at its start and muted: ms-auto text-xs.
	pathText = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.MinWidth(0), s.SingleLine(true), theme.TextXS, muted)
)

// pickerWidth is the popover's w-[min(480px,90vw)].
func pickerWidth(c *ui.Context) float32 { return min(480, 0.9*c.Size().Peek().Width) }

// picker is the title bar's project switcher: a button naming the project
// open, and the list it drops down (ProjectPicker), found by typing.
func (w *window) picker(label func() string) {
	btn := ui.ButtonBase().Label("切换项目").Style(pickerButton, s.When(w.picking, lit))
	btn.OnClick(func() { w.picking.Set(!w.picking.Peek()) }).Children(func() {
		ui.Text(label).Style(oneLine)
		icon.Of(icon.ChevronDown, 14).Style(muted, s.NoShrink(true))
	})
	ui.PopoverBase(btn, w.picking, func(panel ui.Element) {
		menu.PopoverPanel(panel, pickerWidth(w.c))
		panel.Label("项目")
		w.projectList()
	}, ui.Placement{Align: s.Start})
}

func (w *window) projectList() {
	query := ui.NewSignal("")
	active := ui.NewSignal(0)
	shown := ui.NewMemoFunc(func() []project {
		q := strings.ToLower(strings.TrimSpace(query.Get()))
		var out []project
		for _, p := range w.projects.Get() {
			if q == "" || strings.Contains(strings.ToLower(p.title()+" "+p.nodeTitle()+" "+p.ws.GetPath()), q) {
				out = append(out, p)
			}
		}
		return out
	}, slices.Equal[[]project])
	current := ui.NewMemo(func() int { return min(active.Get(), len(shown.Get())-1) })
	chosen := ui.NewSelector(current)
	ui.Watch(query.Get, func(string, string) { active.Set(0) })
	var list *ui.ListElement[project, string]
	pick := func(p project) {
		w.picking.Set(false)
		w.n.Go(p.route())
	}
	move := func(by int) {
		if n := len(shown.Peek()); n > 0 {
			active.Set((current.Peek() + by + n) % n)
			list.ScrollTo(current.Peek(), 0)
		}
	}
	ui.Column().Children(func() {
		ui.Row().Style(pickerField).Children(func() {
			icon.Of(icon.Search, 14).Style(muted, s.NoShrink(true))
			ui.TextInputBase(query).Placeholder("搜索项目或机器").OnSubmit(func() {
				if l := shown.Peek(); len(l) > 0 {
					pick(l[current.Peek()])
				}
			}).Label("搜索项目或机器").Style(pickerInput).Focus()
		}).OnKey(func(k ui.KeyEvent) bool {
			switch {
			case k.Mods != 0:
				return false
			case k.Key == ui.KeyDown:
				move(1)
			case k.Key == ui.KeyUp:
				move(-1)
			default:
				return false
			}
			return true
		})
		ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
			ui.Text("没有匹配的项目").Style(s.Padding(24, 0), s.TextAlign(s.Center), theme.TextXS, muted)
		}, func() {
			list = ui.List(shown, project.key, func(p project, _ ui.ListRow) {
				i := slices.IndexFunc(shown.Peek(), func(o project) bool { return o.key() == p.key() })
				ui.Row().Label(p.title()).Style(pickerRow, s.Dynamic(func() s.Attr {
					if chosen.Is(slices.IndexFunc(shown.Get(), func(o project) bool { return o.key() == p.key() })) {
						return pickerOn
					}
					return s.Of()
				})).OnClick(func() { pick(p) }).OnPointerMove(func(float32, float32) { active.Set(i) }).Children(func() {
					icon.Of(icon.Folder, 14).Style(muted, s.NoShrink(true))
					ui.Text(p.title()).Style(s.NoShrink(true), oneLine)
					ui.Text("["+p.nodeTitle()+"]").Style(s.NoShrink(true), theme.TextXS, muted, s.Dynamic(func() s.Attr {
						if p.node.Info.Get().GetState() != hubv1.NodeState_NODE_STATE_ONLINE {
							return s.Opacity(0.6)
						}
						return s.Of()
					}))
					ui.Text(p.ws.GetPath()).Style(pathText).TruncateStart()
				})
			}).Label("项目").EstimatedRowHeight(32).Style(s.MaxHeight(func() float32 { return 0.5 * w.c.Size().Get().Height }), s.Padding(4))
		})
		ui.Row().Style(pickerEnd).Children(func() {
			ui.ButtonBase().Label("添加工作区…").Style(pickerAdd).OnClick(func() {
				w.picking.Set(false)
				w.addWorkspace()
			}).Children(func() {
				icon.Of(icon.FolderPlus, 14).Style(s.NoShrink(true))
				ui.Text("添加工作区…")
			})
		})
	})
}
