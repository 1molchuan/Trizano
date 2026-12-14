package fixture

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	xlsxsample "github.com/1molchuan/trizano/native/app/xlsx/sample"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The files pane's side of the files: the folders of a workspace as the node
// lists them, what ReadFile says of a file by its kind, and what the hub's
// /nodes/{node}/raw and /media serve of their bytes, with Range.

// The sample files the pane shows by kind, of mac-mini's workspace trizano.
const (
	readmeMd = "# Trizano\n\n一台常开的 hub 统一管理多台机器上的编码智能体。\n\n![界面截图](docs/shot.png)\n\n详见 [使用指南](docs/guide.md)，代码在 `src/main.go`。\n\n```go\nfmt.Println(\"你好\")\n```\n"
	guideMd  = "# 使用指南\n\n回到 [README](../README.md)。\n\n- 打开文件\n- 修改并保存\n"
	utilGo   = "package util\n\n// Join joins the words.\nfunc Join(a, b string) string { return a + b }\n"
	makefile = "build:\n\tgo build ./...\n"
	// demoSnippets is a workspace's snippet file in VS Code's format: one for
	// Go, one for every language, and one that wraps the selection.
	demoSnippets = `{
  // 示例工作区片段，VS Code 也读这个文件。
  "表驱动测试": {
    "scope": "go",
    "prefix": ["tdt", "tabletest"],
    "body": [
      "func Test${1:Name}(t *testing.T) {",
      "\ttests := []struct{ name string }{",
      "\t\t{name: \"${2:case}\"},",
      "\t}",
      "\tfor _, tt := range tests {",
      "\t\tt.Run(tt.name, func(t *testing.T) {",
      "\t\t\t$0",
      "\t\t})",
      "\t}",
      "}"
    ],
    "description": "表驱动测试"
  },
  "文件头": {
    "prefix": "hdr",
    "body": ["// $TM_FILENAME: ${1:说明}", "// $CURRENT_YEAR $WORKSPACE_NAME"],
    "description": "文件头注释，所有语言"
  },
  "用 if 包裹": {
    "scope": "go,typescript",
    "prefix": "wif",
    "body": ["if ${1:ok} {", "\t$TM_SELECTED_TEXT", "}"],
    "description": "用 if 包裹选区"
  },
  "请求方法": {
    "scope": "typescript",
    "prefix": "method",
    "body": "method: '${1|GET,POST,PUT|}'",
    "description": "请求方法，三选一"
  }
}
`
	// outlineMd has headings six levels deep, one of Setext's, a "#" in front
	// matter and in code, which are none, and a heading twice.
	outlineMd = "---\ntitle: 架构说明\ntags: [design]\n# 这一行不是标题\n---\n\n# 架构说明\n\n概述。\n\n## 总体设计\n\n### 进程\n\n#### hub\n\n##### 事件同步\n\n###### 回放窗口\n\n```sh\n# 这是代码里的注释\ngo test ./...\n```\n\n#### node\n\n### 路由\n\n按路径前缀转发。\n\n## 授权\n\n设备配对\n---\n\n### 进程\n\n## 附录\n\n    # 缩进代码块里的 #\n"
)

// sampleFiles are the files added to the workspace trizano besides those of
// files.go: by path, with the bytes of those that are not text (see bytesOf).
func sampleFiles() map[string]string {
	long := &strings.Builder{}
	for i := 1; i <= 300; i++ {
		fmt.Fprintf(long, "func line%03d() int { return %d }\n", i, i)
	}
	return map[string]string{
		"README.md": readmeMd, "Makefile": makefile, "docs/guide.md": guideMd, "docs/outline.md": outlineMd, "docs/shot.png": "\x89PNG shot", "docs/poster.png": "\x89PNG poster", "docs/spec.pdf": samplePDFMarker,
		"assets/budget.xlsx": "PK xlsx", "docs/report.docx": sampleDocxMarker, "assets/clip.mp4": "mp4", "assets/song.mp3": "mp3", "bin/tool.bin": "\x00\x01\x02 tool", "src/util/helpers.go": utilGo,
		"src/util/strings.go": "package util\n", "src/long.go": long.String(), "node_modules/left-pad/index.js": "module.exports = 1\n",
		"big/a.txt": "a\n", "big/b.txt": "b\n", ".vscode/demo.code-snippets": demoSnippets,
	}
}

// sampleDirs are folders with nothing in them, and truncated those whose listing
// is cut short.
var (
	sampleDirs = []string{"empty"}
	truncated  = map[string]bool{"big": true}
)

// mimes are the types of the files the node does not read as text.
var mimes = map[string]string{
	".png": "image/png", ".jpg": "image/jpeg", ".mp4": "video/mp4", ".mp3": "audio/mpeg", ".pdf": "application/pdf",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ".bin": "application/octet-stream",
}

func mimeOf(p string) (string, bool) { m, ok := mimes[strings.ToLower(path.Ext(p))]; return m, ok }

// children are the entries of a workspace's folder: its files and the
// folders the files lie in, directories first, then each by name ignoring
// case.
func (d disk) children(node, workspace, dir string) (entries []*nodev1.FileInfo, found bool) {
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]bool{}
	add := func(p string, directory bool, size int) {
		name, _, nested := strings.Cut(strings.TrimPrefix(p, prefix), "/")
		if nested || directory {
			directory = true
		}
		full := prefix + name
		if seen[full] {
			return
		}
		seen[full] = true
		entries = append(entries, &nodev1.FileInfo{Path: full, Directory: directory, Size: int64(size), Ignored: name == "node_modules"})
	}
	for k, text := range d.texts {
		if k.node == node && k.workspace == workspace && !strings.HasPrefix(k.path, "/") && strings.HasPrefix(k.path, prefix) && k.path != dir {
			found = true
			add(k.path, false, len(text))
		}
	}
	for _, e := range sampleDirs {
		if strings.HasPrefix(e, prefix) && e != dir && !seen[e] {
			add(e, true, 0)
		}
		if e == dir {
			found = true
		}
	}
	slices.SortFunc(entries, func(a, b *nodev1.FileInfo) int {
		if a.GetDirectory() != b.GetDirectory() {
			if a.GetDirectory() {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.GetPath()), strings.ToLower(b.GetPath()))
	})
	return entries, found || dir == ""
}

// ListDirectory lists a folder of the workspace.
func (f files) ListDirectory(_ context.Context, req *nodev1.ListDirectoryRequest) (*nodev1.ListDirectoryResponse, error) {
	f.a.disk.log("ListDirectory " + req.GetPath())
	entries, found := f.a.disk.children(f.n.ID, req.GetWorkspace(), req.GetPath())
	if !found {
		return nil, connect.NewError(connect.CodeNotFound, "没有这个目录："+req.GetPath())
	}
	return &nodev1.ListDirectoryResponse{Entries: entries, Truncated: truncated[req.GetPath()]}, nil
}

// samplePNG is an image of a gradient, 320 by 240.
func samplePNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			img.Set(x, y, color.RGBA{R: uint8(x * 255 / 320), G: uint8(60 + y/2), B: 200, A: 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// posterPNG is an image of 6000 by 3600, over the longest side a picture looked at
// large is shown at (4096): a PNG of it is a few tens of kilobytes.
func posterPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 6000, 3600))
	for y := range 3600 {
		for x := range 6000 {
			c := color.NRGBA{R: uint8(x * 255 / 6000), G: uint8(60 + y*120/3600), B: 200, A: 255}
			if x/300%2 == y/300%2 {
				c.B = 90
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// bytesOf are the bytes a file is served as: a PNG's, the sample PDF, else the text.
func bytesOf(p, text string) []byte {
	if p == "assets/budget.xlsx" {
		return xlsxsample.Workbook()
	}
	if p == "docs/poster.png" {
		return posterPNG()
	}
	if strings.EqualFold(path.Ext(p), ".png") {
		return samplePNG()
	}
	if text == samplePDFMarker {
		return SamplePDF()
	}
	if text == sampleDocxMarker {
		return sampleDocx()
	}
	return []byte(text)
}

const sampleDocxMarker = "PK docx"

func sampleDocx() []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writePart := func(name, body string) {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	writePart("[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`)
	writePart("_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`)
	writePart("word/_rels/document.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
</Relationships>`)
	writePart("word/styles.xml", `<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
</w:styles>`)
	writePart("word/document.xml", `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>项目周报</w:t></w:r></w:p>
    <w:p><w:r><w:t>桌面端原生 Word 预览示例内容。</w:t></w:r></w:p>
  </w:body>
</w:document>`)
	zw.Close()
	return buf.Bytes()
}

// serveRaw answers the hub's /nodes/{node}/raw and /media: the bytes of a
// file, whole or as Range asks, their length to a HEAD; a POST of /raw
// stores an upload and tells its path.
func (a *actions) serveRaw(req *http.Request) (*http.Response, error) {
	answer := func(status int, header http.Header, body []byte) (*http.Response, error) {
		if header == nil {
			header = http.Header{}
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(bytes.NewReader(body)), Header: header, Request: req}, nil
	}
	parts := strings.Split(strings.TrimPrefix(req.URL.Path, "/nodes/"), "/")
	node, kind, q := parts[0], parts[1], req.URL.Query()
	if req.Method == http.MethodPost {
		data, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		p := path.Join(q.Get("dir"), q.Get("name"))
		if strings.HasPrefix(q.Get("name"), "fail") {
			return answer(http.StatusRequestEntityTooLarge, nil, []byte("文件太大\n"))
		}
		k := fileKey{node, q.Get("workspace"), p}
		a.disk.texts[k] = string(data)
		a.disk.changed(k)
		body, _ := json.Marshal(map[string]any{"path": p, "size": len(data)})
		return answer(http.StatusOK, nil, body)
	}
	k := fileKey{node, q.Get("workspace"), q.Get("path")}
	if kind == "media" {
		k = fileKey{node, "", q.Get("path")}
	}
	text, ok := a.disk.texts[k]
	if !ok {
		return answer(http.StatusNotFound, nil, []byte("文件不存在\n"))
	}
	data := bytesOf(k.path, text)
	header := http.Header{"Content-Length": {strconv.Itoa(len(data))}}
	if m, ok := mimeOf(k.path); ok {
		header.Set("Content-Type", m)
	}
	if req.Method == http.MethodHead {
		return answer(http.StatusOK, header, nil)
	}
	spec, ranged := strings.CutPrefix(req.Header.Get("Range"), "bytes=")
	if !ranged {
		return answer(http.StatusOK, header, data)
	}
	from, to, _ := strings.Cut(spec, "-")
	var start, end int
	if from == "" {
		// RFC 9110 suffix range: bytes=-N requests the final N bytes.
		n, _ := strconv.Atoi(to)
		start = max(0, len(data)-n)
		end = len(data) - 1
	} else {
		start, _ = strconv.Atoi(from)
		var err error
		end, err = strconv.Atoi(to)
		if err != nil || end >= len(data) {
			end = len(data) - 1
		}
	}
	if len(data) == 0 || start >= len(data) {
		return answer(http.StatusRequestedRangeNotSatisfiable, http.Header{"Content-Range": {fmt.Sprintf("bytes */%d", len(data))}}, nil)
	}
	header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(data)))
	header.Set("Content-Length", strconv.Itoa(end-start+1))
	return answer(http.StatusPartialContent, header, data[start:end+1])
}
