// Package format is the formatting the views share (web/src/lib/format.ts).
package format

import (
	"fmt"
	"strconv"
	"strings"
)

// Bytes is a size in its largest unit, to a tenth: 512 B, 1.5 KB.
func Bytes(n int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	v, unit := float64(n), 0
	for v >= 1024 && unit < len(units)-1 {
		v /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0") + " " + units[unit]
}
