package editor_test

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The editor's context menu, after the editor's own items and a separator
// (contextmenu.go): completion and the language service with formatting,
// then the file's path and its page on its platform; a submenu of one item
// gives way to the item, and a group of none has no separator.

// ours are the items of the context menu after the editor's own.
func (b *bench) ours() []string {
	b.t.Helper()
	menu := b.contextMenu()
	i := slices.Index(menu, "触发补全")
	if i < 1 {
		b.t.Fatalf("the menu is %q", menu)
	}
	return menu[i-1:]
}

// gopls is the status of the fixture's Go server.
func gopls() *nodev1.LanguageServerStatus {
	return &nodev1.LanguageServerStatus{Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY,
		CompletionTriggers: []string{"."}, Completion: true, Hover: true, Definition: true, Rename: true, References: true, Implementation: true,
		TypeDefinition: true, Formatting: true, RangeFormatting: true}
}

// selectAll selects the whole file, as the keys do.
func (b *bench) selectAll() {
	b.t.Helper()
	b.focus()
	b.key(ui.Cmd, ui.KeyA)
}

// hostedGo is the plain Go file of a hosted repository, gopls serving it.
func hostedGo(t *testing.T, server func(*nodev1.LanguageServerStatus)) *lsBench {
	b := openLanguage(t, mainPath, func(act state.Actions) {
		fixture.SetGitHosting(act, fixture.HostingGitHub)
		if server != nil {
			st := gopls()
			server(st)
			fixture.SetLanguageServer(act, node, st)
		}
	})
	b.focus()
	b.until("the platform is known", func() bool { return slices.Contains(b.contextMenu(), "在 GitHub 中打开") })
	return b
}

func TestContextMenuOfALanguageService(t *testing.T) {
	b := hostedGo(t, nil)
	want := []string{"-", "触发补全", "显示悬停", "转到", "重命名符号", "格式化", "-", "复制路径", "在文件树中显示", "在 GitHub 中打开"}
	if got := b.ours(); !slices.Equal(got, want) {
		t.Fatalf("the menu is %q, want %q", got, want)
	}
	for sub, items := range map[string][]string{
		"转到":   {"转到引用", "转到实现", "转到类型定义"},
		"格式化":  {"格式化文档", "用…格式化…"},
		"复制路径": {"复制路径", "复制相对路径", "复制 GitHub 链接"},
	} {
		if got := b.subMenu(sub); !slices.Equal(got, items) {
			t.Errorf("%s is %q, want %q", sub, got, items)
		}
	}
	// The selection adds formatting it.
	b.selectAll()
	if got := b.ours(); !slices.Equal(got, want) {
		t.Fatalf("with a selection the menu is %q", got)
	}
	if got, want := b.subMenu("格式化"), []string{"格式化文档", "格式化选区", "用…格式化…"}; !slices.Equal(got, want) {
		t.Fatalf("formatting is %q, want %q", got, want)
	}
}

func TestContextMenuWithoutALanguageService(t *testing.T) {
	b := hostedOpen(t, "README.md", fixture.HostingNone)
	want := []string{"-", "触发补全", "格式化", "-", "复制路径", "在文件树中显示"}
	if got := b.ours(); !slices.Equal(got, want) {
		t.Fatalf("the menu is %q, want %q", got, want)
	}
	if got, want := b.subMenu("格式化"), []string{"格式化文档", "用…格式化…"}; !slices.Equal(got, want) {
		t.Fatalf("formatting is %q, want %q", got, want)
	}
}

func TestContextMenuFormatsTheSelectionOnlyWhereTheServerCan(t *testing.T) {
	b := hostedGo(t, func(st *nodev1.LanguageServerStatus) { st.RangeFormatting = false })
	b.selectAll()
	b.ours()
	if got, want := b.subMenu("格式化"), []string{"格式化文档", "用…格式化…"}; !slices.Equal(got, want) {
		t.Fatalf("formatting is %q, want %q", got, want)
	}
}

func TestContextMenuSubmenuOfOneIsTheItem(t *testing.T) {
	b := hostedGo(t, func(st *nodev1.LanguageServerStatus) {
		st.Implementation, st.TypeDefinition, st.Hover = false, false, false
	})
	want := []string{"-", "触发补全", "转到引用", "重命名符号", "格式化", "-", "复制路径", "在文件树中显示", "在 GitHub 中打开"}
	if got := b.ours(); !slices.Equal(got, want) {
		t.Fatalf("the menu is %q, want %q", got, want)
	}
}
