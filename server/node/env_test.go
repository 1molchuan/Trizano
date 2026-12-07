package node

import (
	"maps"
	"os"
	"slices"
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

func TestMergeLoginEnv(t *testing.T) {
	cases := []struct {
		name        string
		current     map[string]string
		prevAdopted map[string]bool
		login       map[string]string
		wantSet     map[string]string
		wantUnset   []string
		wantAdopted map[string]bool
	}{
		{
			name:        "new variable is set",
			current:     map[string]string{"HOME": "/home/u"},
			login:       map[string]string{"HOME": "/home/u", "XAI_API_KEY": "k1"},
			wantSet:     map[string]string{"XAI_API_KEY": "k1"},
			wantAdopted: map[string]bool{"XAI_API_KEY": true},
		},
		{
			name:        "different value is overridden by login env",
			current:     map[string]string{"XAI_API_KEY": "old"},
			login:       map[string]string{"XAI_API_KEY": "new"},
			wantSet:     map[string]string{"XAI_API_KEY": "new"},
			wantAdopted: map[string]bool{"XAI_API_KEY": true},
		},
		{
			name:        "previously adopted variable removed from login is unset",
			current:     map[string]string{"OLD_KEY": "v1", "KEEP_KEY": "v2"},
			prevAdopted: map[string]bool{"OLD_KEY": true, "KEEP_KEY": true},
			login:       map[string]string{"KEEP_KEY": "v2"},
			wantSet:     map[string]string{},
			wantUnset:   []string{"OLD_KEY"},
			wantAdopted: map[string]bool{"KEEP_KEY": true},
		},
		{
			name:        "never-adopted inherited variable is untouched",
			current:     map[string]string{"INHERITED_ONLY": "keep"},
			login:       map[string]string{},
			wantSet:     map[string]string{},
			wantAdopted: map[string]bool{},
		},
		{
			name: "process-local variables are skipped",
			current: map[string]string{
				"PWD":             "/daemon",
				"SHLVL":           "1",
				"SSH_CONNECTION":  "1.2.3.4",
				"TRIZANO_SESSION": "s1",
			},
			prevAdopted: map[string]bool{
				"PWD":             true,
				"SHLVL":           true,
				"SSH_CONNECTION":  true,
				"TRIZANO_SESSION": true,
			},
			login: map[string]string{
				"PWD":             "/other",
				"SHLVL":           "2",
				"SSH_CONNECTION":  "5.6.7.8",
				"TRIZANO_SESSION": "s2",
			},
			wantSet:     map[string]string{},
			wantAdopted: map[string]bool{},
		},
		{
			name:        "PATH is merged and never removed",
			current:     map[string]string{"PATH": pathList("/usr/bin")},
			prevAdopted: map[string]bool{"PATH": true},
			login:       map[string]string{"PATH": pathList("/home/u/.local/bin", "/usr/bin")},
			wantSet:     map[string]string{"PATH": pathList("/usr/bin", "/home/u/.local/bin")},
			wantAdopted: map[string]bool{},
		},
		{
			name:        "PATH absent from login is not removed",
			current:     map[string]string{"PATH": pathList("/usr/bin")},
			prevAdopted: map[string]bool{"PATH": true},
			login:       map[string]string{},
			wantSet:     map[string]string{},
			wantAdopted: map[string]bool{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotSet, gotUnset, gotAdopted := mergeLoginEnv(tc.current, tc.prevAdopted, tc.login, false)
			if !maps.Equal(gotSet, tc.wantSet) {
				t.Fatalf("set = %v, want %v", gotSet, tc.wantSet)
			}
			if !slices.Equal(gotUnset, tc.wantUnset) {
				t.Fatalf("unset = %v, want %v", gotUnset, tc.wantUnset)
			}
			if !maps.Equal(gotAdopted, tc.wantAdopted) {
				t.Fatalf("adopted = %v, want %v", gotAdopted, tc.wantAdopted)
			}
		})
	}
}
