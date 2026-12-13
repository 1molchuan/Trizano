package keys

import (
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// calls records what the commands asked of the IDE.
type calls struct {
	editor          []string
	file, workspace []*nodev1.ProjectScript
}

func context(c *calls) IdeContext {
	nop := func() {}
	return IdeContext{
		HasWorkspace: true, HasActiveTab: true, HasEditor: true, TabCount: 2, CanBack: true, Sidebar: true, Aux: true,
		Actions: IdeActions{
			NewFile: nop, OpenProject: nop, OpenFolder: nop, SaveFile: nop, SaveAllFiles: nop, CloseTab: nop, CloseAllTabs: nop,
			EditorAction: func(id string) { c.editor = append(c.editor, id) }, OpenPalette: nop, ShowView: func(IdeView) {},
			ToggleSidebar: nop, TogglePanel: nop, ToggleAux: nop, ToggleCodeWrap: nop, ToggleMinimap: nop, ToggleMarkdownPreview: nop,
			NavBack: nop, NavForward: nop, OpenFilePicker: nop,
			RunFileScript:      func(s *nodev1.ProjectScript) { c.file = append(c.file, s) },
			RunWorkspaceScript: func(s *nodev1.ProjectScript) { c.workspace = append(c.workspace, s) },
			NewTerminal:        nop, OpenShortcuts: nop, OpenSettings: nop, OpenSettingsJSON: nop,
		},
	}
}

func byID(cmds []IdeCommand) map[string]IdeCommand {
	m := map[string]IdeCommand{}
	for _, c := range cmds {
		m[c.ID] = c
	}
	return m
}

func TestIdeCommandsCoverEveryMenuWithRealCommandsOnly(t *testing.T) {
	py := &nodev1.ProjectScript{Id: "repo:run-py", Name: "运行 Python", Command: "python3 ${file}", Extensions: []string{".py"}, Source: nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY}
	test := &nodev1.ProjectScript{Id: "repo:test", Name: "跑测试", Command: "go test ./...", Icon: nodev1.ScriptIcon_SCRIPT_ICON_TEST, Source: nodev1.ScriptSource_SCRIPT_SOURCE_REPOSITORY}
	var c calls
	ctx := context(&c)
	ctx.FileScripts, ctx.WorkspaceScripts = []*nodev1.ProjectScript{py}, []*nodev1.ProjectScript{test}
	cmds := IdeCommands(ctx)
	for _, m := range IdeMenus {
		if !slices.ContainsFunc(cmds, func(c IdeCommand) bool { return c.Menu == m.ID }) {
			t.Errorf("menu %s is empty", m.ID)
		}
	}
	if slices.ContainsFunc(cmds, func(c IdeCommand) bool { return c.Title == "自动保存" }) {
		t.Error("auto-save is listed")
	}
	all := byID(cmds)
	if runFile := all["run.file"]; runFile.Disabled {
		t.Error("run.file is disabled")
	} else {
		runFile.Run()
	}
	runWs := all["run.script:repo:test"]
	if runWs.Badge != "仓库" {
		t.Errorf("badge %q", runWs.Badge)
	}
	runWs.Run()
	all["edit.find"].Run()
	if !slices.Equal(c.file, []*nodev1.ProjectScript{py}) || !slices.Equal(c.workspace, []*nodev1.ProjectScript{test}) || !slices.Equal(c.editor, []string{"actions.find"}) {
		t.Errorf("calls %+v", c)
	}
}

func TestIdeCommandsOnTheWelcomePageKeepOnlyTheGlobalOnes(t *testing.T) {
	ctx := context(&calls{})
	ctx.HasWorkspace, ctx.HasActiveTab, ctx.HasEditor, ctx.TabCount, ctx.CanBack = false, false, false, 0, false
	all := byID(IdeCommands(ctx))
	for _, id := range []string{"file.openProject", "help.settings", "view.wordWrap"} {
		if all[id].Disabled {
			t.Errorf("%s is disabled", id)
		}
	}
	for _, id := range []string{"file.new", "file.save", "edit.undo", "go.file", "terminal.new"} {
		if !all[id].Disabled {
			t.Errorf("%s is enabled", id)
		}
	}
}

func TestEditorCommandsAreInTheMenusWithTheKeysOfMyGosTable(t *testing.T) {
	all := byID(IdeCommands(context(&calls{})))
	for _, c := range []struct {
		id, menu, sub, keys string
	}{
		{"editor.toggleComment", "edit", "", "mod+/"},
		{"editor.moveLinesDown", "edit", "行操作", "alt+arrowdown"},
		{"editor.uppercase", "edit", "转换", ""},
		{"editor.selectAllMatches", "selection", "", "mod+shift+l"},
		{"editor.foldAll", "view", "折叠", "mod+k mod+0"},
		{"editor.moveToBracket", "go", "", "mod+shift+\\"},
	} {
		cmd, ok := all[c.id]
		if !ok || cmd.Menu != IdeMenu(c.menu) || cmd.Sub != c.sub || cmd.Disabled || cmd.Title == "" {
			t.Errorf("%s: %+v", c.id, cmd)
		}
		// The keys of MyGo's table on a PC are Control's; on a Mac, Zed's.
		if !mac && cmd.Keys != c.keys {
			t.Errorf("%s: keys %q, want %q", c.id, cmd.Keys, c.keys)
		}
	}
}

// windowTakes says the window's shortcuts, or the editor's own, take the keys
// from MyGo's editor while it has the focus.
func windowTakes(keys string) bool {
	return slices.ContainsFunc(Current().window, func(k *Key) bool { return canon(k.Keys) == canon(keys) && k.works(inEditor) })
}

func TestEditorCommandsWhoseKeysTheWindowTakesShowNone(t *testing.T) {
	all := byID(IdeCommands(context(&calls{})))
	// Select line is the chat's quote on every platform.
	if k := all["editor.selectLine"].Keys; k != "" {
		t.Errorf("select line shows %q", k)
	}
	for _, c := range all {
		if first, _, _ := strings.Cut(c.Keys, " "); c.Keys != "" && strings.HasPrefix(c.ID, "editor.") && windowTakes(first) {
			t.Errorf("%s shows %q, which the window takes", c.ID, c.Keys)
		}
	}
	// A PC's block comment is Ctrl+Shift+A, the permission mode's.
	if !mac && all["editor.toggleBlockComment"].Keys != "" {
		t.Errorf("block comment shows %q", all["editor.toggleBlockComment"].Keys)
	}
	// What a Mac's table binds that the window takes: find previous, fold and unfold.
	for _, k := range []string{"mod+shift+g", "mod+alt+[", "mod+alt+]", "mod+shift+a", "mod+l", "mod+s"} {
		if !windowTakes(k) {
			t.Errorf("the window leaves %s to the editor", k)
		}
	}
	for _, k := range []string{"mod+f", "mod+/", "mod+k", "mod+d", "ctrl+g"} {
		if windowTakes(k) {
			t.Errorf("the window takes %s from the editor", k)
		}
	}
}

func TestSaveAllIsInTheFileMenuWithItsKeys(t *testing.T) {
	all := byID(IdeCommands(context(&calls{})))
	if c := all["file.saveAll"]; c.Menu != "file" || c.Keys != "mod+alt+s" || c.Disabled || c.Title != "全部保存" {
		t.Errorf("%+v", c)
	}
	for _, b := range Bindings {
		if b.Command != FileSaveAll && b.Keys == "mod+alt+s" {
			t.Errorf("%s has the keys of save all", b.Command)
		}
	}
}
