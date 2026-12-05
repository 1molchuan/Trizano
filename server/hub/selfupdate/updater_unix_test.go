//go:build !windows

package selfupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/internal/version"
)

func setTestVersion(t *testing.T, v string) {
	t.Helper()
	orig := version.Version
	version.Version = v
	t.Cleanup(func() { version.Version = orig })
}

func makeFakeAppDir(t *testing.T, ver string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.MkdirAll(filepath.Join(dir, "dist"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\necho %s\n", ver)
	if err := os.WriteFile(filepath.Join(dir, "trizano-carbon"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "trizano-h3"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func makeHubArchive(t *testing.T, ver string) []byte {
	t.Helper()
	top := fmt.Sprintf("trizano_%s_%s", runtime.GOOS, runtime.GOARCH)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	addFile := func(rel string, body []byte, mode int64) {
		hdr := &tar.Header{
			Name:     top + "/" + rel,
			Mode:     mode,
			Size:     int64(len(body)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}

	addFile("trizano-carbon", fmt.Appendf(nil, "#!/bin/sh\necho %s\n", ver), 0o755)
	addFile("trizano-h3", []byte("#!/bin/sh\n# "+ver+"\n"), 0o755)
	addFile("dist/trizano-h3_linux_amd64", []byte("node-"+ver), 0o755)

	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCheck(t *testing.T) {
	setTestVersion(t, "0.12.0")
	appDir := makeFakeAppDir(t, "0.12.0")

	var releaseTag, releaseBody, releaseURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("missing User-Agent header")
		}
		if r.URL.Path != "/repos/1molchuan/Trizano/releases/latest" {
			http.NotFound(w, r)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{
			"tag_name": releaseTag,
			"body":     releaseBody,
			"html_url": releaseURL,
		})
	}))
	defer srv.Close()

	u := New(Config{API: srv.URL, Download: srv.URL, AppDir: appDir})

	releaseTag = "v0.12.1"
	releaseBody = "- Hub 在线升级"
	releaseURL = "https://github.com/1molchuan/Trizano/releases/tag/v0.12.1"
	got, err := u.Check(context.Background())
	if err != nil {
		t.Fatalf("Check newer: %v", err)
	}
	if got.AvailableVersion != "0.12.1" || got.Notes != releaseBody || got.ReleaseUrl != releaseURL {
		t.Fatalf("unexpected release info: %+v", got)
	}
	if got.CheckedAt == 0 || got.CheckError != "" {
		t.Fatalf("unexpected check metadata: checked_at=%d check_error=%q", got.CheckedAt, got.CheckError)
	}

	releaseTag = "v0.12.0"
	got, err = u.Check(context.Background())
	if err != nil {
		t.Fatalf("Check same version: %v", err)
	}
	if got.AvailableVersion != "" {
		t.Fatalf("expected empty available_version for same version, got %q", got.AvailableVersion)
	}
}

func TestUpgrade(t *testing.T) {
	setTestVersion(t, "0.12.0")
	appDir := makeFakeAppDir(t, "0.12.0")
	archive := makeHubArchive(t, "0.12.1")
	sum := sha256.Sum256(archive)
	archiveName := fmt.Sprintf("trizano_0.12.1_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	sumsBody := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), archiveName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/1molchuan/Trizano/releases/latest":
			json.NewEncoder(w).Encode(map[string]string{
				"tag_name": "v0.12.1",
				"body":     "notes",
				"html_url": "https://example.invalid/v0.12.1",
			})
		case "/1molchuan/Trizano/releases/download/v0.12.1/SHA256SUMS":
			w.Write([]byte(sumsBody))
		case "/1molchuan/Trizano/releases/download/v0.12.1/" + archiveName:
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	restarted := make(chan struct{}, 1)
	u := New(Config{
		API:      srv.URL,
		Download: srv.URL,
		AppDir:   appDir,
		Restart:  func() { restarted <- struct{}{} },
	})
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := u.Upgrade("0.12.1"); err != nil {
		t.Fatalf("Upgrade: %v", err)
	}

	select {
	case <-restarted:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for Restart; state=%+v", u.State())
	}

	gotNew, err := os.ReadFile(filepath.Join(appDir, "trizano-carbon"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotNew), "echo 0.12.1") {
		t.Fatalf("AppDir does not have new binary: %q", string(gotNew))
	}

	gotPrev, err := os.ReadFile(filepath.Join(appDir+".prev", "trizano-carbon"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotPrev), "echo 0.12.0") {
		t.Fatalf(".prev does not have old binary: %q", string(gotPrev))
	}
}

func TestUpgradeChecksumMismatch(t *testing.T) {
	setTestVersion(t, "0.12.0")
	appDir := makeFakeAppDir(t, "0.12.0")
	archive := makeHubArchive(t, "0.12.1")
	archiveName := fmt.Sprintf("trizano_0.12.1_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	badSums := fmt.Sprintf("%s  %s\n", strings.Repeat("0", 64), archiveName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/1molchuan/Trizano/releases/latest":
			json.NewEncoder(w).Encode(map[string]string{"tag_name": "v0.12.1"})
		case "/1molchuan/Trizano/releases/download/v0.12.1/SHA256SUMS":
			w.Write([]byte(badSums))
		case "/1molchuan/Trizano/releases/download/v0.12.1/" + archiveName:
			w.Write(archive)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	failed := make(chan *hubv1.HubUpdate, 1)
	u := New(Config{
		API:      srv.URL,
		Download: srv.URL,
		AppDir:   appDir,
		Restart:  func() { t.Error("Restart should not be called on checksum mismatch") },
		OnChange: func(s *hubv1.HubUpdate) {
			if !s.Upgrading && s.UpgradeError != "" {
				select {
				case failed <- s:
				default:
				}
			}
		},
	})
	if _, err := u.Check(context.Background()); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := u.Upgrade("0.12.1"); err != nil {
		t.Fatalf("Upgrade: %v", err)
	}

	var st *hubv1.HubUpdate
	select {
	case st = <-failed:
	case <-time.After(10 * time.Second):
		t.Fatalf("timed out waiting for upgrade failure; state=%+v", u.State())
	}

	wantErr := archiveName + " 的 SHA-256 与 SHA256SUMS 不一致"
	if st.UpgradeError != wantErr {
		t.Fatalf("upgrade_error = %q, want %q", st.UpgradeError, wantErr)
	}
	gotApp, err := os.ReadFile(filepath.Join(appDir, "trizano-carbon"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotApp), "echo 0.12.0") {
		t.Fatalf("AppDir was modified on failure: %q", string(gotApp))
	}
}

func TestUpgradeUnsupportedExtraFile(t *testing.T) {
	setTestVersion(t, "0.12.0")
	appDir := makeFakeAppDir(t, "0.12.0")
	if err := os.WriteFile(filepath.Join(appDir, "extra.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	u := New(Config{AppDir: appDir})
	if st := u.State(); st.UnsupportedReason == "" {
		t.Fatal("expected non-empty unsupported_reason when AppDir has extra file")
	}
	err := u.Upgrade("0.12.1")
	if connect.CodeOf(err) != connect.CodeFailedPrecondition {
		t.Fatalf("Upgrade err = %v (code %v), want FAILED_PRECONDITION", err, connect.CodeOf(err))
	}
}
