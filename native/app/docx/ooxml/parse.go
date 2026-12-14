package ooxml

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
)

const (
	// emuPerInch and dipPerInch convert OOXML EMUs (914400/in) to DIPs (96/in).
	emuPerInch = 914400.0
	dipPerInch = 96.0
	// defaultColWidthDIP is used when a table omits both w:tblGrid and w:tcW.
	defaultColWidthDIP = 120.0
)

var oleMagic = [4]byte{0xD0, 0xCF, 0x11, 0xE0}

// Parse validates and parses a .docx archive from r into a Document.
// All trust-boundary checks (file size, OLE header, zip validity, decompression
// limits, XML depth, and safe part paths) are enforced here. Every error
// returned wraps one of the package's Chinese sentinel errors.
func Parse(r io.ReaderAt, size int64) (*Document, error) {
	doc, err := parseArchive(r, size)
	if err != nil {
		return nil, normalizeParseErr(err)
	}
	return doc, nil
}

func normalizeParseErr(err error) error {
	if errors.Is(err, ErrTooLarge) ||
		errors.Is(err, ErrEncryptedOrLegacy) ||
		errors.Is(err, ErrInvalidDocx) ||
		errors.Is(err, ErrDecompressLimit) ||
		errors.Is(err, ErrXMLTooDeep) {
		return err
	}
	return fmt.Errorf("%w：%v", ErrInvalidDocx, err)
}

func parseArchive(r io.ReaderAt, size int64) (*Document, error) {
	if size > MaxFileBytes {
		return nil, ErrTooLarge
	}
	if size >= 4 {
		var hdr [4]byte
		if _, err := r.ReadAt(hdr[:], 0); err != nil && err != io.EOF {
			return nil, ErrInvalidDocx
		}
		if hdr == oleMagic {
			return nil, ErrEncryptedOrLegacy
		}
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, ErrInvalidDocx
	}
	arc := newArchive(zr)

	docPath := "word/document.xml"
	if rootRelsData, ok, err := arc.readOptionalXML("_rels/.rels"); err != nil {
		return nil, err
	} else if ok {
		rootRels, err := parseRels(rootRelsData)
		if err != nil {
			return nil, err
		}
		for _, rel := range rootRels {
			if !rel.external && strings.HasSuffix(rel.relType, "/officeDocument") {
				if p, ok := resolvePartPath("", rel.target); ok {
					docPath = p
					break
				}
			}
		}
	}

	docData, ok, err := arc.readOptionalXML(docPath)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrInvalidDocx
	}

	docDir := path.Dir(docPath)
	docRels := map[string]relationship{}
	if relsData, ok, err := arc.readOptionalXML(relsPathFor(docPath)); err != nil {
		return nil, err
	} else if ok {
		docRels, err = parseRels(relsData)
		if err != nil {
			return nil, err
		}
	}

	stylesPath := relPartByType(docRels, docDir, "/styles", "word/styles.xml")
	stylesData, _, err := arc.readOptionalXML(stylesPath)
	if err != nil {
		return nil, err
	}
	styles, err := parseStyles(stylesData)
	if err != nil {
		return nil, err
	}

	numPath := relPartByType(docRels, docDir, "/numbering", "word/numbering.xml")
	numData, _, err := arc.readOptionalXML(numPath)
	if err != nil {
		return nil, err
	}
	numDefs, err := parseNumbering(numData)
	if err != nil {
		return nil, err
	}

	commentsPath := relPartByType(docRels, docDir, "/comments", "word/comments.xml")
	commentsData, _, err := arc.readOptionalXML(commentsPath)
	if err != nil {
		return nil, err
	}
	comments, err := parseComments(commentsData)
	if err != nil {
		return nil, err
	}

	p := &parser{
		arc:       arc,
		styles:    styles,
		numbering: newNumberingState(numDefs, styles),
		doc: &Document{
			Comments:     comments,
			Media:        map[string]*Media{},
			Bookmarks:    map[string]int{},
			BaseSizeHalf: styles.baseSizeHalf(),
		},
		footnoteDefs:    map[string][]Block{},
		endnoteDefs:     map[string][]Block{},
		footnoteNums:    map[string]int{},
		endnoteNums:     map[string]int{},
		commentHasRange: map[string]bool{},
	}

	fnPath := relPartByType(docRels, docDir, "/footnotes", "word/footnotes.xml")
	if fnData, ok, err := arc.readOptionalXML(fnPath); err != nil {
		return nil, err
	} else if ok {
		fnRels, err := p.loadPartRels(fnPath)
		if err != nil {
			return nil, err
		}
		if err := p.parseNotesPart(fnData, path.Dir(fnPath), fnRels, "footnote", p.footnoteDefs); err != nil {
			return nil, err
		}
	}

	enPath := relPartByType(docRels, docDir, "/endnotes", "word/endnotes.xml")
	if enData, ok, err := arc.readOptionalXML(enPath); err != nil {
		return nil, err
	} else if ok {
		enRels, err := p.loadPartRels(enPath)
		if err != nil {
			return nil, err
		}
		if err := p.parseNotesPart(enData, path.Dir(enPath), enRels, "endnote", p.endnoteDefs); err != nil {
			return nil, err
		}
	}

	if err := p.parseDocumentBody(docData, docDir, docRels); err != nil {
		return nil, err
	}
	return p.doc, nil
}

// --- archive & trust-boundary readers ---

type archive struct {
	exact     map[string]*zip.File
	lower     map[string]*zip.File
	totalRead int64
}

func newArchive(zr *zip.Reader) *archive {
	a := &archive{
		exact: make(map[string]*zip.File, len(zr.File)),
		lower: make(map[string]*zip.File, len(zr.File)),
	}
	for _, f := range zr.File {
		name := strings.TrimPrefix(path.Clean(strings.ReplaceAll(f.Name, "\\", "/")), "/")
		a.exact[name] = f
		a.lower[strings.ToLower(name)] = f
	}
	return a
}

func (a *archive) find(part string) *zip.File {
	if f, ok := a.exact[part]; ok {
		return f
	}
	return a.lower[strings.ToLower(part)]
}

func (a *archive) readBounded(part string, partLimit int64) ([]byte, bool, error) {
	f := a.find(part)
	if f == nil {
		return nil, false, nil
	}
	remain := MaxTotalBytes - a.totalRead
	if remain < 0 {
		return nil, false, ErrDecompressLimit
	}
	limit := min(partLimit, remain)
	rc, err := f.Open()
	if err != nil {
		return nil, false, fmt.Errorf("%w：%v", ErrInvalidDocx, err)
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, false, fmt.Errorf("%w：%v", ErrInvalidDocx, err)
	}
	if int64(len(data)) > limit {
		return nil, false, ErrDecompressLimit
	}
	a.totalRead += int64(len(data))
	return data, true, nil
}

func (a *archive) readOptionalXML(part string) ([]byte, bool, error) {
	return a.readBounded(part, MaxXMLPartBytes)
}

func (a *archive) readMedia(part string) ([]byte, bool, error) {
	return a.readBounded(part, MaxImageBytes)
}

// sniffMediaHeader reads at most 64 bytes from part so unsupported formats
// (EMF, WMF, etc.) can be identified without buffering the whole payload.
func (a *archive) sniffMediaHeader(part string) ([]byte, bool, error) {
	f := a.find(part)
	if f == nil {
		return nil, false, nil
	}
	rc, err := f.Open()
	if err != nil {
		return nil, false, fmt.Errorf("%w：%v", ErrInvalidDocx, err)
	}
	defer rc.Close()
	hdr, err := io.ReadAll(io.LimitReader(rc, 64))
	if err != nil {
		return nil, false, fmt.Errorf("%w：%v", ErrInvalidDocx, err)
	}
	return hdr, true, nil
}

// --- XML depth-checked decoder ---

type xmlReader struct {
	dec   *xml.Decoder
	depth int
}

func newXMLReader(r io.Reader) *xmlReader {
	return &xmlReader{dec: xml.NewDecoder(r)}
}

func (xr *xmlReader) token() (xml.Token, error) {
	tok, err := xr.dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok.(type) {
	case xml.StartElement:
		xr.depth++
		if xr.depth > MaxXMLDepth {
			return nil, ErrXMLTooDeep
		}
	case xml.EndElement:
		xr.depth--
	}
	return tok, nil
}

// skipCurrent skips tokens until the matching EndElement of the element just opened.
func (xr *xmlReader) skipCurrent() error {
	target := xr.depth - 1
	for xr.depth > target {
		if _, err := xr.token(); err != nil {
			return err
		}
	}
	return nil
}

// --- relationships ---

type relationship struct {
	id       string
	relType  string
	target   string
	external bool
}

func relsPathFor(partPath string) string {
	dir := path.Dir(partPath)
	base := path.Base(partPath)
	if dir == "." || dir == "" {
		return "_rels/" + base + ".rels"
	}
	return dir + "/_rels/" + base + ".rels"
}

// resolvePartPath resolves an internal OOXML relationship target relative to
// baseDir and rejects any path escaping the zip package via "..".
func resolvePartPath(baseDir, target string) (string, bool) {
	t := strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")
	if t == "" || strings.Contains(t, "://") {
		return "", false
	}
	var joined string
	if strings.HasPrefix(t, "/") {
		joined = strings.TrimPrefix(t, "/")
	} else if baseDir == "" || baseDir == "." {
		joined = t
	} else {
		joined = baseDir + "/" + t
	}
	cleaned := path.Clean(joined)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	return cleaned, true
}

func parseRels(data []byte) (map[string]relationship, error) {
	out := map[string]relationship{}
	if len(data) == 0 {
		return out, nil
	}
	xr := newXMLReader(bytes.NewReader(data))
	for {
		tok, err := xr.token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "Relationship" {
			continue
		}
		rel := relationship{
			id:       attr(se, "Id"),
			relType:  attr(se, "Type"),
			target:   attr(se, "Target"),
			external: strings.EqualFold(attr(se, "TargetMode"), "External"),
		}
		if rel.id != "" {
			out[rel.id] = rel
		}
	}
	return out, nil
}

func relPartByType(rels map[string]relationship, baseDir, suffix, fallback string) string {
	for _, rel := range rels {
		if !rel.external && strings.HasSuffix(rel.relType, suffix) {
			if p, ok := resolvePartPath(baseDir, rel.target); ok {
				return p
			}
		}
	}
	return fallback
}

// --- comments ---

func parseComments(data []byte) (map[string]*Comment, error) {
	out := map[string]*Comment{}
	if len(data) == 0 {
		return out, nil
	}
	xr := newXMLReader(bytes.NewReader(data))
	for {
		tok, err := xr.token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "comment" {
			continue
		}
		cm := &Comment{
			ID:     attr(se, "id"),
			Author: attr(se, "author"),
			Date:   attr(se, "date"),
		}
		text, err := collectPlainText(xr)
		if err != nil {
			return nil, err
		}
		cm.Text = strings.TrimSpace(text)
		if cm.ID != "" {
			out[cm.ID] = cm
		}
	}
	return out, nil
}

func collectPlainText(xr *xmlReader) (string, error) {
	depth := xr.depth
	var b strings.Builder
	inText := false
	paraCount := 0
	for {
		tok, err := xr.token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				if paraCount > 0 {
					b.WriteByte('\n')
				}
				paraCount++
			case "t", "delText":
				inText = true
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t", "delText":
				inText = false
			}
			if xr.depth < depth {
				return b.String(), nil
			}
		}
	}
}

// --- document, notes, body, paragraphs, tables ---

type parser struct {
	arc       *archive
	styles    *styleSheet
	numbering *numberingState
	doc       *Document

	footnoteDefs map[string][]Block
	endnoteDefs  map[string][]Block
	footnoteNums map[string]int
	endnoteNums  map[string]int

	activeComments  []string
	commentHasRange map[string]bool
	pendingMarks    []string
}

type partCtx struct {
	dir     string
	rels    map[string]relationship
	topBody bool // true only at top-level document body (for bookmark indexing)
	inNote  bool // true when parsing footnotes/endnotes
}

type fieldFrame struct {
	inInstr    bool
	instr      strings.Builder
	linkURL    string
	linkAnchor string
}

type inlineCtx struct {
	part       partCtx
	paraStyle  string
	linkURL    string
	linkAnchor string
	rev        *Revision
	fields     []fieldFrame
}

func (ic *inlineCtx) effectiveLink() (url, anchor string) {
	if ic.linkURL != "" || ic.linkAnchor != "" {
		return ic.linkURL, ic.linkAnchor
	}
	for i := len(ic.fields) - 1; i >= 0; i-- {
		if ic.fields[i].linkURL != "" || ic.fields[i].linkAnchor != "" {
			return ic.fields[i].linkURL, ic.fields[i].linkAnchor
		}
	}
	return "", ""
}

func (ic *inlineCtx) inFieldInstr() bool {
	for i := len(ic.fields) - 1; i >= 0; i-- {
		if ic.fields[i].inInstr {
			return true
		}
	}
	return false
}

func (p *parser) loadPartRels(partPath string) (map[string]relationship, error) {
	data, ok, err := p.arc.readOptionalXML(relsPathFor(partPath))
	if err != nil || !ok {
		return map[string]relationship{}, err
	}
	return parseRels(data)
}

func (p *parser) parseNotesPart(data []byte, dir string, rels map[string]relationship, tag string, dst map[string][]Block) error {
	xr := newXMLReader(bytes.NewReader(data))
	pc := partCtx{dir: dir, rels: rels, inNote: true}
	for {
		tok, err := xr.token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != tag {
			continue
		}
		id := attr(se, "id")
		nt := strings.ToLower(attr(se, "type"))
		if nt == "separator" || nt == "continuationseparator" || nt == "continuationnotice" {
			if err := xr.skipCurrent(); err != nil {
				return err
			}
			continue
		}
		blocks, err := p.parseBlockContainer(xr, pc, nil)
		if err != nil {
			return err
		}
		if id != "" && len(blocks) > 0 {
			dst[id] = blocks
		}
	}
}

func (p *parser) parseDocumentBody(data []byte, dir string, rels map[string]relationship) error {
	xr := newXMLReader(bytes.NewReader(data))
	pc := partCtx{dir: dir, rels: rels, topBody: true}
	for {
		tok, err := xr.token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "body" {
			continue
		}
		blocks, err := p.parseBlockContainer(xr, pc, nil)
		if err != nil {
			return err
		}
		baseIdx := len(p.doc.Blocks)
		p.doc.Blocks = append(p.doc.Blocks, blocks...)
		for i := baseIdx; i < len(p.doc.Blocks); i++ {
			for _, bm := range p.doc.Blocks[i].Bookmarks {
				if _, exists := p.doc.Bookmarks[bm]; !exists {
					p.doc.Bookmarks[bm] = i
				}
			}
		}
	}
}

func (p *parser) parseBlockContainer(xr *xmlReader, pc partCtx, rev *Revision) ([]Block, error) {
	depth := xr.depth
	var blocks []Block
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "p":
				blks, err := p.parseParagraph(xr, pc, rev)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "tbl":
				tbl, err := p.parseTable(xr, pc)
				if err != nil {
					return nil, err
				}
				if tbl != nil {
					blk := Block{Kind: BlockTable, Table: tbl}
					if len(p.pendingMarks) > 0 {
						blk.Bookmarks = append(blk.Bookmarks, p.pendingMarks...)
						p.pendingMarks = nil
					}
					blocks = append(blocks, blk)
				}
			case "sdt":
				blks, err := p.parseSdtBlocks(xr, pc, rev)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "smartTag", "customXml":
				blks, err := p.parseBlockContainer(xr, pc, rev)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "ins", "moveTo":
				r := &Revision{Kind: RevInsert, Author: attr(t, "author"), Date: attr(t, "date")}
				blks, err := p.parseBlockContainer(xr, pc, r)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "del", "moveFrom":
				r := &Revision{Kind: RevDelete, Author: attr(t, "author"), Date: attr(t, "date")}
				blks, err := p.parseBlockContainer(xr, pc, r)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "AlternateContent":
				blks, err := p.parseAlternateBlocks(xr, pc, rev)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			case "oMathPara":
				txt, err := collectMathText(xr)
				if err != nil {
					return nil, err
				}
				if strings.TrimSpace(txt) != "" {
					blocks = append(blocks, Block{
						Kind: BlockParagraph,
						Paragraph: &Paragraph{
							Align:   AlignCenter,
							Inlines: []Inline{{Kind: InlineText, Text: txt, Math: true}},
						},
					})
				}
			case "bookmarkStart":
				if name := attr(t, "name"); name != "" && name != "_GoBack" {
					p.pendingMarks = append(p.pendingMarks, name)
				}
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "commentRangeStart":
				p.startComment(attr(t, "id"))
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "commentRangeEnd":
				p.endComment(attr(t, "id"))
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return blocks, nil
			}
		}
	}
}

func (p *parser) parseSdtBlocks(xr *xmlReader, pc partCtx, rev *Revision) ([]Block, error) {
	depth := xr.depth
	var blocks []Block
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "sdtContent" {
				blks, err := p.parseBlockContainer(xr, pc, rev)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, blks...)
			} else if err := xr.skipCurrent(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return blocks, nil
			}
		}
	}
}

func (p *parser) parseAlternateBlocks(xr *xmlReader, pc partCtx, rev *Revision) ([]Block, error) {
	depth := xr.depth
	var choice, fallback []Block
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Choice":
				choice, err = p.parseBlockContainer(xr, pc, rev)
				if err != nil {
					return nil, err
				}
			case "Fallback":
				if len(choice) > 0 {
					if err := xr.skipCurrent(); err != nil {
						return nil, err
					}
				} else {
					fallback, err = p.parseBlockContainer(xr, pc, rev)
					if err != nil {
						return nil, err
					}
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				if len(choice) > 0 {
					return choice, nil
				}
				return fallback, nil
			}
		}
	}
}

type paraAccum struct {
	inlines    []Inline
	txbxBlocks []Block
	bookmarks  []string
	hasPageBrk bool
}

func (p *parser) parseParagraph(xr *xmlReader, pc partCtx, rev *Revision) ([]Block, error) {
	depth := xr.depth
	var directPPr rawPPr
	ic := inlineCtx{part: pc, rev: rev}
	acc := &paraAccum{}
	if len(p.pendingMarks) > 0 {
		acc.bookmarks = append(acc.bookmarks, p.pendingMarks...)
		p.pendingMarks = nil
	}

	// We may see w:pPr first (always first in valid OOXML) before runs.
	var resolvedPPr rawPPr
	var heading int
	pPrResolved := false
	ensurePPr := func() {
		if pPrResolved {
			return
		}
		pPrResolved = true
		resolvedPPr, heading, ic.paraStyle = p.styles.resolvePPr(directPPr)
	}

	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "pPr" {
				directPPr, err = parsePPr(xr)
				if err != nil {
					return nil, err
				}
				continue
			}
			ensurePPr()
			if err := p.parseParaChild(xr, t, &ic, acc); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				ensurePPr()
				return p.finishParagraph(resolvedPPr, directPPr, heading, acc), nil
			}
		}
	}
}

func (p *parser) finishParagraph(resolved, direct rawPPr, heading int, acc *paraAccum) []Block {
	para := &Paragraph{
		Heading: heading,
		Shading: resolved.shading,
		Inlines: acc.inlines,
	}
	if resolved.align != nil {
		para.Align = *resolved.align
	}
	if resolved.indentLeft != nil {
		para.IndentLeft = *resolved.indentLeft
	}
	if resolved.indentFirst != nil {
		para.IndentFirst = *resolved.indentFirst
	}
	if resolved.spaceBefore != nil {
		para.SpaceBefore = *resolved.spaceBefore
	}
	if resolved.spaceAfter != nil {
		para.SpaceAfter = *resolved.spaceAfter
	}

	if resolved.numID != nil && *resolved.numID > 0 {
		lvl := 0
		if resolved.numLvl != nil {
			lvl = *resolved.numLvl
		}
		marker, lvlIndent := p.numbering.next(*resolved.numID, lvl)
		para.ListMarker = marker
		para.ListLevel = lvl
		if resolved.indentLeft == nil && lvlIndent != nil {
			para.IndentLeft = *lvlIndent
		}
	}

	var out []Block
	if resolved.pageBreakBefore {
		out = append(out, Block{Kind: BlockBreak})
	}
	// Keep paragraph if it has visible content, a list marker, bookmarks, or no
	// textboxes/breaks replacing it. Empty spacing paragraphs are kept when they
	// don't only wrap a page break.
	hasContent := len(para.Inlines) > 0 || para.ListMarker != "" || len(acc.bookmarks) > 0
	if hasContent || (len(acc.txbxBlocks) == 0 && !acc.hasPageBrk && !direct.hasSectPr) {
		out = append(out, Block{
			Kind:      BlockParagraph,
			Paragraph: para,
			Bookmarks: acc.bookmarks,
		})
	}
	out = append(out, acc.txbxBlocks...)
	if acc.hasPageBrk || direct.hasSectPr {
		out = append(out, Block{Kind: BlockBreak})
	}
	return out
}

func (p *parser) parseParaChild(xr *xmlReader, se xml.StartElement, ic *inlineCtx, acc *paraAccum) error {
	switch se.Name.Local {
	case "r":
		return p.parseRun(xr, ic, acc)
	case "hyperlink":
		sub := *ic
		if rID := attr(se, "id"); rID != "" {
			if rel, ok := ic.part.rels[rID]; ok {
				sub.linkURL = rel.target
			}
		}
		if anchor := attr(se, "anchor"); anchor != "" {
			sub.linkAnchor = anchor
		}
		return p.parseInlineContainer(xr, &sub, acc)
	case "fldSimple":
		sub := *ic
		url, anchor := parseHyperlinkInstr(attr(se, "instr"))
		if url != "" {
			sub.linkURL = url
		}
		if anchor != "" {
			sub.linkAnchor = anchor
		}
		return p.parseInlineContainer(xr, &sub, acc)
	case "ins", "moveTo":
		sub := *ic
		sub.rev = &Revision{Kind: RevInsert, Author: attr(se, "author"), Date: attr(se, "date")}
		return p.parseInlineContainer(xr, &sub, acc)
	case "del", "moveFrom":
		sub := *ic
		sub.rev = &Revision{Kind: RevDelete, Author: attr(se, "author"), Date: attr(se, "date")}
		return p.parseInlineContainer(xr, &sub, acc)
	case "sdt":
		return p.parseSdtInlines(xr, ic, acc)
	case "smartTag", "customXml":
		return p.parseInlineContainer(xr, ic, acc)
	case "AlternateContent":
		return p.parseAlternateInlines(xr, ic, acc)
	case "oMath", "oMathPara":
		txt, err := collectMathText(xr)
		if err != nil {
			return err
		}
		if txt != "" {
			rs := p.styles.resolveRPr(ic.paraStyle, rawRPr{})
			acc.inlines = append(acc.inlines, p.makeInline(Inline{
				Kind:  InlineText,
				Text:  txt,
				Style: rs,
				Math:  true,
			}, ic))
		}
		return nil
	case "bookmarkStart":
		if name := attr(se, "name"); name != "" && name != "_GoBack" {
			acc.bookmarks = append(acc.bookmarks, name)
		}
		return xr.skipCurrent()
	case "commentRangeStart":
		p.startComment(attr(se, "id"))
		return xr.skipCurrent()
	case "commentRangeEnd":
		p.endComment(attr(se, "id"))
		return xr.skipCurrent()
	default:
		return xr.skipCurrent()
	}
}

func (p *parser) parseInlineContainer(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if err := p.parseParaChild(xr, t, ic, acc); err != nil {
				return err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

func (p *parser) parseSdtInlines(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "sdtContent" {
				if err := p.parseInlineContainer(xr, ic, acc); err != nil {
					return err
				}
			} else if err := xr.skipCurrent(); err != nil {
				return err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

func (p *parser) parseAlternateInlines(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	choiceUsed := false
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Choice":
				beforeIn, beforeTx := len(acc.inlines), len(acc.txbxBlocks)
				if err := p.parseAlternateBranch(xr, ic, acc); err != nil {
					return err
				}
				if len(acc.inlines) > beforeIn || len(acc.txbxBlocks) > beforeTx {
					choiceUsed = true
				}
			case "Fallback":
				if choiceUsed {
					if err := xr.skipCurrent(); err != nil {
						return err
					}
				} else if err := p.parseAlternateBranch(xr, ic, acc); err != nil {
					return err
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

// parseAlternateBranch handles mc:Choice / mc:Fallback inside either a paragraph
// or a run (where direct children may be w:drawing, w:pict, w:r, etc.).
func (p *parser) parseAlternateBranch(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "drawing":
				if err := p.parseDrawing(xr, ic, acc); err != nil {
					return err
				}
			case "pict":
				if err := p.parsePict(xr, ic, acc); err != nil {
					return err
				}
			default:
				if err := p.parseParaChild(xr, t, ic, acc); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

func (p *parser) parseRun(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	var directRPr rawRPr
	var rs RunStyle
	rPrResolved := false
	ensureRPr := func() RunStyle {
		if !rPrResolved {
			rPrResolved = true
			rs = p.styles.resolveRPr(ic.paraStyle, directRPr)
		}
		return rs
	}

	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rPr":
				directRPr, err = parseRPr(xr)
				if err != nil {
					return err
				}
			case "t", "delText":
				txt, err := readElemText(xr)
				if err != nil {
					return err
				}
				if txt == "" || ic.inFieldInstr() {
					continue
				}
				acc.inlines = append(acc.inlines, p.makeInline(Inline{
					Kind:  InlineText,
					Text:  txt,
					Style: ensureRPr(),
				}, ic))
			case "instrText":
				txt, err := readElemText(xr)
				if err != nil {
					return err
				}
				if len(ic.fields) > 0 && ic.fields[len(ic.fields)-1].inInstr {
					ic.fields[len(ic.fields)-1].instr.WriteString(txt)
				}
			case "fldChar":
				switch strings.ToLower(attr(t, "fldCharType")) {
				case "begin":
					ic.fields = append(ic.fields, fieldFrame{inInstr: true})
				case "separate":
					if len(ic.fields) > 0 {
						top := &ic.fields[len(ic.fields)-1]
						top.inInstr = false
						top.linkURL, top.linkAnchor = parseHyperlinkInstr(top.instr.String())
					}
				case "end":
					if len(ic.fields) > 0 {
						ic.fields = ic.fields[:len(ic.fields)-1]
					}
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "tab", "ptab":
				if !ic.inFieldInstr() {
					acc.inlines = append(acc.inlines, p.makeInline(Inline{Kind: InlineTab, Style: ensureRPr()}, ic))
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "br":
				brType := strings.ToLower(attr(t, "type"))
				if brType == "page" {
					acc.hasPageBrk = true
				} else if !ic.inFieldInstr() {
					acc.inlines = append(acc.inlines, p.makeInline(Inline{Kind: InlineBreak, Style: ensureRPr()}, ic))
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "cr":
				if !ic.inFieldInstr() {
					acc.inlines = append(acc.inlines, p.makeInline(Inline{Kind: InlineBreak, Style: ensureRPr()}, ic))
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "noBreakHyphen":
				if !ic.inFieldInstr() {
					acc.inlines = append(acc.inlines, p.makeInline(Inline{Kind: InlineText, Text: "-", Style: ensureRPr()}, ic))
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "drawing":
				if err := p.parseDrawing(xr, ic, acc); err != nil {
					return err
				}
			case "pict":
				if err := p.parsePict(xr, ic, acc); err != nil {
					return err
				}
			case "AlternateContent":
				if err := p.parseAlternateInlines(xr, ic, acc); err != nil {
					return err
				}
			case "footnoteReference":
				id := attr(t, "id")
				if err := xr.skipCurrent(); err != nil {
					return err
				}
				if !ic.part.inNote && id != "" {
					if num, ok := p.referenceNote(id, true); ok {
						acc.inlines = append(acc.inlines, p.makeInline(Inline{
							Kind:    InlineFootnote,
							NoteID:  id,
							NoteNum: num,
							Style:   ensureRPr(),
						}, ic))
					}
				}
			case "endnoteReference":
				id := attr(t, "id")
				if err := xr.skipCurrent(); err != nil {
					return err
				}
				if !ic.part.inNote && id != "" {
					if num, ok := p.referenceNote(id, false); ok {
						acc.inlines = append(acc.inlines, p.makeInline(Inline{
							Kind:    InlineEndnote,
							NoteID:  id,
							NoteNum: num,
							Style:   ensureRPr(),
						}, ic))
					}
				}
			case "commentReference":
				id := attr(t, "id")
				if err := xr.skipCurrent(); err != nil {
					return err
				}
				if id != "" && p.doc.Comments[id] != nil && !p.commentHasRange[id] {
					acc.inlines = append(acc.inlines, Inline{
						Kind:       InlineCommentRef,
						CommentIDs: []string{id},
					})
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

func (p *parser) makeInline(in Inline, ic *inlineCtx) Inline {
	url, anchor := ic.effectiveLink()
	in.LinkURL = url
	in.LinkAnchor = anchor
	in.Revision = ic.rev
	if len(p.activeComments) > 0 {
		in.CommentIDs = append([]string(nil), p.activeComments...)
		for _, id := range p.activeComments {
			p.commentHasRange[id] = true
		}
	}
	return in
}

func (p *parser) referenceNote(id string, footnote bool) (int, bool) {
	if footnote {
		if n, ok := p.footnoteNums[id]; ok {
			return n, true
		}
		blocks, ok := p.footnoteDefs[id]
		if !ok {
			return 0, false
		}
		num := len(p.doc.Footnotes) + 1
		p.footnoteNums[id] = num
		p.doc.Footnotes = append(p.doc.Footnotes, Note{ID: id, Number: num, Blocks: blocks})
		return num, true
	}
	if n, ok := p.endnoteNums[id]; ok {
		return n, true
	}
	blocks, ok := p.endnoteDefs[id]
	if !ok {
		return 0, false
	}
	num := len(p.doc.Endnotes) + 1
	p.endnoteNums[id] = num
	p.doc.Endnotes = append(p.doc.Endnotes, Note{ID: id, Number: num, Blocks: blocks})
	return num, true
}

func (p *parser) startComment(id string) {
	if id == "" || p.doc.Comments[id] == nil {
		return
	}
	for _, cur := range p.activeComments {
		if cur == id {
			return
		}
	}
	p.activeComments = append(p.activeComments, id)
}

func (p *parser) endComment(id string) {
	for i, cur := range p.activeComments {
		if cur == id {
			p.activeComments = append(p.activeComments[:i], p.activeComments[i+1:]...)
			return
		}
	}
}

// --- drawings, VML pictures, text boxes ---

func (p *parser) parseDrawing(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	var widthDIP, heightDIP float32
	var alt string
	var embedID, linkID string

	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "extent":
				if cx, ok := attrInt(t, "cx"); ok && cx > 0 {
					widthDIP = float32(cx) * dipPerInch / emuPerInch
				}
				if cy, ok := attrInt(t, "cy"); ok && cy > 0 {
					heightDIP = float32(cy) * dipPerInch / emuPerInch
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "docPr":
				if d := attr(t, "descr"); d != "" {
					alt = d
				} else if title := attr(t, "title"); title != "" {
					alt = title
				} else if name := attr(t, "name"); name != "" {
					alt = name
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "blip":
				if e := attr(t, "embed"); e != "" {
					embedID = e
				}
				if l := attr(t, "link"); l != "" {
					linkID = l
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "txbxContent":
				tbPC := ic.part
				tbPC.topBody = false
				blks, err := p.parseBlockContainer(xr, tbPC, ic.rev)
				if err != nil {
					return err
				}
				markTextBox(blks)
				acc.txbxBlocks = append(acc.txbxBlocks, blks...)
			case "AlternateContent":
				if err := p.parseAlternateInlines(xr, ic, acc); err != nil {
					return err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				if embedID != "" || linkID != "" {
					imgRef, err := p.resolveImage(ic.part, embedID, linkID, widthDIP, heightDIP, alt)
					if err != nil {
						return err
					}
					if imgRef != nil {
						acc.inlines = append(acc.inlines, p.makeInline(Inline{
							Kind:  InlineImage,
							Image: imgRef,
						}, ic))
					}
				}
				return nil
			}
		}
	}
}

func (p *parser) parsePict(xr *xmlReader, ic *inlineCtx, acc *paraAccum) error {
	depth := xr.depth
	var widthDIP, heightDIP float32
	var relID, alt string
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "shape":
				w, h := parseVMLSize(attr(t, "style"))
				if w > 0 {
					widthDIP = w
				}
				if h > 0 {
					heightDIP = h
				}
			case "imagedata":
				if id := attr(t, "id"); id != "" {
					relID = id
				}
				if title := attr(t, "title"); title != "" {
					alt = title
				}
				if err := xr.skipCurrent(); err != nil {
					return err
				}
			case "txbxContent":
				tbPC := ic.part
				tbPC.topBody = false
				blks, err := p.parseBlockContainer(xr, tbPC, ic.rev)
				if err != nil {
					return err
				}
				markTextBox(blks)
				acc.txbxBlocks = append(acc.txbxBlocks, blks...)
			}
		case xml.EndElement:
			if xr.depth < depth {
				if relID != "" {
					rel, ok := ic.part.rels[relID]
					if ok {
						var embedID, linkID string
						if rel.external {
							linkID = relID
						} else {
							embedID = relID
						}
						imgRef, err := p.resolveImage(ic.part, embedID, linkID, widthDIP, heightDIP, alt)
						if err != nil {
							return err
						}
						if imgRef != nil {
							acc.inlines = append(acc.inlines, p.makeInline(Inline{
								Kind:  InlineImage,
								Image: imgRef,
							}, ic))
						}
					}
				}
				return nil
			}
		}
	}
}

func markTextBox(blocks []Block) {
	for i := range blocks {
		if blocks[i].Paragraph != nil {
			blocks[i].Paragraph.InTextBox = true
		}
	}
}

func (p *parser) resolveImage(pc partCtx, embedID, linkID string, w, h float32, alt string) (*ImageRef, error) {
	if embedID == "" && linkID != "" {
		return &ImageRef{
			Format:    "外链",
			WidthDIP:  w,
			HeightDIP: h,
			Alt:       alt,
			External:  true,
			Supported: false,
		}, nil
	}
	rel, ok := pc.rels[embedID]
	if !ok {
		return nil, nil
	}
	if rel.external {
		return &ImageRef{
			Format:    "外链",
			WidthDIP:  w,
			HeightDIP: h,
			Alt:       alt,
			External:  true,
			Supported: false,
		}, nil
	}
	partPath, ok := resolvePartPath(pc.dir, rel.target)
	if !ok {
		return nil, nil
	}
	media, loaded := p.doc.Media[partPath]
	if !loaded {
		hdr, exists, err := p.arc.sniffMediaHeader(partPath)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, nil
		}
		format, supported := detectImageFormat(partPath, hdr)
		var data []byte
		if supported {
			data, _, err = p.arc.readMedia(partPath)
			if err != nil {
				return nil, err
			}
		}
		media = &Media{
			Path:      partPath,
			Format:    format,
			Supported: supported,
			Data:      data,
		}
		p.doc.Media[partPath] = media
	}
	return &ImageRef{
		MediaPath: partPath,
		Format:    media.Format,
		WidthDIP:  w,
		HeightDIP: h,
		Alt:       alt,
		Supported: media.Supported,
	}, nil
}

func detectImageFormat(partPath string, data []byte) (format string, supported bool) {
	switch {
	case len(data) >= 8 && bytes.Equal(data[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return "PNG", true
	case len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "JPEG", true
	case len(data) >= 6 && (bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))):
		return "GIF", true
	case len(data) >= 2 && data[0] == 'B' && data[1] == 'M':
		return "BMP", true
	case len(data) >= 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")):
		return "WEBP", true
	case len(data) >= 44 && bytes.Equal(data[40:44], []byte(" EMF")):
		return "EMF", false
	case len(data) >= 4 && (bytes.Equal(data[:4], []byte{0xD7, 0xCD, 0xC6, 0x9A}) || bytes.Equal(data[:4], []byte{0x01, 0x00, 0x09, 0x00})):
		return "WMF", false
	}
	ext := strings.ToUpper(strings.TrimPrefix(path.Ext(partPath), "."))
	switch ext {
	case "PNG", "JPG", "JPEG", "GIF", "BMP", "WEBP":
		if ext == "JPG" {
			ext = "JPEG"
		}
		return ext, true
	case "":
		return "未知格式", false
	default:
		return ext, false
	}
}

func parseVMLSize(css string) (w, h float32) {
	for _, decl := range strings.Split(css, ";") {
		k, v, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.ToLower(strings.TrimSpace(v))
		var val float32
		switch {
		case strings.HasSuffix(v, "pt"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "pt"), 32); err == nil {
				val = float32(f) * 96.0 / 72.0
			}
		case strings.HasSuffix(v, "in"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "in"), 32); err == nil {
				val = float32(f) * 96.0
			}
		case strings.HasSuffix(v, "px"):
			if f, err := strconv.ParseFloat(strings.TrimSuffix(v, "px"), 32); err == nil {
				val = float32(f)
			}
		}
		switch k {
		case "width":
			w = val
		case "height":
			h = val
		}
	}
	return w, h
}

// --- tables ---

func (p *parser) parseTable(xr *xmlReader, pc partCtx) (*Table, error) {
	depth := xr.depth
	tbl := &Table{}
	cellPC := pc
	cellPC.topBody = false

	type rawCell struct {
		cell   TableCell
		vMerge string // "", "restart", "continue"
	}
	var rawRows [][]rawCell

	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblGrid":
				widths, err := parseTblGrid(xr)
				if err != nil {
					return nil, err
				}
				tbl.ColWidths = widths
			case "tr":
				header, cells, err := p.parseTableRow(xr, cellPC)
				if err != nil {
					return nil, err
				}
				var rcs []rawCell
				for _, c := range cells {
					rcs = append(rcs, rawCell{cell: c.cell, vMerge: c.vMerge})
				}
				rawRows = append(rawRows, rcs)
				tbl.Rows = append(tbl.Rows, TableRow{Header: header})
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				// Compute grid column count and resolve vMerge vertical spans.
				maxCols := len(tbl.ColWidths)
				for rIdx, rcs := range rawRows {
					cells := make([]TableCell, len(rcs))
					for i, rc := range rcs {
						cells[i] = rc.cell
						if end := rc.cell.Col + rc.cell.ColSpan; end > maxCols {
							maxCols = end
						}
					}
					tbl.Rows[rIdx].Cells = cells
				}

				for rIdx, rcs := range rawRows {
					for cIdx, rc := range rcs {
						if rc.vMerge != "continue" {
							continue
						}
						col := rc.cell.Col
						// Walk upward to find the cell starting this vertical merge.
						for up := rIdx - 1; up >= 0; up-- {
							found := false
							for uIdx := range tbl.Rows[up].Cells {
								uc := &tbl.Rows[up].Cells[uIdx]
								if uc.Col == col && !uc.Covered {
									uc.RowSpan++
									tbl.Rows[rIdx].Cells[cIdx].Covered = true
									tbl.Rows[rIdx].Cells[cIdx].RowSpan = 0
									found = true
									break
								}
							}
							if found {
								break
							}
						}
					}
				}

				if len(tbl.ColWidths) < maxCols {
					derived := make([]float32, maxCols)
					copy(derived, tbl.ColWidths)
					for _, row := range tbl.Rows {
						for _, cell := range row.Cells {
							if cell.ColSpan == 1 && cell.WidthDIP > 0 && cell.Col < maxCols && derived[cell.Col] == 0 {
								derived[cell.Col] = cell.WidthDIP
							}
						}
					}
					for i := range derived {
						if derived[i] <= 0 {
							derived[i] = defaultColWidthDIP
						}
					}
					tbl.ColWidths = derived
				}
				numCols := len(tbl.ColWidths)
				numRows := len(tbl.Rows)
				if numCols == 0 || numRows == 0 {
					return nil, nil
				}
				// Guarantee every non-covered cell stays strictly inside the grid bounds.
				for rIdx := range tbl.Rows {
					valid := tbl.Rows[rIdx].Cells[:0]
					for _, cell := range tbl.Rows[rIdx].Cells {
						if cell.Col < 0 || cell.Col >= numCols {
							continue
						}
						if !cell.Covered {
							cell.ColSpan = min(max(cell.ColSpan, 1), numCols-cell.Col)
							cell.RowSpan = min(max(cell.RowSpan, 1), numRows-rIdx)
						}
						valid = append(valid, cell)
					}
					tbl.Rows[rIdx].Cells = valid
				}
				return tbl, nil
			}
		}
	}
}

func parseTblGrid(xr *xmlReader) ([]float32, error) {
	depth := xr.depth
	var widths []float32
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "gridCol" {
				if w, ok := attrInt(t, "w"); ok && w > 0 {
					widths = append(widths, float32(w)/twipsPerDIP)
				} else {
					widths = append(widths, defaultColWidthDIP)
				}
			}
			if err := xr.skipCurrent(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return widths, nil
			}
		}
	}
}

type parsedCell struct {
	cell   TableCell
	vMerge string
}

func (p *parser) parseTableRow(xr *xmlReader, pc partCtx) (header bool, cells []parsedCell, err error) {
	depth := xr.depth
	col := 0
	for {
		tok, err := xr.token()
		if err != nil {
			return false, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "trPr":
				h, before, err := parseTrPr(xr)
				if err != nil {
					return false, nil, err
				}
				header = h
				col += before
			case "tc":
				pcCell, err := p.parseTableCell(xr, pc, col)
				if err != nil {
					return false, nil, err
				}
				col += pcCell.cell.ColSpan
				cells = append(cells, pcCell)
			default:
				if err := xr.skipCurrent(); err != nil {
					return false, nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return header, cells, nil
			}
		}
	}
}

func parseTrPr(xr *xmlReader) (header bool, gridBefore int, err error) {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return false, 0, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tblHeader":
				header = attrToggle(t)
			case "gridBefore":
				if v, ok := attrInt(t, "val"); ok && v > 0 {
					gridBefore = v
				}
			}
			if err := xr.skipCurrent(); err != nil {
				return false, 0, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return header, gridBefore, nil
			}
		}
	}
}

func (p *parser) parseTableCell(xr *xmlReader, pc partCtx, col int) (parsedCell, error) {
	depth := xr.depth
	out := parsedCell{
		cell: TableCell{
			Col:     col,
			ColSpan: 1,
			RowSpan: 1,
		},
	}
	for {
		tok, err := xr.token()
		if err != nil {
			return out, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "tcPr":
				colSpan, vMerge, widthDIP, shading, vAlign, err := parseTcPr(xr)
				if err != nil {
					return out, err
				}
				if colSpan > 1 {
					out.cell.ColSpan = colSpan
				}
				out.vMerge = vMerge
				out.cell.WidthDIP = widthDIP
				out.cell.Shading = shading
				out.cell.VAlign = vAlign
			case "p":
				blks, err := p.parseParagraph(xr, pc, nil)
				if err != nil {
					return out, err
				}
				out.cell.Blocks = append(out.cell.Blocks, blks...)
			case "tbl":
				tbl, err := p.parseTable(xr, pc)
				if err != nil {
					return out, err
				}
				if tbl != nil {
					out.cell.Blocks = append(out.cell.Blocks, Block{Kind: BlockTable, Table: tbl})
				}
			case "sdt":
				blks, err := p.parseSdtBlocks(xr, pc, nil)
				if err != nil {
					return out, err
				}
				out.cell.Blocks = append(out.cell.Blocks, blks...)
			default:
				if err := xr.skipCurrent(); err != nil {
					return out, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return out, nil
			}
		}
	}
}

func parseTcPr(xr *xmlReader) (colSpan int, vMerge string, widthDIP float32, shading string, vAlign VAlign, err error) {
	depth := xr.depth
	colSpan = 1
	for {
		tok, err := xr.token()
		if err != nil {
			return 1, "", 0, "", VAlignTop, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "gridSpan":
				if v, ok := attrInt(t, "val"); ok && v > 1 {
					colSpan = v
				}
			case "vMerge":
				val := strings.ToLower(attr(t, "val"))
				if val == "restart" {
					vMerge = "restart"
				} else {
					vMerge = "continue"
				}
			case "tcW":
				if strings.ToLower(attr(t, "type")) == "dxa" {
					if v, ok := attrInt(t, "w"); ok && v > 0 {
						widthDIP = float32(v) / twipsPerDIP
					}
				}
			case "shd":
				if fill := normalizeHexColor(attr(t, "fill")); fill != "" && strings.ToLower(attr(t, "val")) != "nil" {
					shading = fill
				}
			case "vAlign":
				switch strings.ToLower(attr(t, "val")) {
				case "center":
					vAlign = VAlignCenter
				case "bottom":
					vAlign = VAlignBottom
				}
			}
			if err := xr.skipCurrent(); err != nil {
				return 1, "", 0, "", VAlignTop, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return colSpan, vMerge, widthDIP, shading, vAlign, nil
			}
		}
	}
}

// --- helpers: math text, element text, HYPERLINK field instruction ---

func collectMathText(xr *xmlReader) (string, error) {
	depth := xr.depth
	var b strings.Builder
	inT := false
	for {
		tok, err := xr.token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
			}
		case xml.CharData:
			if inT {
				b.Write(t)
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			}
			if xr.depth < depth {
				return b.String(), nil
			}
		}
	}
}

func readElemText(xr *xmlReader) (string, error) {
	depth := xr.depth
	var b strings.Builder
	for {
		tok, err := xr.token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			if xr.depth < depth {
				return b.String(), nil
			}
		}
	}
}

// parseHyperlinkInstr extracts the target URL or internal \l bookmark anchor
// from a Word HYPERLINK field instruction (w:fldSimple or w:instrText).
func parseHyperlinkInstr(instr string) (url, anchor string) {
	s := strings.TrimSpace(instr)
	if len(s) < 9 || !strings.EqualFold(s[:9], "HYPERLINK") {
		return "", ""
	}
	rest := strings.TrimSpace(s[9:])
	tokens := splitFieldTokens(rest)
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if strings.EqualFold(tok, `\l`) && i+1 < len(tokens) {
			anchor = tokens[i+1]
			i++
			continue
		}
		if strings.HasPrefix(tok, `\`) {
			// Skip other switches (\o tooltip, \t target, etc.).
			if (strings.EqualFold(tok, `\o`) || strings.EqualFold(tok, `\t`)) && i+1 < len(tokens) {
				i++
			}
			continue
		}
		if url == "" {
			url = tok
		}
	}
	return url, anchor
}

func splitFieldTokens(s string) []string {
	var out []string
	i := 0
	for i < len(s) {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == '"' {
			i++
			start := i
			for i < len(s) && s[i] != '"' {
				i++
			}
			out = append(out, s[start:i])
			if i < len(s) {
				i++
			}
		} else {
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '\t' {
				i++
			}
			out = append(out, s[start:i])
		}
	}
	return out
}
