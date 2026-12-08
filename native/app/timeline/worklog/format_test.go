package worklog

import "testing"

func TestFormatElapsed(t *testing.T) {
	t.Run("reads in seconds, minutes or hours", func(t *testing.T) {
		for in, want := range map[float64]string{12.7: "12 秒", 65: "1 分 05 秒", 3720: "1 小时 02 分"} {
			if got := FormatElapsed(in); got != want {
				t.Errorf("FormatElapsed(%v) = %q, want %q", in, got, want)
			}
		}
	})
}
