package fixture

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The nodes' language services (LanguageService), as a node runs language
// servers for the files of a workspace: gopls serves the Go files, pyright
// the Python ones but is not installed. A document's diagnostics are an
// error for each "ERROR" in its text and a warning for each "WARN"; a hover
// names the word under the caret; a definition is each "func <word>" of
// the workspace's files; completions are those of alpha, beta (a snippet)
// and gamma (which resolving adds an import to) that the word typed starts. Its streams stay open only with Async:
// without it a call runs on the main thread, where the stream ends at once
// and the window holds no lease.

// langNode is the language service of one node.
type langNode struct {
	mu sync.Mutex
	// absent answers every call with Unimplemented, as a node too old.
	absent  bool
	servers []*nodev1.LanguageServerStatus
	docs    map[langKey]*langDoc
	// seeded are diagnostics of files no lease opened, as a server says of
	// the whole project.
	seeded map[langKey][]*nodev1.Diagnostic
	leases map[string]*langLease
	next   int
	// calls are what the clients asked, in order; refuse makes the next
	// change by edits fail as another client's text came first; delay holds
	// each change that long; busy counts the changes under way.
	calls      []string
	refuse     bool
	delay      time.Duration
	busy, most int
	// list numbers the completions and code actions given, labels are the
	// last completions' and actions the last code actions, by list.
	list    uint64
	labels  []string
	actions map[uint64][]fixtureAction
	// old answers the outline's and the code actions' calls with
	// Unimplemented (OldLanguageNode).
	old bool
	// slow holds the answers of inlay hints and workspace symbols
	// (SlowAnswers).
	slow time.Duration
}

type langKey struct{ workspace, path string }

// langDoc is an open document: its texts by version, the last one the
// current, and how many times the leases opened it.
type langDoc struct {
	texts map[int64]string
	last  int64
	opens map[string]int
}

func (d *langDoc) text() string { return d.texts[d.last] }

// langLease is a client's stream: what it has yet to be told.
type langLease struct {
	workspace string
	queue     []*nodev1.WatchLanguageResponse
	wake      chan struct{}
	end       error
}

func (l *langLease) push(res *nodev1.WatchLanguageResponse) {
	l.queue = append(l.queue, res)
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// langs are the nodes' language services, by node id.
type langs struct {
	mu    sync.Mutex
	nodes map[string]*langNode
}

func (l *langs) of(node string) *langNode {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.nodes == nil {
		l.nodes = map[string]*langNode{}
	}
	if l.nodes[node] == nil {
		l.nodes[node] = &langNode{servers: []*nodev1.LanguageServerStatus{gopls(), {
			Name: "pyright", Languages: []string{"python"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_MISSING,
			Error: "找不到 pyright-langserver", InstallHint: "npm install -g pyright", MemoryLimitBytes: 2 << 30,
		}}, docs: map[langKey]*langDoc{}, seeded: map[langKey][]*nodev1.Diagnostic{}, leases: map[string]*langLease{}, actions: map[uint64][]fixtureAction{}}
	}
	return l.nodes[node]
}

// gopls is the status of the sample's Go server, ready.
func gopls() *nodev1.LanguageServerStatus {
	return &nodev1.LanguageServerStatus{Name: "gopls", Languages: []string{"go"}, State: nodev1.LanguageServerState_LANGUAGE_SERVER_STATE_READY,
		Version: "v0.17.1", ResidentBytes: 182 << 20, MemoryLimitBytes: 2 << 30, CompletionTriggers: []string{"."}, Completion: true, Hover: true, Definition: true,
		DocumentSymbols: true, CodeActions: true, CodeActionKinds: []string{"quickfix", "refactor.extract", "refactor.inline", "source.organizeImports", "source.fixAll"},
		Rename: true, References: true, Implementation: true, TypeDefinition: true, SignatureHelp: true, SignatureTriggers: []string{"(", ","}, SignatureRetriggers: []string{")"},
		Formatting: true, RangeFormatting: true, InlayHints: true, WorkspaceSymbols: true}
}

// serverOf is the server of a path, "" for none.
func (n *langNode) serverOf(path string) string {
	switch {
	case strings.HasSuffix(path, ".go"):
		return "gopls"
	case strings.HasSuffix(path, ".py"):
		return "pyright"
	}
	return ""
}

func (n *langNode) status(name string) *nodev1.LanguageServerStatus {
	return n.servers[slices.IndexFunc(n.servers, func(s *nodev1.LanguageServerStatus) bool { return s.GetName() == name })]
}

// tell sends res to the leases of a workspace; n.mu is held.
func (n *langNode) tell(workspace string, res *nodev1.WatchLanguageResponse) {
	for _, l := range n.leases {
		if l.workspace == workspace {
			l.push(res)
		}
	}
}

// diagnose tells what the server finds in a document; n.mu is held.
func (n *langNode) diagnose(k langKey, d *langDoc) {
	n.tell(k.workspace, &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: &nodev1.DocumentDiagnostics{
		Server: n.serverOf(k.path), Path: k.path, Version: d.last, Sha256: shaOf(d.text()), Items: findProblems(d.text()),
	}}})
}

var problemWords = regexp.MustCompile(`ERROR|WARN`)

// findProblems are an error for each ERROR and a warning for each WARN.
func findProblems(text string) []*nodev1.Diagnostic {
	var out []*nodev1.Diagnostic
	for line, l := range strings.Split(text, "\n") {
		for _, m := range problemWords.FindAllStringIndex(l, -1) {
			d := &nodev1.Diagnostic{Range: span(line, m[0], line, m[1]), Severity: nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_ERROR,
				Message: "未定义：" + l[m[0]:m[1]], Source: "compiler", Code: "UndeclaredName"}
			if l[m[0]:m[1]] == "WARN" {
				d.Severity, d.Message, d.Source, d.Code = nodev1.DiagnosticSeverity_DIAGNOSTIC_SEVERITY_WARNING, "这里可能有问题：WARN", "vet", ""
			}
			out = append(out, d)
		}
	}
	return out
}

func span(l1, c1, l2, c2 int) *nodev1.Range {
	return &nodev1.Range{Start: &nodev1.Position{Line: int32(l1), Character: int32(c1)}, End: &nodev1.Position{Line: int32(l2), Character: int32(c2)}}
}

// NoLanguageService makes a node answer the language service's calls with
// Unimplemented, as a node of a version before it.
func NoLanguageService(act state.Actions, node string) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.absent = true
}

// SetLanguageServer replaces the status of a node's language server of the
// same name, which its leases are told.
func SetLanguageServer(act state.Actions, node string, st *nodev1.LanguageServerStatus) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.servers[slices.IndexFunc(n.servers, func(s *nodev1.LanguageServerStatus) bool { return s.GetName() == st.GetName() })] = st
	for _, l := range n.leases {
		l.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Status{Status: st}})
	}
}

// SeedDiagnostics has a server say what it finds in a file of a workspace no
// lease opened, of its text on disk.
func SeedDiagnostics(act state.Actions, node, workspace, path string, items ...*nodev1.Diagnostic) {
	a := act.(*actions)
	n := a.langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	k := langKey{workspace, path}
	n.seeded[k] = items
	n.tell(workspace, &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: &nodev1.DocumentDiagnostics{
		Server: n.serverOf(path), Path: path, Sha256: shaOf(a.disk.texts[fileKey{node, workspace, path}]), Items: items,
	}}})
}

// PublishDiagnostics has a server say what it finds in a version of an open
// document, as one that answers late.
func PublishDiagnostics(act state.Actions, node, workspace, path string, version int64, items ...*nodev1.Diagnostic) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	d := n.docs[langKey{workspace, path}]
	n.tell(workspace, &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: &nodev1.DocumentDiagnostics{
		Server: n.serverOf(path), Path: path, Version: version, Sha256: shaOf(d.texts[version]), Items: items,
	}}})
}

// DocumentText is the text a node holds of an open document and its version,
// 0 when it is not open.
func DocumentText(act state.Actions, node, workspace, path string) (string, int64) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	if d := n.docs[langKey{workspace, path}]; d != nil {
		return d.text(), d.last
	}
	return "", 0
}

// LanguageCalls are the calls the clients made of a node's language
// service, as "watch workspaces/trizano", "open src/main.go", "change src/main.go 3" (edits on version
// 3) or "change src/main.go text", and how many changes were under way at
// once at most.
func LanguageCalls(act state.Actions, node string) ([]string, int) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.calls), n.most
}

// RefuseChange makes the node refuse the next change by edits, as another
// client changed the document since; SlowChanges holds each change for d.
func RefuseChange(act state.Actions, node string) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.refuse = true
}

func SlowChanges(act state.Actions, node string, d time.Duration) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	n.delay = d
}

// DropLanguage ends a node's language streams, as the node restarting does:
// what the leases opened closes.
func DropLanguage(act state.Actions, node string) {
	n := act.(*actions).langs.of(node)
	n.mu.Lock()
	defer n.mu.Unlock()
	for _, l := range n.leases {
		l.end = connect.NewError(connect.CodeUnavailable, "节点已断开")
		l.push(nil)
	}
}

// languageClient is the LanguageService of a node, served from memory.
func (a *actions) languageClient(node string) nodev1connect.LanguageServiceClient {
	server := connect.NewServer()
	nodev1connect.RegisterLanguageServiceHandler(server, languageService{a: a, n: a.langs.of(node), node: node})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	return nodev1connect.NewLanguageServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: inMemory{mux}}, HubURL)))
}

type languageService struct {
	a    *actions
	n    *langNode
	node string
}

var errUnimplemented = connect.NewError(connect.CodeUnimplemented, "trizano.node.v1.LanguageService is not implemented")

// lock locks the node's service, failing as a node without it does.
func (s languageService) lock() error {
	s.n.mu.Lock()
	if s.n.absent {
		s.n.mu.Unlock()
		return errUnimplemented
	}
	return nil
}

func (s languageService) WatchLanguage(ctx context.Context, req *nodev1.WatchLanguageRequest, stream nodev1connect.LanguageServiceWatchLanguageServerStream) error {
	s.n.mu.Lock()
	s.n.calls = append(s.n.calls, "watch "+req.GetWorkspace())
	s.n.mu.Unlock()
	if err := s.lock(); err != nil {
		return err
	}
	if !s.a.async {
		s.n.mu.Unlock()
		return nil
	}
	s.n.next++
	id := fmt.Sprintf("lease-%d", s.n.next)
	l := &langLease{workspace: req.GetWorkspace(), wake: make(chan struct{}, 1)}
	s.n.leases[id] = l
	l.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Lease{Lease: id}})
	for _, st := range s.n.servers {
		l.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Status{Status: st}})
	}
	for k, items := range s.n.seeded {
		if k.workspace == req.GetWorkspace() {
			l.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: &nodev1.DocumentDiagnostics{
				Server: s.n.serverOf(k.path), Path: k.path, Sha256: shaOf(s.a.disk.texts[fileKey{s.node, k.workspace, k.path}]), Items: items,
			}}})
		}
	}
	s.n.mu.Unlock()
	defer func() {
		s.n.mu.Lock()
		defer s.n.mu.Unlock()
		delete(s.n.leases, id)
		for k, d := range s.n.docs {
			delete(d.opens, id)
			if len(d.opens) == 0 {
				delete(s.n.docs, k)
			}
		}
	}()
	for {
		s.n.mu.Lock()
		queue, end := l.queue, l.end
		l.queue = nil
		s.n.mu.Unlock()
		for _, res := range queue {
			if res == nil {
				return end
			}
			if err := stream.Send(res); err != nil {
				return err
			}
		}
		select {
		case <-l.wake:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// doc is the document a call names; n.mu is held.
func (s languageService) doc(ref *nodev1.DocumentRef) (langKey, *langDoc, error) {
	l := s.n.leases[ref.GetLease()]
	if l == nil {
		return langKey{}, nil, connect.NewError(connect.CodeFailedPrecondition, "租约已结束")
	}
	k := langKey{l.workspace, ref.GetPath()}
	return k, s.n.docs[k], nil
}

func (s languageService) RestartLanguageServer(_ context.Context, req *nodev1.RestartLanguageServerRequest) (*nodev1.RestartLanguageServerResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	s.n.calls = append(s.n.calls, "restart "+req.GetServer())
	st := gopls()
	st.Name = req.GetServer()
	s.n.servers[slices.IndexFunc(s.n.servers, func(o *nodev1.LanguageServerStatus) bool { return o.GetName() == st.GetName() })] = st
	for _, l := range s.n.leases {
		l.push(&nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Status{Status: st}})
	}
	return &nodev1.RestartLanguageServerResponse{}, nil
}

func (s languageService) OpenDocument(_ context.Context, req *nodev1.OpenDocumentRequest) (*nodev1.OpenDocumentResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, d, err := s.doc(req.GetDoc())
	if err != nil {
		return nil, err
	}
	s.n.calls = append(s.n.calls, "open "+k.path)
	server := s.n.serverOf(k.path)
	if server == "" {
		return &nodev1.OpenDocumentResponse{}, nil
	}
	if d == nil {
		d = &langDoc{texts: map[int64]string{}, opens: map[string]int{}}
		s.n.docs[k] = d
	}
	d.opens[req.GetDoc().GetLease()]++
	d.last++
	d.texts[d.last] = req.GetText()
	s.n.diagnose(k, d)
	return &nodev1.OpenDocumentResponse{Version: d.last, Server: server, Language: s.n.status(server).GetLanguages()[0]}, nil
}

func (s languageService) ChangeDocument(_ context.Context, req *nodev1.ChangeDocumentRequest) (*nodev1.ChangeDocumentResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	s.n.busy++
	s.n.most = max(s.n.most, s.n.busy)
	delay := s.n.delay
	s.n.mu.Unlock()
	time.Sleep(delay)
	s.n.mu.Lock()
	defer s.n.mu.Unlock()
	s.n.busy--
	k, d, err := s.doc(req.GetDoc())
	if err != nil {
		return nil, err
	}
	text := d.text()
	if req.Text != nil {
		s.n.calls = append(s.n.calls, "change "+k.path+" text")
		text = req.GetText()
	} else {
		s.n.calls = append(s.n.calls, fmt.Sprintf("change %s %d", k.path, req.GetBaseVersion()))
		if s.n.refuse || req.GetBaseVersion() != d.last {
			s.n.refuse = false
			return nil, connect.NewError(connect.CodeFailedPrecondition, "文档已被另一个窗口改过")
		}
		for _, e := range slices.Backward(req.GetEdits()) {
			from, to := offsetIn(text, e.GetRange().GetStart()), offsetIn(text, e.GetRange().GetEnd())
			text = text[:from] + e.GetText() + text[to:]
		}
	}
	d.last++
	d.texts[d.last] = text
	s.n.diagnose(k, d)
	return &nodev1.ChangeDocumentResponse{Version: d.last}, nil
}

// offsetIn is the byte offset of a position of UTF-8 bytes in text.
func offsetIn(text string, p *nodev1.Position) int {
	off := 0
	for range p.GetLine() {
		off += strings.IndexByte(text[off:], '\n') + 1
	}
	return off + int(p.GetCharacter())
}

func (s languageService) CloseDocument(_ context.Context, req *nodev1.CloseDocumentRequest) (*nodev1.CloseDocumentResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, d, err := s.doc(req.GetDoc())
	if err != nil {
		return nil, err
	}
	s.n.calls = append(s.n.calls, "close "+k.path)
	if d.opens[req.GetDoc().GetLease()]--; d.opens[req.GetDoc().GetLease()] == 0 {
		delete(d.opens, req.GetDoc().GetLease())
	}
	if len(d.opens) == 0 {
		delete(s.n.docs, k)
		s.n.tell(k.workspace, &nodev1.WatchLanguageResponse{Event: &nodev1.WatchLanguageResponse_Diagnostics{Diagnostics: &nodev1.DocumentDiagnostics{Server: s.n.serverOf(k.path), Path: k.path}}})
	}
	return &nodev1.CloseDocumentResponse{}, nil
}

// question is the text a question names, failing as the node does when its
// version is not the current one; n.mu is held.
func (s languageService) question(what string, ref *nodev1.DocumentRef, version int64) (langKey, string, error) {
	k, d, err := s.doc(ref)
	if err != nil {
		return k, "", err
	}
	s.n.calls = append(s.n.calls, fmt.Sprintf("%s %s %d", what, k.path, version))
	if d == nil || version != d.last {
		return k, "", connect.NewError(connect.CodeFailedPrecondition, "版本不是最新的")
	}
	return k, d.text(), nil
}

// wordAt is the word at a position of text, and where it starts and ends.
func wordAt(text string, p *nodev1.Position) (string, int, int) {
	line := strings.Split(text, "\n")[p.GetLine()]
	isWord := func(c byte) bool {
		return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	start, end := int(p.GetCharacter()), int(p.GetCharacter())
	for start > 0 && isWord(line[start-1]) {
		start--
	}
	for end < len(line) && isWord(line[end]) {
		end++
	}
	return line[start:end], start, end
}

func (s languageService) Hover(_ context.Context, req *nodev1.HoverRequest) (*nodev1.HoverResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("hover", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, start, end := wordAt(text, req.GetPosition())
	if word == "" {
		return &nodev1.HoverResponse{}, nil
	}
	line := req.GetPosition().GetLine()
	return &nodev1.HoverResponse{Contents: "```go\nfunc " + word + "()\n```\n\n**" + word + "** 的说明。", Markdown: true, Range: span(int(line), start, int(line), end)}, nil
}

func (s languageService) Definition(_ context.Context, req *nodev1.DefinitionRequest) (*nodev1.DefinitionResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	k, text, err := s.question("definition", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	word, _, _ := wordAt(text, req.GetPosition())
	if word == "Println" {
		return &nodev1.DefinitionResponse{Locations: []*nodev1.Location{{Path: "/usr/local/go/src/fmt/print.go", Range: span(313, 5, 313, 12)}}}, nil
	}
	// The workspace's files, an open document's text in place of the disk's.
	texts := map[string]string{}
	for fk, t := range s.a.disk.texts {
		if fk.node == s.node && (fk.workspace == k.workspace || fk.workspace == "" && strings.HasSuffix(fk.path, ".go")) {
			texts[fk.path] = t
		}
	}
	for dk, d := range s.n.docs {
		if dk.workspace == k.workspace {
			texts[dk.path] = d.text()
		}
	}
	var out []*nodev1.Location
	for _, path := range slices.Sorted(func(yield func(string) bool) {
		for p := range texts {
			if !yield(p) {
				return
			}
		}
	}) {
		for i, l := range strings.Split(texts[path], "\n") {
			if c := strings.Index(l, "func "+word+"("); c >= 0 {
				out = append(out, &nodev1.Location{Path: path, Range: span(i, c+5, i, c+5+len(word))})
			}
		}
	}
	return &nodev1.DefinitionResponse{Locations: out}, nil
}

func (s languageService) Complete(_ context.Context, req *nodev1.CompleteRequest) (*nodev1.CompleteResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("complete", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	_, start, _ := wordAt(text, req.GetPosition())
	p := req.GetPosition()
	word := span(int(p.GetLine()), start, int(p.GetLine()), int(p.GetCharacter()))
	typed := strings.Split(text, "\n")[p.GetLine()][start:p.GetCharacter()]
	s.n.list++
	res := &nodev1.CompleteResponse{List: s.n.list, Resolvable: true}
	for _, it := range []*nodev1.CompletionItem{
		{Label: "alpha", Kind: 6, Detail: "int", InsertText: "alpha", Insert: word, Replace: word},
		{Label: "beta", Kind: 3, Detail: "func(x int) string", InsertText: "beta(${1:x})$0", Snippet: true, Insert: word, Replace: word,
			Documentation: "**beta** 把数字变成文字。", Markdown: true},
		{Label: "gamma", Kind: 22, Detail: "strings.Builder", InsertText: "gamma", Insert: word, Replace: word},
	} {
		// The items are those the word typed starts, as a server filters.
		if strings.HasPrefix(it.GetLabel(), typed) {
			res.Items = append(res.Items, it)
		}
	}
	s.n.labels = nil
	for _, it := range res.Items {
		s.n.labels = append(s.n.labels, it.GetLabel())
	}
	return res, nil
}

func (s languageService) ResolveCompletion(_ context.Context, req *nodev1.ResolveCompletionRequest) (*nodev1.ResolveCompletionResponse, error) {
	if err := s.lock(); err != nil {
		return nil, err
	}
	defer s.n.mu.Unlock()
	_, text, err := s.question("resolve", req.GetDoc(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	return &nodev1.ResolveCompletionResponse{Item: resolved(text, s.n.labels[req.GetIndex()])}, nil
}

// resolved is what resolving adds to a completion of Complete's: its
// documentation, and to gamma the import of strings.
func resolved(text, label string) *nodev1.CompletionItem {
	it := &nodev1.CompletionItem{Label: label, Documentation: label + " 的说明。"}
	if label == "gamma" {
		line := strings.Count(text[:strings.Index(text, "import (")], "\n") + 1
		it.Documentation, it.Markdown = "gamma 需要导入 `strings`。", true
		it.AdditionalEdits = []*nodev1.TextEdit{{Range: span(line, 0, line, 0), Text: "\t\"strings\"\n"}}
	}
	return it
}
