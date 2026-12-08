package ide

import (
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The pure side of the source control view (scm.ts).

// Change is a file's change that is not none.
type Change = nodev1.GitChange

// Entry is a file in one of the two groups, and its change there.
type Entry struct {
	File   *nodev1.GitFile
	Change Change
}

// Badge is a change's letter, its color's name in the theme and its words.
type Badge struct {
	Letter string
	Tone   string
	Label  string
}

// Tones name the colors of the badges: warning, success, destructive, info.
const (
	toneWarning     = "warning"
	toneSuccess     = "success"
	toneDestructive = "destructive"
	toneInfo        = "info"
)

var badges = map[Change]Badge{
	nodev1.GitChange_GIT_CHANGE_MODIFIED:     {"M", toneWarning, "已修改"},
	nodev1.GitChange_GIT_CHANGE_ADDED:        {"A", toneSuccess, "新增"},
	nodev1.GitChange_GIT_CHANGE_DELETED:      {"D", toneDestructive, "已删除"},
	nodev1.GitChange_GIT_CHANGE_RENAMED:      {"R", toneInfo, "已重命名"},
	nodev1.GitChange_GIT_CHANGE_COPIED:       {"C", toneInfo, "已复制"},
	nodev1.GitChange_GIT_CHANGE_TYPE_CHANGED: {"T", toneWarning, "类型变更"},
	nodev1.GitChange_GIT_CHANGE_UNTRACKED:    {"U", toneSuccess, "未跟踪"},
	nodev1.GitChange_GIT_CHANGE_CONFLICTED:   {"!", toneDestructive, "冲突"},
}

// BadgeOf is the badge of a change that is not none.
func BadgeOf(c Change) Badge { return badges[c] }

// SplitFiles splits the status's files into the staged and the unstaged; a
// file changed in both is in both.
func SplitFiles(files []*nodev1.GitFile) (staged, unstaged []Entry) {
	none := nodev1.GitChange_GIT_CHANGE_UNSPECIFIED
	for _, f := range files {
		if f.GetStaged() != none {
			staged = append(staged, Entry{f, f.GetStaged()})
		}
		if f.GetUnstaged() != none {
			unstaged = append(unstaged, Entry{f, f.GetUnstaged()})
		}
	}
	return staged, unstaged
}

// UnstagePaths are the paths to unstage a staged file by: a rename's old
// path too, so that the index drops the old entry.
func UnstagePaths(f *nodev1.GitFile) []string {
	if f.GetFromPath() != "" {
		return []string{f.GetFromPath(), f.GetPath()}
	}
	return []string{f.GetPath()}
}
