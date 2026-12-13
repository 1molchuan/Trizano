package ide

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
)

// vim handles the command that turns the editor's Vim mode on and off.
func (b *bench) vim() {
	keys.Handle(keys.VimToggle, func() { b.set.EditorVim.Set(!b.set.EditorVim.Peek()) })
}

// vimCommands are the commands of the Vim mode.
func (b *bench) vimCommands() []IdeCommand {
	return []IdeCommand{
		{ID: string(keys.VimToggle), Menu: "view", Group: 7, Title: "切换 Vim 模式", Keys: keys.KeysOf(keys.VimToggle), Keywords: []string{"vim", "modal", "普通模式", "插入模式"}, Run: func() { keys.Run(keys.VimToggle) }},
	}
}

var (
	// The mode and the keys of a command not yet done, in the editor's font so
	// that they keep their width as they change.
	vimText = s.Of(theme.Mono, s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Medium))
	// The command bar's line: as wide as a short command or a search word.
	vimLine = s.Of(s.Width(200), s.MinWidth(0), s.Background(s.Transparent), s.BorderWidth(0), s.Padding(0), theme.Mono, s.FontSize(12), s.FixedLineHeight(16))
)

// vimItem is the status bar's place for the Vim mode of the editor shown: its
// mode, the keys of a command not yet done and the words of one that did not
// run; while a command or a search is typed, a line to type it in.
func (w *window) vimItem() {
	h := editor.Active()
	h.ServeVimBar()
	vs := func() *editor.VimStatus { return h.Vim.Get() }
	ui.Show(func() bool { return vs() != nil }, func() {
		ui.Row().Label("Vim 模式").Style(statusItem).Children(func() {
			ui.Text(func() string {
				if v := vs(); v != nil {
					return v.Mode
				}
				return ""
			}).Style(vimText)
			ui.Text(func() string {
				if v := vs(); v != nil {
					return v.Pending
				}
				return ""
			}).Style(vimText)
			ui.Text(func() string {
				if v := vs(); v != nil {
					return v.Message
				}
				return ""
			}).Style(s.TextColor(theme.WarningForeground))
		})
		ui.DynamicOn(func() string {
			if v := vs(); v != nil {
				return v.Prompt
			}
			return ""
		}, func(prompt string) {
			if prompt == "" {
				return
			}
			draft := ui.NewSignal("")
			ui.Watch(draft.Get, func(text, _ string) { h.VimDraft(text) })
			ui.Row().Style(statusItem, s.Gap(2)).Children(func() {
				ui.Text(prompt).Style(vimText)
				ui.TextInputBase(draft).OnSubmit(h.VimSubmit).Label("Vim 命令行").Style(vimLine).Focus()
			}).OnKey(func(k ui.KeyEvent) bool {
				if k.Key != ui.KeyEscape || k.Mods != 0 {
					return false
				}
				h.VimCancel()
				return true
			})
		})
	})
}
