package usage

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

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

// FormatTokens abbreviates a count of tokens: "415", "3.5k", "1.20M".
func FormatTokens(n int64) string {
	v := float64(n)
	switch {
	case v >= 1_000_000:
		return ToFixed(v/1_000_000, 2) + "M"
	case v >= 1_000:
		return ToFixed(v/1_000, 1) + "k"
	}
	return strconv.FormatInt(n, 10)
}

// FormatUSD writes a cost: "$0.00", "$0.0042", "$12.35".
func FormatUSD(v float64) string {
	switch {
	case v == 0:
		return "$0.00"
	case v < 0.01:
		return "$" + ToFixed(v, 4)
	}
	return "$" + ToFixed(v, 2)
}

// FormatRelativeTime is a time as reply footers show it, "刚刚", "3 分钟前",
// "2 小时前", "4 天前", then the date (web/src/lib/format.ts).
func FormatRelativeTime(t, now time.Time) string {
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

// BarPercent is a bar's length in percent of the largest: none for no
// activity, otherwise at least floor so that it stays visible.
func BarPercent(value, largest, floor float64) int {
	if value > 0 {
		return max(int(floor), Round(value/largest*100))
	}
	return 0
}

// number reads text as JavaScript's Number does where it matters here: blank
// is 0, and what is not a plain decimal (Go also reads hex floats and
// "inf") is not a number.
func number(raw string) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, true
	}
	if strings.ContainsAny(raw, "xX_") {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	return v, err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
}

var formula = regexp.MustCompile(`^[=+\-@\t\r]`)

// CSVCell is one RFC-4180 field. Text a spreadsheet would run as a formula (a
// leading = + - @, tab or CR that is not a plain number) is prefixed with an
// apostrophe so it opens as text.
func CSVCell(v string) string {
	if _, ok := number(v); formula.MatchString(v) && !ok {
		v = "'" + v
	}
	if strings.ContainsAny(v, "\",\r\n") {
		return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
	}
	return v
}

// CSVName is the export's file name, dated in the local time zone the hub
// buckets days by.
func CSVName(rng string, now time.Time) string {
	return fmt.Sprintf("trizano-usage-%s-%s.csv", rng, now.Format("2006-01-02"))
}

// UsageCSV exports the aggregated buckets and the daily trend of a summary.
func UsageCSV(sum *hubv1.GetUsageSummaryResponse) string {
	line := func(cells ...string) string {
		for i, c := range cells {
			cells[i] = CSVCell(c)
		}
		return strings.Join(cells, ",")
	}
	i64 := func(v int64) string { return strconv.FormatInt(v, 10) }
	lines := []string{strings.Join([]string{"维度", "标识", "名称", "轮次", "输入Token", "输出Token", "缓存读取Token", "缓存写入Token", "平均速度(tok/s)", "费用(USD)"}, ",")}
	for _, dim := range []struct {
		name    string
		buckets []*hubv1.UsageBucket
	}{{"agent", sum.ByAgent}, {"model", sum.ByModel}, {"node", sum.ByNode}} {
		for _, b := range dim.buckets {
			lines = append(lines, line(dim.name, b.Key, b.Label, i64(b.Turns), i64(b.InputTokens), i64(b.OutputTokens),
				i64(b.CacheReadTokens), i64(b.CacheWriteTokens), ToFixed(b.AvgTokensPerSec, 1), ToFixed(b.CostUsd, 6)))
		}
	}
	for _, d := range sum.ByDay {
		lines = append(lines, line("day", d.Date, d.Date, i64(d.Turns), i64(d.InputTokens), i64(d.OutputTokens), i64(d.CacheReadTokens), "0", "", ToFixed(d.CostUsd, 6)))
	}
	return strings.Join(lines, "\n")
}

// EditablePrice is a row of the pricing dialog as typed.
type EditablePrice struct {
	ModelPattern, InputPerMillion, OutputPerMillion, CacheReadPerMillion, CacheWritePerMillion string
}

// price is a field as entered: blank is free, anything else must be a
// non-negative number.
func price(raw string) (float64, bool) {
	v, ok := number(raw)
	return v, ok && v >= 0
}

// CustomPrices are the custom prices the rows describe, one per pattern
// (case-insensitive, the last row wins, in the order the patterns first
// appeared), or the first pattern with a negative or malformed price.
func CustomPrices(rows []EditablePrice) (prices []*hubv1.ModelPrice, invalid string) {
	byPattern := map[string]*hubv1.ModelPrice{}
	var order []string
	for _, r := range rows {
		pattern := strings.TrimSpace(r.ModelPattern)
		if pattern == "" {
			continue
		}
		in, ok1 := price(r.InputPerMillion)
		out, ok2 := price(r.OutputPerMillion)
		read, ok3 := price(r.CacheReadPerMillion)
		write, ok4 := price(r.CacheWritePerMillion)
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, pattern
		}
		key := strings.ToLower(pattern)
		if _, seen := byPattern[key]; !seen {
			order = append(order, key)
		}
		byPattern[key] = &hubv1.ModelPrice{ModelPattern: pattern, InputPerMillion: in, OutputPerMillion: out, CacheReadPerMillion: read, CacheWritePerMillion: write, Custom: true}
	}
	for _, k := range order {
		prices = append(prices, byPattern[k])
	}
	return prices, ""
}

// Plain writes a price as JavaScript's String does: "3", "0.3", "3.75".
func Plain(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
