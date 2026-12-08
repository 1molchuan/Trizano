// The cases of web/src/components/usage/UsageView.test.ts, and the number
// formats of UsageView.tsx the page shows.
package usage

import (
	"reflect"
	"strings"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

func TestUsageCSVSerializesBucketsAndDays(t *testing.T) {
	csv := UsageCSV(&hubv1.GetUsageSummaryResponse{
		ByAgent: []*hubv1.UsageBucket{{
			Key: "claude", Label: "Claude Code", Turns: 4, InputTokens: 10000, OutputTokens: 2000,
			CacheReadTokens: 8000, CacheWriteTokens: 500, AvgTokensPerSec: 65.4, CostUsd: 0.123456,
		}},
		ByDay: []*hubv1.DailyUsage{{Date: "2026-11-29", Turns: 4, InputTokens: 10000, OutputTokens: 2000, CacheReadTokens: 8000, CostUsd: 0.123456}},
	})
	for _, want := range []string{"agent,claude,Claude Code,4,10000,2000,8000,500,65.4,0.123456", "day,2026-11-29,2026-11-29,4,10000,2000,8000,0,,0.123456"} {
		if !strings.Contains(csv, want) {
			t.Errorf("no %q in %q", want, csv)
		}
	}
}

func TestCSVCellQuotesAndDefusesFormulas(t *testing.T) {
	for in, want := range map[string]string{
		"plain": "plain", `say "hi"`: `"say ""hi"""`, "a,b": `"a,b"`, "line\r": "\"line\r\"", "two\nlines": "\"two\nlines\"",
		"=HYPERLINK(1)": "'=HYPERLINK(1)", "+cmd": "'+cmd", "-2+3+cmd|' /C calc'!A0": "'-2+3+cmd|' /C calc'!A0", "@SUM(A1)": "'@SUM(A1)", "\tx": "'\tx",
		"=a,b": `"'=a,b"`, "-1.5": "-1.5", "-3": "-3", "42": "42",
	} {
		if got := CSVCell(in); got != want {
			t.Errorf("CSVCell(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCSVNameDatesInTheLocalZone(t *testing.T) {
	// 00:30 local on 1 Dec is still 30 Nov in UTC for zones east of UTC.
	if got := CSVName("7d", time.Date(2026, 12, 1, 0, 30, 0, 0, time.Local)); got != "trizano-usage-7d-2026-12-01.csv" {
		t.Errorf("got %q", got)
	}
	if got := CSVName("all", time.Date(2026, 1, 9, 23, 59, 0, 0, time.Local)); got != "trizano-usage-all-2026-01-09.csv" {
		t.Errorf("got %q", got)
	}
}

func TestBarPercentDrawsNothingForNothingAndAFloorForALittle(t *testing.T) {
	for _, c := range []struct {
		v    float64
		want int
	}{{0, 0}, {0.1, 8}, {5, 50}, {10, 100}} {
		if got := BarPercent(c.v, 10, 8); got != c.want {
			t.Errorf("BarPercent(%v) = %d, want %d", c.v, got, c.want)
		}
	}
}

func TestCustomPricesParseBlankAsFreeAndLetTheLastDuplicateWin(t *testing.T) {
	row := func(pattern, in string) EditablePrice {
		return EditablePrice{pattern, in, "2", "0.1", ""}
	}
	prices, invalid := CustomPrices([]EditablePrice{row("gpt-5", "1"), row(" GPT-5 ", "3"), row(" ", "9")})
	if invalid != "" || len(prices) != 1 {
		t.Fatalf("%v %q", prices, invalid)
	}
	if p := prices[0]; p.ModelPattern != "GPT-5" || p.InputPerMillion != 3 || p.OutputPerMillion != 2 || p.CacheReadPerMillion != 0.1 || p.CacheWritePerMillion != 0 || !p.Custom {
		t.Errorf("%v", p)
	}
}

func TestCustomPricesRejectNegativeOrMalformed(t *testing.T) {
	_, invalid := CustomPrices([]EditablePrice{{"gpt-5", "1", "-1.5", "0.1", ""}})
	if invalid != "gpt-5" {
		t.Errorf("negative: %q", invalid)
	}
	_, invalid = CustomPrices([]EditablePrice{{"o3", "1", "2", "abc", ""}})
	if invalid != "o3" {
		t.Errorf("malformed: %q", invalid)
	}
}

// The numbers are written as JavaScript's toFixed and Math.round do: the exact
// value of a double is rounded (1.005 is "1.00"), and halves
// go up, where Go's formatting goes to even.
func TestNumbersAreWrittenAsTheWebWritesThem(t *testing.T) {
	got := []string{
		FormatTokens(415), FormatTokens(999), FormatTokens(1000), FormatTokens(1250), FormatTokens(3500), FormatTokens(1_005_000), FormatTokens(2_420_000),
		FormatUSD(0), FormatUSD(0.004), FormatUSD(0.00005), FormatUSD(0.125), FormatUSD(13.4249), ToFixed(79.65, 1), ToFixed(0.5, 0),
	}
	want := []string{"415", "999", "1.0k", "1.3k", "3.5k", "1.00M", "2.42M", "$0.00", "$0.0040", "$0.0001", "$0.13", "$13.42", "79.7", "1"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if Round(2.5) != 3 || Round(0.49) != 0 {
		t.Errorf("Round(2.5) = %d", Round(2.5))
	}
}

func TestRelativeTimeReadsAsTheWebReadsIt(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	for ago, want := range map[time.Duration]string{
		30 * time.Second: "刚刚", 5 * time.Minute: "5 分钟前", 3 * time.Hour: "3 小时前", 4 * 24 * time.Hour: "4 天前", 40 * 24 * time.Hour: "10月29日",
	} {
		if got := FormatRelativeTime(now.Add(-ago), now); got != want {
			t.Errorf("%v ago: got %q, want %q", ago, got, want)
		}
	}
	if got := FormatRelativeTime(time.Date(2025, 3, 2, 0, 0, 0, 0, time.Local), now); got != "2025年3月2日" {
		t.Errorf("another year: %q", got)
	}
}
