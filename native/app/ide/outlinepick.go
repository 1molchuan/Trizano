package ide

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/fuzzy"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/outline"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// "转到文件中的标题…": the headings of the open file in a list found by typing,
// built as the command palette is, and Enter goes to the one chosen. Of a
// file of code it is "转到文件中的符号…": its symbols, each with the icon of
// its kind and the name of the one it is in.
//
// A query that starts with "#" finds the symbols of the whole workspace
// instead, as VS Code's quick open does: its language servers search them
// once typing rests for workspaceDelay, a new query dropping the one under
// way, and each is listed with its file, ranked by how well its name
// matches. "转到工作区中的符号…" opens the list with "#" typed.

const (
	// gotoTop and gotoWidth are the palette's place: its top 12% down, 640
	// wide at most and 92% of a narrow window.
	gotoTop, gotoWidth, gotoMax = 0.12, 0.92, 640
	// gotoListShare is how much of the window's height the list takes at most.
	gotoListShare = 0.6
	// workspaceDelay is how long typing rests before the workspace's
	// symbols are searched: a search a word, not a letter.
	workspaceDelay = 200 * time.Millisecond
)

var (
	gotoBox = s.Of(s.MinHeight(0), s.Radius(theme.Radius2XL), s.Background(theme.Popover), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.ShadowLG, s.Overflow(s.Clip))
	// The field: h-12 border-b px-4 gap-2.5, text-[15px].
	gotoField = s.Of(s.Height(48), s.NoShrink(true), s.Gap(10), s.Padding(0, 16), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), s.FontSize(15))
	gotoInput = s.Of(s.Grow(1), s.MinWidth(0), s.PlaceholderColor(s.Palette.TextMuted))
	// A row: h-9 gap-2.5 rounded-lg px-2.5, text-sm; the active one on bg-accent.
	gotoRow  = s.Of(s.Height(36), s.Gap(10), s.Padding(0, 10), s.Radius(theme.RadiusLG), theme.TextSM)
	gotoLine = s.Of(s.NoShrink(true), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"))
	// The name of the symbol a symbol is in, after its own.
	gotoParent = s.Of(s.MinWidth(0), s.SingleLine(true), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	// The file of a symbol of the workspace, in place of the line.
	gotoPath = s.Of(s.MinWidth(0), s.Shrink(1), s.SingleLine(true), theme.TextXS, s.TextColor(s.Palette.TextMuted))
	gotoList = s.Of(s.Padding(8), s.MinHeight(0))
	gotoNone = s.Of(s.Padding(40, 0), s.Align(s.Center), s.TextColor(s.Palette.TextMuted), theme.TextSM)
)

// pick is a heading or a symbol the list offers, with the letters of its
// name that the query matched; a symbol's parent is the name of the one it
// is in.
type pick struct {
	anchor, name, parent string
	depth, line          int
	symbol               int32
	positions            []int
	// at is where a symbol of the workspace is, nil for the file's.
	at *Location
}

// goTo shows the list of headings.
func (o *outlineState) goTo() {
	o.typed = ""
	o.picking.Set(true)
}

// goToWorkspace shows the list of the workspace's symbols.
func (o *outlineState) goToWorkspace() {
	o.typed = "#"
	o.picking.Set(true)
}

// searched is what a search of the workspace's symbols gave: the symbols, or
// what the list says in their place; none while the first is under way.
type searched struct {
	symbols []*nodev1.WorkspaceSymbol
	note    string
	done    bool
	more    bool
}

// searchWorkspace searches the workspace's symbols as the query after "#"
// rests, the last search alone telling result.
func (o *outlineState) searchWorkspace(query func() string, result *ui.Signal[searched]) {
	scope := o.b.act.Scope()
	later, stop := func() {}, func() {}
	type request struct {
		query       string
		unavailable bool
	}
	ui.Watch(func() request { return request{query(), o.b.serverUnavailable()} }, func(req, _ request) {
		q := req.query
		later()
		stop()
		if !strings.HasPrefix(q, "#") {
			return
		}
		result.Set(searched{})
		later = o.b.c.After(workspaceDelay, func() {
			stop = o.b.ls.WorkspaceSymbols(scope, strings.TrimSpace(q[1:]), func(res *nodev1.WorkspaceSymbolsResponse, err error) {
				switch code := connect.CodeOf(err); {
				case code == connect.CodeUnimplemented:
					result.Set(searched{note: "这台机器的节点版本过旧，升级节点后可用", done: true})
				case err != nil:
					result.Set(searched{note: "语言服务没有回答：" + toast.Message(err), done: true})
				case res.GetNoServer() && !req.unavailable:
					result.Set(searched{note: "打开一个代码文件，语言服务启动后可用", done: true})
				default:
					result.Set(searched{symbols: res.GetSymbols(), done: true, more: res.GetMore()})
				}
			})
		})
	})
	ui.OnCleanup(func() {
		later()
		stop()
	})
}

// workspacePicks are the symbols of the workspace found, those whose names
// match the query best first.
func workspacePicks(symbols []*nodev1.WorkspaceSymbol, query string) []*pick {
	out := make([]*pick, len(symbols))
	scores := make(map[*pick]int, len(symbols))
	for i, sym := range symbols {
		loc := sym.GetLocation()
		start := loc.GetRange().GetStart()
		at := &Location{loc.GetPath(), int(start.GetLine()) + 1, editor.ColumnOf(loc.GetLine(), 1, int(start.GetCharacter()))}
		out[i] = &pick{anchor: fmt.Sprintf("%s:%d:%d:%s", at.Path, at.Line, at.Column, sym.GetName()), name: sym.GetName(), parent: sym.GetContainer(), symbol: sym.GetKind(), at: at}
		scores[out[i]] = -1
		if m, ok := fuzzy.Find(query, sym.GetName()); ok {
			out[i].positions, scores[out[i]] = m.Positions, m.Score
		}
	}
	slices.SortStableFunc(out, func(a, b *pick) int { return scores[b] - scores[a] })
	return out
}

// ofSymbols says the outline is of symbols, not headings.
func (o *outlineState) ofSymbols() bool {
	nodes := o.nodes.Peek()
	return len(nodes) > 0 && nodes[0].Kind == outline.Symbol
}

// pickable are the nodes of the outline the list offers: headings indented
// by level, symbols flat with the names of their parents.
func pickable(nodes []*outline.Node, parent string) []*pick {
	var out []*pick
	for _, n := range nodes {
		p := &pick{anchor: n.Anchor, name: n.Name, depth: n.Level - 1, line: n.Line, symbol: n.Symbol}
		if n.Kind == outline.Symbol {
			p.parent, p.depth = parent, 0
		}
		out = append(append(out, p), pickable(n.Children, n.Name)...)
	}
	return out
}

func (o *outlineState) dialog(backdrop, panel ui.Element) {
	c := o.b.c
	overlay.Cover()
	size := c.Size()
	backdrop.Style(s.Background(theme.CommandScrim), s.Justify(s.Start), s.Dynamic(func() s.Attr { return s.Padding(size.Get().Height*gotoTop, 0, 0, 0) }))
	what := map[bool]string{false: "标题", true: "符号"}[o.ofSymbols()]
	title := "转到文件中的" + what
	if o.typed == "#" {
		title = "转到工作区中的符号"
	}
	panel.Label(title).Style(gotoBox, s.Dynamic(func() s.Attr { return s.Width(min(gotoMax, size.Get().Width*gotoWidth)) }))

	query := ui.NewSignal(o.typed)
	workspace := ui.NewMemo(func() bool { return strings.HasPrefix(query.Get(), "#") })
	result := ui.NewSignalFunc(searched{}, nil)
	o.searchWorkspace(query.Get, result)
	active := ui.NewSignal(0)
	picks := ui.NewMemoFunc(func() []*pick {
		if workspace.Get() {
			return workspacePicks(result.Get().symbols, strings.TrimSpace(query.Get()[1:]))
		}
		var out []*pick
		for _, p := range pickable(o.nodes.Get(), "") {
			if strings.TrimSpace(query.Get()) != "" {
				m, ok := fuzzy.Find(query.Get(), p.name)
				if !ok {
					continue
				}
				p.positions = m.Positions
			}
			out = append(out, p)
		}
		return out
	}, func(a, b []*pick) bool {
		return slices.EqualFunc(a, b, func(x, y *pick) bool { return x.anchor == y.anchor && slices.Equal(x.positions, y.positions) })
	})
	current := ui.NewMemo(func() int { return min(active.Get(), len(picks.Get())-1) })
	chosen := ui.NewSelector(current)
	var list *ui.ListElement[*pick, string]
	ui.Watch(query.Get, func(string, string) { active.Set(0) })
	move := func(by int) {
		if n := len(picks.Peek()); n > 0 {
			active.Set((current.Peek() + by + n) % n)
			list.ScrollTo(current.Peek(), 0)
		}
	}
	// The jump waits for the list to close and give the focus back.
	choose := func(p *pick) {
		o.picking.Set(false)
		c.Post(func() {
			if p.at != nil {
				o.b.goTo(*p.at)
			} else {
				o.jump(p.anchor)
			}
		})
	}
	ui.Row().Style(gotoField).Children(func() {
		icon.Of(icon.ListTree, 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.TextInputBase(query).Placeholder("转到文件中的" + what + "…").OnSubmit(func() {
			if list := picks.Peek(); len(list) > 0 {
				choose(list[current.Peek()])
			}
		}).Label("转到文件中的" + what).Style(gotoInput).Focus()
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
	ui.Column().Style(gotoList, s.Dynamic(func() s.Attr { return s.MaxHeight(size.Get().Height * gotoListShare) })).Children(func() {
		ui.Show(func() bool { return len(picks.Get()) == 0 }, func() {
			ui.Column().Style(gotoNone, s.Gap(8)).Children(func() {
				ui.Show(func() bool { return workspace.Get() && o.b.serverUnavailable() && result.Get().note == "" }, o.b.serverHint, func() {
					ui.Text(func() string {
						r := result.Get()
						switch {
						case !workspace.Get():
							return "没有匹配的" + what
						case !r.done:
							return "正在查找…"
						case r.note != "":
							return r.note
						case r.more:
							return "搜索达到上限，请缩小范围或转到全文搜索"
						}
						return "没有匹配的符号"
					}).Style(s.TextColor(s.Palette.TextMuted), theme.TextSM)
				})
				ui.Show(func() bool { return workspace.Get() && result.Get().done && strings.TrimSpace(query.Get()[1:]) != "" }, func() {
					ui.Button("转到全文搜索").Style(theme.Outline, theme.ButtonSM).OnClick(func() {
						term := strings.TrimSpace(query.Peek()[1:])
						o.picking.Set(false)
						c.Post(func() {
							o.b.lay.Open(layout.IDESearch)
							o.b.searchTerm.Set(term)
						})
					})
				})
			})
		}, func() {
			list = ui.List(picks, func(p *pick) string { return p.anchor }, func(p *pick, row ui.ListRow) {
				label := p.name
				if p.parent != "" {
					label += " · " + p.parent
				}
				ui.Row().Label(label).Style(gotoRow, s.PaddingLeft(float32(10+p.depth*outlineIndent)), s.When(func() bool { return chosen.Is(row.Index()) }, s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { choose(p) }).OnPointerMove(func(float32, float32) { active.Set(row.Index()) }).Children(func() {
					if p.symbol != 0 {
						icon.Of(editor.SymbolIcon(p.symbol), 16).Style(outlineKind)
					}
					ui.Spans(func() []ui.Span { return highlight(p.name, p.positions) }).Style(s.MinWidth(0), s.SingleLine(true), s.NoShrink(p.parent != ""))
					ui.Text(p.parent).Style(gotoParent).Hidden(p.parent == "")
					ui.Box().Style(s.Grow(1))
					if p.at != nil {
						ui.Text(p.at.Path).Style(gotoPath)
					} else {
						ui.Textf("第 %d 行", p.line).Style(gotoLine)
					}
				})
			}).Label(what).EstimatedRowHeight(36).Style(s.MinHeight(0))
			ui.Show(func() bool { return workspace.Get() && result.Get().more }, func() {
				ui.Text("只显示了部分结果，输入更完整的符号名可缩小范围").Style(muted, theme.TextXS, s.Padding(6, 10))
			})
		})
	})
}

// highlight is a text with the letters at positions, indexes of runes,
// brought out.
func highlight(text string, positions []int) []ui.Span {
	var spans []ui.Span
	var run strings.Builder
	was := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		span := ui.Span{Text: run.String()}
		if was {
			span.Style = s.Of(s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		}
		spans = append(spans, span)
		run.Reset()
	}
	for i, r := range []rune(text) {
		if on := slices.Contains(positions, i); on != was {
			flush()
			was = on
		}
		run.WriteRune(r)
	}
	flush()
	return spans
}
