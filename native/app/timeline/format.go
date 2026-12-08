package timeline

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
)

// formatBytes is a size in its largest unit, to a tenth (lib/format.ts).
func formatBytes(n int64) string {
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

// clock is the time of a row as the setting has it, with its day when it
// is not today (formatClock).
func clock(t, now time.Time, f settings.TimeFormat) string {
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

// relative is how long ago a reply came: "刚刚", "3 分钟前", "2 小时前",
// "4 天前", then its day (formatRelativeTime).
func relative(t, now time.Time) string {
	secs := int(now.Sub(t).Seconds())
	switch mins, hours := secs/60, secs/3600; {
	case secs < 60:
		return "刚刚"
	case mins < 60:
		return fmt.Sprintf("%d 分钟前", mins)
	case hours < 24:
		return fmt.Sprintf("%d 小时前", hours)
	case hours/24 < 30:
		return fmt.Sprintf("%d 天前", hours/24)
	}
	t, now = t.Local(), now.Local()
	year := ""
	if t.Year() != now.Year() {
		year = fmt.Sprintf("%d年", t.Year())
	}
	return fmt.Sprintf("%s%d月%d日", year, t.Month(), t.Day())
}
