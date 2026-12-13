package editor_test

// The editor's context menu offers the file's page on the platform that
// hosts its repository (Models of hosting.go), only while there is one.
//
//  1. A repository on GitHub offers "在 GitHub 中打开" and "复制 GitHub 链接",
//     to the file on the branch's upstream name, with the lines selected when
//     some are. TestHostingMenu
//  2. A remote of no known platform, none at all, and a node too old to say,
//     offer nothing. TestHostingMenuIsAbsentWithoutAPlatform

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/fixture"
)

// hostedOpen shows path of a repository whose remotes are as mode says.
func hostedOpen(t *testing.T, path string, mode fixture.Hosting) *bench {
	b := open(t, path, false, true)
	fixture.SetGitHosting(b.fx, mode)
	b.held.let()
	b.settle()
	b.focus()
	return b
}

// contextMenu is the labels of the editor's context menu.
func (b *bench) contextMenu() []string {
	b.t.Helper()
	if err := b.tt.RightClick(b.path.Peek()); err != nil {
		b.t.Fatal(err)
	}
	items := b.tt.Menu()
	b.subs = map[string][]string{}
	for _, it := range b.tt.SystemMenu().Items {
		if it.Submenu != nil {
			for _, sub := range it.Submenu.Items {
				b.subs[it.Label] = append(b.subs[it.Label], sub.Label)
			}
		}
	}
	b.tt.CloseMenu()
	return items
}

// subMenu is the labels of the items of a submenu of the context menu last
// taken.
func (b *bench) subMenu(label string) []string { return b.subs[label] }

func TestHostingMenu(t *testing.T) {
	b := hostedOpen(t, "src/main.go", fixture.HostingGitHub)
	if menu := b.contextMenu(); !slices.Contains(menu, "在 GitHub 中打开") || !slices.Contains(b.subMenu("复制路径"), "复制 GitHub 链接") {
		t.Fatalf("the menu is %q", menu)
	}
	b.copyLink()
	const file = "https://github.com/acme/trizano/blob/feat/native/src/main.go"
	if got := b.tt.Clipboard(); got != file {
		t.Fatalf("copied %q, want %q", got, file)
	}
	// The selected lines, as the last of them is the one before the line the selection ends at the start of.
	b.focus()
	b.key(ui.Cmd, ui.KeyA)
	lines := strings.Count(b.text(), "\n")
	b.copyLink()
	if got, want := b.tt.Clipboard(), file+"#L1-L"+strconv.Itoa(lines); got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

func TestHostingMenuIsAbsentWithoutAPlatform(t *testing.T) {
	for name, mode := range map[string]fixture.Hosting{"unknown host": fixture.HostingUnknown, "no remote": fixture.HostingNone, "old node": fixture.HostingOldNode} {
		b := hostedOpen(t, "src/main.go", mode)
		if menu := b.contextMenu(); slices.ContainsFunc(menu, func(item string) bool { return strings.Contains(item, "GitHub") }) {
			t.Errorf("%s: the menu is %q", name, menu)
		}
	}
}

// copyLink chooses the menu's link to copy.
func (b *bench) copyLink() {
	b.t.Helper()
	if err := b.tt.RightClick(b.path.Peek()); err != nil {
		b.t.Fatal(err)
	}
	if err := b.tt.ChooseMenuItem("复制路径", "复制 GitHub 链接"); err != nil {
		b.t.Fatal(err)
	}
}
