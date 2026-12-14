package ooxml

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

const (
	// twipsPerDIP converts OOXML twips (1/1440 in) to CSS/MyGo DIPs (1/96 in).
	twipsPerDIP = 15.0
	// defaultBaseSizeHalf is Word's fallback body size: 11 pt = 22 half-points.
	defaultBaseSizeHalf = 22
	// maxStyleChain bounds basedOn resolution against cyclic definitions.
	maxStyleChain = 32
)

type rawRPr struct {
	rStyle       string
	bold         *bool
	italic       *bool
	underline    *bool
	strike       *bool
	vertAlign    string // "superscript", "subscript", "baseline"
	fontSizeHalf *int
	color        string // uppercase 6-hex or "auto"
	highlight    string
	shading      string // uppercase 6-hex or "auto"
	fontName     string
}

type rawPPr struct {
	pStyle          string
	outlineLvl      *int // 0..9
	align           *Align
	indentLeft      *float32
	indentFirst     *float32
	spaceBefore     *float32
	spaceAfter      *float32
	shading         string
	numID           *int
	numLvl          *int
	pageBreakBefore bool
	hasSectPr       bool
}

type styleDef struct {
	id        string
	styleType string // "paragraph", "character", "numbering", "table"
	name      string
	basedOn   string
	isDefault bool
	pPr       rawPPr
	rPr       rawRPr
}

type styleSheet struct {
	defaultRPr       rawRPr
	defaultPPr       rawPPr
	defaultParaStyle string
	byID             map[string]*styleDef
}

func newStyleSheet() *styleSheet {
	return &styleSheet{byID: map[string]*styleDef{}}
}

func parseStyles(data []byte) (*styleSheet, error) {
	ss := newStyleSheet()
	if len(data) == 0 {
		return ss, nil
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
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "docDefaults":
			if err := ss.parseDocDefaults(xr); err != nil {
				return nil, err
			}
		case "style":
			st, err := parseStyleElement(xr, se)
			if err != nil {
				return nil, err
			}
			if st.id != "" {
				ss.byID[st.id] = st
				if st.styleType == "paragraph" && st.isDefault {
					ss.defaultParaStyle = st.id
				}
			}
		}
	}
	return ss, nil
}

func (ss *styleSheet) parseDocDefaults(xr *xmlReader) error {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rPr":
				r, err := parseRPr(xr)
				if err != nil {
					return err
				}
				ss.defaultRPr = r
			case "pPr":
				p, err := parsePPr(xr)
				if err != nil {
					return err
				}
				ss.defaultPPr = p
			}
		case xml.EndElement:
			if xr.depth < depth {
				return nil
			}
		}
	}
}

func parseStyleElement(xr *xmlReader, start xml.StartElement) (*styleDef, error) {
	st := &styleDef{
		id:        attr(start, "styleId"),
		styleType: attr(start, "type"),
		isDefault: attrBool(start, "default", false),
	}
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "name":
				st.name = attr(t, "val")
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "basedOn":
				st.basedOn = attr(t, "val")
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "pPr":
				p, err := parsePPr(xr)
				if err != nil {
					return nil, err
				}
				st.pPr = p
			case "rPr":
				r, err := parseRPr(xr)
				if err != nil {
					return nil, err
				}
				st.rPr = r
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return st, nil
			}
		}
	}
}

func parsePPr(xr *xmlReader) (rawPPr, error) {
	var p rawPPr
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return p, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "pStyle":
				p.pStyle = attr(t, "val")
			case "outlineLvl":
				if v, ok := attrInt(t, "val"); ok {
					p.outlineLvl = &v
				}
			case "jc":
				switch strings.ToLower(attr(t, "val")) {
				case "center":
					a := AlignCenter
					p.align = &a
				case "right", "end":
					a := AlignRight
					p.align = &a
				case "left", "start", "both", "distribute":
					a := AlignLeft
					p.align = &a
				}
			case "ind":
				if v, ok := attrInt(t, "left"); ok {
					f := float32(v) / twipsPerDIP
					p.indentLeft = &f
				} else if v, ok := attrInt(t, "start"); ok {
					f := float32(v) / twipsPerDIP
					p.indentLeft = &f
				}
				if v, ok := attrInt(t, "firstLine"); ok {
					f := float32(v) / twipsPerDIP
					p.indentFirst = &f
				} else if v, ok := attrInt(t, "hanging"); ok {
					f := -float32(v) / twipsPerDIP
					p.indentFirst = &f
				}
			case "spacing":
				if v, ok := attrInt(t, "before"); ok && v >= 0 {
					f := float32(v) / twipsPerDIP
					p.spaceBefore = &f
				}
				if v, ok := attrInt(t, "after"); ok && v >= 0 {
					f := float32(v) / twipsPerDIP
					p.spaceAfter = &f
				}
			case "shd":
				if fill := normalizeHexColor(attr(t, "fill")); fill != "" && strings.ToLower(attr(t, "val")) != "nil" {
					p.shading = fill
				}
			case "pageBreakBefore":
				p.pageBreakBefore = attrToggle(t)
			case "sectPr":
				p.hasSectPr = true
			case "numPr":
				numID, numLvl, err := parseNumPr(xr)
				if err != nil {
					return p, err
				}
				p.numID = numID
				p.numLvl = numLvl
				continue
			}
			if err := xr.skipCurrent(); err != nil {
				return p, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return p, nil
			}
		}
	}
}

func parseNumPr(xr *xmlReader) (numID *int, numLvl *int, err error) {
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numId":
				if v, ok := attrInt(t, "val"); ok {
					numID = &v
				}
			case "ilvl":
				if v, ok := attrInt(t, "val"); ok {
					numLvl = &v
				}
			}
			if err := xr.skipCurrent(); err != nil {
				return nil, nil, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return numID, numLvl, nil
			}
		}
	}
}

func parseRPr(xr *xmlReader) (rawRPr, error) {
	var r rawRPr
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return r, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "rStyle":
				r.rStyle = attr(t, "val")
			case "b":
				v := attrToggle(t)
				r.bold = &v
			case "i":
				v := attrToggle(t)
				r.italic = &v
			case "u":
				val := strings.ToLower(attr(t, "val"))
				v := val != "none" && val != "false" && val != "0"
				r.underline = &v
			case "strike", "dstrike":
				v := attrToggle(t)
				r.strike = &v
			case "vertAlign":
				r.vertAlign = strings.ToLower(attr(t, "val"))
			case "sz":
				if v, ok := attrInt(t, "val"); ok && v > 0 {
					r.fontSizeHalf = &v
				}
			case "color":
				val := attr(t, "val")
				if strings.EqualFold(val, "auto") {
					r.color = "auto"
				} else if hex := normalizeHexColor(val); hex != "" {
					r.color = hex
				}
			case "highlight":
				val := attr(t, "val")
				if val != "" {
					r.highlight = val
				}
			case "shd":
				if strings.EqualFold(attr(t, "val"), "nil") || strings.EqualFold(attr(t, "fill"), "auto") {
					r.shading = "auto"
				} else if hex := normalizeHexColor(attr(t, "fill")); hex != "" {
					r.shading = hex
				}
			case "rFonts":
				for _, k := range []string{"ascii", "hAnsi", "cs", "eastAsia"} {
					if fn := attr(t, k); fn != "" {
						r.fontName = fn
						break
					}
				}
			}
			if err := xr.skipCurrent(); err != nil {
				return r, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return r, nil
			}
		}
	}
}

func (ss *styleSheet) baseSizeHalf() int {
	if ss.defaultParaStyle != "" {
		chain := ss.chain(ss.defaultParaStyle)
		for _, st := range chain {
			if st.rPr.fontSizeHalf != nil && *st.rPr.fontSizeHalf > 0 {
				return *st.rPr.fontSizeHalf
			}
		}
	}
	if ss.defaultRPr.fontSizeHalf != nil && *ss.defaultRPr.fontSizeHalf > 0 {
		return *ss.defaultRPr.fontSizeHalf
	}
	return defaultBaseSizeHalf
}

// chain returns styles from most-specific (id) to least-specific root via basedOn.
func (ss *styleSheet) chain(id string) []*styleDef {
	if id == "" {
		return nil
	}
	var out []*styleDef
	cur := id
	for range maxStyleChain {
		st := ss.byID[cur]
		if st == nil {
			break
		}
		out = append(out, st)
		if st.basedOn == "" || st.basedOn == cur {
			break
		}
		cur = st.basedOn
	}
	return out
}

func mergePPr(base *rawPPr, over rawPPr) {
	if over.outlineLvl != nil {
		base.outlineLvl = over.outlineLvl
	}
	if over.align != nil {
		base.align = over.align
	}
	if over.indentLeft != nil {
		base.indentLeft = over.indentLeft
	}
	if over.indentFirst != nil {
		base.indentFirst = over.indentFirst
	}
	if over.spaceBefore != nil {
		base.spaceBefore = over.spaceBefore
	}
	if over.spaceAfter != nil {
		base.spaceAfter = over.spaceAfter
	}
	if over.shading != "" {
		base.shading = over.shading
	}
	if over.numID != nil {
		base.numID = over.numID
	}
	if over.numLvl != nil {
		base.numLvl = over.numLvl
	}
	if over.pageBreakBefore {
		base.pageBreakBefore = true
	}
}

func mergeRPr(base *rawRPr, over rawRPr) {
	if over.bold != nil {
		base.bold = over.bold
	}
	if over.italic != nil {
		base.italic = over.italic
	}
	if over.underline != nil {
		base.underline = over.underline
	}
	if over.strike != nil {
		base.strike = over.strike
	}
	if over.vertAlign != "" {
		base.vertAlign = over.vertAlign
	}
	if over.fontSizeHalf != nil {
		base.fontSizeHalf = over.fontSizeHalf
	}
	if over.color != "" {
		base.color = over.color
	}
	if over.highlight != "" {
		base.highlight = over.highlight
	}
	if over.shading != "" {
		base.shading = over.shading
	}
	if over.fontName != "" {
		base.fontName = over.fontName
	}
}

func (ss *styleSheet) resolvePPr(direct rawPPr) (merged rawPPr, heading int, styleID string) {
	styleID = direct.pStyle
	if styleID == "" {
		styleID = ss.defaultParaStyle
	}
	merged = ss.defaultPPr
	chain := ss.chain(styleID)
	for i := len(chain) - 1; i >= 0; i-- {
		mergePPr(&merged, chain[i].pPr)
	}
	mergePPr(&merged, direct)

	// Heading level: direct or inherited outlineLvl (0..5 -> 1..6), else style name/ID along basedOn chain.
	if merged.outlineLvl != nil && *merged.outlineLvl >= 0 && *merged.outlineLvl <= 5 {
		heading = *merged.outlineLvl + 1
	} else {
		for _, st := range chain {
			if lvl := headingFromName(st.name); lvl > 0 {
				heading = lvl
				break
			}
			if lvl := headingFromName(st.id); lvl > 0 {
				heading = lvl
				break
			}
		}
	}
	return merged, heading, styleID
}

func (ss *styleSheet) resolveRPr(paraStyleID string, direct rawRPr) RunStyle {
	merged := ss.defaultRPr
	if paraStyleID != "" {
		pChain := ss.chain(paraStyleID)
		for i := len(pChain) - 1; i >= 0; i-- {
			mergeRPr(&merged, pChain[i].rPr)
		}
	}
	if direct.rStyle != "" {
		cChain := ss.chain(direct.rStyle)
		for i := len(cChain) - 1; i >= 0; i-- {
			mergeRPr(&merged, cChain[i].rPr)
		}
	}
	mergeRPr(&merged, direct)

	var rs RunStyle
	if merged.bold != nil {
		rs.Bold = *merged.bold
	}
	if merged.italic != nil {
		rs.Italic = *merged.italic
	}
	if merged.underline != nil {
		rs.Underline = *merged.underline
	}
	if merged.strike != nil {
		rs.Strike = *merged.strike
	}
	switch merged.vertAlign {
	case "superscript":
		rs.Superscript = true
	case "subscript":
		rs.Subscript = true
	}
	if merged.fontSizeHalf != nil {
		rs.FontSizeHalf = *merged.fontSizeHalf
	}
	if merged.color != "" && merged.color != "auto" {
		rs.Color = merged.color
	}
	if merged.highlight != "" && !strings.EqualFold(merged.highlight, "none") {
		rs.Highlight = merged.highlight
	}
	if merged.shading != "" && merged.shading != "auto" {
		rs.Shading = merged.shading
	}
	rs.Monospace = isMonospaceFont(merged.fontName)
	return rs
}

func headingFromName(name string) int {
	n := strings.TrimSpace(name)
	if n == "" {
		return 0
	}
	lower := strings.ToLower(n)
	for _, prefix := range []string{"heading ", "heading", "标题 ", "标题"} {
		if rest, ok := strings.CutPrefix(lower, prefix); ok {
			rest = strings.TrimSpace(rest)
			if len(rest) == 1 && rest[0] >= '1' && rest[0] <= '6' {
				return int(rest[0] - '0')
			}
		}
	}
	return 0
}

func isMonospaceFont(name string) bool {
	if name == "" {
		return false
	}
	l := strings.ToLower(name)
	for _, kw := range []string{
		"courier", "consolas", "mono", "menlo", "monaco",
		"lucida console", "fira code", "jetbrains", "inconsolata",
		"fixedsys", "cascadia", "source code",
	} {
		if strings.Contains(l, kw) {
			return true
		}
	}
	return false
}

func normalizeHexColor(val string) string {
	val = strings.TrimPrefix(strings.TrimSpace(val), "#")
	if len(val) != 6 {
		return ""
	}
	for i := range 6 {
		c := val[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return strings.ToUpper(val)
}

func attr(se xml.StartElement, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func attrInt(se xml.StartElement, local string) (int, bool) {
	v := attr(se, local)
	if v == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, false
	}
	return n, true
}

func attrBool(se xml.StartElement, local string, def bool) bool {
	v := strings.ToLower(strings.TrimSpace(attr(se, local)))
	switch v {
	case "":
		return def
	case "1", "true", "on":
		return true
	case "0", "false", "off":
		return false
	default:
		return def
	}
}

// attrToggle parses OOXML ST_OnOff elements like <w:b/> (true) or <w:b w:val="0"/> (false).
func attrToggle(se xml.StartElement) bool {
	return attrBool(se, "val", true)
}
