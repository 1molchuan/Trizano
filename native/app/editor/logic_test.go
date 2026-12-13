package editor

// The web's tests of the editor's pure logic, case for case: language.test.ts,
// hunks.test.ts (on MyGo's changes: lines from 0, the ends past the last) and
// theme.test.ts. models.test.ts is TestPoolDirtyTracking in view_test.go.

import (
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
)

func TestShebangLanguages(t *testing.T) {
	for line, want := range map[string]string{
		"#!/bin/bash":                     "bash",
		"#!/usr/bin/env python3":          "python",
		"#!/usr/bin/env -S python3.12 -u": "python",
		"#!/usr/bin/env FOO=1 node":       "javascript",
		"#!/usr/bin/env tsx":              "typescript",
		"#!/usr/bin/ruby3.2":              "ruby",
		"not a shebang":                   "",
		"#!/usr/bin/env unknown-tool":     "",
	} {
		if got := langFromShebang(line); got != want {
			t.Errorf("langFromShebang(%q) = %q, want %q", line, got, want)
		}
	}
}

func TestShebangOnlyWithoutPathLanguage(t *testing.T) {
	// The buffer's first line, without its CR, as firstLineOf gives it.
	if got := Detect("bin/deploy", editor.NewBuffer("#!/usr/bin/env python3\r\nprint(1)").Line(0)); got != "python" {
		t.Errorf("bin/deploy: %q", got)
	}
	if got := Detect("script.sh", "#!/usr/bin/env python3"); got != "sh" {
		t.Errorf("script.sh: %q", got)
	}
	if got := Detect("README", "hello"); got != "" {
		t.Errorf("README: %q", got)
	}
}

// TestAcceptAndRejectHunks finds each change with MyGo's diff, as the review
// does, accepts it into the baseline (acceptHunk), and rejects it with the
// diff's Revert, as the review does.
func TestAcceptAndRejectHunks(t *testing.T) {
	for _, c := range []struct {
		name               string
		original, modified string
		hunk               editor.DiffHunk
	}{
		{"modification in the middle", "a\nb\nc\nd", "a\nB1\nB2\nd", editor.DiffHunk{OldStart: 1, OldEnd: 3, NewStart: 1, NewEnd: 3}},
		{"insertion", "a\nc", "a\nb1\nb2\nc", editor.DiffHunk{OldStart: 1, OldEnd: 1, NewStart: 1, NewEnd: 3}},
		{"deletion", "a\nb1\nb2\nc", "a\nc", editor.DiffHunk{OldStart: 1, OldEnd: 3, NewStart: 1, NewEnd: 1}},
		{"insertion at the start", "b\nc", "a\nb\nc", editor.DiffHunk{OldStart: 0, OldEnd: 0, NewStart: 0, NewEnd: 1}},
		{"deletion at the start", "a\nb\nc", "b\nc", editor.DiffHunk{OldStart: 0, OldEnd: 1, NewStart: 0, NewEnd: 0}},
		{"modification at the start", "a\nb", "A\nb", editor.DiffHunk{OldStart: 0, OldEnd: 1, NewStart: 0, NewEnd: 1}},
		{"insertion at the end", "a\nb", "a\nb\nc\nd", editor.DiffHunk{OldStart: 2, OldEnd: 2, NewStart: 2, NewEnd: 4}},
		{"deletion at the end", "a\nb\nc", "a\nb", editor.DiffHunk{OldStart: 2, OldEnd: 3, NewStart: 2, NewEnd: 2}},
		{"modification at the end", "a\nb", "a\nB", editor.DiffHunk{OldStart: 1, OldEnd: 2, NewStart: 1, NewEnd: 2}},
	} {
		d := &editor.DiffState{Old: editor.NewBuffer(c.original), New: editor.NewBuffer(c.modified), Editable: true}
		if hs := d.Hunks(); len(hs) != 1 || hs[0] != c.hunk {
			t.Errorf("%s: hunks %+v, want %+v", c.name, hs, c.hunk)
			continue
		}
		if got := acceptHunk(c.original, c.modified, c.hunk); got != c.modified {
			t.Errorf("%s: accepted %q, want %q", c.name, got, c.modified)
		}
		d.Revert(0)
		if got := d.New.String(); got != c.original {
			t.Errorf("%s: rejected %q, want %q", c.name, got, c.original)
		}
	}
}

func TestModeOf(t *testing.T) {
	for _, c := range []struct {
		viewingDisk, hasDisk, reviewing, hasBase, baseExists bool
		want                                                 Mode
	}{
		{false, false, true, true, false, ReviewNew},
		{false, false, true, true, true, Review},
		{false, false, false, true, false, Normal},
		{true, true, true, true, false, DiskDiff},
	} {
		if got := modeOf(c.viewingDisk, c.hasDisk, c.reviewing, c.hasBase, c.baseExists); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// TestColorsMapThemeVars maps the palette's properties, light and dark, onto
// the editor's and the diff's colors, keeping the code's colors of Shiki's.
func TestColorsMapThemeVars(t *testing.T) {
	for _, dark := range []bool{false, true} {
		v, _ := theme.Derive(theme.Codex, theme.Custom{}, dark)
		th := colors(v, dark, false, false, &settings.CodeColors{})
		for name, got := range map[string]any{
			"--background": th.Background, "--muted-foreground": th.LineNumber, "--foreground": th.Cursor,
			"--accent": th.ActiveLine, "--info-surface": th.Selection, "--border": th.IndentGuide, "--border-strong": th.ActiveIndentGuide,
			"--diff-addition-foreground": th.Added, "--diff-deletion-foreground": th.Deleted,
		} {
			if got != v.Color(name) {
				t.Errorf("dark %v: %s is %v, want %v", dark, name, got, v.Color(name))
			}
		}
		if th.Tokens != theme.Editor.Tokens || th.Text != theme.CodeText(dark) {
			t.Errorf("dark %v: the code's colors changed", dark)
		}
	}
}
