package terminal

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
)

var (
	// FindBar: h-9, gap-1, px-2, a line under it.
	findRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Gap(4), s.Padding(0, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	findField = s.Of(theme.Field, s.Height(28), s.Grow(1), s.MinWidth(0))
	findCount = s.Of(s.Padding(0, 4), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
)

// findBar finds in a screen's output, under the header of its pane or page
// (FindBar.tsx): typing finds as it goes, Enter the next match and
// Shift+Enter the one before, Escape closes, giving the screen back the
// keyboard.
func findBar(sc *Screen, close func()) {
	query := ui.NewSignal("")
	done := func() {
		close()
		sc.Focus()
	}
	find := func(older bool) { sc.Find(query.Peek(), older, false) }
	ui.OnCleanup(func() { sc.Find("", false, false) })
	ui.Row().Style(findRow).Children(func() {
		ui.TextInput(query).Placeholder("在终端中查找").
			OnChange(func() { sc.Find(query.Peek(), false, true) }).
			OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEnter && k.Mods&^ui.Shift == 0:
					find(k.Mods == ui.Shift)
				case k.Key == ui.KeyEscape:
					done()
				default:
					return false
				}
				return true
			}).Label("在终端中查找").Style(findField).AutoFocus()
		ui.Text(func() string {
			f := sc.Found.Get()
			switch {
			case f.Count == 0:
				return "无结果"
			case f.Index < 0:
				return fmt.Sprint(f.Count)
			}
			return fmt.Sprintf("%d/%d", f.Index+1, f.Count)
		}).Style(findCount).Hidden(func() bool { return query.Get() == "" })
		empty := func() bool { return query.Get() == "" }
		panes.Button(icon.ChevronUp, "上一个").Disabled(empty).OnClick(func() { find(true) })
		panes.Button(icon.ChevronDown, "下一个").Disabled(empty).OnClick(func() { find(false) })
		panes.Button(icon.X, "关闭查找").OnClick(done)
	})
}
