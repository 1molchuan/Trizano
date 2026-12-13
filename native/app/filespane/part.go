package filespane

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Part is the pieces of a files pane that the IDE window lays out itself
// (EditorArea and ExplorerView use FileTree, FileTabs, FileBreadcrumb,
// OpenFile and FileMenuItems on their own): the tree, the open files' tabs,
// the path, the open file, and the menu of what can be done with it. The
// files open in the editor at once, not read only first, and are the
// workspace's, whatever session the pane's props name.
type Part struct{ pn *pane }

// PartHooks are what the parts ask of the window.
type PartHooks struct {
	// ShowInTree shows a folder of the open file's path in the explorer.
	ShowInTree func(path string)
	ShowAgent  func()
	// Session is the session of the agent panel, nil with none, followed as
	// it changes: its agent's edits show on their tabs.
	Session func() *state.Session
	// Scope is the scope of the agent panel's session, followed as it changes.
	Scope func() string
	// OnCursor is told where the caret of the file edited is, and OnEdit that
	// the file was typed in.
	OnCursor func(path string, line, column int)
	OnEdit   func()
	// ShowTerminal shows a terminal a script was started in, in the window's
	// panel.
	ShowTerminal func(name string)
}

// Part makes the state of the parts of a workspace's files, for the window's
// explorer and editor group. p.Place must be panes.Inline().
func (f *Files) Part(p panes.Props, h PartHooks) *Part {
	pn := f.newPane(p)
	pn.ide, pn.showIn, pn.session, pn.showTerminal, pn.at = true, h.ShowInTree, h.Session, h.ShowTerminal, h.Scope
	pn.onCursor, pn.onEdit, pn.showAgent = h.OnCursor, h.OnEdit, h.ShowAgent
	return &Part{pn}
}

// Tree is the workspace's tree, which opens a file read in the tab shown
// (a single click) or pinned (a double click).
func (pt *Part) Tree() { pt.pn.tree() }

// Tabs are the open files' tabs.
func (pt *Part) Tabs() { pt.pn.fileTabs() }

// MarkdownButton switches a Markdown tab between its preview and its source.
func (pt *Part) MarkdownButton() { pt.pn.markdownButton() }

// RunButton runs the scripts that take the open file.
func (pt *Part) RunButton() { pt.pn.runButton() }

// Crumb is the open file's path in the workspace, whose segments show their
// folder in the explorer; External is what stands for it when the file is
// outside the workspace.
func (pt *Part) Crumb()    { pt.pn.breadcrumb() }
func (pt *Part) External() { pt.pn.externalPath() }

// File shows the open file, the editor or its preview.
func (pt *Part) File() {
	ui.DynamicOn(pt.pn.active.Get, func(path string) {
		if path != "" {
			pt.pn.file(path)
		}
	})
}

// Rendered is a Markdown file as the preview shows it rendered.
type Rendered struct {
	Path string
	// Text is the file's text, which a binding reading it follows.
	Text func() string
	// ScrollTo scrolls the preview to the heading of a slug, and reports
	// whether the text has one.
	ScrollTo func(anchor string) bool
}

// Rendered is the file the preview shows rendered, nil with none: in the
// IDE, a Markdown file in its preview mode, which no editor holds.
func (pt *Part) Rendered() *Rendered { return pt.pn.rendered.Get() }

// Save saves the open file.
func (pt *Part) Save() { pt.pn.save(pt.pn.active.Peek()) }

var (
	// The path row's menu button: ms-auto size-5 rounded, muted, bg-accent
	// hovered or open.
	moreButton = s.Of(theme.Ghost, s.Width(20), s.Height(20), s.Padding(0), s.Radius(theme.RadiusSM), s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.TextColor(s.Palette.TextMuted),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

// Menu is the "更多文件操作" button of the path row: what can be done with the
// open file, and wrapping.
func (pt *Part) Menu() {
	pn := pt.pn
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("更多文件操作").Tooltip("更多文件操作").Style(moreButton, s.When(open, menuTriggerOpen)).Children(func() { icon.Of(icon.Ellipsis, 14) })
	mb.Popup(func(p ui.Element) {
		panel(p, 224)
		if active := pn.active.Peek(); active != "" && !settings.IsDocument(active) {
			if pn.external.Peek() {
				pn.externalItems(mb, active)
			} else {
				pn.fileItems(mb, active, false, nil)
			}
			separator(mb)
		}
		switchItem(mb, icon.WrapText, "自动换行", pn.set.CodeWrap.Get, func() { pn.set.CodeWrap.Set(!pn.set.CodeWrap.Peek()) })
	}, ui.Placement{Align: s.End})
}

// Refresh lists the open folders of the workspace and reads the open file
// again; Reveal opens the folders above a path, and the path itself with
// open, and puts the tree's cursor on it; CollapseAll closes every folder.
func (f *Files) Refresh(wsKey string)                 { f.refresh(wsKey) }
func (f *Files) Reveal(wsKey, path string, open bool) { f.reveal(wsKey, path, open) }
func (f *Files) CollapseAll(wsKey string)             { f.collapseAll(wsKey) }

// PickedFolder is the folder a new file goes in: the one the tree's cursor
// is on, or the folder of the file it is on; "" for the workspace's top.
func (f *Files) PickedFolder(wsKey string) string {
	v := f.of(wsKey)
	cursor := v.cursor.Peek()
	if cursor == "" {
		return ""
	}
	if l := v.listing(dirName(cursor)).Peek(); l != nil {
		for _, e := range l.entries {
			if e.GetPath() == cursor && e.GetDirectory() {
				return cursor
			}
		}
	}
	return dirName(cursor)
}

// CloseTabs closes tabs one after the other, asking about those with unsaved
// edits (closeFileTab); CloseAll closes every tab (closeAllFileTabs).
func (pt *Part) CloseTabs(paths []string) { pt.pn.closeTabs(paths) }
func (pt *Part) CloseAll()                { CloseAllTabs(pt.pn.c, pt.pn.ed, pt.pn.ps, pt.pn.wsKey) }

// RunScript runs a script on a file in a terminal of its own, after saving
// the file's unsaved edits.
func (pt *Part) RunScript(sc *nodev1.ProjectScript, path string) { pt.pn.runScript(sc, path) }

// InEditor says the open file shows in the editor, which saving works on.
func (pt *Part) InEditor() bool { return pt.pn.inEditor(pt.pn.active.Get()) }

// ScriptsForFile are the scripts whose extensions match the path.
func ScriptsForFile(list []*nodev1.ProjectScript, path string) []*nodev1.ProjectScript {
	return scriptsForFile(list, path)
}

// Version counts the refreshes of the workspace's files, which follow as
// the tree lists again and the open file is read again (useVersion).
func (f *Files) Version(wsKey string) *ui.Signal[int] { return f.of(wsKey).version }
