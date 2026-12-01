package node

import (
	"os"
	"strings"
	"testing"
)

func pathList(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }

func TestMergePathKeepsInheritedFirst(t *testing.T) {
	got := mergePath(pathList("/fake/bin", "/usr/bin"), pathList("/home/me/.local/bin", "/usr/bin", "/fake/bin"))
	if want := pathList("/fake/bin", "/usr/bin", "/home/me/.local/bin"); got != want {
		t.Fatalf("mergePath = %s, want %s", got, want)
	}
}

// In WSL the inherited PATH carries Windows' directories; the login shell's
// Linux ones go ahead of them, and Windows' come last in their order.
func TestWindowsLast(t *testing.T) {
	inherited := pathList("/usr/local/bin", "/usr/bin", "/mnt/c/WINDOWS/system32", "/mnt/c/Users/me/AppData/Roaming/npm")
	login := pathList("/home/me/.nvm/versions/node/v24/bin", "/usr/local/bin", "/usr/bin", "/mnt/c/WINDOWS/system32", "/mnt/d/tools", "/mnt/data")
	got := windowsLast(mergePath(inherited, login))
	want := pathList("/usr/local/bin", "/usr/bin", "/home/me/.nvm/versions/node/v24/bin", "/mnt/data",
		"/mnt/c/WINDOWS/system32", "/mnt/c/Users/me/AppData/Roaming/npm", "/mnt/d/tools")
	if got != want {
		t.Fatalf("windowsLast = %s\nwant %s", got, want)
	}
}

func TestInWSL(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "Ubuntu")
	if !inWSL() {
		t.Fatal("WSL_DISTRO_NAME set but not in WSL")
	}
}
