package git

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// direct runs the pull itself, as the node does when nothing else claims the
// work tree.
func direct(fn func() error) error { return fn() }

// remotePair makes a bare remote and two clones of it holding one pushed
// commit: a is the work tree the node serves, b another person's.
func remotePair(t *testing.T) (a, b string) {
	t.Helper()
	a = repo(t)
	commit(t, a, "first", map[string]string{"a.txt": "one\n"})
	bare := filepath.Join(t.TempDir(), "remote.git")
	gitT(t, a, "init", "-q", "--bare", "-b", "main", bare)
	gitT(t, a, "remote", "add", "origin", bare)
	gitT(t, a, "push", "-q", "-u", "origin", "main")
	b = filepath.Join(t.TempDir(), "b")
	gitT(t, a, "clone", "-q", bare, b)
	return a, b
}

// pushFrom commits in b and pushes it.
func pushFrom(t *testing.T, b, name, content string) {
	t.Helper()
	commit(t, b, "from b: "+name, map[string]string{name: content})
	gitT(t, b, "push", "-q")
}

func failure(t *testing.T, err error) *nodev1.GitRemoteFailure {
	t.Helper()
	ce := new(connect.Error)
	if !errors.As(err, &ce) || len(ce.Details()) != 1 {
		t.Fatalf("want one GitRemoteFailure detail: %v", err)
	}
	msg, uerr := connectproto.UnmarshalErrorDetail(ce.Details()[0])
	if uerr != nil {
		t.Fatal(uerr)
	}
	return msg.(*nodev1.GitRemoteFailure)
}

func TestFetchShowsNewCommits(t *testing.T) {
	a, b := remotePair(t)
	pushFrom(t, b, "b.txt", "x\n")
	if st, _ := Status(ctx, a); st.Behind != 0 {
		t.Fatalf("behind before the fetch: %d", st.Behind)
	}
	st, err := Fetch(ctx, a, "")
	if err != nil {
		t.Fatal(err)
	}
	if st.Behind != 1 || st.Ahead != 0 {
		t.Fatalf("after fetch: ahead %d behind %d", st.Ahead, st.Behind)
	}
	if _, err := Fetch(ctx, a, "nope"); connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("an unknown remote: %v", err)
	}
}

func TestPullFastForwards(t *testing.T) {
	a, b := remotePair(t)
	pushFrom(t, b, "b.txt", "x\n")
	_, st, err := Pull(ctx, a, direct)
	if err != nil {
		t.Fatal(err)
	}
	if st.Behind != 0 || st.Head == "" || gitT(t, a, "show", "HEAD:b.txt") != "x" {
		t.Fatalf("after pull: %+v", st)
	}
}

func TestPullRefusals(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, a, b string)
		code  connect.Code
		want  string
	}{
		{"diverged", func(t *testing.T, a, b string) {
			pushFrom(t, b, "b.txt", "x\n")
			commit(t, a, "local", map[string]string{"c.txt": "y\n"})
		}, connect.CodeAborted, "分叉"},
		{"local changes", func(t *testing.T, a, b string) {
			pushFrom(t, b, "a.txt", "from b\n")
			write(t, a, "a.txt", "mine\n")
		}, connect.CodeFailedPrecondition, "覆盖"},
		{"no upstream", func(t *testing.T, a, b string) { gitT(t, a, "checkout", "-q", "-b", "lonely") },
			connect.CodeFailedPrecondition, "上游"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b := remotePair(t)
			c.setup(t, a, b)
			_, _, err := Pull(ctx, a, direct)
			if connect.CodeOf(err) != c.code || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("pull: %v, want %v with %q", err, c.code, c.want)
			}
		})
	}
}

func TestSecondRemoteOperationIsRefused(t *testing.T) {
	a, _ := remotePair(t)
	entered, release := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		<-release
		http.Error(w, "gone", http.StatusInternalServerError)
	}))
	defer srv.Close()
	gitT(t, a, "remote", "set-url", "origin", srv.URL+"/r.git")
	done := make(chan error, 1)
	go func() { _, err := Fetch(ctx, a, ""); done <- err }()
	<-entered
	for _, err := range []error{
		func() error { _, err := Fetch(ctx, a, ""); return err }(),
		func() error { _, _, err := Pull(ctx, a, direct); return err }(),
		func() error { _, _, err := Push(ctx, a, false); return err }(),
	} {
		if connect.CodeOf(err) != connect.CodeAborted || !strings.Contains(err.Error(), "远程操作") {
			t.Fatalf("while a fetch runs: %v", err)
		}
	}
	close(release)
	<-done
}

func TestRemoteFailureKinds(t *testing.T) {
	a, _ := remotePair(t)
	t.Setenv("GIT_ASKPASS", "")
	t.Setenv("SSH_ASKPASS", "")
	login := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
		http.Error(w, "login", http.StatusUnauthorized)
	}))
	defer login.Close()

	gitT(t, a, "remote", "set-url", "origin", login.URL+"/r.git")
	_, err := Fetch(ctx, a, "")
	f := failure(t, err)
	if connect.CodeOf(err) != connect.CodeUnauthenticated || f.Kind != nodev1.GitRemoteFailure_KIND_AUTH || f.TerminalCommand != "git -C "+a+" fetch --prune" {
		t.Fatalf("a remote that wants a login: %v, %+v", err, f)
	}
	_, _, err = Pull(ctx, a, direct)
	if f := failure(t, err); f.TerminalCommand != "git -C "+a+" pull --ff-only --no-rebase" {
		t.Fatalf("pull's command: %+v", f)
	}
	_, _, err = Push(ctx, a, false)
	if f := failure(t, err); f.Kind != nodev1.GitRemoteFailure_KIND_AUTH || f.TerminalCommand != "git -C "+a+" push" {
		t.Fatalf("push's failure: %v, %+v", err, f)
	}

	gitT(t, a, "remote", "set-url", "origin", "http://127.0.0.1:1/r.git")
	_, err = Fetch(ctx, a, "")
	if f := failure(t, err); connect.CodeOf(err) != connect.CodeUnavailable || f.Kind != nodev1.GitRemoteFailure_KIND_NETWORK || f.TerminalCommand != "" {
		t.Fatalf("an unreachable remote: %v, %+v", err, f)
	}

	err = classify(connect.NewError(connect.CodeFailedPrecondition, "Host key verification failed.\nfatal: Could not read from remote repository."), "/my repo", []string{"push"})
	if f := failure(t, err); f.Kind != nodev1.GitRemoteFailure_KIND_HOST_KEY || !strings.HasPrefix(f.TerminalCommand, "git -C ") || !strings.Contains(f.TerminalCommand, "my repo") {
		t.Fatalf("a host key: %v, %+v", err, f)
	}
	plain := connect.NewError(connect.CodeFailedPrecondition, "fatal: repository 'x' does not exist")
	if classify(plain, a, []string{"fetch"}) != plain {
		t.Fatal("a failure of another kind keeps git's own message")
	}
}
