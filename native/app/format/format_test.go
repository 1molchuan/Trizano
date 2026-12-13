package format

import (
	"testing"
	"time"
)

func TestRelativeTimeReadsAsTheWebReadsIt(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.Local)
	for ago, want := range map[time.Duration]string{
		30 * time.Second: "刚刚", 5 * time.Minute: "5 分钟前", 3 * time.Hour: "3 小时前", 4 * 24 * time.Hour: "4 天前", 40 * 24 * time.Hour: "10月29日",
	} {
		if got := RelativeTime(now.Add(-ago), now); got != want {
			t.Errorf("%v ago: got %q, want %q", ago, got, want)
		}
	}
	if got := RelativeTime(time.Date(2025, 3, 2, 0, 0, 0, 0, time.Local), now); got != "2025年3月2日" {
		t.Errorf("another year: %q", got)
	}
}
