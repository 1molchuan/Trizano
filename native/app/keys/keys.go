// Package keys is the window's keyboard shortcuts in one table, the web
// client's web/src/lib/keybindings.ts: views say what a command does while
// they last (Handle), and Root, in the window's view, runs the command whose
// keys are pressed through the handler said last.
//
// The table (table.go) is every action keys do: the window's shortcuts and
// what a view matches itself (Bindings), and the commands of MyGo's editor
// (editorcommands.go), with the user's changes to their keys
// (settings.Keybindings) laid over the defaults. Menus, the command palette,
// tooltips, the settings and the keys pressed all read the table in use
// (KeysOf, Matches, Current).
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
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/settings"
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
	TerminalPrev   Command = "terminal.prev"
	TerminalNext   Command = "terminal.next"
	NavBack        Command = "nav.back"
	NavForward     Command = "nav.forward"
	EditorQuote    Command = "editor.quote"
	FormatDocument Command = "edit.format"
	// The language service's, which the IDE handles.
	ProblemNext     Command = "go.nextProblem"
	ProblemPrevious Command = "go.previousProblem"
	LanguageRestart Command = "view.restartLanguageServer"
	// The editor's Vim mode, which the IDE handles.
	VimToggle Command = "editor.vimToggle"
	// The code actions of the file's server, which the IDE handles.
	EditorQuickFix        Command = "editor.quickFix"
	EditorOrganizeImports Command = "editor.organizeImports"
	EditorFixAll          Command = "editor.fixAll"
	// The indentation of the editor's file, which the editor handles.
	ConvertIndentToSpaces Command = "edit.convertIndentToSpaces"
	ConvertIndentToTabs   Command = "edit.convertIndentToTabs"
	// The size of the window's content, the appearance's font size, which the
	// window handles (Root).
	ZoomIn    Command = "view.zoomIn"
	ZoomOut   Command = "view.zoomOut"
	ZoomReset Command = "view.zoomReset"
	// Renaming, the places of a symbol, the parameter hints and formatting
	// the selection, by the file's server, which the IDE handles.
	EditorRename         Command = "editor.rename"
	GoReferences         Command = "go.references"
	GoImplementations    Command = "go.implementations"
	GoTypeDefinition     Command = "go.typeDefinition"
	EditorParameterHints Command = "editor.parameterHints"
	FormatSelection      Command = "edit.formatSelection"

	// The language service's inlay hints, and its symbols of the workspace.
	InlayHintsToggle  Command = "editor.toggleInlayHints"
	GoWorkspaceSymbol Command = "go.workspaceSymbol"

	// PDF viewer navigation, search, and zoom commands.
	PDFFind       Command = "pdf.find"
	PDFPageDown   Command = "pdf.pageDown"
	PDFPageUp     Command = "pdf.pageUp"
	PDFScrollDown Command = "pdf.scrollDown"
	PDFScrollUp   Command = "pdf.scrollUp"
	PDFHome       Command = "pdf.home"
	PDFEnd        Command = "pdf.end"
	PDFZoomIn     Command = "pdf.zoomIn"
	PDFZoomOut    Command = "pdf.zoomOut"
	PDFZoomFit    Command = "pdf.zoomFit"
)

// When is where a shortcut works: anywhere, outside a terminal, in one, in an
// editor, or in a PDF viewer.
type When uint8

const (
	Always When = iota
	NotTerminal
	InTerminal
	InEditor
	InPDF
)

// whenNames name where a shortcut works in the user's changes to the table
// (settings.Keybinding.When), as VS Code's keybindings.json does.
var whenNames = map[When]string{Always: "", NotTerminal: "!terminalFocus", InTerminal: "terminalFocus", InEditor: "editorTextFocus", InPDF: "pdfFocus"}

// Binding is a default key of a command of the window's, or of one a view
// matches itself (When InEditor: the editor's own).
type Binding struct {
	Command Command
	// Keys as "mod+k", "ctrl+`", "mod+shift+[": modifiers, then the key.
	Keys  string
	Title string
	// Group is the group the settings list the command in.
	Group string
	When  When
}

// Bindings are the shortcuts, as the web's BINDINGS, one row a key: a
// command of the window's is one row here, of keys "" when it has none by
// default, and a Handle where a view does it. The browser keeps Ctrl+N/T/W, Ctrl+Shift+N/T/W and Ctrl+Tab to
// itself, and on a Mac ⌘⇧[ and ⌘⇧], which switch its tabs: none is used.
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
	{TerminalPrev, "mod+shift+[", "上一个终端", "终端", InTerminal},
	{TerminalNext, "mod+shift+]", "下一个终端", "终端", InTerminal},
	{NavBack, "alt+arrowleft", "返回上一个编辑位置", "窗格", NotTerminal},
	{NavForward, "alt+arrowright", "前进到下一个编辑位置", "窗格", NotTerminal},
	{EditorQuote, "mod+l", "将选区添加到对话", "编辑", InEditor},
	{FormatDocument, "shift+alt+f", "格式化文档", "编辑", InEditor},
	{ProblemNext, "f8", "下一个问题", "转到", InEditor},
	{ProblemPrevious, "shift+f8", "上一个问题", "转到", InEditor},
	{LanguageRestart, "", "重启语言服务器", "查看", NotTerminal},
	{VimToggle, "", "切换 Vim 模式", "编辑", NotTerminal},
	{EditorQuickFix, "mod+.", "快速修复…", "编辑", InEditor},
	{EditorOrganizeImports, "shift+alt+o", "整理 import", "编辑", InEditor},
	{EditorFixAll, "", "修复全部可自动修复的问题", "编辑", InEditor},
	{ConvertIndentToSpaces, "", "将缩进转换为空格", "编辑", NotTerminal},
	{ConvertIndentToTabs, "", "将缩进转换为制表符", "编辑", NotTerminal},
	{ZoomIn, zoomInKeys, "放大界面", "通用", Always},
	{ZoomOut, zoomOutKeys, "缩小界面", "通用", Always},
	{ZoomReset, zoomResetKeys, "重置界面缩放", "通用", Always},
	{EditorRename, "f2", "重命名符号", "编辑", InEditor},
	{GoReferences, "shift+f12", "转到引用", "转到", InEditor},
	{GoImplementations, "mod+f12", "转到实现", "转到", InEditor},
	{GoTypeDefinition, "", "转到类型定义", "转到", InEditor},
	{EditorParameterHints, "mod+shift+space", "触发参数提示", "编辑", InEditor},
	{FormatSelection, "", "格式化选区", "编辑", InEditor},
	{InlayHintsToggle, "", "切换内联提示", "查看", NotTerminal},
	{GoWorkspaceSymbol, workspaceSymbolKeys, "转到工作区中的符号…", "转到", NotTerminal},
	{PDFFind, "mod+f", "在 PDF 中查找", "PDF", InPDF},
	{PDFPageDown, "pagedown", "PDF 下一页", "PDF", InPDF},
	{PDFPageUp, "pageup", "PDF 上一页", "PDF", InPDF},
	{PDFScrollDown, "space", "PDF 向下翻屏", "PDF", InPDF},
	{PDFScrollUp, "shift+space", "PDF 向上翻屏", "PDF", InPDF},
	{PDFHome, "home", "PDF 第一页", "PDF", InPDF},
	{PDFEnd, "end", "PDF 最后一页", "PDF", InPDF},
	{PDFZoomIn, zoomInKeys, "放大 PDF", "PDF", InPDF},
	{PDFZoomIn, zoomInShiftKeys, "放大 PDF", "PDF", InPDF},
	{PDFZoomOut, zoomOutKeys, "缩小 PDF", "PDF", InPDF},
	{PDFZoomFit, zoomResetKeys, "PDF 适合宽度", "PDF", InPDF},
}

// mac is a Mac, where mod is Command: the desktop's, or a browser's there.
var mac = runtime.GOOS == "darwin" || runtime.GOOS == "ios" || macBrowser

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

// named are the keys that are not a letter, a digit or a function key, by
// the names keys use.
var named = map[string]ui.Key{
	"`": ui.KeyBackquote, "[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, ",": ui.KeyComma, ".": ui.KeyPeriod,
	"/": ui.KeySlash, ";": ui.KeySemicolon, "'": ui.KeyQuote, "\\": ui.KeyBackslash, "-": ui.KeyMinus, "=": ui.KeyEqual,
	"arrowleft": ui.KeyLeft, "arrowright": ui.KeyRight, "arrowup": ui.KeyUp, "arrowdown": ui.KeyDown,
	"home": ui.KeyHome, "end": ui.KeyEnd, "pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown, "enter": ui.KeyEnter, "escape": ui.KeyEscape,
	"tab": ui.KeyTab, "space": ui.KeySpace, "backspace": ui.KeyBackspace, "delete": ui.KeyDelete, "insert": ui.KeyInsert,
}

// keyOf is the key of a name keys use, KeyUnknown for none.
func keyOf(name string) ui.Key {
	switch c := name[0]; {
	case len(name) == 1 && c >= 'a' && c <= 'z':
		return ui.KeyA + ui.Key(c-'a')
	case len(name) == 1 && c >= '0' && c <= '9':
		return ui.Key0 + ui.Key(c-'0')
	case c == 'f' && len(name) > 1:
		if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 12 {
			return ui.KeyF1 + ui.Key(n-1)
		}
	}
	return named[name]
}

// keyName is the name keys use of a key, "" for a key they have none for.
func keyName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('a' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return "f" + strconv.Itoa(int(key-ui.KeyF1)+1)
	}
	for name, k := range named {
		if k == key {
			return name
		}
	}
	return ""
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
	return m, keyOf(key)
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

// editorKeeps reports whether an editor with the focus keeps keys from the
// window: they are one of editorKeys, or keys that type.
func editorKeeps(keys string) bool {
	return typed(keys) || slices.ContainsFunc(editorKeys, func(e string) bool { return canon(e) == canon(keys) })
}

// pdfKeys are left to a PDF viewer with the focus so its own find and zoom
// shortcuts take precedence over window-level bindings.
var pdfKeys = []string{"mod+f", "mod+=", "mod+shift+=", "mod+-", "mod+0"}

func pdfKeeps(keys string) bool {
	return slices.ContainsFunc(pdfKeys, func(p string) bool { return canon(p) == canon(keys) })
}

// typed reports whether keys are a key that types, alone or with Shift,
// which stays the field's or the editor's.
func typed(keys string) bool {
	mods, key := parse(keys)
	return len(key) == 1 && !strings.Contains(keys, " ") && (len(mods) == 0 || len(mods) == 1 && mods[0] == "shift")
}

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
	sideFocus *ui.Signal[string]
	c         *ui.Context
	handlers  map[Command][]*func()
	// counts are how many handlers each command has, which its shortcuts
	// follow.
	counts                   map[Command]*ui.Signal[int]
	terminals, editors, pdfs []ui.Element
}

// windows are the windows' handlers, by their contexts.
var windows = map[*ui.Context]*window{}

func win() *window {
	c := ui.Current()
	w, ok := windows[c]
	if !ok {
		w = &window{sideFocus: ui.NewSignal("").OwnedWrite(), c: c, handlers: map[Command][]*func(){}, counts: map[Command]*ui.Signal[int]{}}
		for _, b := range Bindings {
			// Set as the components that handle it come and go.
			w.counts[b.Command] = ui.NewSignal(0).OwnedWrite()
		}
		windows[c] = w
		screen.OnClose(c, func() { delete(windows, c) })
	}
	return w
}

// SideFocus selects the chat that owns shortcuts inside a split leaf.
// A retained, hidden side tab must never receive approvals or stop commands.
func SideFocus() *ui.Signal[string] { return win().sideFocus }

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

// PDF says that el is a PDF viewer, which handles InPDF shortcuts when focused.
func PDF(el ui.Element) { declare(&win().pdfs, el) }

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

// takes reports whether k's command runs for its keys where the focus is.
func (w *window) takes(k *Key) bool {
	switch {
	case focusIn(w.terminals):
		return k.works(inTerminal)
	case focusIn(w.editors):
		return k.works(inEditor)
	case focusIn(w.pdfs):
		if w.c.FocusTakesText() && !strings.Contains(k.Keys, "mod+") && !strings.Contains(k.Keys, "ctrl+") && !strings.Contains(k.Keys, "alt+") {
			return false
		}
		return k.works(inPDF)
	}
	return k.works(elsewhere) && !(typed(k.Keys) && w.c.FocusTakesText())
}

// Dispatch runs the command whose shortcut the key event is, as pressing
// it in the window does where the focus is, and reports whether one ran:
// a control taking every key gives it the keys it does not use itself.
//
//	el.OnKey(func(k ui.KeyEvent) bool { return own(k) || keys.Dispatch(k) })
func Dispatch(ev ui.KeyEvent) bool {
	w := win()
	i := slices.IndexFunc(Current().window, func(k *Key) bool {
		return Match(ev, k.Keys) && w.counts[k.Action.ID].Peek() > 0 && w.takes(k)
	})
	if i < 0 {
		return false
	}
	Run(Current().window[i].Action.ID)
	return true
}

// Root runs the commands on their keys, as the table in use has them, and
// keeps the table following the user's changes. Call it once in the
// window's view, after the views whose shortcuts of the same keys it goes
// before, as the router's back and forward.
func Root() {
	w := win()
	set := settings.Use()
	Handle(ZoomIn, func() { zoom(set, 1) })
	Handle(ZoomOut, func() { zoom(set, -1) })
	Handle(ZoomReset, func() { set.UIFontSize.Set(set.UIFontSize.Default()) })
	ui.WatchFunc(set.Keybindings.Get, func(user, _ []settings.Keybinding) { use(user) }, slices.Equal)
	ui.DynamicOn(Current, func(t *Table) {
		for _, k := range t.window {
			mods, key := combo(k.Keys)
			ui.Show(func() bool { return w.counts[k.Action.ID].Get() > 0 }, func() {
				ui.Shortcut(mods, key, func() {
					if w.takes(k) {
						Run(k.Action.ID)
					}
				})
			})
		}
	})
}

// zoom changes the appearance's font size, which zooms the window, by steps
// of its own, and stops at its ends.
func zoom(set *settings.Settings, steps int) {
	size := set.UIFontSize
	size.Set(min(max(size.Peek()+steps, size.Min), size.Max))
}
