package settingsui

// The shortcuts' page (shortcuts.go):
//
//  1. The groups start folded; a press opens and folds one.
//                                     TestShortcutGroupsStartFolded
//  2. Typing searches the actions' names and the words of their keys, opening
//     the groups it finds something in and hiding the others; emptied, they
//     fold again.                     TestSearchOpensTheGroupsItFinds
//  3. With its toggle on, the search takes the keys pressed; Escape leaves
//     it.                             TestSearchByTheKeysPressed
//  4. A press on an action's keys records: Enter sets keys with modifiers,
//     Escape leaves the keys as they were, Backspace takes them away, a
//     second stroke replaces the first for the window's commands and makes
//     a chord for the editor's.       TestRecordingKeys
//  5. The defaults' conflicts are marked; keys in conflict ask first: 取消
//     changes nothing, 仍然使用 takes the keys from the other action.
//                                     TestAConflictAsksFirst
//  6. An action changed restores its defaults, and 全部恢复默认 all of them
//     once confirmed.                 TestShortcutsRestoreDefaults
//  7. 只看改过的 shows the changed actions alone, their groups open.
//                                     TestOnlyTheChangedShow
//  8. What was changed is there in the window made again.
//                                     TestShortcutsStayWhenTheWindowIsMadeAgain

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
)

// shortcutsWindow opens the shortcuts, the table at its defaults again once
// the test is done.
func shortcutsWindow(t *testing.T) *env {
	e := window(t, 1200, 900, "/?settings=keybindings")
	t.Cleanup(func() { e.set.Keybindings.Set(nil) })
	return e
}

// named reports whether something is named s.
func (e *env) named(s string) bool {
	_, ok := e.tt.AccessNamed(s)
	return ok
}

func TestShortcutGroupsStartFolded(t *testing.T) {
	e := shortcutsWindow(t)
	for _, g := range []string{"通用", "会话", "窗格", "输入框", "终端", "编辑", "选择", "查看", "转到"} {
		if !e.named("展开 " + g) {
			t.Errorf("no folded group %s", g)
		}
	}
	e.lacks("跳转到文件", "删除行")
	e.click("展开 通用")
	e.has("跳转到文件")
	e.has("修改“跳转到文件”的快捷键", "Ctrl+P")
	e.lacks("删除行")
	e.click("收起 通用")
	e.lacks("跳转到文件")
}

func TestSearchOpensTheGroupsItFinds(t *testing.T) {
	e := shortcutsWindow(t)
	e.typeIn("搜索快捷键", "侧栏")
	e.has("显示/隐藏侧栏", "侧栏对话窗格")
	e.lacks("跳转到文件")
	if e.named("展开 编辑") || e.named("收起 编辑") {
		t.Error("编辑 shows, with nothing found")
	}
	e.typeIn("搜索快捷键", "ctrl+shift+k")
	e.has("侧栏对话窗格", "删除行")
	e.lacks("显示/隐藏侧栏")
	e.typeIn("搜索快捷键", "")
	e.lacks("侧栏对话窗格", "删除行")
	if !e.named("展开 编辑") {
		t.Error("编辑 is not folded again")
	}
}

func TestSearchByTheKeysPressed(t *testing.T) {
	e := shortcutsWindow(t)
	e.click("按键搜索")
	e.key(ui.Ctrl|ui.Shift, ui.KeyK)
	e.has("侧栏对话窗格", "删除行")
	e.lacks("跳转到文件", "显示/隐藏侧栏")
	e.key(0, ui.KeyEscape)
	if !e.shown() || !e.named("搜索快捷键") {
		t.Fatal("Escape did not leave the key search alone")
	}
	e.lacks("侧栏对话窗格")
}

// record records keys for an action: a press on its keys, the keys, Enter.
func (e *env) record(title string, strokes ...ui.KeyEvent) {
	e.t.Helper()
	e.click("修改“" + title + "”的快捷键")
	e.has("按下新的快捷键…")
	for _, k := range strokes {
		e.key(k.Mods, k.Key)
	}
	e.key(0, ui.KeyEnter)
}

func stroke(mods ui.Modifiers, k ui.Key) ui.KeyEvent { return ui.KeyEvent{Mods: mods, Key: k} }

func TestRecordingKeys(t *testing.T) {
	e := shortcutsWindow(t)
	e.click("展开 通用")
	e.record("跳转到文件", stroke(ui.Ctrl|ui.Alt, ui.KeyJ))
	if want := []settings.Keybinding{{Key: "mod+alt+j", Command: "file.picker", When: "!terminalFocus"}}; !slices.Equal(e.set.Keybindings.Peek(), want) {
		t.Fatalf("stored %+v", e.set.Keybindings.Peek())
	}
	e.has("Ctrl+Alt+J")
	e.lacks("Ctrl+P")
	// Escape leaves them, and the settings open.
	e.click("修改“跳转到文件”的快捷键")
	e.key(ui.Ctrl, ui.KeyY)
	e.has("回车确认")
	e.key(0, ui.KeyEscape)
	if keys.KeysOf(keys.FilePicker) != "mod+alt+j" || !e.shown() {
		t.Fatalf("after Escape: %q, settings shown %v", keys.KeysOf(keys.FilePicker), e.shown())
	}
	// The window's commands take one stroke: the second is the keys.
	e.record("跳转到文件", stroke(ui.Ctrl, ui.KeyK), stroke(ui.Ctrl|ui.Alt, ui.KeyY))
	if got := keys.KeysOf(keys.FilePicker); got != "mod+alt+y" {
		t.Errorf("two strokes made %q", got)
	}
	e.click("修改“跳转到文件”的快捷键")
	e.key(0, ui.KeyBackspace)
	e.has("未设置")
	if keys.KeysOf(keys.FilePicker) != "" {
		t.Errorf("cleared, it has %q", keys.KeysOf(keys.FilePicker))
	}
	// The editor's take a chord.
	e.typeIn("搜索快捷键", "全部折叠")
	e.record("全部折叠", stroke(ui.Ctrl, ui.KeyK), stroke(ui.Ctrl, ui.Key9))
	if got := keys.KeysOf("editor.foldAll"); got != "mod+k mod+9" {
		t.Errorf("the chord is %q", got)
	}
	e.has("Ctrl+K Ctrl+9")
}

func TestAConflictAsksFirst(t *testing.T) {
	e := shortcutsWindow(t)
	e.click("展开 窗格")
	if !e.named("与“删除行”冲突") {
		t.Errorf("Ctrl+Shift+K's conflict is not marked")
	}
	e.click("展开 会话")
	e.record("新会话", stroke(ui.Ctrl, ui.KeyB))
	e.has("与“显示/隐藏侧栏”冲突")
	e.click("取消")
	e.lacks("与“显示/隐藏侧栏”冲突")
	if keys.KeysOf(keys.SessionNew) != "mod+shift+o" || len(e.set.Keybindings.Peek()) != 0 {
		t.Fatalf("取消 changed %+v", e.set.Keybindings.Peek())
	}
	e.record("新会话", stroke(ui.Ctrl, ui.KeyB))
	e.click("仍然使用")
	if keys.KeysOf(keys.SessionNew) != "mod+b" || keys.KeysOf(keys.SidebarToggle) != "" {
		t.Errorf("仍然使用: %q and %q", keys.KeysOf(keys.SessionNew), keys.KeysOf(keys.SidebarToggle))
	}
}

func TestShortcutsRestoreDefaults(t *testing.T) {
	e := shortcutsWindow(t)
	e.set.Keybindings.Set(keys.Current().Set(keys.FilePicker, "mod+alt+j"))
	e.set.Keybindings.Set(keys.Current().Set("editor.deleteLine", "mod+alt+y"))
	e.settle()
	e.click("展开 通用")
	e.click("恢复默认：跳转到文件")
	if keys.KeysOf(keys.FilePicker) != "mod+p" || len(e.set.Keybindings.Peek()) != 1 {
		t.Fatalf("restored one: %+v", e.set.Keybindings.Peek())
	}
	e.click("全部恢复默认")
	e.has("全部快捷键恢复默认？")
	e.click("恢复默认")
	if len(e.set.Keybindings.Peek()) != 0 || keys.KeysOf("editor.deleteLine") != "" {
		t.Errorf("restored all: %+v", e.set.Keybindings.Peek())
	}
}

func TestOnlyTheChangedShow(t *testing.T) {
	e := shortcutsWindow(t)
	e.set.Keybindings.Set(keys.Current().Set("editor.deleteLine", "mod+alt+y"))
	e.settle()
	e.press(ui.RoleSwitch, "只看改过的")
	e.has("删除行")
	e.lacks("跳转到文件", "向上移动行")
	if e.named("展开 通用") || e.named("收起 通用") {
		t.Error("通用 shows, with nothing changed")
	}
	e.press(ui.RoleSwitch, "只看改过的")
	e.lacks("删除行")
}

func TestShortcutsStayWhenTheWindowIsMadeAgain(t *testing.T) {
	e := shortcutsWindow(t)
	e.click("展开 通用")
	e.record("跳转到文件", stroke(ui.Ctrl|ui.Alt, ui.KeyJ))
	e.tt.Close()
	e = windowOf(t, 1200, 900, "/?settings=keybindings", nil, false)
	t.Cleanup(func() { e.set.Keybindings.Set(nil) })
	if want := []settings.Keybinding{{Key: "mod+alt+j", Command: "file.picker", When: "!terminalFocus"}}; !slices.Equal(e.set.Keybindings.Peek(), want) {
		t.Fatalf("the window made again has %+v", e.set.Keybindings.Peek())
	}
	e.click("展开 通用")
	e.has("Ctrl+Alt+J", "恢复默认：跳转到文件")
}
