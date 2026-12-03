package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
)

// The fake workspace: main.go is as its baseline, app.go awaits review
// with two changes.
const (
	mainText = "package main\n\nfunc main() {}\n"
	appBase  = "package main\n\nfunc a() int { return 1 }\n\nfunc b() {}\n\nfunc c() {}\n\nfunc d() int { return 4 }\n"
	appText  = "package main\n\nfunc a() int { return 10 }\n\nfunc b() {}\n\nfunc c() {}\n\nfunc d() int { return 40 }\n"
)

// fakeNode serves the fake workspace and hands the tests what it was asked
// to write.
type fakeNode struct {
	nodev1connect.UnimplementedFileServiceHandler
	nodev1connect.UnimplementedReviewServiceHandler
	writes chan *nodev1.WriteFileRequest
	bases  chan *nodev1.SetReviewBaseRequest
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func review() *nodev1.Review {
	return &nodev1.Review{Workspace: "workspaces/w", Rev: 1, Availability: nodev1.ReviewAvailability_REVIEW_AVAILABILITY_AVAILABLE,
		Files: []*nodev1.ReviewFile{{Path: "app.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE, Added: 2, Removed: 2}}}
}

func (f *fakeNode) ListDirectory(context.Context, *nodev1.ListDirectoryRequest) (*nodev1.ListDirectoryResponse, error) {
	return &nodev1.ListDirectoryResponse{Directory: &nodev1.FileInfo{Directory: true},
		Entries: []*nodev1.FileInfo{{Path: "app.go"}, {Path: "main.go"}}}, nil
}

func (f *fakeNode) ReadFile(_ context.Context, req *nodev1.ReadFileRequest) (*nodev1.ReadFileResponse, error) {
	return &nodev1.ReadFileResponse{File: &nodev1.FileInfo{Path: req.Path}, Text: mainText, Sha256: sum(mainText)}, nil
}

func (f *fakeNode) WriteFile(_ context.Context, req *nodev1.WriteFileRequest) (*nodev1.WriteFileResponse, error) {
	f.writes <- req
	return &nodev1.WriteFileResponse{File: &nodev1.FileInfo{Path: req.Path}, Sha256: sum(req.Text)}, nil
}

func (f *fakeNode) GetReview(context.Context, *nodev1.GetReviewRequest) (*nodev1.GetReviewResponse, error) {
	return &nodev1.GetReviewResponse{Review: review()}, nil
}

func (f *fakeNode) GetReviewFile(context.Context, *nodev1.GetReviewFileRequest) (*nodev1.GetReviewFileResponse, error) {
	return &nodev1.GetReviewFileResponse{BaseText: appBase, BaseExists: true, BaseSha256: sum(appBase),
		Text: appText, Exists: true, Sha256: sum(appText)}, nil
}

func (f *fakeNode) SetReviewBase(_ context.Context, req *nodev1.SetReviewBaseRequest) (*nodev1.SetReviewBaseResponse, error) {
	f.bases <- req
	return &nodev1.SetReviewBaseResponse{Review: review(), BaseSha256: sum(req.BaseText)}, nil
}

// start serves the fake node on a unix socket, as the node serves its
// owner socket, and opens the app on it in a tester.
func start(t *testing.T) (*fakeNode, *ui.Tester) {
	f := &fakeNode{writes: make(chan *nodev1.WriteFileRequest, 1), bases: make(chan *nodev1.SetReviewBaseRequest, 1)}
	server := connect.NewServer()
	nodev1connect.RegisterFileServiceHandler(server, f)
	nodev1connect.RegisterReviewServiceHandler(server, f)
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	socket := filepath.Join(t.TempDir(), "node.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &httptest.Server{Listener: ln, Config: &http.Server{Handler: mux, Protocols: new(http.Protocols)}}
	srv.Config.Protocols.SetUnencryptedHTTP2(true)
	srv.Start()
	t.Cleanup(srv.Close)
	a := newApp(dialNode(socket), &nodev1.Workspace{Name: "workspaces/w", Title: "demo"})
	return f, ui.NewTester(a.view, 1400, 900)
}

// Saving an edited file writes it over the text it was read as.
func TestSaveWritesOverReadHash(t *testing.T) {
	f, tt := start(t)
	if err := tt.Click("main.go"); err != nil {
		t.Fatal(err)
	}
	tt.Type("// edited ")
	tt.Key(ui.Cmd, ui.KeyS)
	select {
	case req := <-f.writes:
		if req.ExpectedSha256 != sum(mainText) || req.Text != "// edited "+mainText || req.Force {
			t.Errorf("WriteFile(%q, expected %s, force %v), want expected %s", req.Text, req.ExpectedSha256, req.Force, sum(mainText))
		}
	default:
		t.Fatalf("Cmd+S wrote nothing; texts %q", tt.Texts())
	}
}

// Keeping one change of a file awaiting review makes its new lines, and
// only them, the baseline's.
func TestKeepHunkSetsBase(t *testing.T) {
	f, tt := start(t)
	for _, s := range []string{"app.go", "下一处", "接受"} {
		if err := tt.Click(s); err != nil {
			t.Fatalf("click %s: %v; texts %q", s, err, tt.Texts())
		}
		// The diff takes the keyboard as it is next built, and then shows
		// the actions on the change with the caret.
		tt.Frame()
	}
	select {
	case req := <-f.bases:
		want := "package main\n\nfunc a() int { return 10 }\n\nfunc b() {}\n\nfunc c() {}\n\nfunc d() int { return 4 }\n"
		if req.Path != "app.go" || req.BaseText != want || req.ExpectedBaseSha256 != sum(appBase) {
			t.Errorf("SetReviewBase(%s, %q, expected %s), want %q over %s", req.Path, req.BaseText, req.ExpectedBaseSha256, want, sum(appBase))
		}
	default:
		t.Fatal("keeping the change set no baseline")
	}
}
