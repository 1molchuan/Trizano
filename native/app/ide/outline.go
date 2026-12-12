package ide

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/outline"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
)

// The outline of the open file, in the explorer under its tree: a block that
// folds, as VS Code's and Cursor's. Its nodes come from outlineOf, the one
// place that knows where an outline comes from: a Markdown file's headings,
// another's symbols from its language server.

const (
	// outlineKey is where the block's fold and height are kept on this
	// device.
	outlineKey = "trizano:ide-outline:v1"
	// outlineMax is the largest text outlined: 1 MiB, past which parsing it
	// at every pause in typing would hold the window up.
	outlineMax = 1 << 20
	// outlineDelay is how long typing rests before the outline is made again.
	outlineDelay = 200 * time.Millisecond
	// outlineHeight is the block's height at first, and outlineMin the least
	// it is dragged to: some rows of a tree. The tree above keeps treeMin.
	outlineHeight, outlineMin, treeMin = 200, 72, 100
	// outlineIndent is how far each level's rows sit in, as the tree's.
	outlineIndent = 12
)

var (
	// The block's title: h-7 px-2, a button whose mark turns as it opens.
	outlineHead = s.Of(bare, s.Height(28), s.NoShrink(true), s.Gap(2), s.Padding(0, 8, 0, 6), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Semibold), muted,
		s.Hover(s.TextColor(s.Palette.Text)))
	outlineRule = s.Of(s.Height(1), s.NoShrink(true), s.Background(theme.Divider))
	// A row, the file tree's: mx-1 h-7 gap-1.5 rounded-md pe-2 text-[14px], bg-accent
	// hovered, bg-foreground/10 for the heading the caret is in.
	outlineRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Margin(0, 4), s.Gap(6), s.Padding(0, 8, 0, 0), s.Radius(theme.RadiusMD), s.FontSize(14), s.FixedLineHeight(20),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	outlineHere   = s.Of(s.Background(s.Palette.Text.Alpha(0.1)), s.Hover(s.Background(s.Palette.Text.Alpha(0.1))))
	outlineCursor = s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Focus))
	outlineMark   = s.Of(bare, s.Justify(s.Center), s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(theme.Subtle))
	outlineKind   = s.Of(s.NoShrink(true), s.TextColor(theme.Subtle))
	outlineList   = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 0))
)

// srcKey is what the outline is of: the open file, its language, and, when
// no editor holds it, the preview showing it rendered.
type srcKey struct {
	path, language string
	rendered       *filespane.Rendered
}

// orow is a row of the outline. Lists of pointers share one compiled list
// among them, which a list of a struct of its own would not: it costs the
// browser build some 400 KB each.
type orow struct {
	anchor, name string
	depth        int
	kids, folded bool
	// symbol is a symbol's kind, whose icon the row shows; 0 for a heading.
	symbol int32
}

// outlineState is the window's outline of the file open: kept as the
// explorer comes and goes, so that the heading commands work without it.
type outlineState struct {
	b  *bench
	st *store.Store
	h  *editor.Handle
	// open says the block shows its tree, height is its height and live
	// that while a handle drags it.
	open         *ui.Signal[bool]
	height, live *ui.Signal[float64]
	key          *ui.Memo[srcKey]
	// nodes are the headings or the symbols, and note what the block says in
	// their place; symbols are the language server's of a file of code.
	nodes   *ui.Signal[[]*outline.Node]
	note    *ui.Signal[string]
	symbols *ui.Signal[[]*outline.Node]
	// folded are the headings folded, by file and anchor; picked the heading
	// last gone to while a preview shows no caret.
	folded *ui.Signal[map[[2]string]bool]
	picked *ui.Signal[string]
	rows   *ui.Memo[[]*orow]
	// at is the heading the caret is in, or its nearest one in sight; kb the
	// row of the keyboard.
	at, kb  *ui.Signal[string]
	atOf    *ui.Selector[string]
	kbOf    *ui.Selector[string]
	focused *ui.Signal[bool]
	// list and root are the explorer's, nil while it shows another view.
	list *ui.ListElement[*orow, string]
	root ui.Element
	// stop cancels the outline being made after a pause.
	stop func()
	// picking says the list of headings to go to shows, typed what its
	// query starts with: "#" for the workspace's symbols.
	picking *ui.Signal[bool]
	typed   string
}

type outlineSaved struct {
	Open   bool    `json:"open"`
	Height float64 `json:"height"`
}

func newOutline(b *bench) *outlineState {
	o := &outlineState{b: b, st: store.Use(), h: editor.Active(), stop: func() {},
		nodes: ui.NewSignalFunc[[]*outline.Node](nil, nil), note: ui.NewSignal(""), folded: ui.NewSignalFunc(map[[2]string]bool{}, nil), picked: ui.NewSignal(""),
		kb: ui.NewSignal(""), focused: ui.NewSignal(false), live: ui.NewSignal(0.0), picking: ui.NewSignal(false)}
	saved := outlineSaved{true, outlineHeight}
	if raw, ok := o.st.Local.Get(outlineKey); ok {
		json.Unmarshal([]byte(raw), &saved)
	}
	o.open, o.height = ui.NewSignal(saved.Open), ui.NewSignal(saved.Height)
	o.key = ui.NewMemo(func() srcKey {
		path := b.ps.Files(b.wsKey).Active
		if r := b.part.Rendered(); r != nil && r.Path == path {
			return srcKey{path, "markdown", r}
		}
		if st := o.h.Status.Get(); st != nil && st.WsKey == b.wsKey && st.Path == path {
			return srcKey{path: path, language: st.Language}
		}
		return srcKey{path: path}
	})
	o.rows = ui.NewMemoFunc(func() []*orow {
		path, folded := o.key.Get().path, o.folded.Get()
		var out []*orow
		var walk func(nodes []*outline.Node, depth int)
		walk = func(nodes []*outline.Node, depth int) {
			for _, n := range nodes {
				fold := folded[[2]string{path, n.Anchor}]
				out = append(out, &orow{anchor: n.Anchor, name: n.Name, depth: depth, kids: len(n.Children) > 0, folded: fold, symbol: n.Symbol})
				if !fold {
					walk(n.Children, depth+1)
				}
			}
		}
		walk(o.nodes.Get(), 0)
		return out
	}, func(a, b []*orow) bool { return slices.EqualFunc(a, b, func(x, y *orow) bool { return *x == *y }) })
	o.at = ui.NewSignal("")
	o.atOf, o.kbOf = ui.NewSelector(o.at), ui.NewSelector(o.kb)
	o.symbols = lsp.For(b.m, b.act).Of(b.node, b.wsName).Symbols(func() string {
		if k := o.key.Get(); k.rendered == nil && !editor.IsMarkdown(k.language) {
			return k.path
		}
		return ""
	})
	o.follow()
	return o
}

// outlineOf is what the outline of a file is made of: the heading tree of a
// Markdown text, the symbols a language server finds in another, and why
// there is none.
func outlineOf(language, text string, symbols []*outline.Node) (nodes []*outline.Node, note string) {
	if !editor.IsMarkdown(language) {
		switch {
		case symbols == nil:
			return nil, "当前文件没有大纲"
		case len(symbols) == 0:
			return nil, "当前文件没有符号"
		}
		return symbols, ""
	}
	if len(text) > outlineMax {
		return nil, "文件太大，不显示大纲"
	}
	return outline.Markdown(text), ""
}

// textOf is the text of the file the outline is of, as it is now.
func (o *outlineState) textOf(k srcKey) string {
	if k.rendered != nil {
		return ui.Untrack(k.rendered.Text)
	}
	return o.h.Text()
}

// make works the outline out again.
func (o *outlineState) make() {
	k := o.key.Peek()
	text := ""
	if editor.IsMarkdown(k.language) {
		text = o.textOf(k)
	}
	nodes, note := outlineOf(k.language, text, o.symbols.Peek())
	o.nodes.Set(nodes)
	o.note.Set(note)
}

// follow makes the outline as the file shown changes at once, and as its text
// does after typing rests; and the heading the caret is in as it moves.
func (o *outlineState) follow() {
	b := o.b
	ui.Watch(o.key.Get, func(k, _ srcKey) {
		o.stop()
		o.picked.Set("")
		o.make()
	})
	// The server's symbols come after the text rested already.
	ui.WatchFunc(o.symbols.Get, func([]*outline.Node, []*outline.Node) { o.make() }, nil)
	later := func() {
		o.stop()
		o.stop = b.c.After(outlineDelay, o.make)
	}
	ui.Watch(o.h.Edits.Get, func(uint64, uint64) {
		if o.key.Peek().rendered == nil {
			later()
		}
	})
	ui.Watch(func() string {
		if r := o.key.Get().rendered; r != nil {
			return r.Text()
		}
		return ""
	}, func(string, string) {
		if o.key.Peek().rendered != nil {
			later()
		}
	})
	ui.OnCleanup(func() { o.stop() })

	// The caret's heading, or the folded one it is under.
	ui.Watch(func() string {
		k, folded := o.key.Get(), o.folded.Get()
		if k.rendered != nil {
			return o.picked.Get()
		}
		loc := b.cursor.Get()
		if loc.Path != k.path {
			return ""
		}
		chain := outline.PathLine(o.nodes.Get(), loc.Line)
		for _, n := range chain {
			if folded[[2]string{k.path, n.Anchor}] {
				return n.Anchor
			}
		}
		if len(chain) == 0 {
			return ""
		}
		return chain[len(chain)-1].Anchor
	}, func(anchor, _ string) {
		o.at.Set(anchor)
		o.kb.Set(anchor)
		if i := slices.IndexFunc(o.rows.Peek(), func(r *orow) bool { return r.anchor == anchor }); i >= 0 && o.list != nil && o.open.Peek() {
			o.list.ScrollTo(i, 0)
		}
	})
}

// save keeps the block's fold and height.
func (o *outlineState) save() {
	raw, _ := json.Marshal(outlineSaved{o.open.Peek(), o.height.Peek()})
	o.st.Local.Set(outlineKey, string(raw))
}

// find is the heading of an anchor in the outline as it is now.
func (o *outlineState) find(anchor string) *outline.Node {
	i := slices.IndexFunc(outline.Flatten(o.nodes.Peek()), func(n *outline.Node) bool { return n.Anchor == anchor })
	if i < 0 {
		return nil
	}
	return outline.Flatten(o.nodes.Peek())[i]
}

// jump goes to a heading: the editor puts its line at the top with the
// caret on it and the focus, a preview scrolls to the heading rendered.
func (o *outlineState) jump(anchor string) {
	n := o.find(anchor)
	if r := o.key.Peek().rendered; r != nil {
		o.picked.Set(anchor)
		r.ScrollTo(n.Anchor)
		return
	}
	o.h.GoToLine(n.Line)
}

// toggle folds a heading's children away or brings them back.
func (o *outlineState) toggle(anchor string) {
	k := [2]string{o.key.Peek().path, anchor}
	next := maps.Clone(o.folded.Peek())
	if next[k] {
		delete(next, k)
	} else {
		next[k] = true
	}
	o.folded.Set(next)
}

// focus shows the outline and puts the keyboard in its tree.
func (o *outlineState) focus() {
	o.b.lay.Open(layout.IDEFiles)
	if !o.open.Peek() {
		o.open.Set(true)
		o.save()
	}
	o.b.c.Post(func() {
		if o.root.Valid() {
			o.root.Focus()
		}
	})
}

// block is the outline under the explorer's tree: the handle that drags its
// height, its title, and the tree or what stands for it.
func (o *outlineState) block(tree ui.Element) {
	// The tree's height is read while it is laid out, for the most the block
	// is dragged to.
	var treeHeight float32
	ui.Watch(func() float32 { return tree.Size().Get().Height }, func(h, _ float32) { treeHeight = h })
	fit := func(offset float32) float64 {
		room := float64(treeHeight) + o.height.Peek() - treeMin
		return clamp(o.height.Peek()-float64(offset), outlineMin, max(outlineMin, room))
	}
	ui.Show(o.open.Get, func() {
		panes.Handle(false, "调整大纲高度", func(offset float32) { o.live.Set(fit(offset)) }, func(offset float32) {
			v := fit(offset)
			o.live.Set(0)
			o.height.Set(v)
			o.save()
		})
	}, func() { ui.Box().Style(outlineRule) })
	ui.ButtonBase().Label("大纲").Tooltip(func() string {
		if o.open.Get() {
			return "折叠大纲"
		}
		return "展开大纲"
	}).Expanded(o.open).Style(outlineHead).OnClick(func() {
		o.open.Set(!o.open.Peek())
		o.save()
	}).Children(func() {
		icon.Of(icon.ChevronRight, 14).Style(s.When(o.open, s.Rotate(90)))
		ui.Text("大纲")
	})
	ui.Show(o.open.Get, func() {
		ui.Column().Role(ui.RoleRegion).Label("大纲").Style(s.MinHeight(outlineMin), s.Height(func() s.Length {
			if live := o.live.Get(); live > 0 {
				return s.Px(float32(live))
			}
			return s.Px(float32(o.height.Get()))
		})).Children(func() {
			ui.Show(func() bool { return o.note.Get() != "" }, func() {
				ui.Column().Style(s.Padding(0, 16)).Children(func() {
					ui.Show(o.b.serverUnavailable, o.b.serverHint, func() { ui.Text(o.note.Get).Style(muted, theme.TextXS) })
				})
			}, o.tree)
		})
	})
}

// tree is the headings as rows, which fold, with the one the caret is in marked.
func (o *outlineState) tree() {
	o.root = ui.Column().Style(s.Grow(1), s.MinHeight(0)).Role(ui.RoleTree).Label("大纲树").Focusable().FocusRing(false).OnFocus(o.focused.Set).OnKey(o.onKey)
	ui.OnCleanup(func() { o.root, o.list = ui.Element{}, nil })
	o.root.Children(func() {
		o.list = ui.List(o.rows, func(r *orow) string { return r.anchor }, func(r *orow, _ ui.ListRow) { o.row(r) }).RowHeight(28).Label("标题").Style(outlineList)
	})
}

func (o *outlineState) row(r *orow) {
	el := ui.Row().Style(outlineRow, s.PaddingLeft(float32(8+r.depth*outlineIndent)),
		s.When(func() bool { return o.atOf.Is(r.anchor) }, outlineHere),
		s.When(func() bool { return o.focused.Get() && o.kbOf.Is(r.anchor) }, outlineCursor))
	el.Role(ui.RoleTreeItem).Label(r.name).Tooltip(r.name).Level(r.depth + 1).AccessSelected(func() bool { return o.atOf.Is(r.anchor) })
	if r.kids {
		el.Expanded(func() bool { return !r.folded })
	}
	el.OnClick(func() {
		o.kb.Set(r.anchor)
		o.jump(r.anchor)
	})
	el.Children(func() {
		mark := ui.Box().Style(outlineMark)
		if r.kids {
			mark.OnClick(func() { o.toggle(r.anchor) }).Children(func() { icon.Of(icon.ChevronRight, 14).Style(s.When(func() bool { return !r.folded }, s.Rotate(90))) })
		}
		if r.symbol != 0 {
			icon.Of(editor.SymbolIcon(r.symbol), 14).Style(outlineKind)
		}
		ui.Text(r.name).Style(s.MinWidth(0), s.SingleLine(true))
	})
	copied := map[bool]string{false: "标题文字", true: "名称"}[r.symbol != 0]
	menu.Context(el, 0, func(m *ui.MenuParts) {
		menu.Web.Item(m, icon.Copy, "复制"+copied).OnClick(func() {
			o.b.c.WriteClipboardThen(r.name, func(err error) {
				if err != nil {
					toast.Show(o.b.c, toast.Toast{Title: "复制失败", Description: err.Error(), Tone: toast.Error})
					return
				}
				toast.Show(o.b.c, toast.Toast{Title: "已复制" + copied, Duration: 2 * time.Second})
			})
		})
	})
}

// onKey moves the keyboard's row through the tree: Up and Down, Left folds
// or goes up a level, Right unfolds, Enter goes to the heading.
func (o *outlineState) onKey(k ui.KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	rows := o.rows.Peek()
	if len(rows) == 0 {
		return false
	}
	// With the keyboard's row not in sight, the first is where it starts.
	i := max(0, slices.IndexFunc(rows, func(r *orow) bool { return r.anchor == o.kb.Peek() }))
	step := func(to int) {
		to = max(0, min(to, len(rows)-1))
		o.kb.Set(rows[to].anchor)
		o.list.ScrollTo(to, 0)
	}
	switch k.Key {
	case ui.KeyDown:
		step(i + 1)
	case ui.KeyUp:
		step(i - 1)
	case ui.KeyRight:
		if rows[i].kids && rows[i].folded {
			o.toggle(rows[i].anchor)
		}
	case ui.KeyLeft:
		if rows[i].kids && !rows[i].folded {
			o.toggle(rows[i].anchor)
		} else {
			for j := i - 1; j >= 0; j-- {
				if rows[j].depth < rows[i].depth {
					step(j)
					break
				}
			}
		}
	case ui.KeyEnter:
		o.jump(rows[i].anchor)
	default:
		return false
	}
	return true
}
