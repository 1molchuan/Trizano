package knowledgepane

import (
	"context"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The notes (NotesTab.tsx): cards of a fixed height whose words fade out,
// and a note open in place, or beside them when wide.

// autosaveAfter is how long a note waits after the last key to be saved, as
// AUTOSAVE_MS.
const autosaveAfter = 600 * time.Millisecond

// The rows of a list that are not items: the bar adding one, and the words
// saying a search found none.
const (
	adderRow = "\x00adder"
	noneRow  = "\x00none"
)

var (
	// A note's card: h-[114px] rounded-[10px] bg-accent px-3 pt-2.5 pb-2,
	// bg-selected while hovered, and ringed with border-strong while open.
	card = s.Of(s.Height(114), s.Radius(10), s.Padding(9, 11, 7, 11), s.BorderWidth(1), s.BorderColor(s.Transparent), s.Background(s.Palette.SurfaceHover),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfacePressed)))
	cardOpen  = s.Of(s.Background(s.Palette.SurfacePressed), s.BorderColor(s.Palette.BorderStrong))
	cardHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 4, 0))
	cardTitle = s.Of(grow, one, s.FontWeight(s.Semibold), s.FontSize(12.5), s.FixedLineHeight(18), s.TextColor(s.Palette.Text))
	// reveal shows a row's actions while it is hovered or holds the focus.
	reveal = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.NoShrink(true), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)),
		ui.Animate(&ui.Transition{Opacity: true, Animation: ui.Animation{Duration: 150 * time.Millisecond}}))
	shown       = s.Opacity(1)
	previewBox  = s.Of(s.Grow(1), s.MinHeight(0), s.Margin(0, 0, 2, 0), s.Overflow(s.Clip), s.FontSize(11.5), s.LineHeight(1.625), muted)
	cardFoot    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.NoShrink(true), s.Padding(4, 0, 0, 0), s.FontSize(10.5), s.FixedLineHeight(14), muted)
	originLink  = s.Of(s.NoShrink(true), s.TextColor(theme.InfoForeground), s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
	planTag     = s.Of(s.MaxWidth(112), one, s.Radius(theme.RadiusSM), s.Background(s.Palette.Background.Alpha(0.6)), s.Padding(1, 6), s.FontSize(10), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	pinnedMark  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(2), s.TextColor(s.Palette.Text.Alpha(0.8)))
	cardPin     = s.Of(iconButton, s.Width(20), s.Height(20), s.Hover(s.Background(s.Palette.Background.Alpha(0.6)), s.TextColor(s.Palette.Text)))
	cardPinned  = s.TextColor(s.Palette.Text)
	trigger     = s.Of(iconButton, s.Width(24), s.Height(24), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	triggerOpen = s.Background(s.Palette.SurfaceHover)
	// A note's meta in its bar: text-xs muted, gap-1.5.
	meta    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), grow, theme.TextXS, muted)
	unsaved = s.TextColor(theme.WarningForeground)
	// The Markdown shown: max-w-[720px], px-4 py-3.5.
	reading = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(14, 16))
	page    = s.MaxWidth(720)
	// The fade of a card's words: solid to 38%, then gone at the bottom.
	fade = &ui.LinearGradient{Angle: 180, From: s.RGB(0, 0, 0), To: s.Transparent, Start: 0.38, End: 1}
)

// md is how the knowledge shows Markdown: text-[13px] on the chat's lines.
func (sh *shell) md() *markdown.Options {
	return &markdown.Options{App: sh.m, Act: sh.act, Size: 13, LineHeight: 21}
}

// noteOf is the note of a name as last loaded, nil once it is gone.
func (sh *shell) noteOf(name string) func() *nodev1.Note {
	return ui.NewMemo(func() *nodev1.Note {
		notes := sh.w.Knowledge.Get().Notes
		if i := slices.IndexFunc(notes, func(n *nodev1.Note) bool { return n.Name == name }); i >= 0 {
			return notes[i]
		}
		return nil
	}).Get
}

// planTitle is the title of a plan, "" for none.
func (sh *shell) planTitle(name string) string {
	if i := slices.IndexFunc(sh.plans(), func(p *nodev1.Plan) bool { return p.Name == name }); i >= 0 {
		return sh.plans()[i].Title
	}
	return ""
}

// openPlan shows a plan in the plans' view.
func (sh *shell) openPlan(name string) {
	sh.tab.Set(knowledge.Plans)
	sh.selPlan.Set(name)
}

// rows are a list's rows: the adding bar, then the names found, or the
// words saying none was.
func (sh *shell) rows(names func() []string) func() []string {
	return ui.NewMemoFunc(func() []string {
		found := names()
		if len(found) == 0 && strings.TrimSpace(sh.query.Get()) != "" {
			return []string{adderRow, noneRow}
		}
		return append([]string{adderRow}, found...)
	}, slices.Equal).Get
}

func (sh *shell) notesTab() {
	found := func() []string {
		var out []string
		for _, n := range sh.found.Get().Notes {
			out = append(out, n.Name)
		}
		return out
	}
	cur := ui.NewMemo(func() string {
		if n := sh.selNote.Get(); slices.Contains(found(), n) {
			return n
		}
		return ""
	})
	sh.master(cur.Get, func() {
		ui.List(sh.rows(found), func(k string) string { return k }, func(k string, _ ui.ListRow) {
			switch k {
			case adderRow:
				adderBar("knowledge:note:"+sh.w.Key(), "添加笔记…（Shift+Enter 换行）", true, sh.readOnly.Get, func(body string, done func(bool)) {
					attempt(sh.c, sh.scope, "添加笔记失败", func(ctx context.Context) error {
						_, err := sh.act.Node(sh.node).Knowledge.CreateNote(ctx, &nodev1.CreateNoteRequest{Workspace: sh.w.Name, Body: body, Source: nodev1.NoteSource_NOTE_SOURCE_MANUAL})
						return err
					}, done)
				}).Style(s.Margin(0, 0, 2, 0))
			case noneRow:
				ui.Text("没有匹配的笔记").Style(emptyText)
			default:
				sh.noteCard(k, cur.Get)
			}
		}).Style(grow, s.MinHeight(0), listPad, s.Gap(8))
	}, sh.noteDetail, "选择一条笔记查看或编辑")
}

func (sh *shell) linkNotePlan(name, plan string) {
	attempt(sh.c, sh.scope, "更新关联计划失败", func(ctx context.Context) error {
		_, err := sh.act.Node(sh.node).Knowledge.UpdateNote(ctx, &nodev1.UpdateNoteRequest{Name: name, Plan: &plan})
		return err
	}, nil)
}

func (sh *shell) deleteNote(n *nodev1.Note) {
	if sh.selNote.Peek() == n.Name {
		sh.selNote.Set("")
	}
	sh.k.ScheduleDelete(sh.node, sh.w.Name, knowledge.DeleteNote, n.Name, knowledge.NoteTitle(n.Body))
}

// noteCard is a note in the list: its title, its words fading out, where
// it came from, when it changed, its plan and whether it is pinned.
func (sh *shell) noteCard(name string, cur func() string) {
	note := sh.noteOf(name)
	pinned := sh.pinned(name)
	title := func() string { return knowledge.NoteTitle(note().GetBody()) }
	preview := func() string { return knowledge.NotePreview(note().GetBody()) }
	plan := func() string { return sh.planTitle(note().GetPlan()) }
	ui.Column().Group().Style(card, s.When(func() bool { return cur() == name }, cardOpen)).Label(title).Focusable().OnClick(func() { sh.selNote.Set(name) }).Children(func() {
		ui.Row().Style(cardHead).Children(func() {
			highlight(title, sh.query.Get).Style(cardTitle)
			actions := ui.Row().Style(reveal)
			open := ui.NewSignal(false)
			actions.Style(s.When(open.Get, shown)).Children(func() {
				ui.Show(sh.canPin, func() {
					ui.Button("").Label(func() string { return pinLabel(pinned()) }).Tooltip(func() string { return pinLabel(pinned()) }).
						Style(cardPin, s.When(pinned, cardPinned)).OnClick(func() { sh.togglePin(name) }).Children(func() { icon.Of(icon.Pin, 12) })
				})
				sh.noteMenu(name, note, open)
			})
		})
		ui.Box().Style(previewBox).Mask(ui.Mask{Image: fade}).Children(func() {
			ui.Show(func() bool { return preview() != "" }, func() { highlight(preview, sh.query.Get) }, func() {
				ui.Text("无正文").Style(s.Opacity(0.6))
			})
		})
		ui.Row().Style(cardFoot).Children(func() {
			ui.Show(func() bool { return note().GetOriginSession() != "" }, func() {
				ui.Text("来自会话 ↗").Style(originLink).OnClick(func() { sh.openSession(note().GetOriginSession()) })
				ui.Text("·")
			})
			ui.Text(func() string { return since(note().GetUpdateTime()) }).Style(tabular)
			ui.Show(func() bool { return plan() != "" }, func() {
				ui.Text(plan).Style(planTag).OnClick(func() { sh.openPlan(note().GetPlan()) })
			})
			ui.Spacer()
			ui.Row().Style(pinnedMark).Hidden(func() bool { return !pinned() }).Children(func() {
				icon.Of(icon.Pin, 10)
				ui.Text("已挂到本会话")
			})
		})
	})
}

func pinLabel(pinned bool) string {
	if pinned {
		return "取消挂接"
	}
	return "挂到本会话"
}

// menuButton is a ⋯ button opening a menu w wide at its end; open is
// whether it shows.
func (sh *shell) menuButton(label string, w float32, open *ui.Signal[bool], fn func(m menu)) ui.Element {
	parts := ui.MenuBase(open)
	parts.Trigger.Label(label).Style(trigger, s.When(open.Get, triggerOpen)).Children(func() { icon.Of(icon.Ellipsis, 14) })
	popupMenu(parts, sh.c, w, fn)
	return parts.Trigger
}

// noteMenu is a note's ⋯ menu (NoteMenu).
func (sh *shell) noteMenu(name string, note func() *nodev1.Note, open *ui.Signal[bool]) {
	sh.menuButton("更多操作", 176, open, func(m menu) {
		readOnly := sh.readOnly.Get()
		if sh.session() != nil && !readOnly {
			ic := icon.Pin
			if sh.pinned(name)() {
				ic = icon.PinOff
			}
			m.item(ic, pinLabel(sh.pinned(name)()), func() { sh.togglePin(name) })
		}
		m.item(icon.Copy, "复制内容", func() { copyText(sh.c, note().GetBody(), "已复制笔记内容") })
		if !readOnly && len(sh.plans()) > 0 {
			m.sub(icon.FileText, "关联计划", 192, func(sub menu) {
				sub.marked("不关联计划", func() bool { return note().GetPlan() == "" }, func() { sh.linkNotePlan(name, "") })
				for _, p := range sh.plans() {
					sub.marked(p.Title, func() bool { return note().GetPlan() == p.Name }, func() { sh.linkNotePlan(name, p.Name) })
				}
			})
		}
		if !readOnly {
			m.separator()
			m.danger(icon.Trash2, "删除", func() { sh.deleteNote(note()) })
		}
	})
}

// noteDetail is a note open: shown as Markdown, or edited, which saves as
// the typing pauses.
func (sh *shell) noteDetail(name string) {
	note := sh.noteOf(name)
	start := ui.Untrack(note).GetBody()
	editing, saving := ui.NewSignal(false), ui.NewSignal(false)
	body, saved := ui.NewSignal(start), ui.NewSignal(start)
	dirty := func() bool { return body.Get() != saved.Get() }
	// What changed elsewhere shows unless edits wait here.
	ui.Watch(func() string { return note().GetBody() }, func(b, _ string) {
		if b != saved.Peek() && body.Peek() == saved.Peek() {
			body.Set(b)
			saved.Set(b)
		}
	})
	flush := func() {
		next := body.Peek()
		if sh.readOnly.Peek() || next == saved.Peek() || strings.TrimSpace(next) == "" {
			return
		}
		saving.Set(true)
		var res *nodev1.UpdateNoteResponse
		attempt(sh.c, sh.scope, "保存笔记失败", func(ctx context.Context) error {
			var err error
			res, err = sh.act.Node(sh.node).Knowledge.UpdateNote(ctx, &nodev1.UpdateNoteRequest{Name: name, Body: &next})
			return err
		}, func(ok bool) {
			saving.Set(false)
			if ok {
				saved.Set(res.GetNote().GetBody())
			}
		})
	}
	// Edits save once the typing pauses; the field stays editable.
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	ui.Watch(func() string {
		if editing.Get() && dirty() && !sh.readOnly.Get() {
			return body.Get()
		}
		return "\x00"
	}, func(pending, _ string) {
		stop()
		if pending != "\x00" {
			stop = sh.c.After(autosaveAfter, flush)
		}
	})
	toggle := func() {
		if editing.Peek() {
			flush()
		}
		editing.Set(!editing.Peek())
	}
	ui.Row().Style(detailBar).Children(func() {
		ui.Show(func() bool { return !sh.wide() }, func() {
			ui.Button("").Label("返回").Style(theme.Ghost, theme.ButtonXS).OnClick(func() {
				flush()
				sh.selNote.Set("")
			}).Children(func() {
				icon.Of(icon.ArrowLeft, 14)
				ui.Text("返回")
			})
		})
		ui.Row().Style(meta).Children(func() {
			ui.Show(func() bool { return note().GetOriginSession() != "" }, func() {
				ui.Text("来自会话 ↗").Style(originLink).OnClick(func() { sh.openSession(note().GetOriginSession()) })
				ui.Text("·")
			})
			ui.Text(func() string { return since(note().GetUpdateTime()) }).Style(one, tabular)
			ui.Text(func() string {
				switch {
				case saving.Get():
					return "· 保存中…"
				case dirty():
					return "· 未保存"
				case editing.Get():
					return "· 自动保存"
				}
				return ""
			}).Style(s.NoShrink(true), s.When(func() bool { return !saving.Get() && dirty() }, unsaved))
		})
		ui.Show(sh.canPin, func() {
			pinned := sh.pinned(name)
			ui.Button("").Label(func() string {
				if pinned() {
					return "已挂到本会话"
				}
				return "挂到本会话"
			}).Style(s.Dynamic(func() s.Attr {
				if pinned() {
					return s.Of(theme.Secondary, theme.ButtonXS)
				}
				return s.Of(theme.Outline, theme.ButtonXS)
			})).OnClick(func() { sh.togglePin(name) }).Children(func() {
				icon.Of(icon.Pin, 12)
				ui.Text(func() string {
					if pinned() {
						return "已挂到本会话"
					}
					return "挂到本会话"
				})
			})
		})
		ui.Show(func() bool { return !sh.readOnly.Get() }, func() {
			editToggle(editing, "笔记", toggle)
		})
		sh.noteMenu(name, note, ui.NewSignal(false))
	})
	ui.DynamicOn(editing.Get, func(on bool) {
		if on {
			ui.TextArea(body).ReadOnly(sh.readOnly.Get).OnTextKey(saveKey(flush)).Label("编辑笔记内容").AutoFocus().Style(editor).
				OnFocusLeave(flush)
			return
		}
		ui.ScrollView().Style(reading).ObserveInput(func(ev ui.InputEvent) {
			if ev.Kind == ui.InputPointerDown && ev.Clicks == 2 && !sh.readOnly.Peek() {
				editing.Set(true)
			}
		}).Children(func() {
			markdown.View(body.Get, sh.md()).Style(page).DragAxis(s.Horizontal)
		})
	})
}

// editToggle switches what an item shows between its Markdown and its
// editor: the eye while editing, the pencil while not.
func editToggle(editing *ui.Signal[bool], what string, toggle func()) {
	label := func() string {
		if editing.Get() {
			return "预览" + what
		}
		return "编辑" + what
	}
	ui.Button("").Label(label).Tooltip(func() string {
		if editing.Get() {
			return "预览"
		}
		return "编辑"
	}).Style(theme.Ghost, theme.ButtonIconXS).OnClick(toggle).Children(func() {
		icon.Of(icon.Eye, 14).Hidden(func() bool { return !editing.Get() })
		icon.Of(icon.Pencil, 14).Hidden(editing.Get)
	})
}

// saveKey saves on Cmd+S (Ctrl+S off macOS) in an editor.
func saveKey(save func()) func(ui.TextKey) bool {
	return func(k ui.TextKey) bool {
		if k.Key == ui.KeyS && k.Mods&ui.Cmd != 0 {
			save()
			return true
		}
		return false
	}
}
