package fixture

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the IDE window asks of a node beyond what the panes did: a search of
// the workspace's files, and the discussion modes of its .trizano.

const (
	// modesManifest and debateScript are the workspace trizano's own modes,
	// of which one is valid and one is broken.
	modesManifest = ".trizano/discussion-modes.json"
	debateScript  = ".trizano/modes/debate.star"
	brokenScript  = ".trizano/modes/broken.star"
)

const (
	modesJSON = `{
  "modes": [
    { "id": "debate", "title": "辩论", "script": "modes/debate.star" },
    { "id": "broken", "title": "坏掉的模式", "script": "modes/broken.star" }
  ]
}
`
	debateStar = "def run(room):\n    room.ask(\"开场陈述\")\n"
	brokenStar = "def run(room):\n    room.ask(\n"
)

func init() {
	extraFiles = map[string]string{modesManifest: modesJSON, debateScript: debateStar, brokenScript: brokenStar}
}

// extraFiles are files of the workspace trizano besides those of newDisk, which
// add themselves to it.
var extraFiles map[string]string

// SearchContent finds the lines of the workspace's files that have the query,
// by path, as many as MaxMatches allows.
func (f files) SearchContent(_ context.Context, req *nodev1.SearchContentRequest) (*nodev1.SearchContentResponse, error) {
	pattern := req.GetQuery()
	if !req.GetRegex() {
		pattern = regexp.QuoteMeta(pattern)
	}
	if req.GetWholeWord() {
		pattern = `\b(?:` + pattern + `)\b`
	}
	if !req.GetCaseSensitive() {
		pattern = "(?i)" + pattern
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "正则表达式无效："+err.Error())
	}
	limit := int(req.GetMaxMatches())
	if limit == 0 {
		limit = 500
	}
	res := &nodev1.SearchContentResponse{}
	var paths []string
	for k := range f.a.disk.texts {
		if k.node == f.n.ID && k.workspace == req.GetWorkspace() && !strings.HasPrefix(k.path, "/") {
			paths = append(paths, k.path)
		}
	}
	slices.Sort(paths)
	count := 0
	for _, p := range paths {
		group := &nodev1.ContentMatchGroup{Path: p}
		for i, line := range strings.Split(f.a.disk.texts[f.key(req.GetWorkspace(), p)], "\n") {
			at := re.FindAllStringIndex(line, -1)
			if len(at) == 0 {
				continue
			}
			if count++; count > limit {
				res.Truncated = true
				break
			}
			m := &nodev1.LineMatch{Line: int32(i + 1), Text: line}
			for _, r := range at {
				m.Ranges = append(m.Ranges, &nodev1.IntRange{Start: int32(r[0]), End: int32(r[1])})
			}
			group.Matches = append(group.Matches, m)
		}
		if len(group.Matches) > 0 {
			res.Files = append(res.Files, group)
		}
		if res.Truncated {
			break
		}
	}
	return res, nil
}

// ListDiscussionModes lists a built-in mode and the two of the workspace's own.
func (s sessions) ListDiscussionModes(context.Context, *nodev1.ListDiscussionModesRequest) (*nodev1.ListDiscussionModesResponse, error) {
	roles := []*nodev1.DiscussionRole{{Id: "speaker", Label: "发言人", MinCount: 1}, {Id: "chair", Label: "主持", IsChair: true, MinCount: 1, MaxCount: 1}}
	defaults := &nodev1.DiscussionBudget{MaxRounds: 3}
	return &nodev1.ListDiscussionModesResponse{Modes: []*nodev1.DiscussionModeInfo{
		{Mode: &nodev1.DiscussionMode{Id: "committee", Title: "委员会", Roles: roles, Defaults: defaults}, Source: "builtin"},
		{Mode: &nodev1.DiscussionMode{Id: "debate", Title: "辩论", Roles: roles, Defaults: defaults, Script: "modes/debate.star"}, Source: "workspace", Path: modesManifest},
		{Mode: &nodev1.DiscussionMode{Id: "broken", Title: "坏掉的模式", Script: "modes/broken.star"}, Source: "workspace", Path: modesManifest,
			Error: "modes/broken.star:2:5: 括号没有闭合"},
	}}, nil
}

// PreviewDiscussion runs a mode dry: the stages of its trial run.
func (s sessions) PreviewDiscussion(context.Context, *nodev1.PreviewDiscussionRequest) (*nodev1.PreviewDiscussionResponse, error) {
	return &nodev1.PreviewDiscussionResponse{Graph: &nodev1.DiscussionGraph{Stages: []string{"开场陈述", "交叉质询", "总结"}, Width: 400, Height: 300}}, nil
}
