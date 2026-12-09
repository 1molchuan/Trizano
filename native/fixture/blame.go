package fixture

import (
	"context"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The lineHistory of two sample files of Mac mini's trizano, for the editor's
// marks beside the line numbers and its blame: the text the index and HEAD
// hold of each (no change is staged), and which commit made each of their
// lines. What is on disk then differs: the lines that match a line of the
// index keep its commit, the others are not committed.

// commitSpec is a commit of the lineHistory, which age ago made the lines.
type commitSpec struct {
	author, email, subject string
	age                    time.Duration
}

const blameDay = 24 * time.Hour

// lineHistory is a file as the index and HEAD hold it, and the commit of each of
// its lines, by their index in commits.
type lineHistory struct {
	index   string
	commits []commitSpec
	lines   []int
}

var (
	me, lin, wang = "me", "林二", "王三"

	// The sample commits: a year and more ago, a month and a half, hours.
	first  = commitSpec{me, "me@example.com", "chore: start the sample program", 400 * blameDay}
	second = commitSpec{lin, "lin@example.com", "fix: say hello in Chinese", 45 * blameDay}
	third  = commitSpec{wang, "wang@example.com", "feat: print the greeting", 3 * time.Hour}
)

// lineHistories are the files with a lineHistory, by their path in the workspace.
var lineHistories = map[string]lineHistory{
	"src/main.go": {
		index: "package main\n// Deprecated.\n\nimport (\n\t\"fmt\"\n)\n\n// greeting is what the program says first.\nconst greeting = \"你好\"\n// TODO: remove.\n\n" +
			"// main prints the greeting.\nfunc main() {\n\tfmt.Println(greeting)\n}\n",
		commits: []commitSpec{first, second, third},
		lines:   []int{0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 2, 2, 2, 2},
	},
	"src/server.go": {
		index:   serverBase,
		commits: []commitSpec{first, second},
		lines:   []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 1, 1, 1, 1, 1, 1, 1},
	},
}

// blamed is who made each line of text, the lines of the lineHistory's index
// that are in text kept: the lines of a longest run of lines text has in
// common with the index, in order.
func (h lineHistory) blamed(text string) (ranges []*nodev1.BlameRange, commits []*nodev1.BlameCommit, now time.Time) {
	now = time.Now()
	old, cur := strings.SplitAfter(h.index, "\n"), strings.SplitAfter(text, "\n")
	// SplitAfter ends with "" after a final newline.
	old, cur = slices.DeleteFunc(old, func(l string) bool { return l == "" }), slices.DeleteFunc(cur, func(l string) bool { return l == "" })
	// The longest common subsequence by the table of its lengths.
	table := make([][]int, len(old)+1)
	for i := range table {
		table[i] = make([]int, len(cur)+1)
	}
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(cur) - 1; j >= 0; j-- {
			if old[i] == cur[j] {
				table[i][j] = table[i+1][j+1] + 1
			} else {
				table[i][j] = max(table[i+1][j], table[i][j+1])
			}
		}
	}
	origin := make([]int, len(cur))
	for i, j := 0, 0; j < len(cur); {
		switch {
		case i < len(old) && old[i] == cur[j]:
			origin[j] = h.lines[i]
			i, j = i+1, j+1
		case i < len(old) && table[i+1][j] >= table[i][j+1]:
			i++
		default:
			origin[j] = -1
			j++
		}
	}
	for _, c := range h.commits {
		commits = append(commits, &nodev1.BlameCommit{
			Sha: strings.Repeat(string(rune('a'+len(commits))), 40), Author: c.author, AuthorEmail: c.email,
			AuthorTime: timestamppb.New(now.Add(-c.age)), Subject: c.subject,
		})
	}
	for line, c := range origin {
		if last := len(ranges) - 1; last >= 0 && ranges[last].GetUncommitted() == (c < 0) && (c < 0 || int(ranges[last].GetCommit()) == c) {
			ranges[last].Count++
			continue
		}
		ranges = append(ranges, &nodev1.BlameRange{Start: int32(line), Count: 1, Uncommitted: c < 0, Commit: int32(max(c, 0))})
	}
	return ranges, commits, now
}

// GitRequests is how many times a node's GitService was asked to read a file
// of the index and to blame one: what typing in the editor must not add to.
func GitRequests(act state.Actions) (reads, blames int) {
	r := act.(*actions).repo
	return r.reads, r.blames
}

func (g gitService) ReadGitFile(_ context.Context, req *nodev1.ReadGitFileRequest) (*nodev1.ReadGitFileResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	r.reads++
	h, ok := lineHistories[req.GetPath()]
	if !ok || req.GetRev() != "" && req.GetRev() != "HEAD" {
		return &nodev1.ReadGitFileResponse{}, nil
	}
	return &nodev1.ReadGitFileResponse{Exists: true, Text: h.index}, nil
}

func (g gitService) BlameFile(_ context.Context, req *nodev1.BlameFileRequest) (*nodev1.BlameFileResponse, error) {
	r := g.repoOf(req.GetWorkspace())
	r.blames++
	h, ok := lineHistories[req.GetPath()]
	if !ok {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "文件尚未加入 Git")
	}
	text := g.a.disk.texts[fileKey{"mac-mini", req.GetWorkspace(), req.GetPath()}]
	ranges, commits, _ := h.blamed(text)
	return &nodev1.BlameFileResponse{Head: r.commits[0].GetSha(), Sha256: shaOf(text), Ranges: ranges, Commits: commits}, nil
}
