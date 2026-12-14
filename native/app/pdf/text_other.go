//go:build !js

package pdf

import (
	"math"
	"strings"
	"unicode"
)

// Text returns the full page text with line breaks normalized to '\n' and
// PDFium internal control markers stripped.
func (pt *PageText) Text() string {
	return pt.SliceText(0, len(pt.Chars)-1)
}

// SliceText returns the text for inclusive character range [start, end].
// Line breaks are normalized to '\n'. Control characters below 0x20 (other than
// '\n') and Unicode noncharacters U+FFFE/U+FFFF are dropped: PDFium emits
// U+0002 in FPDFText_GetUnicode (mapped to U+FFFE in FPDFText_GetText) for
// line-end soft hyphens, and stripping it matches Chromium's
// PDFiumRange::GetText (IsIgnorableCharacter) so wrapped words rejoin cleanly.
func (pt *PageText) SliceText(start, end int) string {
	var b strings.Builder
	for i := start; i <= end; i++ {
		r := pt.Chars[i].Rune
		if r == '\r' {
			if i+1 <= end && pt.Chars[i+1].Rune == '\n' {
				continue
			}
			b.WriteByte('\n')
			continue
		}
		if r == '\n' {
			b.WriteByte('\n')
			continue
		}
		if r < 0x20 || r == 0xFFFE || r == 0xFFFF {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// CharAt hit-tests normalized page coordinates (nx, ny) against character boxes.
// Returns (-1, false) when the point is outside any text on the page.
func (pt *PageText) CharAt(nx, ny float32) (int, bool) {
	// Exact hit first (small pad bridges sub-pixel gaps between adjacent glyphs).
	const exactPad = 0.002
	for i, c := range pt.Chars {
		if c.Box.Contains(nx, ny, exactPad) {
			return i, true
		}
	}
	// Secondary pass: inside a line's vertical band and within a space width.
	const maxSpaceGap = 0.015
	best := -1
	bestDX := float32(maxSpaceGap)
	for i, c := range pt.Chars {
		if c.Box.Empty() {
			continue
		}
		if ny < c.Box.Top-exactPad || ny > c.Box.Bottom+exactPad {
			continue
		}
		var dx float32
		if nx < c.Box.Left {
			dx = c.Box.Left - nx
		} else if nx > c.Box.Right {
			dx = nx - c.Box.Right
		}
		if dx < bestDX {
			bestDX = dx
			best = i
		}
	}
	if best >= 0 {
		return best, true
	}
	return -1, false
}

// NearestChar returns the closest character index to normalized (nx, ny), or -1
// if the page has no positioned characters. Used while dragging selection so
// moving into margins still tracks the nearest line and character cleanly.
func (pt *PageText) NearestChar(nx, ny float32) int {
	if idx, ok := pt.CharAt(nx, ny); ok {
		return idx
	}
	best := -1
	bestScore := float64(math.MaxFloat64)
	for i, c := range pt.Chars {
		if c.Box.Empty() {
			continue
		}
		var dx, dy float64
		if nx < c.Box.Left {
			dx = float64(c.Box.Left - nx)
		} else if nx > c.Box.Right {
			dx = float64(nx - c.Box.Right)
		}
		if ny < c.Box.Top {
			dy = float64(c.Box.Top - ny)
		} else if ny > c.Box.Bottom {
			dy = float64(ny - c.Box.Bottom)
		}
		// Weight vertical distance higher so horizontal margin drags stay on the same line.
		score := dy*4 + dx
		if score < bestScore {
			bestScore = score
			best = i
		}
	}
	return best
}

func wordClass(r rune) int {
	switch {
	case r == '\r' || r == '\n':
		return 0
	case unicode.IsSpace(r):
		return 1
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return 2
	default:
		return 3
	}
}

// WordRange expands character index idx to the inclusive bounds of its word.
func (pt *PageText) WordRange(idx int) (int, int) {
	cls := wordClass(pt.Chars[idx].Rune)
	if cls == 0 {
		return idx, idx
	}
	start, end := idx, idx
	for start > 0 && wordClass(pt.Chars[start-1].Rune) == cls {
		start--
	}
	for end+1 < len(pt.Chars) && wordClass(pt.Chars[end+1].Rune) == cls {
		end++
	}
	return start, end
}

// Rects returns merged line rectangles covering inclusive range [start, end].
func (pt *PageText) Rects(start, end int) []NormRect {
	var out []NormRect
	for i := start; i <= end; i++ {
		box := pt.Chars[i].Box
		if box.Empty() {
			continue
		}
		if len(out) > 0 {
			last := &out[len(out)-1]
			overlap := min(last.Bottom, box.Bottom) - max(last.Top, box.Top)
			minH := min(last.Bottom-last.Top, box.Bottom-box.Top)
			if minH > 0 && overlap >= 0.35*minH && box.Left >= last.Left-0.01 && box.Left <= last.Right+0.05 {
				if box.Left < last.Left {
					last.Left = box.Left
				}
				if box.Right > last.Right {
					last.Right = box.Right
				}
				if box.Top < last.Top {
					last.Top = box.Top
				}
				if box.Bottom > last.Bottom {
					last.Bottom = box.Bottom
				}
				continue
			}
		}
		out = append(out, box)
	}
	return out
}

// LinkAt returns the first link whose region contains normalized point (nx, ny).
func LinkAt(links []PageLink, nx, ny float32) *PageLink {
	const pad = 0.002
	for i := range links {
		for _, r := range links[i].Rects {
			if r.Contains(nx, ny, pad) {
				return &links[i]
			}
		}
	}
	return nil
}
