package terminal

import (
	"slices"
	"strings"
)

// terminalEnv builds the environment for a terminal process from base:
// deduplicating keys (case-insensitively on Windows), setting TERM and
// COLORTERM, and ensuring a UTF-8 locale on Unix when no explicit locale is set.
func terminalEnv(base []string, goos string) []string {
	fold := goos == "windows"
	norm := func(k string) string {
		if fold {
			return strings.ToUpper(k)
		}
		return k
	}

	out := make([]string, 0, len(base)+3)
	index := make(map[string]int, len(base)+3)
	set := func(k, v string) {
		nk := norm(k)
		entry := k + "=" + v
		if i, ok := index[nk]; ok {
			out[i] = entry
			return
		}
		index[nk] = len(out)
		out = append(out, entry)
	}
	get := func(k string) string {
		if i, ok := index[norm(k)]; ok {
			_, v, _ := strings.Cut(out[i], "=")
			return v
		}
		return ""
	}
	remove := func(k string) {
		nk := norm(k)
		i, ok := index[nk]
		if !ok {
			return
		}
		out = slices.Delete(out, i, i+1)
		delete(index, nk)
		for key, idx := range index {
			if idx > i {
				index[key] = idx - 1
			}
		}
	}

	for _, kv := range base {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "" {
			continue
		}
		set(k, v)
	}

	set("TERM", "xterm-256color")
	set("COLORTERM", "truecolor")

	if goos != "windows" {
		// Respect explicit LC_ALL; otherwise upgrade empty/C/POSIX LC_CTYPE+LANG to a UTF-8 fallback.
		lcAll := get("LC_ALL")
		lcCtype := get("LC_CTYPE")
		lang := get("LANG")
		if lcAll == "" && isEmptyOrCLocale(lcCtype) && isEmptyOrCLocale(lang) {
			if lcCtype == "C" || lcCtype == "POSIX" {
				remove("LC_CTYPE")
			}
			set("LANG", defaultUTF8Locale(goos))
		}
	}

	return out
}

func isEmptyOrCLocale(v string) bool {
	return v == "" || v == "C" || v == "POSIX"
}

func defaultUTF8Locale(goos string) string {
	if goos == "darwin" {
		return "en_US.UTF-8"
	}
	return "C.UTF-8"
}

// envValue returns the last value for key in env, or "".
func envValue(env []string, key string) string {
	prefix := key + "="
	for _, kv := range slices.Backward(env) {
		if v, ok := strings.CutPrefix(kv, prefix); ok {
			return v
		}
	}
	return ""
}
