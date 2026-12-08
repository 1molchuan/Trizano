// Package format is the formatting the views share (web/src/lib/format.ts).
package format

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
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

// Clock is a time of day as the device's setting writes it, with its day
// before it when it is not today (formatClock): the system's format is the
// 24 hours of a Chinese locale.
func Clock(t, now time.Time, f settings.TimeFormat) string {
	t, now = t.Local(), now.Local()
	at := t.Format("15:04")
	if f == settings.Time12h {
		half := "上午"
		if t.Hour() >= 12 {
			half = "下午"
		}
		at = half + t.Format("3:04")
	}
	if y, m, d := t.Date(); y == now.Year() && m == now.Month() && d == now.Day() {
		return at
	}
	return fmt.Sprintf("%d月%d日 %s", t.Month(), t.Day(), at)
}
