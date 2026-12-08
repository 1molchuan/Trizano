package composer

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

// A message being edited (Composer's edit mode): the line over the input
// saying which, its 取消, and the button sending the edit, 撤回 while it
// holds nothing.
var (
	editLine   = s.Of(s.Gap(6), s.Padding(8, 16, 0, 16), theme.TextXS, muted, s.Align(s.Center))
	editCancel = s.Of(s.Padding(2, 4), s.Radius(theme.RadiusSM), muted, s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	withdraw   = s.Of(theme.Destructive, theme.ButtonXS, s.Height(32), s.Padding(0, 12), s.Radius(999), s.NoShrink(true))
)

// editing says the composer edits a message of the session.
func (k *composer) editing() bool { return k.draft.Get().Edit != nil }

// withdrawing says the edit holds nothing, which withdraws the message.
func (k *composer) withdrawing() bool {
	return strings.TrimSpace(k.raw.Get().text) == "" && len(k.draft.Get().Attachments) == 0
}

// editBanner is the line over the input while a message is edited.
func (k *composer) editBanner() {
	ui.Row().Style(editLine).Children(func() {
		icon.Of(icon.Pencil, 12).Style(s.TextColor(s.Palette.Accent), s.NoShrink(true))
		ui.Text(func() string {
			if e := k.draft.Get().Edit; e != nil {
				return fmt.Sprintf("正在编辑第 %d 轮的消息", e.TurnIndex)
			}
			return ""
		})
		ui.Text("·")
		ui.ButtonBase().Style(editCancel).OnClick(func() { k.drafts.ExitEdit(k.scopeKey) }).Children(func() { ui.Text("取消") })
	})
}

// editButton sends the edit: 撤回 while it holds nothing.
func (k *composer) editButton() {
	disabled := func() bool { return k.uploading() || k.sending.Get() }
	ui.Show(k.withdrawing, func() {
		ui.Button("撤回").Style(withdraw).Disabled(disabled).OnClick(k.sendEdit)
	}, func() {
		ui.Button("").Label("发送").Style(send).Disabled(disabled).OnClick(k.sendEdit).Children(func() { icon.Of(icon.Send, 14) })
	})
}

// sendEdit sends what is written in place of the message edited, which
// stays in edit mode unless it went.
func (k *composer) sendEdit() {
	if k.inFlight || k.uploading() {
		return
	}
	k.inFlight = true
	k.sending.Set(true)
	d := k.draft.Peek()
	var ids []string
	for _, a := range d.Attachments {
		ids = append(ids, a.Uploaded.ID)
	}
	k.hooks.SubmitEdit(k.se, d.Edit.Item, d.Edit.TurnIndex, strings.TrimSpace(k.raw.Peek().text), ids, func(ok bool) {
		k.inFlight = false
		k.sending.Set(false)
		if ok {
			k.drafts.ExitEdit(k.scopeKey)
			k.ed.Focus()
		}
	})
}

// followEdit gives the input the focus as a message is opened in it, and
// leaves edit mode, back to the draft before, as the message leaves the
// timeline.
func (k *composer) followEdit() {
	ui.Watch(func() string {
		if e := k.draft.Get().Edit; e != nil {
			return e.Item
		}
		return ""
	}, func(item, _ string) {
		if item != "" {
			k.ed.Focus()
		}
	})
	t := k.m.Timeline(k.se.Key)
	ui.Watch(func() bool {
		e := k.draft.Get().Edit
		return e != nil && t.Loaded.Get() && !slices.ContainsFunc(t.Items.Get(), func(it *state.Item) bool { return it.ID == e.Item })
	}, func(gone, _ bool) {
		if gone {
			k.drafts.ExitEdit(k.scopeKey)
		}
	})
}
