package node

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
)

const envMarker = "__TRIZANO_ENV__"

var (
	loginEnvMu sync.Mutex
	adoptedEnv map[string]bool
)

var skippedEnvVars = map[string]bool{
	"PWD":       true,
	"OLDPWD":    true,
	"SHLVL":     true,
	"_":         true,
	"TERM":      true,
	"COLUMNS":   true,
	"LINES":     true,
	"PS1":       true,
	"PS2":       true,
	"TMUX":      true,
	"TMUX_PANE": true,
}

// DumpEnv writes the current process environment as a marker line followed by
// a JSON string array line, so loginEnv can read a login shell's environment
// regardless of any output the shell's rc files print.
func DumpEnv(w io.Writer) error {
	if _, err := fmt.Fprintf(w, "\n%s\n", envMarker); err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(os.Environ())
}

// adoptLoginEnv reads the user's login environment and merges it into the
// daemon's own process environment so newly spawned agents, terminals, and
// helpers inherit updated PATH entries and variables (such as API keys).
// Running child processes keep the environment they started with.
func adoptLoginEnv() {
	loginEnvMu.Lock()
	defer loginEnvMu.Unlock()

	login, err := loginEnv(adoptedEnv)
	if err != nil {
		slog.Warn("could not read the login environment, keeping the inherited one", "err", err)
		return
	}
	set, unset, next := mergeLoginEnv(parseEnviron(os.Environ()), adoptedEnv, login, inWSL())
	for k, v := range set {
		os.Setenv(k, v)
	}
	for _, k := range unset {
		os.Unsetenv(k)
	}
	adoptedEnv = next
	slog.Info("adopted login environment", "set", slices.Sorted(maps.Keys(set)), "unset", unset)
}

// mergeLoginEnv computes the environment changes to apply from a freshly read
// login environment. Process-local variables are skipped; PATH is merged (with
// Windows directories last in WSL) and never removed; other login variables
// override the current value; variables adopted on the previous pass that are
// absent from login are returned in unset while inherited-only variables stay.
func mergeLoginEnv(current map[string]string, prevAdopted map[string]bool, login map[string]string, wsl bool) (set map[string]string, unset []string, adopted map[string]bool) {
	set = make(map[string]string)
	adopted = make(map[string]bool)

	if lp := login["PATH"]; lp != "" || wsl {
		merged := mergePath(current["PATH"], lp)
		if wsl {
			merged = windowsLast(merged)
		}
		if merged != current["PATH"] {
			set["PATH"] = merged
		}
	}

	for k, v := range login {
		if k == "PATH" || skipEnvKey(k) {
			continue
		}
		cur, ok := current[k]
		if !ok || cur != v {
			set[k] = v
			adopted[k] = true
		} else if prevAdopted[k] {
			adopted[k] = true
		}
	}

	for k := range prevAdopted {
		if k == "PATH" || skipEnvKey(k) {
			continue
		}
		if _, ok := login[k]; !ok {
			unset = append(unset, k)
		}
	}
	slices.Sort(unset)
	return set, unset, adopted
}

func skipEnvKey(k string) bool {
	return skippedEnvVars[k] || strings.HasPrefix(k, "SSH_") || strings.HasPrefix(k, "TRIZANO_")
}

// envKey normalizes an environment variable name the way the OS compares it:
// uppercase on Windows (so Path and PATH match), unchanged elsewhere.
func envKey(k string) string {
	if runtime.GOOS == "windows" {
		return strings.ToUpper(k)
	}
	return k
}

func parseEnviron(pairs []string) map[string]string {
	env := make(map[string]string, len(pairs))
	for _, kv := range pairs {
		if k, v, ok := strings.Cut(kv, "="); ok && k != "" {
			env[envKey(k)] = v
		}
	}
	return env
}

// mergePath appends the directories of extra that first lacks.
func mergePath(first, extra string) string {
	seen := make(map[string]bool)
	var dirs []string
	for _, list := range []string{first, extra} {
		for _, d := range filepath.SplitList(list) {
			if d != "" && !seen[d] {
				seen[d] = true
				dirs = append(dirs, d)
			}
		}
	}
	return strings.Join(dirs, string(os.PathListSeparator))
}

// inWSL tells whether the node runs in a WSL distribution.
func inWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	release, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && (strings.Contains(strings.ToLower(string(release)), "microsoft") || strings.Contains(string(release), "WSL"))
}

// windowsDir matches the directories of Windows' PATH that WSL appends to
// a distribution's, like /mnt/c/Users/me/AppData/Roaming/npm.
var windowsDir = regexp.MustCompile(`^/mnt/[a-z](/|$)`)

// windowsLast moves Windows' directories behind the distribution's own. WSL
// puts them on the PATH a program inherits, ahead of those the login shell
// adds, so an agent CLI installed for Windows as well, like an npm shim,
// would win over the distribution's (nvm, ~/.local/bin).
func windowsLast(path string) string {
	var linux, windows []string
	for _, d := range filepath.SplitList(path) {
		if windowsDir.MatchString(d) {
			windows = append(windows, d)
		} else {
			linux = append(linux, d)
		}
	}
	return strings.Join(append(linux, windows...), string(os.PathListSeparator))
}
