package ide

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/dialog"
	models "github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	reviewStrip = s.Of(row, s.NoShrink(true), s.Wrap(true), s.Gap(4), s.Padding(4, 8), theme.TextXS, s.FontFeatures("tnum"),
		s.BorderColor(theme.Divider), s.Background(theme.Sidebar))
	keepAction    = s.Of(theme.Ghost, theme.ButtonXS, s.TextColor(theme.DiffAdd), s.Background(theme.DiffAddBg))
	restoreAction = s.Of(theme.Ghost, theme.ButtonXS, s.TextColor(theme.DiffDel), s.Hover(s.Background(theme.DiffDelBg)))
)

func reviewLabels(f *nodev1.ReviewFile) (keep, restore string) {
	switch f.GetKind() {
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD:
		return "保留新文件", "删除新文件"
	case nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE:
		return "确认删除", "恢复文件"
	default:
		return "保留本文件", "还原本文件"
	}
}

// The bar outlives every diff, including while loading and on the last
// decision, so that navigating and undoing never require reopening a file.
func (q *reviewQueue) view() {
	ui.Column().Style(grow, s.MinHeight(0)).OnKey(q.key).Children(func() {
		ui.Show(func() bool { return q.failure.Get() != "" }, func() {
			ui.Row().Style(reviewStrip, s.Background(theme.WarningSurface)).Children(func() {
				ui.Text(q.failure).Style(grow, s.TextColor(theme.WarningForeground))
				ui.Button("重新加载").Style(theme.Outline, theme.ButtonXS).Disabled(q.busy).OnClick(func() {
					q.failure.Set("")
					q.reload()
				})
			})
		})
		ui.DynamicOn(q.page.Get, func(p *reviewPage) {
			if p == nil {
				ui.Column().Style(centered).Children(func() {
					ui.Text(func() string {
						switch {
						case q.failure.Get() != "":
							return "请重新载入审阅版本"
						case q.busy.Get():
							return "正在处理…"
						case q.rv.Review.Get() != nil && len(q.rv.Review.Get().GetFiles()) == 0:
							return "审阅完成"
						default:
							return "正在加载 " + q.location().path
						}
					})
					ui.Button("返回编辑").Style(theme.Outline, theme.ButtonXS).OnClick(func() { q.edit(0) })
				})
				return
			}
			q.title(p)
			switch {
			case p.pair.GetBinary():
				notice("二进制文件，仅可按文件处理。")
			case p.pair.GetTruncated():
				notice("文件过大，仅可按文件处理。")
			default:
				q.comparison(p)
			}
			if p.diff == nil {
				ui.Box().Style(grow)
			}
		})
		q.toolbar()
	})
}

func (q *reviewQueue) edit(line int) {
	path := q.location().path
	if path == "" {
		return
	}
	// A deleted file has no source view. Return to the previous editor if
	// possible, or let the tab strip choose the next surviving tab.
	last := q.undo.Peek()
	pending := q.pending(path)
	gone := pending.GetKind() == nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE ||
		pending == nil && last != nil && slices.Contains(last.deleted, path)
	if gone && !models.For(q.m).Dirty(q.wsKey, path) {
		source := q.source
		q.part.CloseTabs([]string{path})
		if slices.Contains(q.ps.Files(q.wsKey).Tabs, source) {
			q.ps.SelectFile(q.wsKey, source)
		}
		return
	}
	q.ps.ShowFile(q.wsKey, path, line)
}

func (q *reviewQueue) title(p *reviewPage) {
	dirty := func() bool { return models.For(q.m).Dirty(q.wsKey, p.path) }
	f := ui.Untrack(func() *nodev1.ReviewFile { return q.pending(p.path) })
	ui.Row().Style(reviewStrip, s.BorderWidth(0, 0, 1, 0)).Children(func() {
		edit := "在源码中编辑"
		if !p.pair.GetExists() {
			edit = "返回编辑"
		}
		ui.Button(edit).Style(theme.Ghost, theme.ButtonXS).OnClick(func() { q.edit(p.line()) })
		if p.diff != nil {
			ui.Button("只看改动").Checked(q.compact).Style(theme.Ghost, theme.ButtonXS, s.When(q.compact.Get, lit)).OnClick(func() {
				q.compact.Set(!q.compact.Peek())
				if q.compact.Peek() {
					p.diff.CollapseAll()
				} else {
					p.diff.ExpandAll()
				}
				q.jump(p, p.index.Peek())
			})
		}
		ui.Text(func() string {
			if n := len(p.hunks.Get()); n > 0 {
				return fmt.Sprintf("本文件剩余 %d 处", n)
			}
			return historyKind(f)
		}).Style(muted, grow)
		keep, restore := reviewLabels(f)
		disabled := func() bool { return q.busy.Get() || dirty() }
		ui.Row().Style(row, s.Gap(4)).Children(func() {
			ui.Button(restore).Style(restoreAction).Disabled(disabled).OnClick(func() { q.file(p.path, true) })
			ui.Button(keep).Style(keepAction).Disabled(disabled).OnClick(func() { q.file(p.path, false) })
		})
	})
	ui.Show(dirty, func() {
		ui.Row().Style(reviewStrip, s.Background(theme.WarningSurface)).Children(func() {
			ui.Text("有未保存草稿，当前显示磁盘版本。").Style(grow, s.TextColor(theme.WarningForeground))
			ui.Button("保存并继续").Style(theme.Outline, theme.ButtonXS).Disabled(q.busy).OnClick(func() { q.save(p.path) })
			ui.Button("跳过文件").Style(theme.Ghost, theme.ButtonXS).Disabled(q.cannotStep).OnClick(func() { q.step(1) })
		})
	})
	if f.GetManualConflict() {
		ui.Row().Style(reviewStrip, s.Background(theme.WarningSurface)).Children(func() {
			ui.Text("手改与待审阅内容重叠，当前显示基线与已保存版。").Style(grow, s.TextColor(theme.WarningForeground))
			if p.pair.BeforeManualText != nil && p.diff != nil {
				q.manualComparison(p)
			}
		})
	}
}

// The modal owns both buffers. It cannot change the active hunk or send
// decisions against the pre-save snapshot.
func (q *reviewQueue) manualComparison(p *reviewPage) {
	open := ui.NewSignal(false)
	ui.Button("查看手改前").Style(theme.Outline, theme.ButtonXS).OnClick(func() { open.Set(true) })
	ui.Show(open.Get, func() {
		dialog.Frame(q.c, dialog.Options{
			Label: "手改对比", MaxWidth: 1200, Close: func() { open.Set(false) },
			Fixed: func(size ui.Size) (float32, float32) { return size.Width * .94, size.Height * .82 },
		}, func(wide func() bool) {
			dialog.Header(wide, nil, "手改前 → 已保存版 · 只读", p.path)
			d := &editor.DiffState{
				Old: editor.NewBuffer(p.pair.GetBeforeManualText()), New: editor.NewBuffer(p.pair.GetText()),
				Layout: editor.DiffUnified, ExpandUnchanged: true,
			}
			q.styleReview(d, p.path)
			editor.DiffView(d).Style(grow, s.MinHeight(0), s.Width(s.Fill))
			ui.WatchFunc(d.Hunks, func(hs, _ []editor.DiffHunk) {
				if len(hs) > 0 {
					d.GoToHunk(0)
				}
			}, slices.Equal)
		})
	})
}

func (q *reviewQueue) cannotStep() bool {
	return q.busy.Get() || len(q.rv.Review.Get().GetFiles()) <= 1
}

func (q *reviewQueue) toolbar() {
	disabled := func() bool {
		p := q.page.Get()
		return q.busy.Get() || p == nil || len(p.hunks.Get()) == 0
	}
	noDecision := func() bool {
		if disabled() {
			return true
		}
		p := q.page.Get()
		return !p.pair.GetBaseExists() || !p.pair.GetExists() || models.For(q.m).Dirty(q.wsKey, p.path)
	}
	ui.Row().Role(ui.RoleToolbar).Label("连续审阅").Style(reviewStrip, s.BorderWidth(1, 0, 0, 0), s.Justify(s.Center)).Children(func() {
		ui.Row().Style(row).Children(func() {
			iconButton(icon.ChevronLeft, "上一个文件", 24, 15).Disabled(q.cannotStep).OnClick(func() { q.step(-1) })
			ui.Text(func() string {
				left := len(q.rv.Review.Get().GetFiles())
				if left == 0 {
					return "剩余 0 个文件"
				}
				return fmt.Sprintf("文件 %d/%d · 剩 %d", slices.Index(q.order, q.location().path)+1, len(q.order), left)
			}).Style(s.TextAlign(s.Center), s.MinWidth(78))
			iconButton(icon.ChevronRight, "下一个文件", 24, 15).Disabled(q.cannotStep).OnClick(func() { q.step(1) })
		})
		ui.Row().Style(row).Children(func() {
			iconButton(icon.ChevronUp, "上一处", 24, 15).Disabled(disabled).OnClick(func() { q.move(-1) })
			ui.Text(func() string {
				p := q.page.Get()
				if p == nil || len(p.hunks.Get()) == 0 {
					return "—"
				}
				return fmt.Sprintf("%d/%d 处 · L%d", p.index.Get()+1, len(p.hunks.Get()), p.line())
			}).Style(s.TextAlign(s.Center), s.MinWidth(78))
			iconButton(icon.ChevronDown, "下一处", 24, 15).Disabled(disabled).OnClick(func() { q.move(1) })
		})
		ui.Row().Style(row, s.Gap(2)).Children(func() {
			ui.Button("还原此处").Tooltip("还原此处 (N)").Style(restoreAction).Disabled(noDecision).OnClick(func() { q.hunk(true, false) })
			iconButton(icon.MessageSquareQuote, "还原并说明原因", 22, 14).Disabled(noDecision).OnClick(func() { q.hunk(true, true) })
			ui.Button("保留此处").Tooltip("保留此处 (Y)").Style(keepAction).Disabled(noDecision).OnClick(func() { q.hunk(false, false) })
			ui.Button("撤销上次").Style(theme.Ghost, theme.ButtonXS).Disabled(func() bool { return q.busy.Get() || q.undo.Get() == nil || q.undo.Get().token == "" }).OnClick(q.restore)
		})
	})
}

func (q *reviewQueue) key(k ui.KeyEvent) bool {
	if keys.Matches(k, keys.EditorQuote) {
		q.quote()
		return true
	}
	if k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyEscape:
		q.edit(0)
	case ui.KeyJ:
		q.move(1)
	case ui.KeyK:
		q.move(-1)
	case ui.KeyY, ui.KeyN:
		if !k.Repeat {
			q.hunk(k.Key == ui.KeyN, false)
		}
	default:
		return false
	}
	return true
}

func (p *reviewPage) line() int {
	hs, i := p.hunks.Get(), p.index.Get()
	if i < 0 || i >= len(hs) {
		return 0
	}
	h := hs[i]
	if h.NewStart == h.NewEnd {
		return min(h.NewStart+1, p.diff.New.LineCount())
	}
	return h.NewStart + 1
}

func (q *reviewQueue) styleReview(d *editor.DiffState, path string) {
	lang := editor.LanguageFor(path)
	d.Old.SetLanguage(lang)
	d.New.SetLanguage(lang)
	ui.Watch(func() [4]any {
		return [4]any{q.c.Theme().Dark, q.set.CodeColors(), q.set.CodeWrap.Get(), q.set.CodeFontSize.Get()}
	}, func(_, _ [4]any) {
		th := ui.Untrack(q.c.Theme)
		colors := *theme.Editor
		colors.Added, colors.Deleted, colors.Background = th.Resolve(theme.DiffAdd), th.Resolve(theme.DiffDel), th.Resolve(s.Palette.Background)
		colors.Text = th.Resolve(colors.Text)
		theme.ApplyCode(&colors, ui.Untrack(q.set.CodeColors))
		d.Theme, d.LineHeight, d.Wrap = &colors, 1.5, q.set.CodeWrap.Peek()
		d.Font = editor.Font{Family: theme.Font, Size: float32(q.set.CodeFontSize.Peek())}
		d.Refresh()
	})
}

func (q *reviewQueue) comparison(p *reviewPage) {
	d := p.diff
	q.styleReview(d, p.path)
	picked := ui.NewSignal(false)
	gutter := false
	d.OnLineSelection = func(lines editor.DiffLineRange) {
		gutter = true
		_, ok := d.SelectedLines()
		picked.Set(ok)
		if !ok {
			return
		}
		for i, h := range p.hunks.Peek() {
			start, end := h.NewStart, h.NewEnd
			if lines.Side == editor.DiffOld {
				start, end = h.OldStart, h.OldEnd
			}
			if start <= lines.Start && lines.Start < end {
				q.selectChange(p, i)
				return
			}
		}
	}
	ui.Show(picked.Get, func() {
		ui.Button("选区加入对话").Style(theme.Outline, theme.ButtonXS, s.AlignSelf(s.End)).OnClick(q.quote)
	})
	d.Bindings = []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyL, Command: editor.NoCommand}}
	diff := editor.DiffView(d).Style(grow, s.MinHeight(0), s.Width(s.Fill))
	keys.Editor(diff)
	// A unified view draws deleted rows outside the new-side caret. Use
	// their actual layout, including wrapped rows, to select the red block.
	diff.ObserveInput(func(ev ui.InputEvent) {
		if ev.Kind != ui.InputPointerDown || ev.Button != 0 {
			return
		}
		y := d.ScrollY() + float64(ev.Y)
		p.armed = false
		gutter = false
		for i, h := range p.hunks.Peek() {
			top, bottom := p.bounds(h)
			if y >= top && y < bottom {
				q.selectChange(p, i)
				// Let the gutter finish its own selection first.
				q.scope.Post(func() {
					if gutter || q.page.Peek() != p {
						return
					}
					p.highlight(h)
					if ev.Clicks == 2 {
						offset := sort.Search(h.NewEnd-h.NewStart, func(j int) bool {
							return d.LineTop(editor.DiffNew, h.NewStart+j+1) > y
						})
						q.edit(min(p.line()+offset, d.New.LineCount()))
					}
				})
				return
			}
		}
	})
	ui.WatchFunc(d.Hunks, func(hs, _ []editor.DiffHunk) {
		p.hunks.Set(hs)
		if len(hs) > 0 {
			q.jump(p, p.locate(q.positions[p.path]))
		}
	}, slices.Equal)
}

// A fingerprint of the changed text on both sides survives line shifts.
// For identical changes prefer the saved slot, then search the others.
type reviewAnchor struct {
	index        int
	old, current [sha256.Size]byte
}

func (p *reviewPage) anchor(i int) reviewAnchor {
	h := p.hunks.Peek()[i]
	hash := func(buf *editor.Buffer, start, end int) [sha256.Size]byte {
		offset := func(line int) int {
			if line >= buf.LineCount() {
				return buf.Len()
			}
			return buf.Offset(editor.Pos{Line: line})
		}
		return sha256.Sum256([]byte(buf.Slice(offset(start), offset(end))))
	}
	return reviewAnchor{index: i, old: hash(p.diff.Old, h.OldStart, h.OldEnd), current: hash(p.diff.New, h.NewStart, h.NewEnd)}
}

func (p *reviewPage) locate(saved reviewAnchor) int {
	if saved == (reviewAnchor{}) {
		return 0
	}
	n := len(p.hunks.Peek())
	for delta := 0; delta < n; delta++ {
		i := (saved.index + delta) % n
		a := p.anchor(i)
		if a.old == saved.old && a.current == saved.current {
			return i
		}
	}
	return saved.index % n
}

func (p *reviewPage) bounds(h editor.DiffHunk) (float64, float64) {
	top := p.diff.LineTop(editor.DiffNew, h.NewStart)
	if h.OldStart < h.OldEnd {
		top = p.diff.LineTop(editor.DiffOld, h.OldStart)
	}
	return top, p.diff.LineTop(editor.DiffNew, h.NewEnd)
}

func (q *reviewQueue) selectChange(p *reviewPage, i int) {
	p.index.Set(i)
	p.armed = true
	q.positions[p.path] = p.anchor(i)
}

func (q *reviewQueue) move(delta int) {
	if p := q.page.Peek(); p != nil && !q.busy.Peek() {
		if n := len(p.hunks.Peek()); n > 0 {
			q.jump(p, (p.index.Peek()+delta+n)%n)
		}
	}
}

func (q *reviewQueue) jump(p *reviewPage, i int) {
	hs := p.hunks.Peek()
	if i < 0 || i >= len(hs) {
		return
	}
	q.selectChange(p, i)
	d := p.diff
	d.GoToHunk(i)
	p.highlight(hs[i])
	if !q.keepChatFocus {
		d.Focus()
	}
	q.keepChatFocus = false
}

func (p *reviewPage) highlight(h editor.DiffHunk) {
	lines := editor.DiffLineRange{Side: editor.DiffNew, Start: h.NewStart, End: h.NewEnd - 1}
	if h.NewEnd == h.NewStart {
		lines = editor.DiffLineRange{Side: editor.DiffOld, Start: h.OldStart, End: h.OldEnd - 1}
	}
	p.diff.SetSelectedLines(lines, true)
}

func (q *reviewQueue) hunk(reject, reason bool) {
	p := q.page.Peek()
	if p == nil || !p.pair.GetBaseExists() || !p.pair.GetExists() || q.busy.Peek() || len(p.hunks.Peek()) == 0 {
		return
	}
	i := p.index.Peek()
	h := p.hunks.Peek()[i]
	top, bottom := p.bounds(h)
	y, height := p.diff.ScrollY(), p.diff.ViewportHeight()
	if !p.armed || height > 0 && (bottom <= y || top >= y+height) {
		q.jump(p, i)
		return
	}
	text := reviewHunkText(p.pair.GetBaseText(), p.pair.GetText(), h, reject)
	q.decide([]string{p.path}, reject, &text, false, reason)
}

// A read-only MyGo diff counts full lines including their terminators.
// Preserve the original bytes of both sides, including an absent final LF.
func reviewHunkText(base, disk string, h editor.DiffHunk, reject bool) string {
	dst, src := strings.SplitAfter(base, "\n"), strings.SplitAfter(disk, "\n")
	start, end, from, to := h.OldStart, h.OldEnd, h.NewStart, h.NewEnd
	if reject {
		src, dst = dst, src
		start, end, from, to = from, to, start, end
	}
	return strings.Join(dst[:start], "") + strings.Join(src[from:to], "") + strings.Join(dst[end:], "")
}

func (q *reviewQueue) quote() {
	p := q.page.Peek()
	if p == nil || p.diff == nil {
		return
	}
	r, ok := p.diff.SelectedLines()
	if !ok {
		return
	}
	side, sha, text := "new", p.pair.GetSha256(), p.pair.GetText()
	if r.Side == editor.DiffOld {
		side, sha, text = "old", p.pair.GetBaseSha256(), p.pair.GetBaseText()
	}
	lines := strings.SplitAfter(text, "\n")
	if r.Start < 0 || r.End >= len(lines) {
		return
	}
	loc := &annotations.Location{Node: q.node, Workspace: q.wsName, Root: q.ws.Peek().GetPath(), Path: p.path, StartLine: r.Start + 1, EndLine: r.End + 1, Side: side, BaseSHA: sha}
	annotations.Add(q.at.Peek(), fmt.Sprintf("file:%s:%d-%d", p.path, loc.StartLine, loc.EndLine), strings.Join(lines[r.Start:r.End+1], ""), "", loc)
	q.lay.Aux.Set(true)
}

func (q *reviewQueue) explain(p *reviewPage, i int) {
	h := p.hunks.Peek()[i]
	old, newer := strings.Split(p.pair.GetBaseText(), "\n"), strings.Split(p.pair.GetText(), "\n")
	var lines []string
	for _, line := range old[h.OldStart:h.OldEnd] {
		lines = append(lines, "- "+line)
	}
	for _, line := range newer[h.NewStart:h.NewEnd] {
		lines = append(lines, "+ "+line)
	}
	loc := &annotations.Location{Node: q.node, Workspace: q.wsName, Root: q.ws.Peek().GetPath(), Path: p.path, StartLine: h.NewStart + 1, EndLine: max(h.NewStart+1, h.NewEnd)}
	scope := q.at.Peek()
	annotations.Add(scope, fmt.Sprintf("reject:%s:%d-%d", p.path, loc.StartLine, loc.EndLine), strings.Join(lines, "\n"), "已还原此处改动", loc)
	q.lay.Aux.Set(true)
	q.scope.Post(func() { composer.FocusInput(scope) })
}
