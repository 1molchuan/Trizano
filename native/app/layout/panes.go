package layout

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/store"
)

// settingsScheme begins the path of a document the device keeps, as the IDE
// window's settings file (web/src/lib/ideSettings.ts) and the user's snippets.
const settingsScheme = "trizano-settings://"

// Mode is how the pane area places the panes now, which decides what is on
// screen: beside the chat in columns, floating over it, or as a phone's sheet.
type Mode string

const (
	ModeColumns Mode = "columns"
	ModeOverlay Mode = "overlay"
	ModeSheet   Mode = "sheet"
)

// View is, for one session and this window only, what the panes show of what
// is open: the pane last asked for, which is the one a narrow screen shows, and
// whether they were sent away (the work rail's toggle, a click on the chat,
// Esc, Back), still open but off screen.
type View struct {
	Latest Kind
	Away   bool
	// Launcher is the transient "new tab" launcher shown in the right panel,
	// never stored.
	Launcher bool
	// Asked is the pane asked for until it takes the keyboard; one mounted again
	// (another layout, a session come back to) leaves it be.
	Asked Kind
	Mode  Mode
	// Float is the room at the bottom that the composer floating over the
	// maximized Git pane takes, 0 while it does not float; the views of the
	// pane leave it at the end of what they scroll (--composer-float).
	Float float32
}

var noView = View{Mode: ModeColumns}

// GitTab is a view of the Git pane.
type GitTab string

const (
	GitChanges   GitTab = "changes"
	GitWorktrees GitTab = "worktrees"
	GitGraph     GitTab = "graph"
)

// GitView is what a session's Git pane shows. Worktree nil is the session's
// own work tree, "" the workspace's.
type GitView struct {
	Tab      GitTab
	Worktree *string
}

// MarkdownMode is how a Markdown file is shown.
type MarkdownMode string

const (
	MarkdownRender MarkdownMode = "render"
	MarkdownSource MarkdownMode = "source"
)

// TerminalCommandMode is what a command asked of a terminal does.
type TerminalCommandMode string

const (
	CommandRun    TerminalCommandMode = "run"
	CommandInsert TerminalCommandMode = "insert"
)

// PendingCommand is a command a terminal is asked to take. Nonce changes with
// each ask, so the same command asked again is seen.
type PendingCommand struct {
	Command string
	Mode    TerminalCommandMode
	Nonce   int
}

// DiffJump is the file, and the line of it, the diff pane is asked to show,
// until it takes it. Line is 0 for the top of the file.
type DiffJump struct {
	Path  string
	Line  int
	Nonce int
}

// TimelineJump is the item a pane asked the conversation to scroll to, until
// the conversation takes it.
type TimelineJump struct {
	ItemID string
	Nonce  int
}

// ideWindow is what the IDE window shows: the workspace whose files, terminal
// commands and diff jumps go to it instead of a session's panes, and the scope
// of the agent panel's session, whose following picks made there pause.
type ideWindow struct{ wsKey, scope string }

// Panes are the side panes of each session: which are open, as tabs of which
// column, which tab each column shows and how wide it is, plus what each pane
// shows per workspace. A pane opens as a tab of the column last used, with the
// whole height to itself; a second column beside it is there only when asked
// for. What is stored lets another session, or the next run, find the panes as
// left.
//
// Scope is a session's key, "<node id>/<session resource name>"; wsKey is
// that of a workspace, from WsKey. Readers bind to the one entry they read.
type Panes struct {
	st         *store.Store
	save       debounce
	now        func() int64
	closeModel func(wsKey, path string)
	ide        *ideWindow

	layouts        *table[layoutEntry]
	lastLayout     *ui.Signal[PaneLayout]
	followAgent    *table[bool]
	files          *table[FilesState]
	terminals      *table[string]
	browserTabs    *table[string]
	terminalShells *table[string]
	diffScope      *table[DiffScope]
	diffBase       *table[string]
	tasksClearedAt *table[int64]

	// What follows lasts as long as the window.
	views           *table[View]
	sideSessions    *table[string]
	gitViews        *table[GitView]
	markdownModes   *table[MarkdownMode]
	fileEditing     *table[bool]
	diffJumps       *table[DiffJump]
	pendingCommands *table[PendingCommand]
	timelineJumps   *table[TimelineJump]
}

// NewPanes makes the panes of the device's store, as they were left or none.
// closeModel is told of an editor buffer whose file no tab holds any more, for
// the editor to let go of.
func NewPanes(st *store.Store, after After, closeModel func(wsKey, path string)) *Panes {
	p := &Panes{st: st, now: func() int64 { return time.Now().UnixMilli() }, closeModel: closeModel}
	p.save = debounce{after: after, save: p.store}
	changed := p.save.change
	p.layouts = newTable[layoutEntry](changed)
	p.followAgent = newTable[bool](changed)
	p.files = newTable[FilesState](changed)
	p.terminals = newTable[string](changed)
	p.browserTabs = newTable[string](changed)
	p.terminalShells = newTable[string](changed)
	p.diffScope = newTable[DiffScope](changed)
	p.diffBase = newTable[string](changed)
	p.tasksClearedAt = newTable[int64](changed)
	idle := func() {}
	p.views = newTable[View](idle)
	p.sideSessions = newTable[string](idle)
	p.gitViews = newTable[GitView](idle)
	p.markdownModes = newTable[MarkdownMode](idle)
	p.fileEditing = newTable[bool](idle)
	p.diffJumps = newTable[DiffJump](idle)
	p.pendingCommands = newTable[PendingCommand](idle)
	p.timelineJumps = newTable[TimelineJump](idle)

	var s panesState
	if text, ok := st.Local.Get(PanesStorageKey); ok {
		if raw, ok := decode(text); ok {
			s, _ = panesOf(raw)
		}
	}
	p.lastLayout = ui.NewSignalFunc(s.lastLayout, nil)
	for k, v := range s.layouts {
		p.layouts.put(k, v)
	}
	for k, v := range s.followAgent {
		p.followAgent.put(k, v)
	}
	for k, v := range s.files {
		p.files.put(k, v)
	}
	for k, v := range s.terminals {
		p.terminals.put(k, v)
	}
	for k, v := range s.browserTabs {
		p.browserTabs.put(k, v)
	}
	for k, v := range s.terminalShells {
		p.terminalShells.put(k, v)
	}
	for k, v := range s.diffScope {
		p.diffScope.put(k, v)
	}
	for k, v := range s.diffBase {
		p.diffBase.put(k, v)
	}
	for k, v := range s.tasksClearedAt {
		p.tasksClearedAt.put(k, v)
	}
	return p
}

var (
	panesMu sync.Mutex
	panes   = map[*ui.Context]*Panes{}
)

// UsePanes returns the panes of the window whose view is being made; the first
// call of a window makes them, with its closeModel, and they are dropped as
// the window closes.
func UsePanes(closeModel func(wsKey, path string)) *Panes {
	panesMu.Lock()
	defer panesMu.Unlock()
	c := ui.Current()
	if _, ok := panes[c]; !ok {
		panes[c] = NewPanes(store.Use(), afterOf(), closeModel)
		onPageHide(panes[c].Flush)
		screen.OnClose(c, func() { panesMu.Lock(); delete(panes, c); panesMu.Unlock() })
	}
	return panes[c]
}

// store writes the panes under the page's key.
func (p *Panes) store() {
	s := panesState{
		layouts:        map[string]layoutEntry{},
		lastLayout:     p.lastLayout.Peek(),
		followAgent:    map[string]bool{},
		files:          map[string]FilesState{},
		terminals:      map[string]string{},
		browserTabs:    map[string]string{},
		terminalShells: map[string]string{},
		diffScope:      map[string]DiffScope{},
		diffBase:       map[string]string{},
		tasksClearedAt: map[string]int64{},
	}
	fill(p.layouts, s.layouts)
	fill(p.followAgent, s.followAgent)
	fill(p.files, s.files)
	fill(p.terminals, s.terminals)
	fill(p.browserTabs, s.browserTabs)
	fill(p.terminalShells, s.terminalShells)
	fill(p.diffScope, s.diffScope)
	fill(p.diffBase, s.diffBase)
	fill(p.tasksClearedAt, s.tasksClearedAt)
	p.st.Local.Set(PanesStorageKey, s.jsonOf())
}

// fill copies the entries of t into dst.
func fill[V any](t *table[V], dst map[string]V) {
	for _, k := range t.keys() {
		dst[k], _ = t.peek(k)
	}
}

// Flush stores what a change within the last moment has not stored yet, for
// the page going away.
func (p *Panes) Flush() { p.save.Flush() }

// WsKey is a workspace's key in the files, terminals and diff scopes;
// workspaceName is the resource name.
func WsKey(nodeID, workspaceName string) string { return nodeID + "/" + workspaceName }

// ---- Reading. These bind to what they read.

// Layout is the panes of the scope: the layout left for it, or the one last
// used by any session.
func (p *Panes) Layout(scope string) PaneLayout {
	if e, ok := p.layouts.get(scope); ok {
		return e.PaneLayout
	}
	return p.lastLayout.Get()
}

func (p *Panes) layoutOf(scope string) PaneLayout {
	if e, ok := p.layouts.peek(scope); ok {
		return e.PaneLayout
	}
	return p.lastLayout.Peek()
}

// FollowAgent is whether the IDE window's editor follows the files the agent of
// the scope changes, once the user has opted in.
func (p *Panes) FollowAgent(scope string) bool {
	on, _ := p.followAgent.get(scope)
	return on
}

func (p *Panes) followsAgent(scope string) bool {
	on, _ := p.followAgent.peek(scope)
	return on
}

// Files is the files pane state of the workspace.
func (p *Panes) Files(wsKey string) FilesState {
	if f, ok := p.files.get(wsKey); ok {
		return f
	}
	return DefaultFiles
}

func (p *Panes) filesOf(wsKey string) FilesState {
	if f, ok := p.files.peek(wsKey); ok {
		return f
	}
	return DefaultFiles
}

// Terminal is the workspace's terminal shown, "" with none.
func (p *Panes) Terminal(wsKey string) string { s, _ := p.terminals.get(wsKey); return s }

// BrowserTab is the node's browser tab shown, "" with none.
func (p *Panes) BrowserTab(nodeID string) string { s, _ := p.browserTabs.get(nodeID); return s }

// TerminalShell is the shell id last chosen for new terminals of the node, ""
// with none.
func (p *Panes) TerminalShell(nodeID string) string { s, _ := p.terminalShells.get(nodeID); return s }

// DiffScope is what the workspace's diff pane compares.
func (p *Panes) DiffScope(wsKey string) DiffScope {
	if s, ok := p.diffScope.get(wsKey); ok {
		return s
	}
	return DiffAll
}

// DiffBase is the ref the "branch" diff scope compares with, "" when unset: the
// default base ref of the worktree list then.
func (p *Panes) DiffBase(gitKey string) string { s, _ := p.diffBase.get(gitKey); return s }

// TasksClearedAt is when finished tasks of the scope were cleared, in ms on the
// node's clock; 0 when never.
func (p *Panes) TasksClearedAt(scope string) int64 { n, _ := p.tasksClearedAt.get(scope); return n }

// View is what the scope's panes show now.
func (p *Panes) View(scope string) View {
	if v, ok := p.views.get(scope); ok {
		return v
	}
	return noView
}

func (p *Panes) viewOf(scope string) View {
	if v, ok := p.views.peek(scope); ok {
		return v
	}
	return noView
}

// HasView reports whether the panes of the scope were asked anything in this
// window yet.
func (p *Panes) HasView(scope string) bool { _, ok := p.views.get(scope); return ok }

// GitView is what the scope's Git pane shows, for this window only: a work tree
// picked in another session's pane says nothing here.
func (p *Panes) GitView(scope string) GitView {
	if v, ok := p.gitViews.get(scope); ok {
		return v
	}
	return GitView{Tab: GitChanges}
}

// MarkdownMode is how the file is shown, for this window only; ok is false for
// the default, the rendered preview.
func (p *Panes) MarkdownMode(wsKey, path string) (MarkdownMode, bool) {
	return p.markdownModes.get(pathKey(wsKey, path))
}

// FileEditMode reports whether the file is switched to the editor in the
// session files pane, for this window only.
func (p *Panes) FileEditMode(wsKey, path string) bool {
	on, _ := p.fileEditing.get(pathKey(wsKey, path))
	return on
}

// DiffJump is what the workspace's diff pane is asked to show.
func (p *Panes) DiffJump(wsKey string) (DiffJump, bool) { return p.diffJumps.get(wsKey) }

// PendingCommand is the command the workspace's terminal is asked to take.
func (p *Panes) PendingCommand(wsKey string) (PendingCommand, bool) {
	return p.pendingCommands.get(wsKey)
}

// TimelineJump is what the scope's conversation is asked to scroll to.
func (p *Panes) TimelineJump(scope string) (TimelineJump, bool) { return p.timelineJumps.get(scope) }

// pathKey is the key of a file of a workspace; NUL is in no path.
func pathKey(wsKey, path string) string { return wsKey + "\x00" + path }

// track binds the caller to what IsShown and CurrentPane read.
func (p *Panes) track(scope string) {
	p.Layout(scope)
	p.View(scope)
}

// CurrentPane is the pane a narrow screen shows: the one last asked for while
// it is open, else the newest placed; "" with none open.
func (p *Panes) CurrentPane(scope string) Kind {
	p.track(scope)
	return p.currentPane(scope)
}

func (p *Panes) currentPane(scope string) Kind {
	layout := p.layoutOf(scope)
	if latest := p.viewOf(scope).Latest; latest != "" && IsOpen(layout, latest) {
		return latest
	}
	return LatestPane(layout)
}

// IsShown reports whether kind is on screen: open and not away, the tab its
// column shows, neither under another pane that is maximized nor in the column
// a floating one leaves out, and on a phone the one the sheet shows.
func (p *Panes) IsShown(scope string, kind Kind) bool {
	p.track(scope)
	return p.isShown(scope, kind)
}

func (p *Panes) isShown(scope string, kind Kind) bool {
	layout, view := p.layoutOf(scope), p.viewOf(scope)
	if !IsOpen(layout, kind) || view.Away {
		return false
	}
	if view.Mode == ModeSheet {
		return p.currentPane(scope) == kind
	}
	if layout.Maximized != "" {
		return !view.Launcher && layout.Maximized == kind
	}
	at := ColumnOf(layout, kind)
	if view.Launcher && at == layout.LastColumn {
		return false
	}
	return layout.Columns[at].Active == kind && (view.Mode == ModeColumns || at == layout.LastColumn)
}

// ---- Changing.

func (p *Panes) setView(scope string, change func(*View)) {
	v := p.viewOf(scope)
	change(&v)
	p.views.set(scope, v)
}

// SetFloat tells the panes how much room the composer floating over them
// takes at the bottom, 0 when it stops floating.
func (p *Panes) SetFloat(scope string, room float32) {
	p.setView(scope, func(v *View) { v.Float = room })
}

// SetMode tells the panes how the pane area places them now.
func (p *Panes) SetMode(scope string, mode Mode) {
	p.setView(scope, func(v *View) { v.Mode = mode })
}

// trimmed drops the layouts beyond the maxLayouts touched last.
func (p *Panes) trimmed() {
	scopes := p.layouts.keys()
	if len(scopes) <= maxLayouts {
		return
	}
	touched := func(s string) int64 { e, _ := p.layouts.peek(s); return e.Touched }
	sort.SliceStable(scopes, func(i, j int) bool { return touched(scopes[i]) > touched(scopes[j]) })
	for _, s := range scopes[maxLayouts:] {
		p.layouts.drop(s)
	}
}

func (p *Panes) setLayout(scope string, change func(PaneLayout) PaneLayout) {
	next := change(p.layoutOf(scope))
	p.layouts.set(scope, layoutEntry{next, p.now()})
	p.trimmed()
	// A new session opens with these panes, but beside its chat, not over it.
	last := next
	last.Maximized = ""
	if !sameLayout(p.lastLayout.Peek(), last) {
		p.lastLayout.Set(last)
		p.save.change()
	}
}

func sameLayout(a, b PaneLayout) bool {
	return a.Maximized == b.Maximized && a.LastColumn == b.LastColumn && slices.EqualFunc(a.Columns, b.Columns, func(x, y Column) bool {
		return x.ID == y.ID && x.Active == y.Active && x.Width == y.Width && slices.Equal(x.Panes, y.Panes)
	})
}

// setFilesOf changes the workspace's files state, starting from the default
// when it has none. change must not change the slices it is given.
func (p *Panes) setFilesOf(wsKey string, change func(*FilesState)) {
	f := p.filesOf(wsKey)
	change(&f)
	p.files.set(wsKey, f)
}

// pausedFollow pauses following the agent in the IDE window when it shows
// wsKey and a pick there switched files.
func (p *Panes) pausedFollow(wsKey string, switched bool) {
	if switched && p.ide != nil && p.ide.wsKey == wsKey && p.ide.scope != "" {
		p.followAgent.set(p.ide.scope, false)
	}
}

// inIDE reports whether the IDE window shows the workspace of wsKey.
func (p *Panes) inIDE(wsKey string) bool { return p.ide != nil && p.ide.wsKey == wsKey }

// Toggle closes a pane on screen; one open but off it is brought into view
// instead.
func (p *Panes) Toggle(scope string, kind Kind) {
	if p.isShown(scope, kind) {
		p.Close(scope, kind)
	} else {
		p.Open(scope, kind)
	}
}

// Open places kind and shows it: a maximized column showing it instead stays
// maximized, another one is restored.
func (p *Panes) Open(scope string, kind Kind) {
	p.setLayout(scope, func(l PaneLayout) PaneLayout {
		next := Placed(l, kind)
		sameColumn := next.Maximized != "" && ColumnOf(next, next.Maximized) == ColumnOf(next, kind)
		next.Maximized = ""
		if sameColumn {
			next.Maximized = kind
		}
		return next
	})
	p.setView(scope, func(v *View) { v.Latest, v.Away, v.Launcher, v.Asked = kind, false, false, kind })
}

// OpenLauncher opens the transient "new tab" launcher in the right panel.
func (p *Panes) OpenLauncher(scope string) {
	p.setView(scope, func(v *View) { v.Launcher, v.Away = true, false })
}

// CloseLauncher closes the launcher without altering open pane tabs.
func (p *Panes) CloseLauncher(scope string) {
	p.setView(scope, func(v *View) { v.Launcher = false })
}

// Focused tells that the pane asked for has taken the keyboard.
func (p *Panes) Focused(scope string) {
	p.setView(scope, func(v *View) { v.Asked = "" })
}

// Close closes the pane.
func (p *Panes) Close(scope string, kind Kind) {
	p.setLayout(scope, func(l PaneLayout) PaneLayout { return Removed(l, kind) })
}

// SetAway sends the panes away, or brings them back. Sending them away also
// restores a maximized one and closes the launcher.
func (p *Panes) SetAway(scope string, away bool) {
	p.setView(scope, func(v *View) {
		v.Away = away
		if away {
			v.Launcher = false
		}
	})
	if away && p.layoutOf(scope).Maximized != "" {
		p.Maximize(scope, "")
	}
}

// Reveal brings the panes back with the one a narrow screen shows in front;
// with none open, opens the files pane, or the launcher beside the chat.
func (p *Panes) Reveal(scope string) {
	switch {
	case len(p.layoutOf(scope).Columns) > 0:
		current := p.currentPane(scope)
		if current == "" {
			current = Files
		}
		p.Open(scope, current)
	case p.viewOf(scope).Mode == ModeSheet:
		p.Open(scope, Files)
	default:
		p.OpenLauncher(scope)
	}
}

// ToggleArea is the right panel's toggle: collapses the visible panel as is,
// restores parked panes, or opens the launcher when empty.
func (p *Panes) ToggleArea(scope string) {
	hasColumns, view := len(p.layoutOf(scope).Columns) > 0, p.viewOf(scope)
	switch {
	case (hasColumns || view.Launcher) && !view.Away:
		p.SetAway(scope, true)
	case hasColumns:
		p.SetAway(scope, false)
	default:
		p.OpenLauncher(scope)
	}
}

// CloseAll closes every pane.
func (p *Panes) CloseAll(scope string) {
	p.setLayout(scope, func(PaneLayout) PaneLayout { return EmptyLayout })
	p.setView(scope, func(v *View) { v.Launcher = false })
}

// Maximize maximizes kind's column showing kind, or with "" restores it.
func (p *Panes) Maximize(scope string, kind Kind) {
	p.setLayout(scope, func(l PaneLayout) PaneLayout {
		if kind == "" {
			l.Maximized = ""
			return l
		}
		l = Placed(l, kind)
		l.Maximized = kind
		return l
	})
}

// ToggleMaximized maximizes the pane opened last, bringing the panes back if
// they were away, or restores the maximized one.
func (p *Panes) ToggleMaximized(scope string) {
	kind := p.currentPane(scope)
	if p.layoutOf(scope).Maximized != "" {
		p.Maximize(scope, "")
		return
	}
	if kind == "" {
		return
	}
	p.Open(scope, kind)
	p.Maximize(scope, kind)
}

// MoveToOtherColumn moves kind into a column of its own beside the one it
// shares, or into the other column.
func (p *Panes) MoveToOtherColumn(scope string, kind Kind) {
	p.setLayout(scope, func(l PaneLayout) PaneLayout { return Moved(l, kind) })
}

// ResizeColumns keeps the columns' widths after a drag, one per column.
func (p *Panes) ResizeColumns(scope string, widths []float64) {
	p.setLayout(scope, func(l PaneLayout) PaneLayout {
		columns := slices.Clone(l.Columns)
		for j := range columns {
			columns[j].Width = widths[j]
		}
		l.Columns = columns
		return l
	})
}

// SetFollowAgent pauses or resumes following the agent in the IDE window.
func (p *Panes) SetFollowAgent(scope string, on bool) {
	if p.followsAgent(scope) != on {
		p.followAgent.set(scope, on)
	}
}

// FollowFile shows a file the agent of the scope changed in the IDE window's
// editor, unless following it is paused.
func (p *Panes) FollowFile(scope, wsKey, path string) {
	if !p.followsAgent(scope) {
		return
	}
	if isMarkdown(path) {
		p.SetMarkdownMode(wsKey, path, MarkdownSource)
	}
	p.setFilesOf(wsKey, func(f *FilesState) {
		f.Tabs = withTab(f.Tabs, path)
		f.Reviewing = false
		f.Active = path
		if f.Preview == path {
			f.Preview = ""
		}
		f.Line, f.Quote = 0, nil
		f.HunkNonce++
	})
}

// withTab is the tabs with path, added at the end if it is not among them.
func withTab(tabs []string, path string) []string {
	if slices.Contains(tabs, path) {
		return tabs
	}
	return append(slices.Clone(tabs), path)
}

// PreviewFile opens path in the workspace's single preview tab (italic),
// replacing any previous unpinned preview tab.
func (p *Panes) PreviewFile(wsKey, path string) {
	f := p.filesOf(wsKey)
	switched := f.Active != "" && f.Active != path
	existing := slices.Contains(f.Tabs, path)
	replaceAt := -1
	if !existing && f.Preview != "" {
		replaceAt = slices.Index(f.Tabs, f.Preview)
	}
	replaced := ""
	switch {
	case existing:
	case replaceAt != -1:
		replaced = f.Preview
		f.Tabs = slices.Clone(f.Tabs)
		f.Tabs[replaceAt] = path
		f.Preview = path
	default:
		f.Tabs = append(slices.Clone(f.Tabs), path)
		f.Preview = path
	}
	f.Active, f.Reviewing = path, false
	f.Line, f.Quote = 0, nil
	f.HunkNonce++
	p.files.set(wsKey, f)
	p.pausedFollow(wsKey, switched)
	if replaced == "" {
		return
	}
	p.dropMarkdownModes(wsKey, replaced)
	// The device's documents are one buffer for every workspace.
	open := slices.Contains(p.filesOf(wsKey).Tabs, replaced)
	if strings.HasPrefix(replaced, settingsScheme) {
		open = false
		for _, k := range p.files.keys() {
			if other, _ := p.files.peek(k); slices.Contains(other.Tabs, replaced) {
				open = true
			}
		}
	}
	if !open {
		p.closeModel(wsKey, replaced)
	}
}

// PinFile pins the preview tab if it currently holds path.
func (p *Panes) PinFile(wsKey, path string) {
	if f, ok := p.files.peek(wsKey); ok && f.Preview == path {
		f.Preview = ""
		p.files.set(wsKey, f)
	}
}

// SelectFile switches to an open tab by hand, which in the IDE window pauses
// following the agent.
func (p *Panes) SelectFile(wsKey, path string) {
	f := p.filesOf(wsKey)
	switched := f.Active != path
	f.Active, f.Line, f.Quote = path, 0, nil
	f.Reviewing = false
	p.files.set(wsKey, f)
	p.pausedFollow(wsKey, switched)
}

// OpenFile opens a file, at line (0 for none), in the files pane of the scope,
// or in the IDE window's editor while that shows the workspace.
func (p *Panes) OpenFile(scope, wsKey, path string, line int) {
	p.openFile(scope, wsKey, path, line, nil)
}

// OpenQuote reveals a captured range in the file or its read-only preview.
func (p *Panes) OpenQuote(scope, wsKey, path string, a *annotations.Annotation) {
	p.openFile(scope, wsKey, path, a.Location.StartLine, a)
}

func (p *Panes) openFile(scope, wsKey, path string, line int, a *annotations.Annotation) {
	if !p.inIDE(wsKey) {
		p.Open(scope, Files)
	}
	p.show(wsKey, path, line, 0, 0, a)
}

// ShowFile makes path the workspace's file shown, at line (0 for none); in the
// IDE window, showing another than the one shown pauses following the agent.
func (p *Panes) ShowFile(wsKey, path string, line int) { p.show(wsKey, path, line, 0, 0, nil) }

// ShowReviewFile opens the IDE review without changing the source buffer.
func (p *Panes) ShowReviewFile(wsKey, path string) {
	if path == "" || !p.inIDE(wsKey) {
		return
	}
	p.SetFollowAgent(p.ide.scope, false)
	p.setFilesOf(wsKey, func(f *FilesState) {
		f.Tabs = withTab(f.Tabs, path)
		f.Active, f.Reviewing = path, true
		f.Line, f.Quote = 0, nil
		f.HunkNonce++
	})
}

// ShowMatch is ShowFile at line with the text from byte column col to end of
// it selected.
func (p *Panes) ShowMatch(wsKey, path string, line, col, end int) {
	p.show(wsKey, path, line, col, end, nil)
}

func (p *Panes) show(wsKey, path string, line, col, end int, a *annotations.Annotation) {
	if line != 0 && isMarkdown(path) {
		p.SetMarkdownMode(wsKey, path, MarkdownSource)
	}
	f := p.filesOf(wsKey)
	switched := f.Active != "" && f.Active != path
	f.Tabs = withTab(f.Tabs, path)
	f.Active = path
	if f.Preview == path {
		f.Preview = ""
	}
	f.Line, f.Col, f.EndCol, f.Quote = line, col, end, a
	f.Reviewing = false
	if line != 0 {
		f.LineNonce++
	} else {
		f.HunkNonce++
	}
	p.files.set(wsKey, f)
	p.pausedFollow(wsKey, switched)
}

// ShowIDE tells that the IDE window shows the workspace of wsKey, and the
// session of scope in its agent panel, until the returned function is called.
func (p *Panes) ShowIDE(wsKey, scope string) (leave func()) {
	p.ide = &ideWindow{wsKey, scope}
	return func() { p.ide = nil }
}

// IDEWorkspace is the resolved resource of the current workbench, empty
// while the route is loading or has no editor.
func (p *Panes) IDEWorkspace() string {
	if p.ide == nil {
		return ""
	}
	_, name, _ := strings.Cut(p.ide.wsKey, "/")
	return name
}

// SessionWorkspace directs actions in the IDE's agent panel to its checkout.
func (p *Panes) SessionWorkspace(scope, project string) string {
	if p.ide != nil && p.ide.scope == scope {
		return p.IDEWorkspace()
	}
	return project
}

// IsIDE reports whether the IDE window currently shows the workspace of wsKey.
func (p *Panes) IsIDE(wsKey string) bool { return p.inIDE(wsKey) }

// CloseFiles closes the tabs of paths.
func (p *Panes) CloseFiles(wsKey string, paths []string) {
	for _, path := range paths {
		p.dropMarkdownModes(wsKey, path)
		p.fileEditing.drop(pathKey(wsKey, path))
	}
	p.setFilesOf(wsKey, func(f *FilesState) {
		dropped := func(t string) bool { return slices.Contains(paths, t) }
		tabs := slices.DeleteFunc(slices.Clone(f.Tabs), dropped)
		active := f.Active
		if active != "" && dropped(active) {
			f.Reviewing = false
			// The tab after the one closed, else the last.
			after := f.Tabs[slices.Index(f.Tabs, active)+1:]
			active = ""
			if i := slices.IndexFunc(after, func(t string) bool { return !dropped(t) }); i != -1 {
				active = after[i]
			} else if len(tabs) > 0 {
				active = tabs[len(tabs)-1]
			}
		}
		if dropped(f.Preview) {
			f.Preview = ""
		}
		if active != f.Active {
			f.Line, f.Quote = 0, nil
		}
		f.Tabs, f.Active = tabs, active
	})
}

// CloseFile closes the tab of path.
func (p *Panes) CloseFile(wsKey, path string) { p.CloseFiles(wsKey, []string{path}) }

// SetFiles changes the workspace's files state.
func (p *Panes) SetFiles(wsKey string, change func(*FilesState)) { p.setFilesOf(wsKey, change) }

func (p *Panes) dropMarkdownModes(wsKey, path string) { p.markdownModes.drop(pathKey(wsKey, path)) }

// SetMarkdownMode shows the file rendered or as source, for this window only.
func (p *Panes) SetMarkdownMode(wsKey, path string, mode MarkdownMode) {
	p.markdownModes.set(pathKey(wsKey, path), mode)
	if f, ok := p.files.peek(wsKey); ok && mode == MarkdownRender && f.Active == path && f.Line != 0 {
		f.Line, f.Quote = 0, nil
		p.files.set(wsKey, f)
	}
}

// SetFileEditMode switches the file to the editor, or back, in the session
// files pane, for this window only.
func (p *Panes) SetFileEditMode(wsKey, path string, editing bool) {
	if !editing {
		p.fileEditing.drop(pathKey(wsKey, path))
		return
	}
	p.fileEditing.set(pathKey(wsKey, path), true)
	p.PinFile(wsKey, path)
	if isMarkdown(path) {
		p.SetMarkdownMode(wsKey, path, MarkdownSource)
	}
}

// OpenTerminal opens the terminal pane of the scope on the named terminal of
// the workspace.
func (p *Panes) OpenTerminal(scope, wsKey, name string) {
	p.Open(scope, Terminal)
	p.SetTerminal(wsKey, name)
}

// SetTerminal shows the named terminal in the workspace, "" for none.
func (p *Panes) SetTerminal(wsKey, name string) { p.terminals.set(wsKey, name) }

// OpenBrowserTab opens the browser pane of the scope on the named tab of the
// node.
func (p *Panes) OpenBrowserTab(scope, nodeID, name string) {
	p.Open(scope, Browser)
	p.SetBrowserTab(nodeID, name)
}

// SetBrowserTab shows the named browser tab on the node, "" for none.
func (p *Panes) SetBrowserTab(nodeID, name string) { p.browserTabs.set(nodeID, name) }

// SetTerminalShell remembers the shell chosen for new terminals of the node.
func (p *Panes) SetTerminalShell(nodeID, shell string) { p.terminalShells.set(nodeID, shell) }

func (p *Panes) SetDiffScope(wsKey string, scope DiffScope) { p.diffScope.set(wsKey, scope) }

func (p *Panes) SetDiffBase(gitKey, ref string) { p.diffBase.set(gitKey, ref) }

// ShowGit switches the Git pane of the scope to the tab, and to another work
// tree when worktree is given.
func (p *Panes) ShowGit(scope string, tab GitTab, worktree *string) {
	if cur, ok := p.gitViews.peek(scope); ok && worktree == nil {
		worktree = cur.Worktree
	}
	p.gitViews.set(scope, GitView{tab, worktree})
}

// ClearCompletedTasks hides the finished tasks that ended at or before
// through, a time in ms on the node's clock.
func (p *Panes) ClearCompletedTasks(scope string, through int64) {
	p.tasksClearedAt.set(scope, through)
}

// RunTerminalCommand runs or inserts the command in the workspace's terminal:
// in the terminal pane of the scope, or the IDE window's panel while it shows
// the workspace.
func (p *Panes) RunTerminalCommand(scope, wsKey, command string, mode TerminalCommandMode) {
	if !p.inIDE(wsKey) {
		p.Open(scope, Terminal)
	}
	prev, _ := p.pendingCommands.peek(wsKey)
	p.pendingCommands.set(wsKey, PendingCommand{command, mode, prev.Nonce + 1})
}

// ConsumeTerminalCommand tells that the terminal took its command.
func (p *Panes) ConsumeTerminalCommand(wsKey string) { p.pendingCommands.drop(wsKey) }

// SideSession is the resource name bound to the side tab in this window.
func (p *Panes) SideSession(scope string) string {
	if name, ok := p.sideSessions.get(scope); ok {
		return name
	}
	name, _ := p.st.Session.Get("trizano:sidechat:" + scope)
	return name
}

func (p *Panes) BindSide(scope, name string) {
	key := "trizano:sidechat:" + scope
	if name == "" {
		p.st.Session.Remove(key)
	} else {
		p.st.Session.Set(key, name)
	}
	p.sideSessions.set(scope, name)
}

// ShowInTimeline asks the conversation of the scope to scroll to the item,
// unfolding the turn or work group it is in.
func (p *Panes) ShowInTimeline(scope, itemID string) {
	prev, _ := p.timelineJumps.peek(scope)
	p.timelineJumps.set(scope, TimelineJump{itemID, prev.Nonce + 1})
}

// ConsumeTimelineJump tells that the conversation took its jump.
func (p *Panes) ConsumeTimelineJump(scope string) { p.timelineJumps.drop(scope) }

// ShowChanges opens the diff pane of the scope on the session's changes (a
// turn's "查看改动"); in the IDE window, its source control, which a jump to
// no file asks for.
func (p *Panes) ShowChanges(scope, wsKey string) {
	p.SetDiffScope(wsKey, "session")
	if !p.inIDE(wsKey) {
		p.Open(scope, Diff)
		return
	}
	prev, _ := p.diffJumps.peek(wsKey)
	p.diffJumps.set(wsKey, DiffJump{Nonce: prev.Nonce + 1})
}

// ShowDiffLine opens the diff pane of the scope at the line of path, a path as
// the pane shows it; in the IDE window, its source control.
func (p *Panes) ShowDiffLine(scope, wsKey, path string, line int) {
	if !p.inIDE(wsKey) {
		p.Open(scope, Diff)
	}
	prev, _ := p.diffJumps.peek(wsKey)
	p.diffJumps.set(wsKey, DiffJump{path, line, prev.Nonce + 1})
}

// ShowDiffFile opens the diff pane of the scope at the top of path: as the
// pane shows it, or as a tool wrote it (absolute or relative); in the IDE
// window, its source control.
func (p *Panes) ShowDiffFile(scope, wsKey, path string) { p.ShowDiffLine(scope, wsKey, path, 0) }

// ConsumeDiffJump tells that the diff pane took its jump.
func (p *Panes) ConsumeDiffJump(wsKey string) { p.diffJumps.drop(wsKey) }

// isMarkdown reports whether the path is a Markdown file, as
// web/src/lib/fileIcon.ts decides it: by the extension of its name, after a
// dot that is not its first character.
func isMarkdown(path string) bool {
	name := strings.ToLower(path[strings.LastIndex(path, "/")+1:])
	dot := strings.LastIndex(name, ".")
	return dot > 0 && slices.Contains([]string{"md", "markdown", "mdx"}, name[dot+1:])
}
