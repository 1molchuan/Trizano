package health

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/1molchuan/trizano/native/app/format"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The formatting of the figures, as health.ts writes them.

// PercentOf is used of total in whole percent, 0 to 100.
func PercentOf(used, total uint64) int {
	return min(100, max(0, format.Round(ExactPercentOf(used, total))))
}

// ExactPercentOf is used of total in percent, 0 to 100.
func ExactPercentOf(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return min(100, max(0, float64(used)/float64(total)*100))
}

// FormatUptime is an uptime as the sidebar's tip writes it: "3天 4小时",
// "4小时 12分", "12分钟".
func FormatUptime(seconds uint64) string {
	if seconds == 0 {
		return "—"
	}
	days, hours, mins := seconds/86400, seconds%86400/3600, seconds%3600/60
	switch {
	case days > 0:
		return fmt.Sprintf("%d天 %d小时", days, hours)
	case hours > 0:
		return fmt.Sprintf("%d小时 %d分", hours, mins)
	}
	return fmt.Sprintf("%d分钟", max(1, mins))
}

// FormatCompactUptime is an uptime as Moshi writes it: "21d 22h 39m".
func FormatCompactUptime(seconds uint64) string {
	if seconds == 0 {
		return "—"
	}
	days, hours, mins := seconds/86400, seconds%86400/3600, seconds%3600/60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", max(1, mins))
}

var binUnits = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}

// FormatBinaryBytes is a size in IEC units: "4.3 GiB", "562 MiB", "226 GiB".
func FormatBinaryBytes(n float64) string {
	if !(n > 0) || math.IsInf(n, 1) {
		return "0 B"
	}
	unit := 0
	for n >= 1024 && unit < len(binUnits)-1 {
		n /= 1024
		unit++
	}
	if unit == 0 {
		return strconv.Itoa(format.Round(n)) + " B"
	}
	if n >= 100 {
		return strconv.Itoa(format.Round(n)) + " " + binUnits[unit]
	}
	// +v.toFixed(1): one decimal, but none for a whole number.
	return strings.TrimSuffix(format.ToFixed(n, 1), ".0") + " " + binUnits[unit]
}

// FormatBinaryRate is a throughput in IEC units: "88.2 KiB/s".
func FormatBinaryRate(bytesPerSec float64) string {
	if !(bytesPerSec > 0) || math.IsInf(bytesPerSec, 1) {
		return "0 B/s"
	}
	return FormatBinaryBytes(bytesPerSec) + "/s"
}

// LoadNote is " · 负载 0.42", or nothing for a Windows machine, which keeps
// no load average.
func LoadNote(node *hubv1.Node, h *nodev1.NodeHealth) string {
	if node.GetInfo().GetOs() == "windows" {
		return ""
	}
	return " · 负载 " + format.ToFixed(h.Load_1M, 2)
}
