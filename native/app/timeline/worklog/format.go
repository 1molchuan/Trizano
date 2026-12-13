package worklog

import (
	"fmt"
	"math"
)

// FormatElapsed reads in seconds, minutes or hours: "12 秒", "1 分 05 秒",
// "1 小时 02 分" (web/src/lib/format.ts).
func FormatElapsed(totalSeconds float64) string {
	s := int(math.Floor(totalSeconds))
	m := s / 60
	h := m / 60
	switch {
	case h > 0:
		return fmt.Sprintf("%d 小时 %02d 分", h, m%60)
	case m > 0:
		return fmt.Sprintf("%d 分 %02d 秒", m, s%60)
	}
	return fmt.Sprintf("%d 秒", s)
}
