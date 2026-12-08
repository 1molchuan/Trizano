package workspace

import (
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// debounce is how long typing rests before the node is asked, and limit how
// many files it is asked for.
const (
	debounce = 80 * time.Millisecond
	limit    = 50
)

// fileRequest is an open file picker: the workspace to look in, the files
// open in it, and what to do with the file picked.
type fileRequest struct {
	node, workspace string
	tabs            []string
	pick            func(path string, inEditor bool)
}

// PickFile opens the dialog that goes to a file of a workspace by its name
// (the web's FilePicker). It lists tabs, the files open in the workspace,
// until a name is typed, and closes when the route changes. pick is called,
// once the dialog is closed, with the file's path in the workspace and
// whether to open it in the preferred editor, as Mod+Enter says.
func PickFile(c *ui.Context, node, workspace string, tabs []string, pick func(path string, inEditor bool)) {
	hosts[c].file.Set(&fileRequest{node, workspace, tabs, pick})
}

// hit is a file found: its path, and the runes of it that matched.
type hit struct {
	path      string
	positions []int
}

var (
	// The picker sits top-[14dvh], w-[min(560px,92vw)], on bg-black/16 (/32
	// dark): rounded-2xl bg-popover shadow-panel, clipped.
	pickScrim = s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.32))
	pickBack  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(pickScrim), s.Align(s.Center))
	pickBox   = s.Of(s.Width(s.Percent(92)), s.MaxWidth(560), s.Radius(theme.Radius2XL), s.Background(theme.Popover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.ShadowLG, s.Overflow(s.Clip))
	// The search: h-12, a divider below, px-4, text-[15px], gap-2.5.
	search   = s.Of(s.Height(48), s.NoShrink(true), s.Gap(10), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.FontSize(15))
	searchIn = s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(15), s.PlaceholderColor(s.Palette.TextMuted))
	// The files: p-1.5, at most half the window high; a file h-8 rounded-lg px-2.5.
	files    = s.Of(s.Padding(6), s.MinHeight(0), s.Grow(1))
	fileRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Height(32), s.Padding(0, 10), s.Radius(theme.RadiusLG), theme.TextSM)
	fileLook = s.Of(s.TextColor(theme.Subtle), s.NoShrink(true))
	where    = s.Of(theme.TextXS, s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))
	empty    = s.Of(s.Padding(32, 0), s.TextAlign(s.Center), theme.TextSM, s.TextColor(s.Palette.TextMuted))
)

// baseName and dirName split a path at its last "/".
func baseName(path string) string { return path[strings.LastIndex(path, "/")+1:] }
func dirName(path string) string  { return path[:max(0, strings.LastIndex(path, "/"))] }

// charPositions turns offsets in bytes into the indexes of the runes there.
func charPositions(path string, bytes []int32) []int {
	var out []int
	i := 0
	for offset := range path {
		if slices.Contains(bytes, int32(offset)) {
			out = append(out, i)
		}
		i++
	}
	return out
}

// fileDialog is the dialog of a file picker request.
func fileDialog(c *ui.Context, h *host, r *fileRequest) {
	n := nav.Use()
	close := func() { h.file.Set(nil) }
	// Open for the session or window it was opened in: leaving it closes it.
	var at nav.Route
	var opened bool
	ui.Watch(n.Current, func(now, _ nav.Route) {
		if !opened {
			at, opened = now, true
		} else if now != at {
			close()
		}
	})
	node := nodeOf(h.m, r.node)
	workspace := ui.NewMemo(func() *nodev1.Workspace {
		for _, w := range node.Workspaces.Get() {
			if w.GetName() == r.workspace {
				return w
			}
		}
		return nil
	})
	wide := wideFn(c)
	overlay.Cover()
	ui.Overlay(func() {
		ui.Column().Style(pickBack, s.Dynamic(func() s.Attr { return s.Padding(float32(c.Size().Get().Height)*0.14, 16, 0, 16) })).Modal().OverlayShortcut(0, ui.KeyEscape, close).Children(func() {
			ui.Column().Style(pickBox).Label("跳转到文件").OnPressOutside(close).
				// The page's shortcuts are off under a dialog, so its own one closes it here.
				OnKey(func(k ui.KeyEvent) bool {
					if !keys.Match(k, keys.KeysOf(keys.FilePicker)) {
						return false
					}
					close()
					return true
				}).Children(func() {
				ui.DynamicOn(workspace.Get, func(w *nodev1.Workspace) {
					if w == nil {
						ui.Text("这个工作区已不存在，没有文件可找").Style(empty)
						return
					}
					searcher(c, h, r, w, close)
				})
			})
		})
	})
	_ = wide
}

// searcher is the search box and the files it finds.
func searcher(c *ui.Context, h *host, r *fileRequest, w *nodev1.Workspace, close func()) {
	scope := h.act.Scope()
	api := h.act.Node(r.node)
	query := ui.NewSignal("")
	found := ui.NewSignalFunc[[]*hit](nil, nil)
	active := ui.NewSignal(0)
	var rows *ui.ListElement[*hit, string]
	var stopTimer, stopSearch func()

	q := ui.NewMemo(func() string { return strings.TrimSpace(query.Get()) })
	hits := ui.NewMemoFunc(func() []*hit {
		if q.Get() != "" {
			return found.Get()
		}
		out := make([]*hit, len(r.tabs))
		for i, t := range r.tabs {
			out[i] = &hit{path: t}
		}
		return out
	}, slices.Equal[[]*hit])
	cur := ui.NewMemo(func() int { return min(active.Get(), len(hits.Get())-1) })

	// Typing again after clearing shows no stale matches while the next search runs.
	ui.Watch(query.Get, func(v, _ string) {
		active.Set(0)
		if strings.TrimSpace(v) == "" {
			found.Set(nil)
		}
	})
	ui.Watch(q.Get, func(q, _ string) {
		if stopTimer != nil {
			stopTimer()
		}
		if stopSearch != nil {
			stopSearch()
		}
		if q == "" {
			return
		}
		stopTimer = c.After(debounce, func() {
			var res *nodev1.SearchFilesResponse
			stopSearch = scope.Do(func(ctx context.Context) (err error) {
				res, err = api.Files.SearchFiles(ctx, &nodev1.SearchFilesRequest{Workspace: w.GetName(), Query: q, Limit: limit})
				return err
			}, func(err error) {
				if err != nil {
					fail(c, "无法查找文件", err)
					return
				}
				var list []*hit
				for _, m := range res.GetMatches() {
					if !m.GetDirectory() {
						list = append(list, &hit{m.GetPath(), charPositions(m.GetPath(), m.GetPositions())})
					}
				}
				found.Set(list)
				active.Set(0)
			})
		})
	})
	ui.OnCleanup(func() {
		if stopTimer != nil {
			stopTimer()
		}
		if stopSearch != nil {
			stopSearch()
		}
	})

	pick := func(x *hit, inEditor bool) {
		close()
		r.pick(x.path, inEditor)
	}
	ui.Row().Style(search).Children(func() {
		icon.Of(icon.Search, 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.TextInputBase(query).Placeholder("按名称查找文件…").OnTextKey(func(k ui.TextKey) bool {
			if keys.Match(ui.KeyEvent{Key: k.Key, Mods: k.Mods}, keys.KeysOf(keys.FilePicker)) {
				close()
				return true
			}
			list := hits.Peek()
			if len(list) == 0 {
				return false
			}
			switch k.Key {
			case ui.KeyDown:
				active.Set((cur.Peek() + 1) % len(list))
			case ui.KeyUp:
				active.Set((cur.Peek() + len(list) - 1) % len(list))
			case ui.KeyEnter:
				pick(list[cur.Peek()], k.Mods&ui.Cmd != 0)
			default:
				return false
			}
			return true
		}).AutoFocus().Label("按名称查找文件").Style(searchIn)
	})
	ui.Column().Style(files, s.MaxHeight(func() s.Length { return s.Px(float32(c.Size().Get().Height) * 0.5) })).Role(ui.RoleListBox).Children(func() {
		rows = ui.List(hits, func(x *hit) string { return x.path }, func(x *hit, row ui.ListRow) {
			name := baseName(x.path)
			start := len([]rune(x.path)) - len([]rune(name))
			var inName []int
			for _, p := range x.positions {
				if p >= start {
					inName = append(inName, p-start)
				}
			}
			ui.Row().Style(fileRow, s.Dynamic(func() s.Attr {
				if row.Index() == cur.Get() {
					return lit
				}
				return plain
			})).Label(x.path).Role(ui.RoleOption).AccessSelected(func() bool { return row.Index() == cur.Get() }).Tooltip(x.path).
				OnPointerMove(func(_, _ float32) { active.Set(row.Index()) }).OnClick(func() { pick(x, false) }).Children(func() {
				icon.Seti(x.path, 16, 14).Style(fileLook)
				ui.Spans(spans(name, inName, matched)).Style(s.NoShrink(true))
				ui.Text(dirName(x.path)).Style(where)
			})
		}).RowHeight(32).Style(s.MinHeight(0))
		rows.Children(func() {
			ui.Text(func() string {
				if q.Get() == "" {
					return "输入文件名查找"
				}
				return "没有匹配的文件"
			}).Style(empty)
		})
	})
	ui.Watch(cur.Get, func(i, _ int) {
		if i >= 0 {
			rows.ScrollTo(i, 0)
		}
	})
}
