package fixture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The files the editor reads and writes, and the review of them: what is on
// disk, and the baseline of each file an agent changed, as the node keeps
// them. A file awaits review while its baseline and the disk differ.

// readLimit is how much of a file ReadFile returns, as the node's 1 MiB.
const readLimit = 1 << 20

// fileKey names a file of a node's workspace.
type fileKey struct{ node, workspace, path string }

// baseline is a file's text before the changes under review; a file the
// review adds has none.
type baseline struct {
	text   string
	exists bool
}

// disk is the files' texts and their baselines. A file that is not plain
// UTF-8 has an entry in encodings too.
type disk struct {
	texts     map[fileKey]string
	bases     map[fileKey]baseline
	revs      map[[2]string]uint64
	undo      map[[2]string]reviewUndo
	encodings map[fileKey]*encoded
	// drifted are the workspaces whose baseline was taken at a commit that
	// is no longer HEAD.
	drifted map[[2]string]bool
	// ops is the state of renaming, moving, copying and deleting (fileops.go).
	ops *fileOps
	// search is the state of the streamed content search (search.go).
	search *searchStream
	// asked is what the file services were asked (stat.go).
	asked *fileLog
}

// encoded is how a sample file is on disk: the encoding it is in, and whether
// bytes of it are damaged, which reading shows as replacement characters.
type encoded struct {
	encoding string
	lossy    bool
}

// encodedFiles are the sample files in other encodings, by path in the
// workspace trizano: what the node's file service would make of old files
// from a Windows machine.
var encodedFiles = map[string]struct {
	text string
	encoded
}{
	"docs/legacy-gbk.txt":    {"这是一个用 GBK 保存的旧文件。\n第二行也是中文。\n", encoded{encoding: "gb18030"}},
	"docs/legacy-utf16.txt":  {"UTF-16 小端，带字节序标记。\nsecond line\n", encoded{encoding: "utf-16le"}},
	"docs/legacy-bom.txt":    {"带 BOM 的 UTF-8 文件。\n", encoded{encoding: "utf-8-bom"}},
	"docs/legacy-broken.txt": {"这个文件里有 \ufffd 无法识别的字节。\n", encoded{encoding: "utf-8", lossy: true}},
}

// The sample files, of mac-mini's workspace trizano: a plain file, one with
// changes under review, a new one, the scripts, an image and one too long to
// read whole.
const (
	mainGo = `package main

import (
	"fmt"
	"os"
)

// greeting is what the program says first.
const greeting = "你好，Trizano"

// main prints the greeting and the arguments.
func main() {
	fmt.Println(greeting)
	for i, arg := range os.Args[1:] {
		fmt.Printf("%d: %s\n", i, arg)
	}
}
`
	serverBase = `package server

import "net/http"

// Server serves the hub.
type Server struct {
	addr string
}

// New makes a server.
func New(addr string) *Server {
	return &Server{addr: addr}
}

// Run serves until it fails.
func (s *Server) Run() error {
	return http.ListenAndServe(s.addr, nil)
}

// Addr is where it listens.
func (s *Server) Addr() string { return s.addr }
`
	serverNow = `package server

import (
	"log"
	"net/http"
)

// Server serves the hub.
type Server struct {
	addr string
}

// New makes a server.
func New(addr string) *Server {
	return &Server{addr: addr}
}

// Run serves until it fails, and logs why.
func (s *Server) Run() error {
	err := http.ListenAndServe(s.addr, nil)
	log.Printf("server stopped: %v", err)
	return err
}
`
	featureGo = `package server

// Feature is a feature behind a flag.
type Feature struct {
	Name    string
	Enabled bool
}
`
	scriptsJSON = `{
  "scripts": [{ "name": "build", "command": "make build" }]
}
`
)

func newDisk() disk {
	ws := func(path string) fileKey { return fileKey{"mac-mini", "workspaces/trizano", path} }
	out := func(path string) fileKey { return fileKey{"mac-mini", "", path} }
	d := disk{
		texts: map[fileKey]string{
			ws("src/main.go"): mainGo, ws("src/server.go"): serverNow, ws("src/feature.go"): featureGo,
			ws(".trizano/scripts.json"): scriptsJSON, ws("logo.png"): "\x89PNG",
			// The agents' files: those in the workspace by their absolute
			// paths, the others outside any workspace.
			ws("/Users/me/trizano/CLAUDE.md"): "# CLAUDE.md\n\n不写防御性代码。\n", ws("/Users/me/trizano/.claude/rules/ui.md"): "界面文案用中文。\n",
			out("/Users/me/.claude/CLAUDE.md"): "# 全局约定\n\n始终用中文回答。\n", out("/Users/me/.codex/AGENTS.md"): "# 全局 Codex 约定\n",
			out("/Users/me/.claude/projects/-Users-me-trizano/memory/MEMORY.md"): "- 主工作区常有别的会话在改\n",
			ws("logs/huge.log"): strings.Repeat("2026-12-08T10:00:00Z info a line of the log, again and again\n", readLimit/60+100),
		},
		bases: map[fileKey]baseline{ws("src/server.go"): {serverBase, true}, ws("src/feature.go"): {}},
		revs:  map[[2]string]uint64{},
		undo:  map[[2]string]reviewUndo{},
		// The workspace notes was checked out at another branch since its
		// baseline, and nobody changed a file.
		drifted:   map[[2]string]bool{{"mac-mini", "workspaces/notes"}: true},
		encodings: map[fileKey]*encoded{}, ops: &fileOps{}, search: &searchStream{}, asked: &fileLog{},
	}
	for p, f := range encodedFiles {
		d.texts[ws(p)], d.encodings[ws(p)] = f.text, &f.encoded
	}
	for p, text := range sampleFiles() {
		d.texts[ws(p)] = text
	}
	for p, text := range extraFiles {
		d.texts[ws(p)] = text
	}
	return d
}

func shaOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// changed counts a change of a workspace's files.
func (d disk) changed(k fileKey) { d.revs[[2]string{k.node, k.workspace}]++ }

// SetFile writes a file of a node's workspace as something else than the
// window would, as an agent or another device.
func SetFile(act state.Actions, node, workspace, path, text string) {
	d := act.(*actions).disk
	k := fileKey{node, workspace, path}
	d.texts[k] = text
	d.changed(k)
}

// File is a file's text on disk, and whether it is there.
func File(act state.Actions, node, workspace, path string) (string, bool) {
	text, ok := act.(*actions).disk.texts[fileKey{node, workspace, path}]
	return text, ok
}

func (f files) key(workspace, path string) fileKey { return fileKey{f.n.ID, workspace, path} }

func (f files) ReadFile(_ context.Context, req *nodev1.ReadFileRequest) (*nodev1.ReadFileResponse, error) {
	f.a.disk.log("ReadFile " + req.GetPath())
	text, ok := f.a.disk.texts[f.key(req.GetWorkspace(), req.GetPath())]
	switch {
	case !ok:
		return nil, connect.NewError(connect.CodeNotFound, "没有这个文件："+req.GetPath())
	case func() bool { _, binary := mimeOf(req.GetPath()); return binary }():
		m, _ := mimeOf(req.GetPath())
		return &nodev1.ReadFileResponse{MimeType: m, Binary: true}, nil
	case len(text) > readLimit:
		return &nodev1.ReadFileResponse{MimeType: "text/plain; charset=utf-8", Text: text[:readLimit], Truncated: true}, nil
	}
	res := &nodev1.ReadFileResponse{MimeType: "text/plain; charset=utf-8", Text: text, Sha256: shaOf(text), Encoding: "utf-8"}
	if e := f.a.disk.encodings[f.key(req.GetWorkspace(), req.GetPath())]; e != nil {
		res.Encoding, res.Lossy = e.encoding, e.lossy
	}
	if as := req.GetEncoding(); as != "" && as != res.Encoding {
		// Read as what it is not: the characters that do not fit are lost, or
		// come out as others.
		res.Encoding = as
		res.Text, res.Lossy = misread(text, as)
	}
	return res, nil
}

// misread is the text of a file read as an encoding it is not in: every
// character that is not ASCII is replaced, by U+FFFD where the encoding is
// UTF-8 (lossy), by another character elsewhere.
func misread(text, encoding string) (string, bool) {
	utf8 := strings.HasPrefix(encoding, "utf-8")
	return strings.Map(func(r rune) rune {
		switch {
		case r < 0x80:
			return r
		case utf8:
			return '\ufffd'
		}
		return 'Ã'
	}, text), utf8
}

// encodingNames are how the node's error calls the encodings.
var encodingNames = map[string]string{"utf-8": "UTF-8", "utf-8-bom": "UTF-8 with BOM", "utf-16le": "UTF-16 LE", "utf-16be": "UTF-16 BE",
	"gb18030": "GB18030", "big5": "Big5", "shift-jis": "Shift JIS", "latin-1": "ISO-8859-1"}

// holds fails as the node does for the first character the encoding cannot
// hold; the fixture's encodings but Latin-1 hold everything.
func holds(text, encoding string) error {
	if encoding != "latin-1" {
		return nil
	}
	line, col := 1, 1
	for _, r := range text {
		switch {
		case r > 0xff:
			return connect.Errorf(connect.CodeInvalidArgument, "%s 无法表示字符 %q（第 %d 行第 %d 列），未保存", encodingNames[encoding], r, line, col)
		case r == '\n':
			line, col = line+1, 1
		default:
			col++
		}
	}
	return nil
}

// WriteFile refuses to write over a file changed since it was read, as the
// node does, unless forced.
func (f files) WriteFile(_ context.Context, req *nodev1.WriteFileRequest) (*nodev1.WriteFileResponse, error) {
	k := f.key(req.GetWorkspace(), req.GetPath())
	held, ok := f.a.disk.texts[k]
	if !ok {
		held = ""
	}
	if !req.GetForce() && (ok && req.GetExpectedSha256() != shaOf(held) || !ok && req.GetExpectedSha256() != "") {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "文件已被修改")
	}
	if err := holds(req.GetText(), req.GetEncoding()); err != nil {
		return nil, err
	}
	if as := req.GetEncoding(); as != "" {
		f.a.disk.encodings[k] = &encoded{encoding: as}
	} else if e := f.a.disk.encodings[k]; e != nil {
		e.lossy = false
	}
	f.a.disk.texts[k] = req.GetText()
	f.a.disk.changed(k)
	f.touched(req.GetPath(), req.GetText())
	return &nodev1.WriteFileResponse{Sha256: shaOf(req.GetText())}, nil
}

// ReadExternalFile reads a file outside the workspaces, the agents' own.
func (f files) ReadExternalFile(_ context.Context, req *nodev1.ReadExternalFileRequest) (*nodev1.ReadExternalFileResponse, error) {
	text, ok := f.a.disk.texts[f.key("", req.GetPath())]
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, "没有这个文件："+req.GetPath())
	}
	return &nodev1.ReadExternalFileResponse{MimeType: "text/plain; charset=utf-8", Text: text, Sha256: shaOf(text)}, nil
}

// WriteExternalFile refuses, as WriteFile does, to write over a file changed
// since it was read.
func (f files) WriteExternalFile(_ context.Context, req *nodev1.WriteExternalFileRequest) (*nodev1.WriteExternalFileResponse, error) {
	k := f.key("", req.GetPath())
	held, ok := f.a.disk.texts[k]
	if ok && req.GetExpectedSha256() != shaOf(held) || !ok && req.GetExpectedSha256() != "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "文件已被修改")
	}
	f.a.disk.texts[k] = req.GetText()
	f.touched(req.GetPath(), req.GetText())
	return &nodev1.WriteExternalFileResponse{Sha256: shaOf(req.GetText())}, nil
}

// review is the ReviewService of a node of the fixture's.
type review struct {
	nodev1connect.ReviewServiceClient
	a *actions
	n *state.Node
}

func (r review) review(workspace string) *nodev1.Review {
	d := r.a.disk
	ws := [2]string{r.n.ID, workspace}
	rv := &nodev1.Review{Workspace: workspace, Rev: d.revs[ws], Availability: nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE, HeadDrifted: d.drifted[ws]}
	for k, b := range d.bases {
		text, ok := d.texts[k]
		if k.node != r.n.ID || k.workspace != workspace || ok == b.exists && text == b.text {
			continue
		}
		f := &nodev1.ReviewFile{Path: k.path, Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE}
		switch {
		case !b.exists:
			f.Kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD
		case !ok:
			f.Kind = nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE
		}
		f.Added, f.Removed = lineChanges(b.text, text)
		rv.Files = append(rv.Files, f)
	}
	slices.SortFunc(rv.Files, func(a, b *nodev1.ReviewFile) int { return strings.Compare(a.GetPath(), b.GetPath()) })
	return rv
}

// lineChanges counts the lines of now that before lacks, and the other way.
func lineChanges(before, now string) (added, removed int32) {
	count := func(text string) map[string]int32 {
		n := map[string]int32{}
		for _, l := range strings.SplitAfter(text, "\n") {
			if l != "" {
				n[l]++
			}
		}
		return n
	}
	b, n := count(before), count(now)
	for l, c := range n {
		added += max(0, c-b[l])
	}
	for l, c := range b {
		removed += max(0, c-n[l])
	}
	return added, removed
}

func (r review) GetTurnChanges(context.Context, *nodev1.GetTurnChangesRequest) (*nodev1.GetTurnChangesResponse, error) {
	return &nodev1.GetTurnChangesResponse{UnavailableReason: "示例会话没有历史检查点。"}, nil
}

func (r review) GetReview(_ context.Context, req *nodev1.GetReviewRequest) (*nodev1.GetReviewResponse, error) {
	return &nodev1.GetReviewResponse{Review: r.review(req.GetWorkspace())}, nil
}

func (r review) GetReviewFile(_ context.Context, req *nodev1.GetReviewFileRequest) (*nodev1.GetReviewFileResponse, error) {
	k := fileKey{r.n.ID, req.GetWorkspace(), req.GetPath()}
	text, ok := r.a.disk.texts[k]
	b, tracked := r.a.disk.bases[k]
	if !tracked {
		b = baseline{text, ok}
	}
	res := &nodev1.GetReviewFileResponse{BaseText: b.text, BaseExists: b.exists, Text: text, Exists: ok}
	if ok {
		res.Sha256 = shaOf(text)
	}
	if b.exists {
		res.BaseSha256 = shaOf(b.text)
	}
	return res, nil
}

// paths are the files a request names, those awaiting review when it names
// none.
func (r review) paths(workspace string, named []string) []string {
	if len(named) > 0 {
		return named
	}
	var all []string
	for _, f := range r.review(workspace).GetFiles() {
		all = append(all, f.GetPath())
	}
	return all
}

type reviewUndo struct {
	token string
	files map[fileKey]*nodev1.GetReviewFileResponse
}

func (r review) DecideReview(ctx context.Context, req *nodev1.DecideReviewRequest) (*nodev1.DecideReviewResponse, error) {
	d := r.a.disk
	ws := [2]string{r.n.ID, req.Workspace}
	if req.ExpectedRev != d.revs[ws] || len(req.Paths) == 0 {
		return nil, connect.NewError(connect.CodeAborted, "待审阅内容已变化")
	}
	before := make(map[fileKey]*nodev1.GetReviewFileResponse)
	for _, p := range req.Paths {
		k := fileKey{r.n.ID, req.Workspace, p}
		f, err := r.GetReviewFile(ctx, &nodev1.GetReviewFileRequest{Workspace: req.Workspace, Path: p})
		if err != nil {
			return nil, err
		}
		if _, ok := d.bases[k]; !ok || req.ExpectedSha256 != nil && *req.ExpectedSha256 != f.Sha256 ||
			req.ExpectedBaseSha256 != nil && *req.ExpectedBaseSha256 != f.BaseSha256 {
			return nil, connect.NewError(connect.CodeAborted, "文件已变化")
		}
		before[k] = f
	}
	switch {
	case req.ResultText != nil:
		k := fileKey{r.n.ID, req.Workspace, req.Paths[0]}
		if req.Reject {
			d.texts[k] = *req.ResultText
		} else {
			d.bases[k] = baseline{*req.ResultText, true}
		}
		if d.bases[k].text == d.texts[k] {
			delete(d.bases, k)
		}
		d.changed(k)
	case req.Reject:
		if _, err := r.RejectFiles(ctx, &nodev1.RejectFilesRequest{Workspace: req.Workspace, Paths: req.Paths}); err != nil {
			return nil, err
		}
	default:
		if _, err := r.AcceptFiles(ctx, &nodev1.AcceptFilesRequest{Workspace: req.Workspace, Paths: req.Paths}); err != nil {
			return nil, err
		}
	}
	token := strconv.FormatUint(d.revs[ws], 10)
	d.undo[ws] = reviewUndo{token, before}
	return &nodev1.DecideReviewResponse{Review: r.review(req.Workspace), UndoToken: token}, nil
}

func (r review) UndoReview(_ context.Context, req *nodev1.UndoReviewRequest) (*nodev1.UndoReviewResponse, error) {
	d := r.a.disk
	ws := [2]string{r.n.ID, req.Workspace}
	u, ok := d.undo[ws]
	if !ok || req.UndoToken != u.token || strconv.FormatUint(d.revs[ws], 10) != u.token {
		return nil, connect.NewError(connect.CodeAborted, "文件已变化，无法撤销")
	}
	for k, f := range u.files {
		d.bases[k] = baseline{f.BaseText, f.BaseExists}
		if f.Exists {
			d.texts[k] = f.Text
		} else {
			delete(d.texts, k)
		}
		d.changed(k)
	}
	delete(d.undo, ws)
	return &nodev1.UndoReviewResponse{Review: r.review(req.Workspace)}, nil
}

func (r review) AcceptFiles(_ context.Context, req *nodev1.AcceptFilesRequest) (*nodev1.AcceptFilesResponse, error) {
	for _, p := range r.paths(req.GetWorkspace(), req.GetPaths()) {
		k := fileKey{r.n.ID, req.GetWorkspace(), p}
		delete(r.a.disk.bases, k)
		r.a.disk.changed(k)
	}
	return &nodev1.AcceptFilesResponse{Review: r.review(req.GetWorkspace())}, nil
}

// RejectFiles puts the baselines back on disk, deleting the files the review
// adds.
func (r review) RejectFiles(_ context.Context, req *nodev1.RejectFilesRequest) (*nodev1.RejectFilesResponse, error) {
	for _, p := range r.paths(req.GetWorkspace(), req.GetPaths()) {
		k := fileKey{r.n.ID, req.GetWorkspace(), p}
		if b := r.a.disk.bases[k]; b.exists {
			r.a.disk.texts[k] = b.text
		} else {
			delete(r.a.disk.texts, k)
		}
		delete(r.a.disk.bases, k)
		r.a.disk.changed(k)
	}
	return &nodev1.RejectFilesResponse{Review: r.review(req.GetWorkspace())}, nil
}

// SetReviewBase moves a file's baseline, unless it moved since the client
// read it.
func (r review) SetReviewBase(_ context.Context, req *nodev1.SetReviewBaseRequest) (*nodev1.SetReviewBaseResponse, error) {
	k := fileKey{r.n.ID, req.GetWorkspace(), req.GetPath()}
	b, tracked := r.a.disk.bases[k]
	if !tracked {
		b.text, b.exists = r.a.disk.texts[k]
	}
	if b.exists && req.GetExpectedBaseSha256() != shaOf(b.text) || !b.exists && req.GetExpectedBaseSha256() != "" {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "审阅基线已变化")
	}
	r.a.disk.bases[k] = baseline{req.GetBaseText(), true}
	if r.a.disk.texts[k] == req.GetBaseText() {
		delete(r.a.disk.bases, k)
	}
	r.a.disk.changed(k)
	return &nodev1.SetReviewBaseResponse{Review: r.review(req.GetWorkspace()), BaseSha256: shaOf(req.GetBaseText())}, nil
}

// ResetReview takes the baseline anew from the disk: nothing awaits review,
// and HEAD is where the baseline was taken.
func (r review) ResetReview(_ context.Context, req *nodev1.ResetReviewRequest) (*nodev1.ResetReviewResponse, error) {
	d := r.a.disk
	for k := range d.bases {
		if k.node == r.n.ID && k.workspace == req.GetWorkspace() {
			delete(d.bases, k)
		}
	}
	delete(d.drifted, [2]string{r.n.ID, req.GetWorkspace()})
	d.changed(fileKey{r.n.ID, req.GetWorkspace(), ""})
	return &nodev1.ResetReviewResponse{Review: r.review(req.GetWorkspace())}, nil
}
