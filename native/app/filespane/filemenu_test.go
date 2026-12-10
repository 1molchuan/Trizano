package filespane

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
)

// panels are the menus showing, one after another from the first opened: the
// labels of their items in order, "-" for a separator.
func (r *rig) panels() [][]string {
	r.t.Helper()
	var out [][]string
	for _, a := range r.tt.AccessAll() {
		switch {
		case a.Bounds.W == 0:
		case a.Role == ui.RoleMenu:
			out = append(out, nil)
		case a.Role == ui.RoleMenuItem:
			out[len(out)-1] = append(out[len(out)-1], a.Name)
		case a.Role == ui.RoleSeparator:
			out[len(out)-1] = append(out[len(out)-1], "-")
		}
	}
	return out
}

// choose clicks the items along path in the menus showing: the last of those
// of a name, which is of the submenu the item before opened.
func (r *rig) choose(path ...string) {
	r.t.Helper()
	for _, name := range path {
		var found *ui.AccessInfo
		for _, a := range r.tt.AccessAll() {
			switch {
			case a.Bounds.W == 0:
			case a.Role == ui.RoleMenuItem && a.Name == name:
				found = &a
			}
		}
		if found == nil {
			r.t.Fatalf("no menu item %q in %q", name, r.panels())
		}
		r.clickAt(*found)
	}
}

// emptyRoom right-clicks the tree below its rows.
func (r *rig) emptyRoom() {
	r.tt.RightClickAt(ui.Point{X: centre(r.row("README.md")).X, Y: 700})
	r.settle()
}

func TestFileMenuGroupsItsItems(t *testing.T) {
	ops := []string{"重命名", "复制", "剪切", "粘贴", "创建副本", "删除"}
	r := newRig(t, 1400, 800)
	r.open()

	r.rightClick("README.md")
	if got, want := r.panels(), [][]string{append(slices.Clone(ops), "-", "打开方式", "复制路径", "-", "下载")}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("a file's menu is %q", got)
	}
	r.choose("打开方式")
	opens := []string{"在 VS Code 中打开", "用本机默认程序打开", "在本机文件夹中显示"}
	if windows {
		opens = append(opens, "打开方式…")
	}
	opens = append(opens, "在终端中打开", "在 GitHub 中打开")
	if got := r.panels()[1]; !slices.Equal(got, opens) {
		t.Fatalf("a file's way to open is %q, want %q", got, opens)
	}
	r.choose("复制路径")
	if got, want := r.panels()[1], []string{"复制路径", "复制相对路径", "复制 GitHub 链接"}; !slices.Equal(got, want) {
		t.Fatalf("a file's paths are %q", got)
	}

	r.tt.CloseMenu()
	r.rightClick("docs")
	if got, want := r.panels(), [][]string{append(slices.Clone(ops), "-", "打开方式", "复制路径", "-", "上传文件到此目录")}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("a folder's menu is %q", got)
	}
	r.choose("打开方式")
	if got, want := r.panels()[1], []string{"在 VS Code 中打开", "在终端中打开"}; !slices.Equal(got, want) {
		t.Fatalf("a folder's way to open is %q", got)
	}
	r.choose("复制路径")
	if got, want := r.panels()[1], []string{"复制路径", "复制相对路径"}; !slices.Equal(got, want) {
		t.Fatalf("a folder's paths are %q", got)
	}
}

func TestWorkspaceRootMenu(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open()
	r.emptyRoom()
	// Its path is one item, so it is not in a submenu.
	if got, want := r.panels(), [][]string{{"粘贴", "-", "打开方式", "复制路径", "-", "上传文件到此目录"}}; !slices.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("the root's menu is %q", got)
	}
	r.choose("复制路径")
	if r.tt.Clipboard() != "/Users/me/trizano" {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
}

func TestAFoldOfOneItemShowsAtTheTop(t *testing.T) {
	r := newRig(t, 1400, 800)
	// Without a platform a file's way to open has no page to open.
	fixture.SetGitHosting(r.act, fixture.HostingNone)
	r.open()
	r.rightClick("README.md")
	r.choose("打开方式")
	if got := r.panels()[1]; slices.Contains(got, "在 GitHub 中打开") {
		t.Fatalf("a file's way to open is %q", got)
	}
	r.tt.CloseMenu()
	// Without an editor a folder can only be opened in a terminal.
	r.noEditor = true
	r.rightClick("docs")
	if got := r.panels()[0]; !slices.Contains(got, "在终端中打开") || slices.Contains(got, "打开方式") {
		t.Fatalf("a folder's menu is %q", got)
	}
	r.choose("在终端中打开")
	if r.ps.Terminal(trizanoWs) == "" {
		t.Fatal("no terminal opened")
	}
}

func TestToolbarMenuHasTheGroupsWithoutOperations(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.open("src/main.go")
	r.click("更多文件操作")
	if got := r.panels()[0]; !slices.Equal(got[:3], []string{"打开方式", "复制路径", "-"}) || slices.Contains(got, "重命名") {
		t.Fatalf("the toolbar's menu is %q", got)
	}
	r.choose("复制路径", "复制相对路径")
	if r.tt.Clipboard() != "src/main.go" {
		t.Fatalf("clipboard %q", r.tt.Clipboard())
	}
}
