package ide

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/session/scripts"
	"github.com/1molchuan/trizano/native/app/settings"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// welcomeCommands are the commands of the welcome page: the ones that need no
// project work (useIdeCommands without a target).
func (w *window) welcomeCommands() []IdeCommand {
	return keys.IdeCommands(keys.IdeContext{
		CodeWrap: w.set.CodeWrap.Peek(), Minimap: w.set.EditorMinimap.Peek(),
		Actions: keys.IdeActions{
			OpenProject: func() { w.picking.Set(true) }, OpenFolder: w.addWorkspace,
			OpenPalette:    func() { keys.Run(keys.PaletteToggle) },
			ToggleCodeWrap: func() { w.set.CodeWrap.Set(!w.set.CodeWrap.Peek()) },
			ToggleMinimap:  func() { w.set.EditorMinimap.Set(!w.set.EditorMinimap.Peek()) },
			OpenShortcuts:  func() { keys.Run(keys.ShortcutsShow) }, OpenSettings: func() { keys.Run(keys.SettingsOpen) },
			// Without a project, these do nothing: their commands are disabled.
			NewFile: func() {}, SaveFile: func() {}, SaveAllFiles: func() {}, CloseTab: func() {}, CloseAllTabs: func() {}, EditorAction: func(string) {},
			ShowView: func(keys.IdeView) {}, ToggleSidebar: func() {}, TogglePanel: func() {}, ToggleAux: func() {},
			ToggleMarkdownPreview: func() {}, NavBack: func() {}, NavForward: func() {}, OpenFilePicker: func() {},
			RunFileScript: func(*nodev1.ProjectScript) {}, RunWorkspaceScript: func(*nodev1.ProjectScript) {}, NewTerminal: func() {}, OpenSettingsJSON: func() {},
			FocusOutline: func() {}, GoToHeading: func() {}, GitFetch: func() {}, GitPull: func() {}, GitPush: func() {}, RestoreDiscarded: func() {}, OpenTrash: func() {},
		},
	})
}

// commandsOf are the commands of the project shown, as its state is now
// (useIdeCommands with a target).
func (b *bench) commandsOf() []IdeCommand {
	return ui.Untrack(b.buildCommands)
}

func (b *bench) buildCommands() []IdeCommand {
	key := b.wsKey
	files := b.ps.Files(key)
	active := files.Active
	h := editor.Active()
	st := h.Status.Peek()
	md, _ := b.ps.MarkdownMode(key, active)
	var fileScripts, wsScripts []*nodev1.ProjectScript
	list := scripts.Of(b.m).Get(b.node, b.wsName).Scripts
	wsScripts = scripts.Whole(list)
	if active != "" && !filespane.IsExternal(active) {
		fileScripts = filespane.ScriptsForFile(list, active)
	}
	cmds := keys.IdeCommands(keys.IdeContext{
		HasWorkspace: true, HasActiveTab: active != "", HasEditor: st != nil && st.WsKey == key && st.Path == active,
		IsMarkdown: icon.IsMarkdown(active), HasOutline: len(b.outline.nodes.Peek()) > 0, OutlineSymbols: b.outline.ofSymbols(), TabCount: len(files.Tabs), CanBack: b.hist.of(key).Peek().CanBack(), CanForward: b.hist.of(key).Peek().CanForward(),
		Sidebar: b.lay.Sidebar.Peek(), Panel: b.lay.Panel.Peek(), Aux: b.lay.Aux.Peek(), CodeWrap: b.set.CodeWrap.Peek(), Minimap: b.set.EditorMinimap.Peek(),
		FileScripts: fileScripts, WorkspaceScripts: wsScripts,
		CanFetch: b.sync.CanFetch(), CanPull: b.sync.CanPull(), CanPush: b.sync.CanPush(),
		Actions: keys.IdeActions{
			NewFile: b.newFile, OpenProject: func() { b.picking.Set(true) }, OpenFolder: b.addWorkspace,
			SaveFile:      func() { b.part.Save() },
			SaveAllFiles:  func() { keys.Run(keys.FileSaveAll) },
			CloseTab:      func() { b.part.CloseTabs([]string{active}) },
			CloseAllTabs:  b.part.CloseAll,
			EditorAction:  h.Trigger,
			OpenPalette:   func() { keys.Run(keys.PaletteToggle) },
			ShowView:      func(v keys.IdeView) { b.lay.Open(layout.IDEView(v)) },
			ToggleSidebar: func() { b.lay.Toggle(b.lay.Sidebar) }, TogglePanel: func() { b.lay.Toggle(b.lay.Panel) }, ToggleAux: func() { b.lay.Toggle(b.lay.Aux) },
			ToggleCodeWrap: func() { b.set.CodeWrap.Set(!b.set.CodeWrap.Peek()) },
			ToggleMinimap:  func() { b.set.EditorMinimap.Set(!b.set.EditorMinimap.Peek()) },
			ToggleMarkdownPreview: func() {
				next := layout.MarkdownSource
				if md == layout.MarkdownSource {
					next = layout.MarkdownRender
				}
				b.ps.SetMarkdownMode(key, active, next)
			},
			NavBack: func() { keys.Run(keys.NavBack) }, NavForward: func() { keys.Run(keys.NavForward) }, OpenFilePicker: func() { keys.Run(keys.FilePicker) },
			RunFileScript: func(sc *nodev1.ProjectScript) {
				b.lay.Panel.Set(true)
				b.part.RunScript(sc, active)
			},
			RunWorkspaceScript: func(sc *nodev1.ProjectScript) {
				b.lay.Panel.Set(true)
				scripts.Of(b.m).Run(b.rpc, b.node, b.wsName, sc, func(t string) { b.ps.SetTerminal(key, t) })
			},
			NewTerminal: func() { keys.Run(keys.TerminalNew) }, OpenShortcuts: func() { keys.Run(keys.ShortcutsShow) }, OpenSettings: func() { keys.Run(keys.SettingsOpen) },
			OpenSettingsJSON: func() { b.ps.ShowFile(key, settings.IDEJSONPath, 0) },
			FocusOutline:     b.outline.focus, GoToHeading: b.outline.goTo,
			GitFetch:         func() { b.sync.Fetch(b.rpc) },
			GitPull:          func() { b.sync.Pull(b.rpc, b.afterPull) },
			GitPush:          func() { b.sync.Push(b.rpc, nil) },
			RestoreDiscarded: func() { b.restoring.Set(true) },
			OpenTrash:        func() { b.files.OpenTrash(b.node, b.wsKey, b.wsName) },
		},
	})
	noEditor := st == nil || st.WsKey != key || st.Path != active
	cmds = append(cmds, b.formatCommands(noEditor)...)
	cmds = append(append(cmds, changeCommands(noEditor, h.Trigger)...), b.languageCommands(noEditor, h.Trigger)...)
	cmds = append(append(cmds, codeActionCommands(noEditor)...), placeCommands(noEditor)...)
	return append(append(cmds, b.snippetCommands(h)...), b.vimCommands()...)
}

// changeCommands are the editor's commands of the lines changed against the
// index, which MyGo's editor has and marks beside the line numbers: to the
// next and the previous change, and to put a change back. Their keys are
// those of the editor's commands in the table.
func changeCommands(noEditor bool, trigger func(id string)) []IdeCommand {
	run := func(id string) func() { return func() { trigger(id) } }
	return []IdeCommand{
		{ID: "go.nextChange", Menu: "go", Group: 3, Title: "下一处改动", Keys: keys.KeysOf("editor.nextHunk"), Keywords: []string{"change", "diff", "git", "改动"}, Disabled: noEditor, Run: run("editor.action.dirtydiff.next")},
		{ID: "go.previousChange", Menu: "go", Group: 3, Title: "上一处改动", Keys: keys.KeysOf("editor.previousHunk"), Keywords: []string{"change", "diff", "git", "改动"}, Disabled: noEditor, Run: run("editor.action.dirtydiff.previous")},
		{ID: "edit.revertChange", Menu: "edit", Group: 3, Title: "还原此处改动", Keys: keys.KeysOf("editor.revertHunk"), Keywords: []string{"revert", "git", "回滚", "撤销改动"}, Disabled: noEditor, Run: run("git.revertChange")},
	}
}
