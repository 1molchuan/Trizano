//go:build !js

package docx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/docx/ooxml"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

// buildZip packs named parts into an in-memory zip archive.
func buildZip(t *testing.T, parts map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return buf.Bytes()
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{R: 40, G: 120, B: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

// buildRichDocx constructs an in-memory .docx exercising 3 heading levels,
// basedOn-inherited bold, multi-level (%1.%2.) and Chinese numbering,
// gridSpan + vMerge table, embedded PNG, external hyperlink, footnote,
// tracked changes (w:ins / w:del), and comments.
func buildRichDocx(t *testing.T) []byte {
	t.Helper()
	return buildZip(t, map[string][]byte{
		"[Content_Types].xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
  <Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
  <Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
  <Override PartName="/word/numbering.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.numbering+xml"/>
  <Override PartName="/word/footnotes.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.footnotes+xml"/>
  <Override PartName="/word/comments.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.comments+xml"/>
</Types>`),
		"_rels/.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`),
		"word/_rels/document.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rIdStyles" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>
  <Relationship Id="rIdNum" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/numbering" Target="numbering.xml"/>
  <Relationship Id="rIdFn" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/footnotes" Target="footnotes.xml"/>
  <Relationship Id="rIdCmt" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/comments" Target="comments.xml"/>
  <Relationship Id="rIdImg1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/pic1.png"/>
  <Relationship Id="rIdLink1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/docs" TargetMode="External"/>
</Relationships>`),
		"word/styles.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:docDefaults><w:rPrDefault><w:rPr><w:sz w:val="22"/></w:rPr></w:rPrDefault></w:docDefaults>
  <w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/></w:style>
  <w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/><w:pPr><w:outlineLvl w:val="1"/></w:pPr></w:style>
  <w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="标题 3"/></w:style>
  <w:style w:type="paragraph" w:styleId="BoldParent"><w:name w:val="BoldParent"/><w:basedOn w:val="Normal"/><w:rPr><w:b/></w:rPr></w:style>
  <w:style w:type="paragraph" w:styleId="BoldChild"><w:name w:val="BoldChild"/><w:basedOn w:val="BoldParent"/></w:style>
</w:styles>`),
		"word/numbering.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:numbering xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:abstractNum w:abstractNumId="1">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1."/></w:lvl>
    <w:lvl w:ilvl="1"><w:start w:val="1"/><w:numFmt w:val="decimal"/><w:lvlText w:val="%1.%2."/></w:lvl>
  </w:abstractNum>
  <w:abstractNum w:abstractNumId="2">
    <w:lvl w:ilvl="0"><w:start w:val="1"/><w:numFmt w:val="chineseCounting"/><w:lvlText w:val="%1、"/></w:lvl>
  </w:abstractNum>
  <w:num w:numId="1"><w:abstractNumId w:val="1"/></w:num>
  <w:num w:numId="2"><w:abstractNumId w:val="2"/></w:num>
</w:numbering>`),
		"word/footnotes.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:footnotes xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:footnote w:type="separator" w:id="-1"><w:p><w:r><w:separator/></w:r></w:p></w:footnote>
  <w:footnote w:id="1"><w:p><w:r><w:footnoteRef/></w:r><w:r><w:t xml:space="preserve"> 脚注说明正文</w:t></w:r></w:p></w:footnote>
</w:footnotes>`),
		"word/comments.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:comments xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:comment w:id="10" w:author="李四" w:date="2026-05-01T10:00:00Z"><w:p><w:r><w:t>请核对这里的数据</w:t></w:r></w:p></w:comment>
</w:comments>`),
		"word/media/pic1.png": testPNG(t, 160, 80),
		"word/document.xml": []byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"
            xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"
            xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"
            xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"
            xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>一级标题</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="Heading2"/></w:pPr><w:r><w:t>二级标题</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="Heading3"/></w:pPr><w:r><w:t>三级标题</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="BoldChild"/></w:pPr><w:r><w:t>继承粗体段落</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>第一项</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>子项甲</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="1"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>子项乙</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>中文条目一</w:t></w:r></w:p>
    <w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="2"/></w:numPr></w:pPr><w:r><w:t>中文条目二</w:t></w:r></w:p>
    <w:tbl>
      <w:tblGrid><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/><w:gridCol w:w="2400"/></w:tblGrid>
      <w:tr>
        <w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr><w:p><w:r><w:t>纵向合并格</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>横向合并格</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p><w:r><w:t>纵向合并格</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>单元格B2</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>单元格C2</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
    <w:p>
      <w:r>
        <w:drawing>
          <wp:inline>
            <wp:extent cx="1524000" cy="762000"/>
            <wp:docPr id="1" name="示例图"/>
            <a:graphic><a:graphicData><pic:pic><pic:blipFill><a:blip r:embed="rIdImg1"/></pic:blipFill></pic:pic></a:graphicData></a:graphic>
          </wp:inline>
        </w:drawing>
      </w:r>
    </w:p>
    <w:p>
      <w:hyperlink r:id="rIdLink1"><w:r><w:t>外部链接</w:t></w:r></w:hyperlink>
      <w:r><w:footnoteReference w:id="1"/></w:r>
    </w:p>
    <w:p>
      <w:ins w:id="1" w:author="张三" w:date="2026-05-01T09:00:00Z"><w:r><w:t>新增内容</w:t></w:r></w:ins>
      <w:r><w:t xml:space="preserve"> </w:t></w:r>
      <w:del w:id="2" w:author="王五" w:date="2026-05-02T11:00:00Z"><w:r><w:delText>删除内容文字</w:delText></w:r></w:del>
    </w:p>
    <w:p>
      <w:commentRangeStart w:id="10"/>
      <w:r><w:t>批注目标词</w:t></w:r>
      <w:commentRangeEnd w:id="10"/>
      <w:r><w:commentReference w:id="10"/></w:r>
    </w:p>
  </w:body>
</w:document>`),
	})
}

type fakeHTTP struct{ data []byte }

func (f fakeHTTP) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode:    http.StatusOK,
		Status:        http.StatusText(http.StatusOK),
		ContentLength: int64(len(f.data)),
		Header:        http.Header{"Content-Length": {strconv.Itoa(len(f.data))}},
		Body:          io.NopCloser(bytes.NewReader(f.data)),
		Request:       req,
	}, nil
}

type fakeActions struct {
	state.Actions
	hub *state.HubClients
}

func (a fakeActions) Hub() *state.HubClients { return a.hub }

func mountViewer(t *testing.T, data []byte, w, h float32) *ui.Tester {
	t.Helper()
	st := store.NewMemory()
	tt := ui.NewTester(func() {
		theme.UseIn(st, settings.New(st))
		m := state.New()
		base := fixture.NewInstant(m)
		hc := *base.Hub()
		hc.HTTP = fakeHTTP{data: data}
		act := fakeActions{Actions: base, hub: &hc}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			View(act, Options{
				Src:           func() string { return "/test/doc.docx" },
				Version:       func() int { return 1 },
				Title:         "report.docx",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() {},
			})
		})
	}, w, h)
	t.Cleanup(tt.Close)
	for deadline := time.Now().Add(5 * time.Second); tt.HasText("正在打开…") && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		tt.Frame()
	}
	tt.Frame()
	return tt
}

// 1. Parse rich document: headings, basedOn bold, multi-level & Chinese numbering,
// gridSpan + vMerge table, image size, hyperlink, footnote, revisions, comments.
func TestParseRichDocument(t *testing.T) {
	raw := buildRichDocx(t)
	doc, err := ooxml.Parse(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(doc.Blocks) != 14 {
		t.Fatalf("blocks = %d, want 14", len(doc.Blocks))
	}

	// Headings 1..3.
	for i, wantH := range []int{1, 2, 3} {
		if got := doc.Blocks[i].Paragraph.Heading; got != wantH {
			t.Errorf("block %d heading = %d, want %d", i, got, wantH)
		}
	}

	// Style inheritance: BoldChild -> BoldParent (bold).
	if !doc.Blocks[3].Paragraph.Inlines[0].Style.Bold {
		t.Errorf("BoldChild paragraph did not inherit Bold through basedOn chain")
	}

	// Multi-level (%1.%2.) and Chinese numbering.
	wantMarkers := []string{"1.", "1.1.", "1.2.", "一、", "二、"}
	for i, want := range wantMarkers {
		got := doc.Blocks[4+i].Paragraph.ListMarker
		if got != want {
			t.Errorf("list block %d marker = %q, want %q", 4+i, got, want)
		}
	}

	// Table with vMerge + gridSpan.
	tbl := doc.Blocks[9].Table
	if tbl == nil || len(tbl.Rows) != 2 {
		t.Fatalf("expected 2-row table at block 9")
	}
	c00 := tbl.Rows[0].Cells[0]
	c01 := tbl.Rows[0].Cells[1]
	c10 := tbl.Rows[1].Cells[0]
	if c00.RowSpan != 2 || c00.ColSpan != 1 {
		t.Errorf("cell(0,0) span = (%d,%d), want (1,2)", c00.ColSpan, c00.RowSpan)
	}
	if c01.ColSpan != 2 || c01.RowSpan != 1 {
		t.Errorf("cell(0,1) span = (%d,%d), want (2,1)", c01.ColSpan, c01.RowSpan)
	}
	if !c10.Covered || c10.RowSpan != 0 {
		t.Errorf("cell(1,0) covered=%v rowspan=%d, want covered=true rowspan=0", c10.Covered, c10.RowSpan)
	}

	// Image dimensions: 1524000 EMU = 160 DIP, 762000 EMU = 80 DIP.
	imgIn := doc.Blocks[10].Paragraph.Inlines[0]
	if imgIn.Kind != ooxml.InlineImage || imgIn.Image == nil {
		t.Fatalf("expected image inline at block 10")
	}
	if imgIn.Image.WidthDIP != 160 || imgIn.Image.HeightDIP != 80 {
		t.Errorf("image DIP = %.1fx%.1f, want 160x80", imgIn.Image.WidthDIP, imgIn.Image.HeightDIP)
	}

	// Hyperlink + footnote.
	linkPara := doc.Blocks[11].Paragraph
	if linkPara.Inlines[0].LinkURL != "https://example.com/docs" {
		t.Errorf("link URL = %q, want https://example.com/docs", linkPara.Inlines[0].LinkURL)
	}
	if linkPara.Inlines[1].Kind != ooxml.InlineFootnote || linkPara.Inlines[1].NoteNum != 1 {
		t.Errorf("expected footnote 1, got %+v", linkPara.Inlines[1])
	}
	if len(doc.Footnotes) != 1 {
		t.Fatalf("footnotes = %d, want 1", len(doc.Footnotes))
	}

	// Revisions: w:ins by 张三, w:del by 王五.
	revPara := doc.Blocks[12].Paragraph
	if revPara.Inlines[0].Revision == nil || revPara.Inlines[0].Revision.Kind != ooxml.RevInsert || revPara.Inlines[0].Revision.Author != "张三" {
		t.Errorf("insert revision = %+v", revPara.Inlines[0].Revision)
	}
	delIn := revPara.Inlines[len(revPara.Inlines)-1]
	if delIn.Revision == nil || delIn.Revision.Kind != ooxml.RevDelete || delIn.Revision.Author != "王五" {
		t.Errorf("delete revision = %+v", delIn.Revision)
	}

	// Comment by 李四.
	cmtPara := doc.Blocks[13].Paragraph
	if len(cmtPara.Inlines[0].CommentIDs) != 1 || cmtPara.Inlines[0].CommentIDs[0] != "10" {
		t.Errorf("comment IDs = %v, want [10]", cmtPara.Inlines[0].CommentIDs)
	}
	if cm := doc.Comments["10"]; cm == nil || cm.Author != "李四" || cm.Text != "请核对这里的数据" {
		t.Errorf("comment 10 = %+v", cm)
	}
}

// 2. UI rendering: headings, expanded numbering, merged cell text shown once,
// and deleted text rendered in red.
func TestViewerRendersRichDocument(t *testing.T) {
	tt := mountViewer(t, buildRichDocx(t), 900, 1200)

	for _, want := range []string{"一级标题", "二级标题", "三级标题", "1.1.", "1.2.", "一、", "二、", "横向合并格", "新增内容", "删除内容文字"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}

	// Merged cell text must appear only once (covered vMerge cell skipped).
	mergedCount := 0
	for _, txt := range tt.Texts() {
		mergedCount += strings.Count(txt, "纵向合并格")
	}
	if mergedCount != 1 {
		t.Errorf("merged cell text appeared %d times, want 1", mergedCount)
	}

	// Deleted text ("删除内容文字") is drawn in red (theme.DiffDel).
	r, ok := tt.Find("删除内容文字")
	if !ok {
		t.Fatalf("could not locate deleted text bounds in %q", tt.Texts())
	}
	img := tt.Image()
	box := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Intersect(img.Bounds())
	foundRed := false
	for y := box.Min.Y; y < box.Max.Y && !foundRed; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if int(c.R) > int(c.G)+35 && int(c.R) > int(c.B)+35 {
				foundRed = true
				break
			}
		}
	}
	if !foundRed {
		t.Errorf("expected red pixels inside deleted text bounds %v", box)
	}

	// Drag-select across paragraphs 1..3 and copy to clipboard.
	r1, ok1 := tt.Find("一级标题")
	r3, ok3 := tt.Find("三级标题")
	if !ok1 || !ok3 {
		t.Fatalf("could not locate paragraphs 1 and 3: %v %v", ok1, ok3)
	}
	tt.Drag(ui.Point{X: r1.X + 1, Y: r1.Y + r1.H/2}, ui.Point{X: r3.X + r3.W - 1, Y: r3.Y + r3.H/2})
	tt.SetClipboard("")
	tt.Key(ui.Cmd, ui.KeyC)
	if got, want := tt.Clipboard(), "一级标题\n二级标题\n三级标题"; got != want {
		t.Errorf("cross-paragraph copy = %q, want %q", got, want)
	}
}

// 3. Bad inputs: OLE header, zip missing word/document.xml, and oversized
// decompressed XML part each show their Chinese message and fallback button.
func TestBadInputs(t *testing.T) {
	oleData := append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 64)...)
	missingDocZip := buildZip(t, map[string][]byte{
		"[Content_Types].xml": []byte(`<Types/>`),
	})

	// Build a zip whose word/document.xml decompresses past 64 MiB (compresses to ~64 KiB).
	var bombBuf bytes.Buffer
	zw := zip.NewWriter(&bombBuf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	w.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>`))
	chunk := bytes.Repeat([]byte("A"), 1<<20)
	for range 65 {
		w.Write(chunk)
	}
	w.Write([]byte(`</w:t></w:r></w:p></w:body></w:document>`))
	zw.Close()

	truncatedXMLZip := buildZip(t, map[string][]byte{
		"word/document.xml": []byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>未闭合的正文`),
	})

	cases := []struct {
		name    string
		data    []byte
		wantMsg string
	}{
		{"ole_legacy_or_encrypted", oleData, "这是加密的或旧版 Word 文档，无法预览"},
		{"zip_missing_document_xml", missingDocZip, "文件已损坏或不是 Word 文档"},
		{"truncated_xml", truncatedXMLZip, "文件已损坏或不是 Word 文档"},
		{"decompress_limit", bombBuf.Bytes(), "文档解压后超出安全大小限制，无法预览"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := mountViewer(t, tc.data, 800, 600)
			if !tt.HasText(tc.wantMsg) {
				t.Errorf("got texts %q, want %q", tt.Texts(), tc.wantMsg)
			}
			if !tt.HasText("用本机默认程序打开") {
				t.Errorf("missing fallback button in %q", tt.Texts())
			}
			if tt.HasText("重试") {
				t.Errorf("permanent parse error should not show retry button: %q", tt.Texts())
			}
		})
	}
}

// 4. Large document (5000 paragraphs) builds far fewer than 5000 rows via ui.List.
func TestLargeDocumentVirtualized(t *testing.T) {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for i := range 5000 {
		fmt.Fprintf(&body, `<w:p><w:r><w:t>第 %d 段正文内容</w:t></w:r></w:p>`, i+1)
	}
	body.WriteString(`</w:body></w:document>`)

	raw := buildZip(t, map[string][]byte{
		"word/document.xml": []byte(body.String()),
	})

	built := 0
	oldHook := onRowBuilt
	onRowBuilt = func(int) { built++ }
	t.Cleanup(func() { onRowBuilt = oldHook })

	tt := mountViewer(t, raw, 800, 600)
	if !tt.HasText("第 1 段正文内容") {
		t.Fatalf("first paragraph not rendered; texts %q", tt.Texts())
	}
	if built == 0 || built >= 200 {
		t.Fatalf("built %d rows for 5000-paragraph document, expected virtualization (1..199)", built)
	}
}

// 5. Browser wasm build omits the OOXML parser and native desktop docx view.
func TestBrowserBuildLeavesDocxOut(t *testing.T) {
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")

	depsCmd := exec.Command(goBin, "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/trizano-native")
	depsCmd.Dir = "../.."
	depsCmd.Env = append(depsCmd.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := depsCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v: %s", err, out)
	}
	if strings.Contains(string(out), "native/app/docx/ooxml") {
		t.Error("the browser build links native/app/docx/ooxml")
	}

	filesCmd := exec.Command(goBin, "list", "-f", "{{.GoFiles}}", "./app/docx")
	filesCmd.Dir = "../.."
	filesCmd.Env = append(filesCmd.Environ(), "GOOS=js", "GOARCH=wasm")
	fout, err := filesCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list GoFiles: %v: %s", err, fout)
	}
	files := string(fout)
	if strings.Contains(files, "view_other.go") || strings.Contains(files, "table_other.go") || strings.Contains(files, "colors_other.go") {
		t.Errorf("the browser build includes desktop docx files: %s", files)
	}
}
