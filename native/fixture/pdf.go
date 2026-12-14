package fixture

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
)

// samplePDFMarker is the placeholder stored in disk.texts for docs/spec.pdf so
// bytesOf serves SamplePDF() unless a test overwrites the file via SetFile.
const samplePDFMarker = "%PDF-1.4 spec"

type pdfPageSpec struct {
	w, h    float64
	content string
}

var (
	samplePDFOnce sync.Once
	samplePDFData []byte
)

// SamplePDF returns a self-generated 4-page PDF with mixed portrait and
// landscape pages for tests and cmd/shot screenshots.
func SamplePDF() []byte {
	samplePDFOnce.Do(func() {
		samplePDFData = buildPDF([]pdfPageSpec{
			{w: 595, h: 842, content: page1Stream()},
			{w: 842, h: 595, content: page2Stream()},
			{w: 595, h: 842, content: page3Stream()},
			{w: 595, h: 842, content: page4Stream()},
		})
	})
	return samplePDFData
}

// BuildSimplePDF generates a valid multi-page PDF with the given page
// dimensions (in PDF points) and titles. Used by tests to create alternate
// versions of a document.
func BuildSimplePDF(pages [][2]float64, heading string) []byte {
	specs := make([]pdfPageSpec, len(pages))
	for i, sz := range pages {
		specs[i] = pdfPageSpec{
			w: sz[0],
			h: sz[1],
			content: fmt.Sprintf(
				"0.15 0.25 0.45 rg 40 %.1f %.1f 56 re f "+
					"1 1 1 rg BT /F2 20 Tf 56 %.1f Td (%s - Page %d) Tj ET "+
					"0.2 0.2 0.2 rg BT /F1 13 Tf 48 %.1f Td (Dimensions: %.0f x %.0f pt) Tj ET",
				sz[1]-96, sz[0]-80, sz[1]-74, pdfEscape(heading), i+1, sz[1]-140, sz[0], sz[1],
			),
		}
	}
	return buildPDF(specs)
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `(`, `\(`)
	s = strings.ReplaceAll(s, `)`, `\)`)
	return s
}

func page1Stream() string {
	var b strings.Builder
	// Top banner
	b.WriteString("0.12 0.22 0.38 rg 40 726 515 76 re f\n")
	b.WriteString("1 1 1 rg BT /F2 24 Tf 60 766 Td (Trizano Native PDF) Tj ET\n")
	b.WriteString("0.82 0.88 0.96 rg BT /F1 12 Tf 60 742 Td (Page 1 of 4 - Portrait 595 x 842 pt) Tj ET\n")
	// Accent rule
	b.WriteString("0.22 0.52 0.92 rg 40 718 515 4 re f\n")
	// Intro text
	b.WriteString("0.15 0.17 0.20 rg BT /F2 15 Tf 40 682 Td (1. Overview) Tj ET\n")
	b.WriteString("0.25 0.28 0.32 rg BT /F1 11 Tf 40 658 Td (Desktop PDF previews render natively through PDFium compiled to WebAssembly) Tj ET\n")
	b.WriteString("BT /F1 11 Tf 40 640 Td (inside an isolated pdf-worker child process. Pages load on demand over HTTP) Tj ET\n")
	b.WriteString("BT /F1 11 Tf 40 622 Td (Range requests with a 64 KiB block cache, so page 1 appears right away.) Tj ET\n")
	// Architecture diagram boxes
	b.WriteString("0.94 0.96 0.99 rg 40 460 515 132 re f 0.78 0.84 0.92 RG 1 w 40 460 515 132 re S\n")
	b.WriteString("0.18 0.44 0.82 rg 64 494 135 64 re f\n")
	b.WriteString("1 1 1 rg BT /F2 12 Tf 84 530 Td (Main Process) Tj ET\n")
	b.WriteString("0.88 0.93 1 rg BT /F1 10 Tf 78 512 Td (MyGo UI + 8 MiB LRU) Tj ET\n")
	b.WriteString("0.14 0.56 0.48 rg 230 494 135 64 re f\n")
	b.WriteString("1 1 1 rg BT /F2 12 Tf 264 530 Td (IPC Pipe) Tj ET\n")
	b.WriteString("0.88 0.98 0.95 rg BT /F1 10 Tf 246 512 Td (Framed RGBA + Read) Tj ET\n")
	b.WriteString("0.68 0.36 0.14 rg 396 494 135 64 re f\n")
	b.WriteString("1 1 1 rg BT /F2 12 Tf 428 530 Td (pdf-worker) Tj ET\n")
	b.WriteString("1 0.92 0.86 rg BT /F1 10 Tf 414 512 Td (PDFium WASM + Cache) Tj ET\n")
	// Connecting arrows
	b.WriteString("0.25 0.30 0.38 RG 2 w 199 526 m 230 526 l S 365 526 m 396 526 l S\n")
	// Summary bullets
	b.WriteString("0.15 0.17 0.20 rg BT /F2 15 Tf 40 420 Td (2. Key Highlights) Tj ET\n")
	lines := []string{
		"- Pure Go wazero compilation cache on disk for ~70 ms warm worker start.",
		"- Bounded 32 MiB viewport bitmap cache with farthest-page eviction.",
		"- Mixed portrait and landscape page aspect ratios preserved accurately.",
		"- Worker exits automatically after 30 seconds idle to reclaim all memory.",
	}
	for i, l := range lines {
		fmt.Fprintf(&b, "0.25 0.28 0.32 rg BT /F1 11 Tf 48 %d Td (%s) Tj ET\n", 392-i*24, pdfEscape(l))
	}
	// Footer
	b.WriteString("0.85 0.87 0.90 RG 0.5 w 40 72 m 555 72 l S\n")
	b.WriteString("0.45 0.48 0.52 rg BT /F1 10 Tf 40 52 Td (Trizano Fixture Sample PDF) Tj ET\n")
	b.WriteString("BT /F1 10 Tf 515 52 Td (1 / 4) Tj ET\n")
	return b.String()
}

func page2Stream() string {
	var b strings.Builder
	// Landscape header (842 x 595)
	b.WriteString("0.10 0.42 0.36 rg 40 500 762 60 re f\n")
	b.WriteString("1 1 1 rg BT /F2 22 Tf 60 526 Td (Page 2 of 4 - Landscape Chart) Tj ET\n")
	b.WriteString("0.82 0.96 0.92 rg BT /F1 11 Tf 560 526 Td (Landscape 842 x 595 pt) Tj ET\n")
	// Bar chart background
	b.WriteString("0.96 0.97 0.98 rg 40 120 762 350 re f 0.80 0.84 0.88 RG 1 w 40 120 762 350 re S\n")
	b.WriteString("0.18 0.20 0.24 rg BT /F2 14 Tf 64 436 Td (Relative First-Page Transfer Size by Block Strategy) Tj ET\n")
	bars := []struct {
		label    string
		w        int
		r, g, bl float64
	}{
		{"64 KiB Range (0.27 MiB)", 110, 0.16, 0.58, 0.48},
		{"128 KiB Range (0.33 MiB)", 140, 0.20, 0.48, 0.82},
		{"256 KiB Range (0.46 MiB)", 190, 0.45, 0.42, 0.84},
		{"Full Download (38.2 MiB)", 540, 0.78, 0.30, 0.26},
	}
	for i, bar := range bars {
		y := 370 - i*62
		fmt.Fprintf(&b, "0.22 0.24 0.28 rg BT /F1 11 Tf 64 %d Td (%s) Tj ET\n", y+14, pdfEscape(bar.label))
		fmt.Fprintf(&b, "%.2f %.2f %.2f rg 230 %d %d 34 re f\n", bar.r, bar.g, bar.bl, y, bar.w)
	}
	b.WriteString("0.45 0.48 0.52 rg BT /F1 10 Tf 40 64 Td (Trizano Fixture Sample PDF - Mixed Orientation Check) Tj ET\n")
	b.WriteString("BT /F1 10 Tf 768 64 Td (2 / 4) Tj ET\n")
	return b.String()
}

func page3Stream() string {
	var b strings.Builder
	b.WriteString("0.24 0.22 0.48 rg 40 726 515 76 re f\n")
	b.WriteString("1 1 1 rg BT /F2 22 Tf 60 766 Td (Page 3 - Block Cache Layout) Tj ET\n")
	b.WriteString("0.86 0.86 0.98 rg BT /F1 11 Tf 60 742 Td (Page 3 of 4 - Portrait 595 x 842 pt) Tj ET\n")
	b.WriteString("0.20 0.22 0.26 rg BT /F1 11 Tf 40 684 Td (Each 64 KiB block is cached in an 8 MiB LRU inside the main process:) Tj ET\n")
	for row := range 5 {
		for col := range 6 {
			x := 48 + col*84
			y := 580 - row*74
			if (row+col)%3 == 0 {
				fmt.Fprintf(&b, "0.24 0.48 0.86 rg %d %d 72 54 re f\n", x, y)
				fmt.Fprintf(&b, "1 1 1 rg BT /F2 10 Tf %d %d Td (BLK %02d) Tj ET\n", x+14, y+22, row*6+col)
			} else {
				fmt.Fprintf(&b, "0.92 0.94 0.97 rg %d %d 72 54 re f 0.78 0.82 0.88 RG 1 w %d %d 72 54 re S\n", x, y, x, y)
				fmt.Fprintf(&b, "0.35 0.40 0.48 rg BT /F1 10 Tf %d %d Td (BLK %02d) Tj ET\n", x+14, y+22, row*6+col)
			}
		}
	}
	b.WriteString("0.45 0.48 0.52 rg BT /F1 10 Tf 40 52 Td (Trizano Fixture Sample PDF) Tj ET\n")
	b.WriteString("BT /F1 10 Tf 515 52 Td (3 / 4) Tj ET\n")
	return b.String()
}

func page4Stream() string {
	var b strings.Builder
	b.WriteString("0.20 0.24 0.28 rg 40 726 515 76 re f\n")
	b.WriteString("1 1 1 rg BT /F2 22 Tf 60 766 Td (Page 4 - End of Document) Tj ET\n")
	b.WriteString("0.84 0.88 0.92 rg BT /F1 11 Tf 60 742 Td (Page 4 of 4 - Portrait 595 x 842 pt) Tj ET\n")
	b.WriteString("0.95 0.97 0.96 rg 40 520 515 160 re f 0.72 0.84 0.78 RG 1 w 40 520 515 160 re S\n")
	b.WriteString("0.14 0.44 0.32 rg BT /F2 16 Tf 64 640 Td (Verification Checklist) Tj ET\n")
	items := []string{
		"[OK] Virtualized vertical list with independent page aspect ratios",
		"[OK] Toolbar: page jump, zoom out, zoom in, fit width",
		"[OK] 120 ms zoom debounce with immediate placeholder stretching",
		"[OK] Automatic reload when the file changes on disk",
	}
	for i, it := range items {
		fmt.Fprintf(&b, "0.22 0.26 0.28 rg BT /F1 11 Tf 64 %d Td (%s) Tj ET\n", 608-i*22, pdfEscape(it))
	}
	b.WriteString("0.45 0.48 0.52 rg BT /F1 10 Tf 40 52 Td (Trizano Fixture Sample PDF) Tj ET\n")
	b.WriteString("BT /F1 10 Tf 515 52 Td (4 / 4) Tj ET\n")
	return b.String()
}

func buildPDF(pages []pdfPageSpec) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	// Object IDs: 1=Catalog, 2=Pages, 3=Helvetica, 4=Helvetica-Bold,
	// then for each page i: pageObj = 5+2*i, contentObj = 6+2*i.
	totalObjs := 4 + 2*len(pages)
	offsets := make([]int, totalObjs+1)

	writeObj := func(id int, body string) {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	var kids strings.Builder
	for i := range pages {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", 5+2*i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), len(pages)))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>")

	for i, p := range pages {
		pageID := 5 + 2*i
		contentID := 6 + 2*i
		writeObj(pageID, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> >>",
			p.w, p.h, contentID,
		))
		writeObj(contentID, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(p.content), p.content))
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefPos)
	return buf.Bytes()
}
