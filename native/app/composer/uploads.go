package composer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// file is a file to attach: its bytes, or a path to read them from (one
// dropped or copied in a file manager, or the browser backend's copy of a
// dropped file).
type file struct {
	name, mimeType string
	data           []byte
	path           string
}

// upload stores a file with a node as an attachment, as uploadAttachment
// of web/src/lib/uploads.ts posts it to /nodes/{node}/attachments.
func upload(ctx context.Context, client *http.Client, nodeURL string, f file) (*Uploaded, error) {
	data := f.data
	if f.path != "" {
		var err error
		if data, err = os.ReadFile(f.path); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, nodeURL+"/attachments?name="+url.QueryEscape(f.name), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if f.mimeType != "" {
		req.Header.Set("Content-Type", f.mimeType)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		msg := strings.TrimSpace(string(body))
		if msg == "" {
			msg = fmt.Sprintf("上传失败（%d）", res.StatusCode)
		}
		return nil, errors.New(msg)
	}
	var up Uploaded
	return &up, json.Unmarshal(body, &up)
}

// attachmentURL is where a node serves a stored attachment.
func attachmentURL(nodeURL, id string) string { return nodeURL + "/attachments/" + url.PathEscape(id) }

// fetch reads what url serves.
func fetch(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return io.ReadAll(res.Body)
}

func isImage(mimeType string) bool { return strings.HasPrefix(strings.ToLower(mimeType), "image/") }

// mimeOf is the type of a file by its name's extension, as a browser types
// the files it is given.
func mimeOf(name string) string {
	t, _, _ := strings.Cut(mime.TypeByExtension(filepath.Ext(name)), ";")
	return t
}

// named gives a file without a name, as an image pasted, one of its type
// and the time, as ensureName does.
func named(f file, now time.Time) file {
	if f.name == "" || f.name == "image.png" {
		kind := "file"
		if isImage(f.mimeType) {
			kind = "image"
		}
		f.name = kind + "-" + now.Format("0102-150405") + extOf(f.mimeType)
	}
	return f
}

// extOf is extOfMime.
func extOf(mimeType string) string {
	t, _, _ := strings.Cut(strings.ToLower(mimeType), ";")
	return map[string]string{
		"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp", "image/bmp": ".bmp",
		"application/pdf": ".pdf", "text/plain": ".txt",
	}[strings.TrimSpace(t)]
}

// formatBytes is formatBytes of web/src/lib/format.ts: 512 B, 1.5 KB.
func formatBytes(n int64) string {
	v := float64(n)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	u := 0
	for v >= 1024 && u < len(units)-1 {
		v /= 1024
		u++
	}
	if u == 0 {
		return strconv.FormatInt(n, 10) + " B"
	}
	return strconv.FormatFloat(float64(int64(v*10+0.5))/10, 'f', -1, 64) + " " + units[u]
}
