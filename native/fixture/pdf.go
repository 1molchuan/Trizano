package fixture

import (
	"bytes"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"
)

// samplePDFMarker is the placeholder stored in disk.texts for docs/spec.pdf so
// bytesOf serves SamplePDF() unless a test overwrites the file via SetFile.
const samplePDFMarker = "%PDF-1.4 spec"

type pdfLinkSpec struct {
	rect       [4]float64 // PDF user space: [left, bottom, right, top]
	targetPage int        // >= 0 for GoTo link
	uri        string     // non-empty for URI link
}

type pdfPageSpec struct {
	w, h    float64
	content string
	links   []pdfLinkSpec
}

type pdfBookmarkSpec struct {
	title    string
	page     int
	children []pdfBookmarkSpec
}

var (
	samplePDFOnce sync.Once
	samplePDFData []byte
)

// SamplePDF returns a self-generated 4-page PDF with mixed portrait and
// landscape pages, selectable text, 2-level bookmarks, and both internal and
// external links for tests and cmd/shot screenshots.
func SamplePDF() []byte {
	samplePDFOnce.Do(func() {
		samplePDFData = buildPDF([]pdfPageSpec{
			{
				w:       595,
				h:       842,
				content: page1Stream(),
				links: []pdfLinkSpec{
					{rect: [4]float64{44, 246, 232, 266}, targetPage: 2},
					{rect: [4]float64{44, 222, 186, 242}, targetPage: -1, uri: "https://example.com/trizano-docs"},
				},
			},
			{w: 842, h: 595, content: page2Stream()},
			{w: 595, h: 842, content: page3Stream()},
			{w: 595, h: 842, content: page4Stream()},
		}, []pdfBookmarkSpec{
			{
				title: "1. Overview",
				page:  0,
				children: []pdfBookmarkSpec{
					{title: "1.1 Architecture", page: 0},
					{title: "1.2 Block Cache", page: 2},
				},
			},
			{
				title: "2. Performance",
				page:  1,
				children: []pdfBookmarkSpec{
					{title: "2.1 Transfer Sizes", page: 1},
					{title: "2.2 Verification", page: 3},
				},
			},
		}, "")
	})
	return samplePDFData
}

// BuildSimplePDF generates a valid multi-page PDF without bookmarks for tests
// that need an alternate document or a bookmark-free document.
func BuildSimplePDF(pages [][2]float64, heading string) []byte {
	return buildPDF(simplePageSpecs(pages, heading), nil, "")
}

// BuildEncryptedPDF generates a PDF 1.4 document encrypted with the Standard
// Security Handler (V=1, R=2, 40-bit RC4) requiring password to open.
func BuildEncryptedPDF(pages [][2]float64, heading, password string) []byte {
	return buildPDF(simplePageSpecs(pages, heading), nil, password)
}

func simplePageSpecs(pages [][2]float64, heading string) []pdfPageSpec {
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
	return specs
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
	// References & links section
	b.WriteString("0.15 0.17 0.20 rg BT /F2 15 Tf 40 282 Td (3. References & Links) Tj ET\n")
	b.WriteString("0.12 0.42 0.85 rg BT /F1 11 Tf 48 252 Td (Jump to Block Cache \\(Page 3\\)) Tj ET\n")
	b.WriteString("0.12 0.42 0.85 RG 0.7 w 48 249 m 204 249 l S\n")
	b.WriteString("0.12 0.42 0.85 rg BT /F1 11 Tf 48 228 Td (Project Documentation) Tj ET\n")
	b.WriteString("0.12 0.42 0.85 RG 0.7 w 48 225 m 162 225 l S\n")
	b.WriteString("0.25 0.28 0.32 rg BT /F1 11 Tf 48 204 Td (More details at https://example.com/plain-guide) Tj ET\n")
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
	b.WriteString("0.20 0.22 0.26 rg BT /F1 11 Tf 40 684 Td (Each 64 KiB block is cached in an 8 MiB LRU inside the main process for PDFium:) Tj ET\n")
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
		"[OK] PDFium text selection, search highlights, bookmarks, and links",
	}
	for i, it := range items {
		fmt.Fprintf(&b, "0.22 0.26 0.28 rg BT /F1 11 Tf 64 %d Td (%s) Tj ET\n", 608-i*20, pdfEscape(it))
	}
	b.WriteString("0.45 0.48 0.52 rg BT /F1 10 Tf 40 52 Td (Trizano Fixture Sample PDF) Tj ET\n")
	b.WriteString("BT /F1 10 Tf 515 52 Td (4 / 4) Tj ET\n")
	return b.String()
}

// pdfStdPad is the standard 32-byte password padding string from ISO 32000-1 §7.6.3.3.
var pdfStdPad = [32]byte{
	0x28, 0xBF, 0x4E, 0x5E, 0x4E, 0x75, 0x8A, 0x41,
	0x64, 0x00, 0x4E, 0x56, 0xFF, 0xFA, 0x01, 0x08,
	0x2E, 0x2E, 0x00, 0xB6, 0xD0, 0x68, 0x3E, 0x80,
	0x2F, 0x0C, 0xA9, 0xFE, 0x64, 0x53, 0x69, 0x7A,
}

var pdfFileID = [16]byte{
	0x54, 0x52, 0x5A, 0x4E, 0x50, 0x44, 0x46, 0x32,
	0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
}

func padPDFPassword(pw string) [32]byte {
	var out [32]byte
	n := copy(out[:], pw)
	copy(out[n:], pdfStdPad[:32-n])
	return out
}

func rc4Crypt(key, data []byte) []byte {
	c, _ := rc4.NewCipher(key)
	out := make([]byte, len(data))
	c.XORKeyStream(out, data)
	return out
}

func pdfEncryptSetup(password string) (encKey, oVal, uVal []byte, perm int32) {
	padded := padPDFPassword(password)
	oSum := md5.Sum(padded[:])
	oVal = rc4Crypt(oSum[:5], padded[:])
	perm = -4
	var pBuf [4]byte
	binary.LittleEndian.PutUint32(pBuf[:], uint32(perm))

	h := md5.New()
	h.Write(padded[:])
	h.Write(oVal)
	h.Write(pBuf[:])
	h.Write(pdfFileID[:])
	encKey = h.Sum(nil)[:5]
	uVal = rc4Crypt(encKey, pdfStdPad[:])
	return encKey, oVal, uVal, perm
}

func pdfEncryptObject(encKey []byte, objID int, data []byte) []byte {
	var suffix [5]byte
	suffix[0] = byte(objID)
	suffix[1] = byte(objID >> 8)
	suffix[2] = byte(objID >> 16)
	h := md5.New()
	h.Write(encKey)
	h.Write(suffix[:])
	return rc4Crypt(h.Sum(nil)[:10], data)
}

func buildPDF(pages []pdfPageSpec, bookmarks []pdfBookmarkSpec, password string) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	// Allocate object IDs:
	// 1=Catalog, 2=Pages, 3=Helvetica, 4=Helvetica-Bold,
	// pages: 5+2*i (page), 6+2*i (content),
	// followed by link annotations, outline objects, and optional /Encrypt dict.
	nextID := 5 + 2*len(pages)
	pageIDOf := func(i int) int { return 5 + 2*i }

	type annotRec struct {
		id   int
		spec pdfLinkSpec
	}
	pageAnnots := make([][]annotRec, len(pages))
	for i, p := range pages {
		for _, lk := range p.links {
			pageAnnots[i] = append(pageAnnots[i], annotRec{id: nextID, spec: lk})
			nextID++
		}
	}

	type outlineObj struct {
		id, parent, prev, next, first, last, count int
		title                                      string
		page                                       int
	}
	var outlinesRootID int
	var outlineObjs []outlineObj
	if len(bookmarks) > 0 {
		outlinesRootID = nextID
		nextID++
		var assign func(parent int, items []pdfBookmarkSpec) (first, last, total int)
		assign = func(parent int, items []pdfBookmarkSpec) (int, int, int) {
			ids := make([]int, len(items))
			for i := range items {
				ids[i] = nextID
				nextID++
			}
			totalCount := len(items)
			for i, bm := range items {
				idx := len(outlineObjs)
				outlineObjs = append(outlineObjs, outlineObj{
					id:     ids[i],
					parent: parent,
					title:  bm.title,
					page:   bm.page,
				})
				if i > 0 {
					outlineObjs[idx].prev = ids[i-1]
				}
				if i+1 < len(items) {
					outlineObjs[idx].next = ids[i+1]
				}
				if len(bm.children) > 0 {
					cf, cl, ct := assign(ids[i], bm.children)
					outlineObjs[idx].first = cf
					outlineObjs[idx].last = cl
					outlineObjs[idx].count = ct
					totalCount += ct
				}
			}
			return ids[0], ids[len(ids)-1], totalCount
		}
		first, last, total := assign(outlinesRootID, bookmarks)
		outlineObjs = append([]outlineObj{{
			id:    outlinesRootID,
			first: first,
			last:  last,
			count: total,
		}}, outlineObjs...)
	}

	var encKey, oVal, uVal []byte
	var encPerm int32
	var encryptID int
	if password != "" {
		encKey, oVal, uVal, encPerm = pdfEncryptSetup(password)
		encryptID = nextID
		nextID++
	}

	totalObjs := nextID - 1
	offsets := make([]int, totalObjs+1)

	writeObj := func(id int, body []byte) {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", id)
		buf.Write(body)
		buf.WriteString("\nendobj\n")
	}

	if outlinesRootID > 0 {
		writeObj(1, []byte(fmt.Sprintf("<< /Type /Catalog /Pages 2 0 R /Outlines %d 0 R >>", outlinesRootID)))
	} else {
		writeObj(1, []byte("<< /Type /Catalog /Pages 2 0 R >>"))
	}

	var kids strings.Builder
	for i := range pages {
		if i > 0 {
			kids.WriteByte(' ')
		}
		fmt.Fprintf(&kids, "%d 0 R", pageIDOf(i))
	}
	writeObj(2, []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), len(pages))))
	writeObj(3, []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"))
	writeObj(4, []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>"))

	for i, p := range pages {
		pageID := pageIDOf(i)
		contentID := pageID + 1
		var annotsPart string
		if len(pageAnnots[i]) > 0 {
			var ab strings.Builder
			ab.WriteString(" /Annots [")
			for j, a := range pageAnnots[i] {
				if j > 0 {
					ab.WriteByte(' ')
				}
				fmt.Fprintf(&ab, "%d 0 R", a.id)
			}
			ab.WriteByte(']')
			annotsPart = ab.String()
		}
		writeObj(pageID, []byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] /Contents %d 0 R /Resources << /Font << /F1 3 0 R /F2 4 0 R >> >>%s >>",
			p.w, p.h, contentID, annotsPart,
		)))
		streamData := []byte(p.content)
		if encKey != nil {
			streamData = pdfEncryptObject(encKey, contentID, streamData)
		}
		var sb bytes.Buffer
		fmt.Fprintf(&sb, "<< /Length %d >>\nstream\n", len(streamData))
		sb.Write(streamData)
		sb.WriteString("\nendstream")
		writeObj(contentID, sb.Bytes())
	}

	for _, annots := range pageAnnots {
		for _, a := range annots {
			r := a.spec.rect
			var action string
			if a.spec.uri != "" {
				action = fmt.Sprintf("/A << /S /URI /URI (%s) >>", pdfEscape(a.spec.uri))
			} else {
				action = fmt.Sprintf("/A << /S /GoTo /D [%d 0 R /Fit] >>", pageIDOf(a.spec.targetPage))
			}
			writeObj(a.id, []byte(fmt.Sprintf(
				"<< /Type /Annot /Subtype /Link /Rect [%.2f %.2f %.2f %.2f] /Border [0 0 0] %s >>",
				r[0], r[1], r[2], r[3], action,
			)))
		}
	}

	for _, o := range outlineObjs {
		if o.id == outlinesRootID {
			writeObj(o.id, []byte(fmt.Sprintf(
				"<< /Type /Outlines /First %d 0 R /Last %d 0 R /Count %d >>",
				o.first, o.last, o.count,
			)))
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<< /Title (%s) /Parent %d 0 R /Dest [%d 0 R /Fit]", pdfEscape(o.title), o.parent, pageIDOf(o.page))
		if o.prev > 0 {
			fmt.Fprintf(&b, " /Prev %d 0 R", o.prev)
		}
		if o.next > 0 {
			fmt.Fprintf(&b, " /Next %d 0 R", o.next)
		}
		if o.first > 0 {
			fmt.Fprintf(&b, " /First %d 0 R /Last %d 0 R /Count %d", o.first, o.last, o.count)
		}
		b.WriteString(" >>")
		writeObj(o.id, []byte(b.String()))
	}

	if encryptID > 0 {
		writeObj(encryptID, []byte(fmt.Sprintf(
			"<< /Filter /Standard /V 1 /R 2 /Length 40 /P %d /O <%s> /U <%s> >>",
			encPerm, hex.EncodeToString(oVal), hex.EncodeToString(uVal),
		)))
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	if encryptID > 0 {
		idHex := hex.EncodeToString(pdfFileID[:])
		fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R /Encrypt %d 0 R /ID [<%s> <%s>] >>\nstartxref\n%d\n%%%%EOF\n",
			totalObjs+1, encryptID, idHex, idHex, xrefPos)
	} else {
		fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefPos)
	}
	return buf.Bytes()
}
