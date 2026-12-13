// Package settings is this device's preferences, the data layer of the web
// page's lib/settings.ts and lib/prefs.ts: every setting is a signal views
// bind to, and setting one writes it to the store (package store) at once.
//
// The web page keeps all of them as one JSON object under the localStorage key
// "trizano:settings:v1", holding only what differs from the defaults, and so
// does this package, byte for byte what the page writes: keys in the order of
// the table below, no spaces. The page and this client read each other's
// values.
//
// Like the page, a stored value is accepted by its type alone: a known key
// whose JSON is of the type of the default replaces the default, whatever its
// value, and anything else is the default. A number or enum outside the
// documented range is kept as stored. Min, Max and Choices on a Setting are
// the documented ranges, for the controls that set it. The page has no
// migration of older values. What a setting does to the window (font scale,
// theme, chat width) is not done here.
//
// Setting key (web) → field of Settings, in the order they are stored:
//
//	notifications → Notifications          inAppNotifications → InAppNotifications
//	sessionSort → SessionSort              hideChildSessions → HideChildSessions
//	sidebarShowChildren → SidebarShowChildren (ordinary children per parent, zero for all)
//	sidebarGroup → SidebarGroup            sidebarShowTime → SidebarShowTime
//	sidebarShowWorkspace → SidebarShowWorkspace
//	sidebarShowMachine → SidebarShowMachine
//	sidebarShowBranch → SidebarShowBranch  confirmArchive → ConfirmArchive
//	confirmDelete → ConfirmDelete          confirmTerminalClose → ConfirmTerminalClose
//	timeFormat → TimeFormat                chatWidth → ChatWidth
//	uiFontSize → UIFontSize                codeFontSize → CodeFontSize
//	codeFontFamily → CodeFontFamily        codeWrap → CodeWrap
//	sendShortcut → SendShortcut            showReasoning → ShowReasoning
//	expandWorkGroups → ExpandWorkGroups    terminalFontSize → TerminalFontSize
//	terminalFontFamily → TerminalFontFamily
//	terminalCursorStyle → TerminalCursorStyle
//	terminalCursorBlink → TerminalCursorBlink
//	terminalScrollback → TerminalScrollback
//	terminalFollowTitle → TerminalFollowTitle (the web has no such setting:
//	whether a terminal's tab shows the title its program sets)
//	diffLayout → DiffLayout                diffIgnoreWhitespace → DiffIgnoreWhitespace
//	diffWordDiff → DiffWordDiff            diffCollapsed → DiffCollapsed
//	editorTabSize → EditorTabSize          editorInsertSpaces → EditorInsertSpaces
//	editorMinimap → EditorMinimap          editorStickyScroll → EditorStickyScroll
//	editorBlame → EditorBlame (the web has no such setting: the caret line's
//	blame at its end)
//	editorChangeMarks → EditorChangeMarks (nor this one: the marks of the
//	lines changed against the index, beside the line numbers)
//	editorLanguageServices → EditorLanguageServices (nor this one: whether
//	the IDE asks the nodes' language servers about its files)
//	editorSnippets → EditorSnippets (nor this one: whether the completions
//	offer code snippets)
//	editorParameterHints → EditorParameterHints (nor this one: whether the
//	signatures of a call show as one types it)
//	editorInlayHints → EditorInlayHints (nor this one: whether the code shows
//	the names and types its language server tells it leaves unwritten)
//	editorVim → EditorVim (nor this one: whether the IDE's editor takes its
//	keys as Vim's modes do)
//	editorLineNumbers → EditorLineNumbers   editorWhitespace → EditorWhitespace
//	editorCursorShape → EditorCursorShape   editorRuler → EditorRuler
//	editorWrapColumn → EditorWrapColumn     editorScrollPastEnd → EditorScrollPastEnd
//	editorIndentGuides → EditorIndentGuides editorDetectIndent → EditorDetectIndent
//	editorNewFileEOL → EditorNewFileEOL (none of these has a setting in the
//	web: what the IDE's editor shows and how it takes a new file)
//	ideActivityBarLocation → IDEActivityBarLocation
//	ideSideBarLocation → IDESideBarLocation
//	ideStatusBarVisible → IDEStatusBarVisible
//	ideMenuBarVisibility → IDEMenuBarVisibility
//	ideAuxDefaultVisible → IDEAuxDefaultVisible
//	idePanelDefaultVisible → IDEPanelDefaultVisible
//	formatOnSave → FormatOnSave (nor this one: whether saving formats the
//	file first, with the formatter its node has for it)
//	trimOnSave → TrimOnSave, finalNewlineOnSave → FinalNewlineOnSave (nor
//	these: whether saving takes the spaces off the ends of lines, and ends
//	the file with a line break)
//	ideCloseUnsaved → IDECloseUnsaved (the web has no such setting: what
//	closing a tab with unsaved edits does)
//	ideConfirmFileDelete → IDEConfirmFileDelete (nor this one: whether deleting in
//	the file tree asks first)
//	idePreviewImageSide → IDEPreviewImageSide (nor this one: the longest side
//	of an image looked at large)
//	ideMarkdownWidth → IDEMarkdownWidth (nor this one: how wide, in pixels,
//	a file's Markdown preview is, 0 for as wide as the pane)
//	editor → Editor                        editorHosts → EditorHosts
//	keybindings → Keybindings (nor this one: the user's changes to the
//	shortcuts, VS Code's keybindings.json, [{"key","command","when"}])
//
// lib/prefs.ts, which remembers per node what a new session was last started
// with, is in prefs.go: Prefs, SetPrefs, MoveLocalPrefs and Resolve.
//
// Differences from the page, both from what Go cannot hold: a number setting
// is an integer, so a stored 13.5 is the default; and EditorHosts is written
// with its keys sorted, where the page writes them in the order they were
// added.
package settings

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/store"
)

// storageKey is where the page keeps its device settings.
const storageKey = "trizano:settings:v1"

type (
	Notifications       string
	SessionSort         string
	SidebarGroup        string
	TimeFormat          string
	ChatWidth           string
	SendShortcut        string
	CursorStyle         string
	DiffLayout          string
	ActivityBarLocation string
	SideBarLocation     string
	MenuBarVisibility   string
	CloseUnsaved        string
	Editor              string
	// Keybinding is a change of the user's to the shortcuts (package keys), as
	// VS Code's keybindings.json has one: Key, "mod+k" or a chord "mod+k
	// mod+c", is a key of the action Command, in place of its defaults; ""
	// takes the defaults away. When names where the action works, as the
	// table of package keys has it.
	Keybinding struct {
		Key     string `json:"key"`
		Command string `json:"command"`
		When    string `json:"when"`
	}
	// Scrollback is the lines a terminal keeps.
	Scrollback int
	// LineNumbers is how the editor's gutter numbers lines, Whitespace where
	// it shows spaces and tabs, CaretShape the shape of its carets: VS Code's
	// names of them (editor.lineNumbers, editor.renderWhitespace,
	// editor.cursorStyle).
	LineNumbers string
	Whitespace  string
	CaretShape  string
	// LineEnding is "\n" or "\r\n", as VS Code's files.eol has them.
	LineEnding string
	// ImageSide is the longest side, in pixels, an image looked at large is
	// decoded to, which a larger one is shrunk to; 0 is no limit.
	ImageSide int
)

const (
	NotifyOff    Notifications = "off"
	NotifySystem Notifications = "system"
	NotifySound  Notifications = "sound"
	NotifyBoth   Notifications = "both"

	SortActivity SessionSort = "activity"
	SortCreated  SessionSort = "created"
	// SortPrompt keeps agent activity from moving human conversations.
	SortPrompt SessionSort = "prompt"

	GroupMachine   SidebarGroup = "machine"
	GroupWorkspace SidebarGroup = "workspace"
	GroupTime      SidebarGroup = "time"
	GroupStatus    SidebarGroup = "status"

	TimeSystem TimeFormat = "system"
	Time12h    TimeFormat = "12h"
	Time24h    TimeFormat = "24h"

	WidthComfortable ChatWidth = "comfortable"
	WidthWide        ChatWidth = "wide"
	WidthFull        ChatWidth = "full"

	SendOnEnter    SendShortcut = "enter"
	SendOnModEnter SendShortcut = "mod-enter"

	CursorBlock     CursorStyle = "block"
	CursorBar       CursorStyle = "bar"
	CursorUnderline CursorStyle = "underline"

	DiffUnified DiffLayout = "unified"
	DiffSplit   DiffLayout = "split"

	BarTop     ActivityBarLocation = "top"
	BarDefault ActivityBarLocation = "default"
	BarHidden  ActivityBarLocation = "hidden"

	SideLeft  SideBarLocation = "left"
	SideRight SideBarLocation = "right"

	MenuClassic MenuBarVisibility = "classic"
	MenuCompact MenuBarVisibility = "compact"
	MenuHidden  MenuBarVisibility = "hidden"

	CloseAsk     CloseUnsaved = "ask"
	CloseSave    CloseUnsaved = "save"
	CloseDiscard CloseUnsaved = "discard"

	LinesOn       LineNumbers = "on"
	LinesRelative LineNumbers = "relative"
	LinesOff      LineNumbers = "off"

	SpaceSelection Whitespace = "selection"
	SpaceNone      Whitespace = "none"
	SpaceAll       Whitespace = "all"
	SpaceTrailing  Whitespace = "trailing"
	SpaceBoundary  Whitespace = "boundary"

	CaretLine      CaretShape = "line"
	CaretBlock     CaretShape = "block"
	CaretUnderline CaretShape = "underline"

	EndLF   LineEnding = "\n"
	EndCRLF LineEnding = "\r\n"

	EditorVSCode         Editor = "vscode"
	EditorCursor         Editor = "cursor"
	EditorWindsurf       Editor = "windsurf"
	EditorVSCodeInsiders Editor = "vscode-insiders"
	EditorZed            Editor = "zed"
)

// Setting is one device setting. Get binds to it like a signal; Set changes it
// and stores it. A map value is replaced, never edited in place.
type Setting[T any] struct {
	key     string
	def     T
	same    func(a, b T) bool
	sig     *ui.Signal[T]
	owner   *Settings
	Choices []T // the values a control offers, for an enum
	Min     int // the range of a number a control accepts
	Max     int
}

func (s *Setting[T]) Get() T  { return s.sig.Get() }
func (s *Setting[T]) Peek() T { return s.sig.Peek() }

// Set changes the setting and stores it, unless it already is v.
func (s *Setting[T]) Set(v T) {
	if s.same(s.sig.Peek(), v) {
		return
	}
	s.sig.Set(v)
	s.owner.save()
}

// IsDefault reports whether the setting is what the page starts with.
func (s *Setting[T]) IsDefault() bool { return s.same(s.sig.Peek(), s.def) }

// Default is what the setting starts as.
func (s *Setting[T]) Default() T { return s.def }

// pristine is IsDefault, following the setting.
func (s *Setting[T]) pristine() bool { return s.same(s.sig.Get(), s.def) }

func (s *Setting[T]) storeKey() string { return s.key }

// stored is the setting as the page writes it, as JSON.
func (s *Setting[T]) stored() string { return jsonOf(reflect.ValueOf(s.sig.Peek())) }

// apply takes the setting's value from the stored object, or its default where
// the object has none or one of another type.
func (s *Setting[T]) apply(stored map[string]json.RawMessage) { s.sig.Set(s.read(stored)) }

// read is the setting's value in the stored object, or its default where the
// object has none or one of another type.
func (s *Setting[T]) read(stored map[string]json.RawMessage) T {
	// A null is of no type the page accepts.
	if raw, ok := stored[s.key]; ok && string(raw) != "null" {
		var got T
		if json.Unmarshal(raw, &got) == nil {
			return got
		}
	}
	return s.def
}

// entry is a Setting without its type, for what goes over all of them.
type entry interface {
	storeKey() string
	IsDefault() bool
	pristine() bool
	stored() string
	apply(map[string]json.RawMessage)
}

// Settings is the device settings of one window.
type Settings struct {
	st      *store.Store
	entries []entry
	// initial is the stored object as New found it.
	initial map[string]json.RawMessage

	Notifications          *Setting[Notifications]
	InAppNotifications     *Setting[bool]
	SessionSort            *Setting[SessionSort]
	HideChildSessions      *Setting[bool]
	SidebarShowChildren    *Setting[int]
	SidebarGroup           *Setting[SidebarGroup]
	SidebarShowTime        *Setting[bool]
	SidebarShowWorkspace   *Setting[bool]
	SidebarShowMachine     *Setting[bool]
	SidebarShowBranch      *Setting[bool]
	ConfirmArchive         *Setting[bool]
	ConfirmDelete          *Setting[bool]
	ConfirmTerminalClose   *Setting[bool]
	TimeFormat             *Setting[TimeFormat]
	ChatWidth              *Setting[ChatWidth]
	UIFontSize             *Setting[int]
	CodeFontSize           *Setting[int]
	CodeFontFamily         *Setting[string]
	CodeWrap               *Setting[bool]
	SendShortcut           *Setting[SendShortcut]
	ShowReasoning          *Setting[bool]
	ExpandWorkGroups       *Setting[bool]
	TerminalFontSize       *Setting[int]
	TerminalFontFamily     *Setting[string]
	TerminalCursorStyle    *Setting[CursorStyle]
	TerminalCursorBlink    *Setting[bool]
	TerminalScrollback     *Setting[Scrollback]
	TerminalFollowTitle    *Setting[bool]
	DiffLayout             *Setting[DiffLayout]
	DiffIgnoreWhitespace   *Setting[bool]
	DiffWordDiff           *Setting[bool]
	DiffCollapsed          *Setting[bool]
	EditorTabSize          *Setting[int]
	EditorInsertSpaces     *Setting[bool]
	EditorMinimap          *Setting[bool]
	EditorStickyScroll     *Setting[bool]
	EditorBlame            *Setting[bool]
	EditorChangeMarks      *Setting[bool]
	EditorLanguageServices *Setting[bool]
	EditorSnippets         *Setting[bool]
	EditorParameterHints   *Setting[bool]
	EditorInlayHints       *Setting[bool]
	FormatOnSave           *Setting[bool]
	EditorVim              *Setting[bool]
	EditorLineHeight       *Setting[int]
	EditorBracketColors    *Setting[bool]
	EditorLineNumbers      *Setting[LineNumbers]
	EditorWhitespace       *Setting[Whitespace]
	EditorCursorShape      *Setting[CaretShape]
	EditorRuler            *Setting[int]
	EditorWrapColumn       *Setting[int]
	EditorScrollPastEnd    *Setting[bool]
	EditorIndentGuides     *Setting[bool]
	EditorDetectIndent     *Setting[bool]
	EditorNewFileEOL       *Setting[LineEnding]
	TrimOnSave             *Setting[bool]
	FinalNewlineOnSave     *Setting[bool]
	IDEActivityBarLocation *Setting[ActivityBarLocation]
	IDESideBarLocation     *Setting[SideBarLocation]
	IDEStatusBarVisible    *Setting[bool]
	IDEMenuBarVisibility   *Setting[MenuBarVisibility]
	IDEAuxDefaultVisible   *Setting[bool]
	IDEPanelDefaultVisible *Setting[bool]
	IDECloseUnsaved        *Setting[CloseUnsaved]
	IDEConfirmFileDelete   *Setting[bool]
	IDEPreviewImageSide    *Setting[ImageSide]
	IDEMarkdownWidth       *Setting[int]
	// Editor is the editor "open in editor" starts.
	Editor *Setting[Editor]
	// Editors is the set of links this device can open. The desktop checks
	// system associations. Browsers leave the choice to the user.
	Editors *ui.Signal[[]ExternalEditor]
	// EditorHosts maps a node id to the host name this device's ssh config
	// reaches the node by.
	EditorHosts *Setting[map[string]string]
	// Keybindings are the user's changes to the shortcuts, in the order made.
	Keybindings *Setting[[]Keybinding]

	prefs  map[string]*ui.Signal[*NewSessionPrefs]
	ide    []jsonEntry
	extras *ui.Signal[*ideExtras]
}

// declare adds a setting; the order of the calls is the order they are stored in.
func declare[T any](s *Settings, key string, def T, same func(a, b T) bool) *Setting[T] {
	e := &Setting[T]{key: key, def: def, same: same, owner: s}
	// The signal starts at what is stored: a view that makes the settings as
	// it is made writes no signal.
	e.sig = ui.NewSignalFunc(e.read(s.initial), same)
	s.entries = append(s.entries, e)
	return e
}

func add[T comparable](s *Settings, key string, def T, choices ...T) *Setting[T] {
	e := declare(s, key, def, func(a, b T) bool { return a == b })
	e.Choices = choices
	return e
}

func number(s *Settings, key string, def, lo, hi int) *Setting[int] {
	e := add(s, key, def)
	e.Min, e.Max = lo, hi
	return e
}

// New loads the settings from st. Call it while a window's view is made.
func New(st *store.Store) *Settings {
	s := &Settings{st: st, prefs: map[string]*ui.Signal[*NewSessionPrefs]{}}
	s.initial = s.stored()
	s.Notifications = add(s, "notifications", NotifyBoth, NotifyOff, NotifySystem, NotifySound, NotifyBoth)
	s.InAppNotifications = add(s, "inAppNotifications", true)
	s.SessionSort = add(s, "sessionSort", SortActivity, SortActivity, SortCreated, SortPrompt)
	s.HideChildSessions = add(s, "hideChildSessions", false)
	s.SidebarShowChildren = add(s, "sidebarShowChildren", 5, 3, 5, 0)
	s.SidebarGroup = add(s, "sidebarGroup", GroupMachine, GroupMachine, GroupWorkspace, GroupTime, GroupStatus)
	s.SidebarShowTime = add(s, "sidebarShowTime", true)
	s.SidebarShowWorkspace = add(s, "sidebarShowWorkspace", false)
	s.SidebarShowMachine = add(s, "sidebarShowMachine", false)
	s.SidebarShowBranch = add(s, "sidebarShowBranch", false)
	s.ConfirmArchive = add(s, "confirmArchive", false)
	s.ConfirmDelete = add(s, "confirmDelete", true)
	s.ConfirmTerminalClose = add(s, "confirmTerminalClose", true)
	s.TimeFormat = add(s, "timeFormat", TimeSystem, TimeSystem, Time12h, Time24h)
	s.ChatWidth = add(s, "chatWidth", WidthComfortable, WidthComfortable, WidthWide, WidthFull)
	s.UIFontSize = number(s, "uiFontSize", 14, 12, 18)
	s.CodeFontSize = number(s, "codeFontSize", 13, 8, 40)
	s.CodeFontFamily = add(s, "codeFontFamily", "")
	s.CodeWrap = add(s, "codeWrap", false)
	s.SendShortcut = add(s, "sendShortcut", SendOnEnter, SendOnEnter, SendOnModEnter)
	s.ShowReasoning = add(s, "showReasoning", true)
	s.ExpandWorkGroups = add(s, "expandWorkGroups", false)
	s.TerminalFontSize = number(s, "terminalFontSize", 13, 10, 20)
	s.TerminalFontFamily = add(s, "terminalFontFamily", "")
	s.TerminalCursorStyle = add(s, "terminalCursorStyle", CursorBlock, CursorBlock, CursorBar, CursorUnderline)
	s.TerminalCursorBlink = add(s, "terminalCursorBlink", true)
	s.TerminalScrollback = add[Scrollback](s, "terminalScrollback", 5000, 1000, 5000, 10000, 50000)
	// Off: many shells title the terminal with "user@host: dir" at every
	// prompt, which would make the tabs' names jump.
	s.TerminalFollowTitle = add(s, "terminalFollowTitle", false)
	s.DiffLayout = add(s, "diffLayout", DiffUnified, DiffUnified, DiffSplit)
	s.DiffIgnoreWhitespace = add(s, "diffIgnoreWhitespace", false)
	s.DiffWordDiff = add(s, "diffWordDiff", true)
	s.DiffCollapsed = add(s, "diffCollapsed", false)
	// 1 to 16: the widths of Monaco's tabSize a person sets; the web's three
	// choices, 2, 4 and 8, are in it, so a stored one reads as it did.
	s.EditorTabSize = number(s, "editorTabSize", 2, 1, 16)
	s.EditorInsertSpaces = add(s, "editorInsertSpaces", true)
	s.EditorMinimap = add(s, "editorMinimap", false)
	s.EditorStickyScroll = add(s, "editorStickyScroll", true)
	s.EditorBlame = add(s, "editorBlame", true)
	s.EditorChangeMarks = add(s, "editorChangeMarks", true)
	s.EditorLanguageServices = add(s, "editorLanguageServices", true)
	s.EditorSnippets = add(s, "editorSnippets", true)
	s.EditorParameterHints = add(s, "editorParameterHints", true)
	// Off: the hints change how the code looks.
	s.EditorInlayHints = add(s, "editorInlayHints", false)
	// Off: saving writes what the person typed, as it always did.
	s.FormatOnSave = add(s, "formatOnSave", false)
	s.TrimOnSave = add(s, "trimOnSave", false)
	s.FinalNewlineOnSave = add(s, "finalNewlineOnSave", false)
	// Off: the editor keeps the keys it has always had.
	s.EditorVim = add(s, "editorVim", false)
	// The editor as it has always been: numbered lines, spaces shown in the
	// selection, bar carets, no ruler, wrapping at the window, no scrolling
	// past the last line, indentation guides, indentation read from the file,
	// new files ended with LF.
	s.EditorLineHeight = number(s, "editorLineHeight", 0, 0, 100)
	s.EditorBracketColors = add(s, "editorBracketColors", true)
	s.EditorLineNumbers = add(s, "editorLineNumbers", LinesOn, LinesOn, LinesRelative, LinesOff)
	s.EditorWhitespace = add(s, "editorWhitespace", SpaceSelection, SpaceSelection, SpaceNone, SpaceAll, SpaceTrailing, SpaceBoundary)
	s.EditorCursorShape = add(s, "editorCursorShape", CaretLine, CaretLine, CaretBlock, CaretUnderline)
	// 400 columns is wider than any window shows; 0 is none.
	s.EditorRuler = number(s, "editorRuler", 0, 0, 400)
	s.EditorWrapColumn = number(s, "editorWrapColumn", 0, 0, 400)
	s.EditorScrollPastEnd = add(s, "editorScrollPastEnd", false)
	s.EditorIndentGuides = add(s, "editorIndentGuides", true)
	s.EditorDetectIndent = add(s, "editorDetectIndent", true)
	s.EditorNewFileEOL = add(s, "editorNewFileEOL", EndLF, EndLF, EndCRLF)
	s.IDEActivityBarLocation = add(s, "ideActivityBarLocation", BarTop, BarTop, BarDefault, BarHidden)
	s.IDESideBarLocation = add(s, "ideSideBarLocation", SideLeft, SideLeft, SideRight)
	s.IDEStatusBarVisible = add(s, "ideStatusBarVisible", true)
	s.IDEMenuBarVisibility = add(s, "ideMenuBarVisibility", MenuClassic, MenuClassic, MenuCompact, MenuHidden)
	s.IDEAuxDefaultVisible = add(s, "ideAuxDefaultVisible", true)
	s.IDEPanelDefaultVisible = add(s, "idePanelDefaultVisible", false)
	s.IDECloseUnsaved = add(s, "ideCloseUnsaved", CloseAsk, CloseAsk, CloseSave, CloseDiscard)
	s.IDEConfirmFileDelete = add(s, "ideConfirmFileDelete", true)
	// 4096 holds a 12-megapixel photo whole and costs 64 MB decoded; 8192 holds a
	// 50-megapixel one (256 MB); 2048 is for a machine short of memory.
	s.IDEPreviewImageSide = add[ImageSide](s, "idePreviewImageSide", 4096, 2048, 4096, 8192, 0)
	// 720 is the width a preview has always had; 4000 is wider than a window
	// shows. 0 is the pane's own width.
	s.IDEMarkdownWidth = number(s, "ideMarkdownWidth", 720, 0, 4000)
	s.Editor = add(s, "editor", EditorVSCode)
	s.Editors = ui.NewSignalFunc(EditorLinks, nil)
	s.EditorHosts = declare(s, "editorHosts", map[string]string{}, maps.Equal)
	s.Keybindings = declare(s, "keybindings", []Keybinding(nil), slices.Equal)
	s.ide = s.ideEntries()
	s.extras = ui.NewSignal(s.loadExtras())

	c := ui.Current()
	s.st.Local.Watch(func(key string) {
		if key == ideExtraKey || key == "" {
			c.Post(func() { s.extras.Set(s.loadExtras()) })
		}
		if key == storageKey || key == "" {
			c.Post(s.load)
		}
	})
	return s
}

var (
	windowsMu sync.Mutex
	windows   = map[*ui.Context]*Settings{}
)

// Use returns the settings of the window whose view is being made, loading
// them from the device's store the first time, and dropped as the window
// closes.
func Use() *Settings {
	windowsMu.Lock()
	defer windowsMu.Unlock()
	c := ui.Current()
	if _, ok := windows[c]; !ok {
		windows[c] = New(store.Use())
		screen.OnClose(c, func() { windowsMu.Lock(); delete(windows, c); windowsMu.Unlock() })
	}
	return windows[c]
}

// load takes every setting from the store, the stored object being what the
// page writes: anything else is the defaults.
func (s *Settings) load() {
	stored := s.stored()
	for _, e := range s.entries {
		e.apply(stored)
	}
}

// stored is the object the store holds, nil where it holds none or what is
// no object.
func (s *Settings) stored() map[string]json.RawMessage {
	var stored map[string]json.RawMessage
	if raw, ok := s.st.Local.Get(storageKey); ok && json.Unmarshal([]byte(raw), &stored) != nil {
		return nil
	}
	return stored
}

// save stores what differs from the defaults, as the page does.
func (s *Settings) save() {
	var b strings.Builder
	for _, e := range s.entries {
		if e.IsDefault() {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(quote(e.storeKey()) + ":" + e.stored())
	}
	if b.Len() == 0 {
		s.st.Local.Remove(storageKey)
		return
	}
	s.st.Local.Set(storageKey, "{"+b.String()+"}")
}

// Pristine reports whether every setting is its default, following them.
func (s *Settings) Pristine() bool {
	s.extras.Get()
	if _, ok := s.st.Local.Get(ideExtraKey); ok {
		return false
	}
	for _, e := range s.entries {
		if !e.pristine() {
			return false
		}
	}
	return true
}

// Reset puts every setting back to its default.
func (s *Settings) Reset() {
	s.saveExtras("", &ideExtras{colors: CodeColors{Scheme: "default"}})
	for _, e := range s.entries {
		e.apply(nil)
	}
	s.save()
}

// jsonOf writes a value as JavaScript's JSON.stringify does.
func jsonOf(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Int:
		return strconv.FormatInt(v.Int(), 10)
	case reflect.String:
		return quote(v.String())
	case reflect.Map:
		keys := v.MapKeys()
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = quote(k.String()) + ":" + jsonOf(v.MapIndex(k))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case reflect.Slice:
		parts := make([]string, v.Len())
		for i := range parts {
			parts[i] = jsonOf(v.Index(i))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case reflect.Struct:
		parts := make([]string, v.NumField())
		for i := range parts {
			parts[i] = quote(v.Type().Field(i).Tag.Get("json")) + ":" + jsonOf(v.Field(i))
		}
		return "{" + strings.Join(parts, ",") + "}"
	}
	panic("unsupported setting type " + v.Type().String())
}

// quote writes a string as JSON.stringify does: only the quote, the backslash
// and the control characters are escaped.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\b':
			b.WriteString(`\b`)
		case r == '\f':
			b.WriteString(`\f`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20:
			b.WriteString(`\u00` + strconv.FormatInt(int64(r)+0x100, 16)[1:])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
