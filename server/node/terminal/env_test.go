package terminal

import (
	"strings"
	"testing"
)

func hasEnvKey(env []string, key string) bool {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

func TestTerminalEnv(t *testing.T) {
	tests := []struct {
		name           string
		goos           string
		base           []string
		wantLANG       string
		wantLCCTYPE    string
		wantHasLCCTYPE bool
		wantLCALL      string
	}{
		{
			name:     "linux empty locale gets C.UTF-8",
			goos:     "linux",
			base:     []string{"PATH=/usr/bin"},
			wantLANG: "C.UTF-8",
		},
		{
			name:     "darwin empty locale gets en_US.UTF-8",
			goos:     "darwin",
			base:     []string{"PATH=/usr/bin"},
			wantLANG: "en_US.UTF-8",
		},
		{
			name:     "linux LANG=C upgraded to C.UTF-8",
			goos:     "linux",
			base:     []string{"LANG=C"},
			wantLANG: "C.UTF-8",
		},
		{
			name:     "darwin LANG=POSIX upgraded to en_US.UTF-8",
			goos:     "darwin",
			base:     []string{"LANG=POSIX"},
			wantLANG: "en_US.UTF-8",
		},
		{
			name:           "LC_CTYPE=C removed when upgrading LANG",
			goos:           "linux",
			base:           []string{"LC_CTYPE=C", "LANG=POSIX"},
			wantLANG:       "C.UTF-8",
			wantHasLCCTYPE: false,
		},
		{
			name:           "LC_CTYPE=POSIX alone removed and LANG set",
			goos:           "darwin",
			base:           []string{"LC_CTYPE=POSIX"},
			wantLANG:       "en_US.UTF-8",
			wantHasLCCTYPE: false,
		},
		{
			name:      "explicit LC_ALL=C leaves locale untouched",
			goos:      "linux",
			base:      []string{"LC_ALL=C"},
			wantLCALL: "C",
		},
		{
			name:      "explicit LC_ALL UTF-8 leaves locale untouched",
			goos:      "linux",
			base:      []string{"LC_ALL=en_GB.UTF-8"},
			wantLCALL: "en_GB.UTF-8",
		},
		{
			name:     "non-UTF-8 explicit LANG like GBK left untouched",
			goos:     "linux",
			base:     []string{"LANG=zh_CN.GBK"},
			wantLANG: "zh_CN.GBK",
		},
		{
			name:           "non-UTF-8 explicit LC_CTYPE left untouched",
			goos:           "linux",
			base:           []string{"LC_CTYPE=zh_CN.GBK", "LANG=C"},
			wantLANG:       "C",
			wantLCCTYPE:    "zh_CN.GBK",
			wantHasLCCTYPE: true,
		},
		{
			name:           "configured LC_CTYPE UTF-8 left untouched",
			goos:           "darwin",
			base:           []string{"LC_CTYPE=ja_JP.UTF-8"},
			wantLCCTYPE:    "ja_JP.UTF-8",
			wantHasLCCTYPE: true,
		},
		{
			name:           "configured LANG UTF-8 with LC_CTYPE=C left untouched",
			goos:           "linux",
			base:           []string{"LC_CTYPE=C", "LANG=zh_CN.UTF-8"},
			wantLANG:       "zh_CN.UTF-8",
			wantLCCTYPE:    "C",
			wantHasLCCTYPE: true,
		},
		{
			name:     "windows does not set LANG",
			goos:     "windows",
			base:     []string{"Path=C:\\Windows"},
			wantLANG: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := terminalEnv(tc.base, tc.goos)
			if got := envValue(env, "TERM"); got != "xterm-256color" {
				t.Errorf("TERM = %q, want xterm-256color", got)
			}
			if got := envValue(env, "COLORTERM"); got != "truecolor" {
				t.Errorf("COLORTERM = %q, want truecolor", got)
			}
			if got := envValue(env, "LANG"); got != tc.wantLANG {
				t.Errorf("LANG = %q, want %q", got, tc.wantLANG)
			}
			if got := hasEnvKey(env, "LC_CTYPE"); got != tc.wantHasLCCTYPE {
				t.Errorf("has LC_CTYPE = %v, want %v (env=%v)", got, tc.wantHasLCCTYPE, env)
			}
			if tc.wantHasLCCTYPE {
				if got := envValue(env, "LC_CTYPE"); got != tc.wantLCCTYPE {
					t.Errorf("LC_CTYPE = %q, want %q", got, tc.wantLCCTYPE)
				}
			}
			if got := envValue(env, "LC_ALL"); got != tc.wantLCALL {
				t.Errorf("LC_ALL = %q, want %q", got, tc.wantLCALL)
			}
		})
	}

	t.Run("deduplicates TERM case-insensitively on windows", func(t *testing.T) {
		env := terminalEnv([]string{"term=dumb", "COLORTERM=none", "Path=C:\\Windows"}, "windows")
		termCount := 0
		for _, kv := range env {
			if len(kv) >= 5 && (kv[:5] == "TERM=" || kv[:5] == "term=") {
				termCount++
			}
		}
		if termCount != 1 {
			t.Errorf("expected 1 TERM entry, got %d in %v", termCount, env)
		}
		if got := envValue(env, "TERM"); got != "xterm-256color" {
			t.Errorf("TERM = %q", got)
		}
		if got := envValue(env, "COLORTERM"); got != "truecolor" {
			t.Errorf("COLORTERM = %q", got)
		}
	})
}
