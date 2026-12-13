package markdown

import (
	"regexp"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
)

// copiedFor is how long a copy button shows a check (useCopyToClipboard).
const copiedFor = 2 * time.Second

// confirmShown is how much of a command the question before running it
// shows, as the web cuts it.
const confirmShown = 240

// riskyShell matches commands that delete, rewrite history, kill, escalate
// or pipe into an interpreter, which ask before they run (RISKY_SHELL).
var riskyShell = regexp.MustCompile("(?i)(?:^|[\\s;&|(`/\\\\])(?:rm|sudo|mkfs(?:\\.\\w+)?|shutdown|reboot|killall)(?:\\s|$)|\\bdd\\s+if=|\\bchmod\\s+(?:-R\\s+)?777\\b|\\bgit\\s+(?:reset|clean)\\b|\\bgit\\s+push\\b.*\\s(?:-f|--force)\\b|\\b(?:kill|pkill)\\s+-(?:9|KILL)\\b|\\|\\s*(?:sudo\\s+)?(?:sh|bash|zsh|python\\d*(?:\\.\\d+)?|node|perl|ruby)\\b|>\\s*/dev/")

// The languages of blocks a terminal runs, and of transcripts of one, which
// it only takes unrun (web/src/components/markdownCode.ts).
var (
	shellLangs   = map[string]bool{"sh": true, "bash": true, "zsh": true, "shell": true, "fish": true, "powershell": true, "pwsh": true, "ps1": true, "cmd": true}
	consoleLangs = map[string]bool{"console": true, "shell-session": true}
)

// codeActions is whether a block of code can be put into a terminal unrun
// (insert) and run there: shell blocks both, unlabeled blocks and console
// transcripts insert only, others neither.
func codeActions(lang, text string) (insert, run bool) {
	if strings.TrimSpace(text) == "" {
		return false, false
	}
	l := strings.ToLower(strings.TrimSpace(lang))
	switch {
	case l == "":
		return true, false
	case shellLangs[l]:
		return true, true
	case consoleLangs[l]:
		return true, false
	}
	return false, false
}

// terminalCommand is a block's text as a terminal takes it: trimmed, the
// "$ " prompts at the starts of its lines gone ($VAR stays).
func terminalCommand(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimPrefix(l, "$ ")
	}
	return strings.Join(lines, "\n")
}

var (
	// .chat-markdown-codeblock: a border, rounded-lg, the code's face; its
	// head h-8 with ps-3.5 pe-2, the language in font-mono text-2xs.
	codeBox  = s.Of(s.Background(theme.Code), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(theme.RadiusLG), s.Overflow(s.Clip))
	codeHead = s.Of(s.Height(32), s.Padding(0, 8, 0, 14), s.Align(s.Center), s.Justify(s.SpaceBetween))
	codeLang = s.Of(theme.Text2XS, s.Font(theme.Font), s.TextColor(s.Palette.TextMuted))
	actions  = s.Of(s.Align(s.Center), s.Gap(4))
	// The head's buttons: h-6 rounded-md, muted, the foreground on the
	// accent as the pointer is over them; with a word px-1.5 gap-1
	// text-2xs, an icon alone size-6.
	headButton = s.Of(s.Height(24), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.TextColor(s.Palette.TextMuted), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	wordButton = s.Of(headButton, s.Padding(0, 6), s.Gap(4), theme.Text2XS)
	iconButton = s.Of(headButton, s.Width(24))
)

// headIcon is the size of the icons of a block's head: size-3.
const headIcon = 12

// button makes a button of the head: an icon, and its word unless "".
func button(ic *ui.SVG, word string) ui.Element {
	look := iconButton
	if word != "" {
		look = wordButton
	}
	return ui.ButtonBase().Style(look).Children(func() {
		icon.Of(ic, headIcon)
		if word != "" {
			ui.Text(word).Unselectable()
		}
	})
}

// copyButton makes the head's button copying text, which shows a check for
// a moment after it did.
func copyButton(text func() string) {
	c := ui.Current()
	copied := ui.NewSignal(false)
	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	ui.ButtonBase().Style(iconButton).
		Label(func() string {
			if copied.Get() {
				return "已复制"
			}
			return "复制代码"
		}).
		OnClick(func() {
			c.WriteClipboard(text())
			copied.Set(true)
			cancel()
			cancel = c.After(copiedFor, func() { copied.Set(false) })
		}).
		Children(func() {
			ui.Show(copied, func() { icon.Of(icon.Check, headIcon) }, func() { icon.Of(icon.Copy, headIcon) })
		})
}

// codeText is a block's code as the web has it, without its last newline.
func codeText(b *markdown.CodeBlockView) string { return strings.TrimSuffix(b.Code(), "\n") }

// codeBlock makes a fenced block as the web's: its language, the terminal's
// insert and run where the block is a command and the caller runs them,
// and copy, over the highlighted code; mermaid blocks show their diagram.
func (v *view) codeBlock(b *markdown.CodeBlockView) {
	if strings.EqualFold(b.Language, "mermaid") {
		v.mermaid(b)
		return
	}
	c := ui.Current()
	run := v.o.RunCommand
	can := func() (bool, bool) {
		if run == nil || b.Open() {
			return false, false
		}
		return codeActions(b.Language, codeText(b))
	}
	ui.Column().Style(codeBox).Role(ui.RoleGroup).Label("代码 " + b.Language).Children(func() {
		ui.Row().Style(codeHead).Children(func() {
			ui.Text(b.Language).Style(codeLang).Unselectable()
			ui.Row().Style(actions).Children(func() {
				ui.Show(func() bool { ok, _ := can(); return ok }, func() {
					button(icon.Terminal, "插入").Label("插入到终端").Tooltip("插入到终端（不执行）").
						OnClick(func() { run(terminalCommand(codeText(b)), true) })
				})
				ui.Show(func() bool { _, ok := can(); return ok }, func() {
					button(icon.Play, "运行").Label("在终端运行").Tooltip("在工作区终端中运行").
						OnClick(func() { runAsked(c, terminalCommand(codeText(b)), run) })
				})
				copyButton(func() string { return codeText(b) })
			})
		})
		b.Body().Style(s.Background(themeOf(v.look).CodeBlockBackground))
	})
}

// runAsked runs a command, first asking for one of several lines or one
// that is risky.
func runAsked(c *ui.Context, cmd string, run func(string, bool)) {
	risky := riskyShell.MatchString(cmd)
	if !risky && !strings.Contains(cmd, "\n") {
		run(cmd, false)
		return
	}
	shown := cmd
	if r := []rune(cmd); len(r) > confirmShown {
		shown = string(r[:confirmShown]) + "…"
	}
	toast.Confirm(c, toast.Request{Title: "在终端中执行命令？", Description: shown, Action: "执行", Destructive: risky}, func(ok bool) {
		if ok {
			run(cmd, false)
		}
	})
}
