// Package keys is the window's keyboard shortcuts in one table, the web
// client's web/src/lib/keybindings.ts: views say what a command does while
// they last (Handle), and Root, in the window's view, runs the command whose
// keys are pressed through the handler said last.
//
// MyGo gives a key to the element with the focus before the window's
// shortcuts, where the web's listener comes first. So what the web yields
// to an editor (its find, comment and chord keys) or a terminal is theirs
// as they take it; a control that takes every key, as a terminal or the
// rich text editor (which takes mod+b and mod+k for its formats, and has
// no way to let a key go on up), hands the window's keys to Dispatch in
// its OnKey. The shortcuts of a command are made only while it has a
// handler, so that a key no view handles goes on, as on the web it goes to
// the browser; and a modal layer (Element.Modal) holds them while it
// shows, as MyGo holds the window's shortcuts behind a dialog. Dispatch
// knows no modal layer: a control inside one does not call it.
//
// "mod" is Command on a Mac and Control elsewhere. In a browser on a Mac,
// MyGo sends Command as Control and Control as Super, so mod is ui.Cmd
// (Control there) and ctrl is Super, which keeps the keys pressed the
// web's.
//
// What MyGo cannot tell as the web does: AltGr, which Windows reports as
// Control and Alt, is a shortcut's Control and Alt here; a key's name is
// MyGo's (the US key the layout types, else the key's place), not the
// character typed.
package keys

import (
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
)

// Command names what a shortcut does.
type Command string

const (
	PaletteToggle  Command = "palette.toggle"
	FilePicker     Command = "file.picker"
	FileSave       Command = "file.save"
	FileSaveAll    Command = "file.saveAll"
	FileRun        Command = "file.run"
	SettingsOpen   Command = "settings.open"
	ShortcutsShow  Command = "shortcuts.show"
	SidebarToggle  Command = "sidebar.toggle"
	SessionNew     Command = "session.new"
	SessionPrev    Command = "session.prev"
	SessionNext    Command = "session.next"
	PaneTerminal   Command = "pane.terminal"
	PaneFiles      Command = "pane.files"
	PaneDiff       Command = "pane.diff"
	PaneKnowledge  Command = "pane.knowledge"
	PaneTasks      Command = "pane.tasks"
	PaneSidechat   Command = "pane.sidechat"
	PaneServices   Command = "pane.services"
	PaneBrowser    Command = "pane.browser"
	PaneToggleArea Command = "pane.toggleArea"
	PaneCloseAll   Command = "pane.closeAll"
	PaneMaximize   Command = "pane.maximize"
	SplitRight     Command = "split.right"
	SplitDown      Command = "split.down"
	SplitClose     Command = "split.close"
	EditorOpen     Command = "editor.open"
	SessionSearch  Command = "session.search"
	ComposerModel  Command = "composer.model"
	ComposerMode   Command = "composer.mode"
	ComposerStash  Command = "composer.stash"
	TerminalNew    Command = "terminal.new"
	NavBack        Command = "nav.back"
	NavForward     Command = "nav.forward"
)

// When is where a shortcut works: anywhere, outside a terminal, or in one.
type When uint8

const (
	Always When = iota
	NotTerminal
	InTerminal
)

// Binding is a shortcut of a command.
type Binding struct {
	Command Command
	// Keys as "mod+k", "ctrl+`", "mod+shift+[": modifiers, then the key.
	Keys  string
	Title string
	// Group is "通用", "会话", "窗格", "输入框" or "终端".
	Group string
	When  When
}

// Bindings are the shortcuts, as the web's BINDINGS. The browser keeps
// Ctrl+N/T/W, Ctrl+Shift+N/T/W and Ctrl+Tab to itself, and on a Mac ⌘⇧[
// and ⌘⇧], which switch its tabs: none is used.
var Bindings = []Binding{
	{PaletteToggle, "mod+k", "命令面板", "通用", NotTerminal},
	{PaletteToggle, "/", "命令面板", "通用", NotTerminal},
	{FilePicker, "mod+p", "跳转到文件", "通用", NotTerminal},
	{SettingsOpen, "mod+,", "设置", "通用", Always},
	{ShortcutsShow, "mod+/", "快捷键", "通用", Always},
	{SidebarToggle, "mod+b", "显示/隐藏侧栏", "通用", NotTerminal},
	{EditorOpen, "mod+o", "在首选编辑器中打开工作区", "通用", NotTerminal},
	{SessionNew, "mod+shift+o", "新会话", "会话", NotTerminal},
	{SessionPrev, "mod+alt+[", "上一个会话", "会话", NotTerminal},
	{SessionNext, "mod+alt+]", "下一个会话", "会话", NotTerminal},
	{SessionSearch, "mod+f", "会话内搜索", "会话", NotTerminal},
	{PaneTerminal, "ctrl+`", "终端窗格", "窗格", Always},
	{PaneFiles, "mod+shift+e", "文件窗格", "窗格", NotTerminal},
	{PaneDiff, "mod+shift+g", "Git 窗格", "窗格", NotTerminal},
	{PaneKnowledge, "mod+alt+k", "项目知识窗格", "窗格", NotTerminal},
	{PaneTasks, "mod+shift+b", "后台任务窗格", "窗格", NotTerminal},
	{PaneSidechat, "mod+shift+k", "侧栏对话窗格", "窗格", NotTerminal},
	{PaneServices, "mod+shift+v", "服务窗格", "窗格", NotTerminal},
	{PaneBrowser, "mod+alt+w", "浏览器窗格", "窗格", NotTerminal},
	{PaneToggleArea, "mod+\\", "显示/收起工作区", "窗格", Always},
	{PaneCloseAll, "mod+alt+b", "关闭所有窗格", "窗格", Always},
	{PaneMaximize, "mod+alt+e", "最大化/还原当前窗格", "窗格", Always},
	{SplitRight, "mod+alt+d", "向右分屏", "窗格", NotTerminal},
	{SplitDown, "mod+alt+shift+d", "向下分屏", "窗格", NotTerminal},
	{SplitClose, "mod+alt+x", "关闭当前面板", "窗格", NotTerminal},
	{FileSave, "mod+s", "保存当前文件", "窗格", NotTerminal},
	{FileSaveAll, "mod+alt+s", "保存全部文件", "窗格", NotTerminal},
	{FileRun, "mod+r", "运行当前文件脚本", "窗格", NotTerminal},
	{ComposerModel, "mod+shift+m", "模型选择器", "输入框", NotTerminal},
	{ComposerMode, "mod+shift+a", "权限模式", "输入框", NotTerminal},
	{ComposerStash, "mod+shift+s", "暂存草稿", "输入框", NotTerminal},
	{TerminalNew, "ctrl+shift+`", "新终端", "终端", Always},
	{NavBack, "alt+arrowleft", "返回上一个编辑位置", "窗格", NotTerminal},
	{NavForward, "alt+arrowright", "前进到下一个编辑位置", "窗格", NotTerminal},
}

// mac is a Mac, where mod is Command: the desktop's, or a browser's there.
var mac = runtime.GOOS == "darwin" || runtime.GOOS == "ios" || macBrowser

// KeysOf is the keys of a command's first shortcut.
func KeysOf(cmd Command) string {
	return Bindings[slices.IndexFunc(Bindings, func(b Binding) bool { return b.Command == cmd })].Keys
}

// TerminalFindKeys finds in a terminal: Ctrl+F is the shell's
// forward-char outside a Mac.
func TerminalFindKeys() string {
	if mac {
		return "mod+f"
	}
	return "ctrl+shift+f"
}

// parse splits keys into their modifiers, mod made ctrl or meta, and the key.
func parse(keys string) (mods []string, key string) {
	parts := strings.Split(keys, "+")
	for _, p := range parts[:len(parts)-1] {
		if p == "mod" {
			p = "ctrl"
			if mac {
				p = "meta"
			}
		}
		mods = append(mods, p)
	}
	return mods, parts[len(parts)-1]
}

// named are the keys that are not a letter or a digit, by the names keys use.
var named = map[string]ui.Key{
	"`": ui.KeyBackquote, "[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, ",": ui.KeyComma, ".": ui.KeyPeriod,
	"/": ui.KeySlash, ";": ui.KeySemicolon, "'": ui.KeyQuote, "\\": ui.KeyBackslash, "-": ui.KeyMinus, "=": ui.KeyEqual,
	"arrowleft": ui.KeyLeft, "arrowright": ui.KeyRight, "arrowup": ui.KeyUp, "arrowdown": ui.KeyDown,
}

// combo is how MyGo names keys: the modifiers held and the key.
func combo(keys string) (ui.Modifiers, ui.Key) {
	mods, key := parse(keys)
	var m ui.Modifiers
	for _, p := range mods {
		switch p {
		case "meta":
			m |= ui.Cmd
		case "ctrl":
			if macBrowser {
				m |= ui.Super
			} else {
				m |= ui.Ctrl
			}
		case "alt":
			m |= ui.Alt
		case "shift":
			m |= ui.Shift
		}
	}
	switch c := key[0]; {
	case len(key) == 1 && c >= 'a' && c <= 'z':
		return m, ui.KeyA + ui.Key(c-'a')
	case len(key) == 1 && c >= '0' && c <= '9':
		return m, ui.Key0 + ui.Key(c-'0')
	}
	return m, named[key]
}

// Match reports whether a key event is the keys' shortcut.
func Match(ev ui.KeyEvent, keys string) bool {
	m, k := combo(keys)
	return ev.Mods == m && ev.Key == k
}

var (
	macSymbols = map[string]string{"mod": "⌘", "ctrl": "⌃", "alt": "⌥", "shift": "⇧", "meta": "⌘"}
	names      = map[string]string{"mod": "Ctrl", "ctrl": "Ctrl", "alt": "Alt", "shift": "Shift", "meta": "Win"}
	keyNames   = map[string]string{"arrowleft": "←", "arrowright": "→", "arrowup": "↑", "arrowdown": "↓", "pageup": "PageUp", "pagedown": "PageDown"}
)

// Caps is the keys as caps: ["⌘", "⇧", "["] on a Mac, ["Ctrl", "Shift", "["]
// elsewhere; a chord, its keys with a space, is the caps of its keys one
// after the other.
func Caps(keys string) []string {
	var out []string
	for _, chord := range strings.Fields(keys) {
		parts := strings.Split(chord, "+")
		key := parts[len(parts)-1]
		symbols := names
		if mac {
			symbols = macSymbols
		}
		for _, p := range parts[:len(parts)-1] {
			out = append(out, symbols[p])
		}
		name, ok := keyNames[key]
		if !ok {
			name = strings.ToUpper(key[:1]) + key[1:]
		}
		out = append(out, name)
	}
	return out
}

// Label is the keys as "⌘⇧[" on a Mac and "Ctrl+Shift+[" elsewhere; the keys
// of a chord are told apart by a space.
func Label(keys string) string {
	chords := strings.Fields(keys)
	for i, chord := range chords {
		if mac {
			chords[i] = strings.Join(Caps(chord), "")
		} else {
			chords[i] = strings.Join(Caps(chord), "+")
		}
	}
	return strings.Join(chords, " ")
}

// editorKeys are left to an editor with the focus: find and replace,
// comment, its chords, go to line and to symbol.
var editorKeys = []string{"mod+f", "mod+h", "mod+alt+f", "mod+/", "mod+k", "ctrl+g", "mod+shift+o"}

// terminalOwns reports whether keys are Control and one key a terminal
// reads as a control character, outside a Mac: ^\ quits, ^/ undoes.
func terminalOwns(keys string) bool {
	mods, key := parse(keys)
	if mac || len(mods) != 1 || mods[0] != "ctrl" || len(key) != 1 {
		return false
	}
	return key[0] >= 'a' && key[0] <= 'z' || key == "\\" || key == "/"
}

// window is a window's handlers and the elements that said they are a
// terminal or an editor.
type window struct {
	c        *ui.Context
	handlers map[Command][]*func()
	// counts are how many handlers each command has, which its shortcuts
	// follow.
	counts             map[Command]*ui.Signal[int]
	terminals, editors []ui.Element
}

// windows are the windows' handlers, by their contexts.
var windows = map[*ui.Context]*window{}

func win() *window {
	c := ui.Current()
	w, ok := windows[c]
	if !ok {
		w = &window{c: c, handlers: map[Command][]*func(){}, counts: map[Command]*ui.Signal[int]{}}
		for _, b := range Bindings {
			// Set as the components that handle it come and go.
			w.counts[b.Command] = ui.NewSignal(0).OwnedWrite()
		}
		windows[c] = w
		screen.OnClose(c, func() { delete(windows, c) })
	}
	return w
}

// Handlers is how many handlers the windows have, of all commands: as many
// as the pages and panes open ask for, whatever the time.
func Handlers() int {
	n := 0
	for _, w := range windows {
		for _, hs := range w.handlers {
			n += len(hs)
		}
	}
	return n
}

// Handle has fn do what cmd's shortcut does for as long as the component
// calling it lasts, before the handlers said earlier: the last one said
// runs. Call it in a Show for a handler that is not always on.
func Handle(cmd Command, fn func()) {
	w := win()
	p := &fn
	w.handlers[cmd] = append(w.handlers[cmd], p)
	w.counts[cmd].Set(len(w.handlers[cmd]))
	ui.OnCleanup(func() {
		w.handlers[cmd] = slices.DeleteFunc(w.handlers[cmd], func(q *func()) bool { return q == p })
		w.counts[cmd].Set(len(w.handlers[cmd]))
	})
}

// Run does what cmd's shortcut does, through its handler said last, if any:
// for the command palette.
func Run(cmd Command) {
	if hs := win().handlers[cmd]; len(hs) > 0 {
		(*hs[len(hs)-1])()
	}
}

// Terminal says that el is a terminal: while the focus is in it, the
// commands of NotTerminal do nothing, those of InTerminal work, and outside
// a Mac Control with a letter, \ or / is the terminal's. Editor says el is
// an editor, which keeps its find, comment and chord keys and the keys that
// type. Both last as long as the component calling them.
func Terminal(el ui.Element) { declare(&win().terminals, el) }

func Editor(el ui.Element) { declare(&win().editors, el) }

func declare(list *[]ui.Element, el ui.Element) {
	*list = append(*list, el)
	ui.OnCleanup(func() { *list = slices.DeleteFunc(*list, func(o ui.Element) bool { return o == el }) })
}

// FocusInTerminal reports whether the focus is in an element that said it
// is a terminal.
func FocusInTerminal() bool { return focusIn(win().terminals) }

func focusIn(els []ui.Element) bool {
	return slices.ContainsFunc(els, func(el ui.Element) bool { return el.FocusWithin() })
}

// takes reports whether b's command runs for its keys where the focus is.
func (w *window) takes(b Binding) bool {
	terminal, editor := focusIn(w.terminals), focusIn(w.editors)
	switch {
	case b.When == InTerminal && !terminal, b.When == NotTerminal && terminal,
		terminal && terminalOwns(b.Keys), editor && slices.Contains(editorKeys, b.Keys),
		// A bare key stays the field's or the editor's.
		!strings.Contains(b.Keys, "+") && (editor || w.c.FocusTakesText()):
		return false
	}
	return true
}

// Dispatch runs the command whose shortcut the key event is, as pressing
// it in the window does where the focus is, and reports whether one ran:
// a control taking every key gives it the keys it does not use itself.
//
//	el.OnKey(func(k ui.KeyEvent) bool { return own(k) || keys.Dispatch(k) })
func Dispatch(ev ui.KeyEvent) bool {
	w := win()
	i := slices.IndexFunc(Bindings, func(b Binding) bool {
		return Match(ev, b.Keys) && w.counts[b.Command].Peek() > 0 && w.takes(b)
	})
	if i < 0 {
		return false
	}
	Run(Bindings[i].Command)
	return true
}

// Root runs the commands on their keys. Call it once in the window's view,
// after the views whose shortcuts of the same keys it goes before, as the
// router's back and forward.
func Root() {
	w := win()
	for _, b := range Bindings {
		mods, key := combo(b.Keys)
		ui.Show(func() bool { return w.counts[b.Command].Get() > 0 }, func() {
			ui.Shortcut(mods, key, func() {
				if w.takes(b) {
					Run(b.Command)
				}
			})
		})
	}
}
