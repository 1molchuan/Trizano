// Package format is the formatting the views share (web/src/lib/format.ts).
package format

import (
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/settings"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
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

// ToFixed writes x with digits decimals as JavaScript's toFixed does: the
// exact value of the double rounded half up, which Go's own formatting does
// half to even (1.25 is "1.3" here, "1.2" there). x is not negative.
func ToFixed(x float64, digits int) string {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(digits)), nil)
	r := new(big.Rat).SetFloat64(x)
	r.Mul(r, new(big.Rat).SetInt(scale))
	r.Add(r, big.NewRat(1, 2))
	n := new(big.Int).Div(r.Num(), r.Denom()).String()
	if digits == 0 {
		return n
	}
	n = strings.Repeat("0", max(0, digits+1-len(n))) + n
	return n[:len(n)-digits] + "." + n[len(n)-digits:]
}

// Round is JavaScript's Math.round: halves go up.
func Round(x float64) int { return int(math.Floor(x + 0.5)) }

// Tokens is a count of tokens (formatTokens): grouped by thousands under
// 10,000 ("9,876"), in 万 from there ("1.2万").
func Tokens(n int64) string {
	if n < 10_000 {
		digits := strconv.FormatInt(n, 10)
		for i := len(digits) - 3; i > 0; i -= 3 {
			digits = digits[:i] + "," + digits[i:]
		}
		return digits
	}
	return strings.TrimSuffix(ToFixed(float64(n)/10_000, 1), ".0") + "万"
}

// RelativeTime is how long ago a reply came (formatRelativeTime): "刚刚",
// "3 分钟前", "2 小时前", "4 天前", then its day.
func RelativeTime(t, now time.Time) string {
	sec := int(now.Sub(t).Seconds())
	if sec < 60 {
		return "刚刚"
	}
	mins := sec / 60
	if mins < 60 {
		return fmt.Sprintf("%d 分钟前", mins)
	}
	hours := mins / 60
	if hours < 24 {
		return fmt.Sprintf("%d 小时前", hours)
	}
	days := hours / 24
	if days < 30 {
		return fmt.Sprintf("%d 天前", days)
	}
	t, now = t.In(time.Local), now.In(time.Local)
	year := ""
	if t.Year() != now.Year() {
		year = fmt.Sprintf("%d年", t.Year())
	}
	return fmt.Sprintf("%s%d月%d日", year, int(t.Month()), t.Day())
}

// LiveDuration is a running turn's time (formatLiveDuration): "42s",
// "1m 05s", "1h 02m".
func LiveDuration(d time.Duration) string {
	sec := max(0, int(d.Seconds()))
	m, h := sec/60, sec/3600
	switch {
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m%60)
	case m > 0:
		return fmt.Sprintf("%dm %02ds", m, sec%60)
	}
	return fmt.Sprintf("%ds", sec)
}

// TPS is a rate of output (formatTps): "42.5 tok/s".
func TPS(tps float64) string {
	if tps >= 100 {
		return strconv.Itoa(Round(tps)) + " tok/s"
	}
	return ToFixed(tps, 1) + " tok/s"
}

// USD is a cost (formatUsd), to four places under a cent.
func USD(v float64) string {
	if v < 0.01 {
		return "$" + ToFixed(v, 4)
	}
	return "$" + ToFixed(v, 2)
}

// CacheHit is the share of the input read from the cache, in percent, and
// whether any was (cacheHitPercent).
func CacheHit(u *nodev1.ContextUsage) (int, bool) {
	if u.GetTotalInputTokens() <= 0 || u.GetCacheReadTokens() <= 0 {
		return 0, false
	}
	// Totals told before they counted the cached tokens are the uncached
	// ones alone.
	cached := u.GetCacheReadTokens() + u.GetCacheWriteTokens()
	total := u.GetTotalInputTokens()
	if cached > total {
		total += cached
	}
	return min(100, Round(float64(u.GetCacheReadTokens())/float64(total)*100)), true
}
