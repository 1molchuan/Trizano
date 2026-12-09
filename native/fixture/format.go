package fixture

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/node/format"
)

// The nodes' format services (FormatService), as a node runs formatters: the
// node's own rules choose the formatter of a file (package format, on the
// node's settings), and the formatters it has are gofmt, ruff and black; the
// others are not installed. A formatter's work is trimming the lines' ends
// and ending the text with one newline, black also writing "double" quotes.

// installed are the formatters the sample nodes have.
var installed = []string{"gofmt", "ruff", "black"}

// formatNode is the format service of one node.
type formatNode struct {
	mu sync.Mutex
	// absent answers every call with Unimplemented, as a node too old.
	absent bool
	// slow makes a call that has less time than that fail as one that ran
	// over it.
	slow time.Duration
	// calls are the files formatted, as "path formatter", with the name the
	// request gave, "" when none.
	calls []string
	lists int
}

// formats are the nodes' format services, by node id.
type formats struct {
	mu    sync.Mutex
	nodes map[string]*formatNode
}

func (f *formats) of(node string) *formatNode {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.nodes == nil {
		f.nodes = map[string]*formatNode{}
	}
	if f.nodes[node] == nil {
		f.nodes[node] = &formatNode{}
	}
	return f.nodes[node]
}

// NoFormatService makes a node answer the format service's calls with
// Unimplemented, as a node of a version before it.
func NoFormatService(act state.Actions, node string) {
	n := act.(*actions).formats.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.absent = true
}

// SlowFormatters makes the node's formatters take d: a call whose context
// ends sooner fails with DEADLINE_EXCEEDED.
func SlowFormatters(act state.Actions, node string, d time.Duration) {
	n := act.(*actions).formats.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.slow = d
}

// FormatCalls are the files a node was asked to format, as "path formatter"
// (formatter "" when the request named none), and how many times it was asked
// which formatters a file has.
func FormatCalls(act state.Actions, node string) ([]string, int) {
	n := act.(*actions).formats.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.calls), n.lists
}

// formatClient is the FormatService of a node, answering from memory.
type formatClient struct {
	a    *actions
	n    *formatNode
	node *state.Node
}

var _ nodev1connect.FormatServiceClient = formatClient{}

func (a *actions) formatClient(node *state.Node) formatClient {
	return formatClient{a, a.formats.of(node.ID), node}
}

// languages are the language ids of the sample's extensions.
var languages = map[string]string{".go": "go", ".py": "python", ".ts": "typescript", ".js": "javascript", ".json": "json", ".md": "markdown"}

func (c formatClient) resolve(path string) (format.Resolution, map[string]*nodev1.FormatterSettings, error) {
	if c.n.absent {
		return format.Resolution{}, nil, connect.NewError(connect.CodeUnimplemented, "trizano.node.v1.FormatService is not implemented")
	}
	ns := c.node.Settings.Peek()
	table := format.Table(ns.GetFormatters())
	ext := strings.ToLower(path[strings.LastIndex(path, "."):])
	return format.Resolve(table, ns.GetFormatDefault(), path, languages[ext], func(name string) bool { return slices.Contains(installed, name) }), table, nil
}

func (c formatClient) FormatFile(ctx context.Context, req *nodev1.FormatFileRequest) (*nodev1.FormatFileResponse, error) {
	c.n.mu.Lock()
	defer c.n.mu.Unlock()
	res, table, err := c.resolve(req.GetPath())
	if err != nil {
		return nil, err
	}
	c.n.calls = append(c.n.calls, req.GetPath()+" "+req.GetFormatter())
	name := req.GetFormatter()
	if name == "" {
		if res.Err != nil {
			return nil, res.Err
		}
		name = res.Chosen
	}
	if !slices.Contains(installed, name) {
		return nil, connect.Errorf(connect.CodeFailedPrecondition, "这台机器上没有找到 %s（格式化器 %s 要用它）", table[name].GetCommand()[0], name)
	}
	if dl, ok := ctx.Deadline(); ok && c.n.slow > time.Until(dl) {
		return nil, connect.Errorf(connect.CodeDeadlineExceeded, "格式化器 %s 超过 10 秒还没结束，已停止", name)
	}
	if strings.Contains(req.GetText(), "SYNTAX ERROR") {
		return nil, connect.Errorf(connect.CodeAborted, "格式化器 %s 失败（exit status 2）：\n%s:1:1: expected declaration", name, req.GetPath())
	}
	return &nodev1.FormatFileResponse{Text: fakeFormat(name, req.GetText()), Formatter: name}, nil
}

func (c formatClient) ListFormatters(_ context.Context, req *nodev1.ListFormattersRequest) (*nodev1.ListFormattersResponse, error) {
	c.n.mu.Lock()
	defer c.n.mu.Unlock()
	res, table, err := c.resolve(req.GetPath())
	if err != nil {
		return nil, err
	}
	c.n.lists++
	out := &nodev1.ListFormattersResponse{DefaultKey: format.DefaultKey(req.GetPath()), Configured: res.Configured}
	for _, name := range res.Candidates {
		out.Formatters = append(out.Formatters, &nodev1.FormatterInfo{Name: name, Title: format.Title(name), Program: table[name].GetCommand()[0],
			Installed: slices.Contains(installed, name), Selected: name == res.Chosen})
	}
	return out, nil
}

// fakeFormat is what the sample formatters make of a text.
func fakeFormat(name, text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	out := strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
	if name == "black" {
		out = strings.ReplaceAll(out, "'", `"`)
	}
	return out
}
