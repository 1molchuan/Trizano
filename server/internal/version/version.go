// Package version reports and compares build versions. Release versions are
// injected via -ldflags "-X github.com/1molchuan/1molchuan-code/server/internal/version.Version=…".
package version

import (
	"cmp"
	"strconv"
	"strings"
)

var Version = "0.0.0-dev"

// IsRelease reports whether v strictly matches MAJOR.MINOR.PATCH with ASCII digits.
// Any other string (including -dev suffixes) is treated as a development build.
func IsRelease(v string) bool {
	_, _, _, ok := parseRelease(v)
	return ok
}

// Compare orders two release versions as -1, 0, or 1. It is only meaningful
// when IsRelease(a) && IsRelease(b).
func Compare(a, b string) int {
	aMaj, aMin, aPat, aOK := parseRelease(a)
	bMaj, bMin, bPat, bOK := parseRelease(b)
	if !aOK || !bOK {
		return cmp.Compare(a, b)
	}
	if c := cmp.Compare(aMaj, bMaj); c != 0 {
		return c
	}
	if c := cmp.Compare(aMin, bMin); c != 0 {
		return c
	}
	return cmp.Compare(aPat, bPat)
}

func parseRelease(v string) (major, minor, patch int, ok bool) {
	p1, rest, ok := strings.Cut(v, ".")
	if !ok {
		return 0, 0, 0, false
	}
	p2, p3, ok := strings.Cut(rest, ".")
	if !ok || strings.Contains(p3, ".") {
		return 0, 0, 0, false
	}
	major, ok1 := parseDigits(p1)
	minor, ok2 := parseDigits(p2)
	patch, ok3 := parseDigits(p3)
	if !ok1 || !ok2 || !ok3 {
		return 0, 0, 0, false
	}
	return major, minor, patch, true
}

func parseDigits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}
