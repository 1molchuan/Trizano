package files

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"connectrpc.com/connect/v2"
)

// workspaces names directories as workspaces.
type workspaces map[string]string

func (ws workspaces) Path(name string) (string, error) {
	dir, ok := ws[name]
	if !ok {
		return "", connect.Errorf(connect.CodeNotFound, "%s not found", name)
	}
	return dir, nil
}

func TestRaw(t *testing.T) {
	dir := workspace(t, map[string]string{
		"docs/a.png":    "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"page.html":     "<script>alert(1)</script>",
		"a b;c.txt":     "0123456789",
		"sub/empty.bin": "",
	})
	srv := httptest.NewServer(Raw(workspaces{"workspaces/w": dir}))
	defer srv.Close()
	get := func(path string, query url.Values, header http.Header) (*http.Response, string) {
		t.Helper()
		query.Set("path", path)
		if !query.Has("workspace") {
			query.Set("workspace", "workspaces/w")
		}
		req, err := http.NewRequest("GET", srv.URL+"?"+query.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header = header
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res, string(body)
	}

	res, body := get("docs/a.png", url.Values{}, http.Header{})
	for key, want := range map[string]string{
		"Content-Type":                 "image/png",
		"Content-Disposition":          "inline; filename*=UTF-8''a.png",
		"X-Content-Type-Options":       "nosniff",
		"Content-Security-Policy":      "sandbox; default-src 'none'; img-src 'self' data:; media-src 'self'; style-src 'unsafe-inline'",
		"Cross-Origin-Resource-Policy": "same-origin",
		"Cache-Control":                "private, no-cache",
	} {
		if got := res.Header.Get(key); got != want {
			t.Errorf("%s: %q, want %q", key, got, want)
		}
	}
	if res.StatusCode != http.StatusOK || len(body) != 16 {
		t.Errorf("png: %d, %d bytes", res.StatusCode, len(body))
	}
	etag := res.Header.Get("ETag")
	if len(etag) < 6 || etag[:4] != `W/"1` {
		t.Errorf("ETag %q", etag)
	}

	if res, _ := get("docs/a.png", url.Values{"download": {"1"}}, http.Header{}); res.Header.Get("Content-Disposition") != "attachment; filename*=UTF-8''a.png" {
		t.Errorf("download: %s", res.Header.Get("Content-Disposition"))
	}
	if res, _ := get("page.html", url.Values{}, http.Header{}); res.Header.Get("Content-Disposition") != "attachment; filename*=UTF-8''page.html" {
		t.Errorf("html: %s", res.Header.Get("Content-Disposition"))
	}
	if res, _ := get("a b;c.txt", url.Values{}, http.Header{}); res.Header.Get("Content-Disposition") != "inline; filename*=UTF-8''a%20b%3Bc.txt" {
		t.Errorf("text: %s", res.Header.Get("Content-Disposition"))
	}
	if res, _ := get("docs/a.png", url.Values{}, http.Header{"If-None-Match": {etag}}); res.StatusCode != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", res.StatusCode)
	}
	if res, body := get("a b;c.txt", url.Values{}, http.Header{"Range": {"bytes=0-3"}}); res.StatusCode != http.StatusPartialContent || body != "0123" {
		t.Errorf("Range: %d %q", res.StatusCode, body)
	}
	for _, tc := range []struct {
		path, workspace string
		status          int
	}{
		{"sub", "", http.StatusBadRequest},
		{"../x", "", http.StatusBadRequest},
		{"missing", "", http.StatusNotFound},
		{"page.html", "workspaces/other", http.StatusNotFound},
	} {
		query := url.Values{}
		if tc.workspace != "" {
			query.Set("workspace", tc.workspace)
		}
		if res, _ := get(tc.path, query, http.Header{}); res.StatusCode != tc.status {
			t.Errorf("%s in %q: %d, want %d", tc.path, tc.workspace, res.StatusCode, tc.status)
		}
	}
}
