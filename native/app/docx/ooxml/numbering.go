package ooxml

import (
	"bytes"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
)

const maxListLevels = 9

type numLevel struct {
	start      int
	hasStart   bool
	numFmt     string
	lvlText    string
	isLgl      bool
	lvlRestart *int // nil = default (restart on parent), 0 = never restart, 1..9 = restart on level-1
	indentLeft *float32
}

type abstractNum struct {
	id           int
	numStyleLink string
	levels       [maxListLevels]*numLevel
}

type lvlOverride struct {
	hasStartOverride bool
	startOverride    int
	lvl              *numLevel
}

type numInstance struct {
	numID         int
	abstractNumID int
	overrides     map[int]lvlOverride
}

type numberingDefs struct {
	abstracts map[int]*abstractNum
	nums      map[int]*numInstance
}

type numCounter struct {
	counts [maxListLevels]int
	active [maxListLevels]bool
}

type numberingState struct {
	defs     *numberingDefs
	styles   *styleSheet
	counters map[int]*numCounter
}

func newNumberingState(defs *numberingDefs, styles *styleSheet) *numberingState {
	return &numberingState{
		defs:     defs,
		styles:   styles,
		counters: map[int]*numCounter{},
	}
}

func parseNumbering(data []byte) (*numberingDefs, error) {
	defs := &numberingDefs{
		abstracts: map[int]*abstractNum{},
		nums:      map[int]*numInstance{},
	}
	if len(data) == 0 {
		return defs, nil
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
		case "abstractNum":
			an, err := parseAbstractNum(xr, se)
			if err != nil {
				return nil, err
			}
			defs.abstracts[an.id] = an
		case "num":
			ni, err := parseNumInstance(xr, se)
			if err != nil {
				return nil, err
			}
			defs.nums[ni.numID] = ni
		}
	}
	return defs, nil
}

func parseAbstractNum(xr *xmlReader, start xml.StartElement) (*abstractNum, error) {
	id, _ := attrInt(start, "abstractNumId")
	an := &abstractNum{id: id}
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numStyleLink":
				an.numStyleLink = attr(t, "val")
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "lvl":
				ilvl, ok := attrInt(t, "ilvl")
				lvl, err := parseNumLevel(xr)
				if err != nil {
					return nil, err
				}
				if ok && ilvl >= 0 && ilvl < maxListLevels {
					an.levels[ilvl] = lvl
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return an, nil
			}
		}
	}
}

func parseNumInstance(xr *xmlReader, start xml.StartElement) (*numInstance, error) {
	numID, _ := attrInt(start, "numId")
	ni := &numInstance{
		numID:         numID,
		abstractNumID: -1,
		overrides:     map[int]lvlOverride{},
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
			case "abstractNumId":
				if v, ok := attrInt(t, "val"); ok {
					ni.abstractNumID = v
				}
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			case "lvlOverride":
				ilvl, ok := attrInt(t, "ilvl")
				ov, err := parseLvlOverride(xr)
				if err != nil {
					return nil, err
				}
				if ok && ilvl >= 0 && ilvl < maxListLevels {
					ni.overrides[ilvl] = ov
				}
			default:
				if err := xr.skipCurrent(); err != nil {
					return nil, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return ni, nil
			}
		}
	}
}

func parseLvlOverride(xr *xmlReader) (lvlOverride, error) {
	var ov lvlOverride
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return ov, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "startOverride":
				if v, ok := attrInt(t, "val"); ok {
					ov.hasStartOverride = true
					ov.startOverride = v
				}
				if err := xr.skipCurrent(); err != nil {
					return ov, err
				}
			case "lvl":
				lvl, err := parseNumLevel(xr)
				if err != nil {
					return ov, err
				}
				ov.lvl = lvl
			default:
				if err := xr.skipCurrent(); err != nil {
					return ov, err
				}
			}
		case xml.EndElement:
			if xr.depth < depth {
				return ov, nil
			}
		}
	}
}

func parseNumLevel(xr *xmlReader) (*numLevel, error) {
	lvl := &numLevel{start: 1, numFmt: "decimal"}
	depth := xr.depth
	for {
		tok, err := xr.token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "start":
				if v, ok := attrInt(t, "val"); ok {
					lvl.start = v
					lvl.hasStart = true
				}
			case "numFmt":
				if v := attr(t, "val"); v != "" {
					lvl.numFmt = v
				}
			case "lvlText":
				lvl.lvlText = attr(t, "val")
			case "isLgl":
				lvl.isLgl = attrToggle(t)
			case "lvlRestart":
				if v, ok := attrInt(t, "val"); ok {
					lvl.lvlRestart = &v
				}
			case "pPr":
				p, err := parsePPr(xr)
				if err != nil {
					return nil, err
				}
				lvl.indentLeft = p.indentLeft
				continue
			}
			if err := xr.skipCurrent(); err != nil {
				return nil, err
			}
		case xml.EndElement:
			if xr.depth < depth {
				return lvl, nil
			}
		}
	}
}

func (ns *numberingState) resolveAbstract(numID int) (*abstractNum, *numInstance) {
	ni := ns.defs.nums[numID]
	if ni == nil {
		return nil, nil
	}
	an := ns.defs.abstracts[ni.abstractNumID]
	if an != nil && an.numStyleLink != "" && ns.styles != nil {
		if st := ns.styles.byID[an.numStyleLink]; st != nil && st.pPr.numID != nil {
			if linked := ns.defs.nums[*st.pPr.numID]; linked != nil {
				if la := ns.defs.abstracts[linked.abstractNumID]; la != nil {
					an = la
				}
			}
		}
	}
	return an, ni
}

func (ns *numberingState) levelDef(an *abstractNum, ni *numInstance, ilvl int) *numLevel {
	var base *numLevel
	if an != nil && ilvl >= 0 && ilvl < maxListLevels {
		base = an.levels[ilvl]
	}
	if ni != nil {
		if ov, ok := ni.overrides[ilvl]; ok {
			if ov.lvl != nil {
				cp := *ov.lvl
				if ov.hasStartOverride {
					cp.start = ov.startOverride
					cp.hasStart = true
				}
				return &cp
			}
			if ov.hasStartOverride {
				var cp numLevel
				if base != nil {
					cp = *base
				} else {
					cp = numLevel{numFmt: "decimal"}
				}
				cp.start = ov.startOverride
				cp.hasStart = true
				return &cp
			}
		}
	}
	if base != nil {
		return base
	}
	return &numLevel{start: 1, numFmt: "decimal", lvlText: "%" + strconv.Itoa(ilvl+1) + "."}
}

// next advances the counter for (numID, ilvl) and returns the formatted marker
// text and any level-defined left indent.
func (ns *numberingState) next(numID, ilvl int) (marker string, levelIndent *float32) {
	if numID <= 0 {
		return "", nil
	}
	if ilvl < 0 {
		ilvl = 0
	} else if ilvl >= maxListLevels {
		ilvl = maxListLevels - 1
	}
	an, ni := ns.resolveAbstract(numID)
	if an == nil && ni == nil {
		return "", nil
	}
	lvl := ns.levelDef(an, ni, ilvl)

	c := ns.counters[numID]
	if c == nil {
		c = &numCounter{}
		ns.counters[numID] = c
	}

	// Ensure ancestor levels are initialized if referenced in lvlText (e.g. %1.%2.).
	for k := 0; k < ilvl; k++ {
		if !c.active[k] {
			kl := ns.levelDef(an, ni, k)
			c.counts[k] = kl.start
			c.active[k] = true
		}
	}

	if !c.active[ilvl] {
		c.counts[ilvl] = lvl.start
		c.active[ilvl] = true
	} else {
		c.counts[ilvl]++
	}

	// Reset deeper levels unless lvlRestart disables it.
	for j := ilvl + 1; j < maxListLevels; j++ {
		jl := ns.levelDef(an, ni, j)
		if jl.lvlRestart != nil {
			r := *jl.lvlRestart
			if r == 0 || ilvl+1 > r {
				continue
			}
		}
		c.active[j] = false
		c.counts[j] = 0
	}

	if lvl.numFmt == "none" {
		return "", lvl.indentLeft
	}
	if lvl.numFmt == "bullet" {
		return formatBullet(lvl.lvlText, ilvl), lvl.indentLeft
	}

	text := lvl.lvlText
	if text == "" {
		text = "%" + strconv.Itoa(ilvl+1) + "."
	}
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == '%' && i+1 < len(text) && text[i+1] >= '1' && text[i+1] <= '9' {
			ref := int(text[i+1] - '1')
			rl := ns.levelDef(an, ni, ref)
			val := c.counts[ref]
			if !c.active[ref] {
				val = rl.start
			}
			fmtName := rl.numFmt
			if lvl.isLgl && ref < ilvl {
				fmtName = "decimal"
			}
			out.WriteString(formatNumber(val, fmtName))
			i++
			continue
		}
		out.WriteByte(text[i])
	}
	return out.String(), lvl.indentLeft
}

var defaultBullets = [3]string{"•", "◦", "▪"}

// formatBullet normalizes Symbol/Wingdings private-use bullet glyphs into
// standard Unicode bullets readable in the UI font.
func formatBullet(lvlText string, ilvl int) string {
	s := strings.TrimSpace(lvlText)
	if s == "" {
		return defaultBullets[ilvl%len(defaultBullets)]
	}
	for _, r := range s {
		// Private Use Area (Word's Symbol/Wingdings bullets like U+F0B7) or single ASCII
		// letter placeholders ('o', 'v', '§') used with Courier/Wingdings in Word.
		if (r >= 0xE000 && r <= 0xF8FF) || s == "o" || s == "§" || s == "v" || s == "q" || s == "l" {
			return defaultBullets[ilvl%len(defaultBullets)]
		}
	}
	return s
}

func formatNumber(n int, fmtName string) string {
	switch fmtName {
	case "decimal":
		return strconv.Itoa(n)
	case "decimalZero":
		if n >= 0 && n < 10 {
			return "0" + strconv.Itoa(n)
		}
		return strconv.Itoa(n)
	case "lowerLetter":
		return formatLetter(n, 'a')
	case "upperLetter":
		return formatLetter(n, 'A')
	case "lowerRoman":
		return strings.ToLower(formatRoman(n))
	case "upperRoman":
		return formatRoman(n)
	case "chineseCounting", "chineseCountingThousand", "chineseLegalSimplified", "ideographTraditional":
		return formatChinese(n)
	case "decimalEnclosedCircle", "decimalEnclosedCircleChinese":
		return formatCircled(n)
	case "bullet":
		return "•"
	case "none":
		return ""
	default:
		return strconv.Itoa(n)
	}
}

// formatLetter implements ECMA-376 ST_NumberFormat lowerLetter/upperLetter (a..z, aa, bb, ...).
func formatLetter(n int, base byte) string {
	if n <= 0 {
		return strconv.Itoa(n)
	}
	idx := (n - 1) % 26
	rep := (n-1)/26 + 1
	return strings.Repeat(string(base+byte(idx)), rep)
}

func formatRoman(n int) string {
	if n <= 0 || n >= 4000 {
		return strconv.Itoa(n)
	}
	vals := [...]int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := [...]string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var b strings.Builder
	for i, v := range vals {
		for n >= v {
			b.WriteString(syms[i])
			n -= v
		}
	}
	return b.String()
}

var cnDigits = [...]string{"零", "一", "二", "三", "四", "五", "六", "七", "八", "九"}

func formatChinese(n int) string {
	if n < 0 || n > 99999 {
		return strconv.Itoa(n)
	}
	if n == 0 {
		return cnDigits[0]
	}
	if n < 10 {
		return cnDigits[n]
	}
	if n < 20 {
		if n == 10 {
			return "十"
		}
		return "十" + cnDigits[n%10]
	}
	units := [...]string{"", "十", "百", "千", "万"}
	var digits [5]int
	length := 0
	for x := n; x > 0; x /= 10 {
		digits[length] = x % 10
		length++
	}
	var b strings.Builder
	zero := false
	for i := length - 1; i >= 0; i-- {
		d := digits[i]
		if d == 0 {
			zero = true
			continue
		}
		if zero {
			b.WriteString(cnDigits[0])
			zero = false
		}
		b.WriteString(cnDigits[d])
		b.WriteString(units[i])
	}
	return b.String()
}

func formatCircled(n int) string {
	switch {
	case n >= 1 && n <= 20:
		return string(rune(0x2460 + n - 1))
	case n >= 21 && n <= 35:
		return string(rune(0x3251 + n - 21))
	case n >= 36 && n <= 50:
		return string(rune(0x32B1 + n - 36))
	default:
		return "(" + strconv.Itoa(n) + ")"
	}
}
