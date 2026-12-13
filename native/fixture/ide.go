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
// the workspace's files, and the files of its discussion modes.

const (
	// modesManifest, triageScript and brokenScript are the workspace trizano's
	// own modes (discussion.go lists them): a valid one and one that fails.
	modesManifest = ".trizano/discussion-modes.json"
	triageScript  = ".trizano/modes/triage.star"
	brokenScript  = ".trizano/modes/broken.star"
)

const (
	modesJSON  = "{\n  \"modes\": [\n    { \"id\": \"triage\", \"title\": \"故障分诊\", \"script\": \"modes/triage.star\" },\n    { \"id\": \"broken\", \"title\": \"坏掉的模式\", \"script\": \"modes/broken.star\" }\n  ]\n}\n"
	triageStar = "def run(room):\n    room.ask(\"分派排查\")\n"
)

func init() {
	// The broken script has the line its error names, the twelfth.
	extraFiles = map[string]string{modesManifest: modesJSON, triageScript: triageStar, brokenScript: strings.Repeat("# 一行\n", 11) + "def run(room): foo\n"}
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
