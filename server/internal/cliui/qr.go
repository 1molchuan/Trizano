package cliui

import (
	"strings"

	"rsc.io/qr"
)

// QR encodes text as a scannable terminal QR code using Unicode half-block
// characters with a 2-module quiet zone.
func QR(text string) (string, error) {
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return "", err
	}
	const margin = 2
	size := code.Size
	black := func(x, y int) bool {
		if x < 0 || y < 0 || x >= size || y >= size {
			return false
		}
		return code.Black(x, y)
	}

	var b strings.Builder
	color := Color()
	for y := -margin; y < size+margin; y += 2 {
		if y > -margin {
			b.WriteByte('\n')
		}
		if color {
			b.WriteString("\x1b[40;97m")
		}
		for x := -margin; x < size+margin; x++ {
			top := black(x, y)
			bot := black(x, y+1)
			switch {
			case !top && !bot:
				b.WriteRune('█')
			case !top && bot:
				b.WriteRune('▀')
			case top && !bot:
				b.WriteRune('▄')
			default:
				b.WriteRune(' ')
			}
		}
		if color {
			b.WriteString("\x1b[0m")
		}
	}
	return b.String(), nil
}
