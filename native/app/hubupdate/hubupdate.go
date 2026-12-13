// Package hubupdate decides, from the model, whether the entry has a newer
// release, whether it needs an upgrade, and what the sidebar and the settings
// say of it: the web client's lib/hubUpdate.ts. The views that show it (the
// about page, the knowledge pane's notice) are the other packages'.
package hubupdate

import (
	"fmt"
	"math"
	"regexp"
	"strconv"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/state"
)

// ManualCommand upgrades an entry by hand, where it cannot upgrade itself.
const ManualCommand = "curl -fsSL https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh | sh"

var releaseRE = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// IsRelease reports whether v is MAJOR.MINOR.PATCH; anything else is a
// development build.
func IsRelease(v string) bool { return releaseRE.MatchString(v) }

func part(s string) uint64 {
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		panic(err)
	}
	return n
}

// Compare orders two release versions as -1, 0 or 1; both must be IsRelease.
func Compare(a, b string) int {
	pa, pb := releaseRE.FindStringSubmatch(a), releaseRE.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		if x, y := part(pa[i]), part(pb[i]); x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// IsHubOlderThanDesktop reports whether a desktop client runs a newer release
// than the connected hub.
func IsHubOlderThanDesktop(u *hubv1.HubUpdate, desktopVersion string) bool {
	if desktopVersion == "" || u == nil || !IsRelease(desktopVersion) || !IsRelease(u.GetCurrentVersion()) {
		return false
	}
	return Compare(desktopVersion, u.GetCurrentVersion()) > 0
}

// Mode is how the desktop app reaches its hub.
type Mode string

const (
	// Browser is no desktop app at all.
	Browser    Mode = ""
	Standalone Mode = "standalone"
	Remote     Mode = "remote"
)

// Snapshot is what the state is derived from.
type Snapshot struct {
	HubUpdate *hubv1.HubUpdate
	HubTooOld bool
	Stream    state.StreamState
	// UpgradingTo is the version this window asked for; empty for none.
	UpgradingTo string
	// DesktopVersion is the desktop app's release, empty in a browser.
	DesktopVersion string
	DesktopMode    Mode
}

// State is what the hub's section of the settings shows.
type State string

const (
	Hidden      State = "hidden"
	Loading     State = "loading"
	Restarting  State = "restarting"
	Upgrading   State = "upgrading"
	Old         State = "old"
	Failed      State = "failed"
	Unsupported State = "unsupported"
	Available   State = "available"
	Skew        State = "skew"
	Latest      State = "latest"
)

// Tone is how a notice looks.
type Tone string

const (
	Info    Tone = "info"
	Warning Tone = "warning"
)

// Notice is the sidebar's pill.
type Notice struct {
	Tone  Tone
	Label string
}

// Derived is what Derive tells.
type Derived struct {
	State            State
	NeedsUpgrade     bool
	OlderThanDesktop bool
	// Percent is the download's progress (0 to 100) while upgrading and the
	// size is known; -1 otherwise.
	Percent int
	// Target is the version being upgraded to or restarted into.
	Target        string
	ShowAboutDot  bool
	SidebarNotice *Notice
}

// Derive computes the state, whether an upgrade is needed, the sidebar's pill
// and the settings' dot from the entry's update state.
func Derive(s Snapshot) Derived {
	// The desktop app runs its own hub in standalone mode, and that hub
	// updates with the app.
	if s.DesktopMode == Standalone {
		return Derived{State: Hidden, Percent: -1}
	}
	u := s.HubUpdate
	older := IsHubOlderThanDesktop(u, s.DesktopVersion)
	available := u.GetAvailableVersion() != ""
	needs := available || s.HubTooOld || older
	target := s.UpgradingTo
	if target == "" {
		target = u.GetAvailableVersion()
	}
	percent := -1
	if u.GetUpgrading() && u.GetTotalBytes() > 0 {
		percent = min(100, int(math.Round(float64(u.GetDownloadedBytes())/float64(u.GetTotalBytes())*100)))
	}

	var st State
	switch {
	case s.Stream != state.Live && (u.GetUpgrading() || s.UpgradingTo != ""):
		st = Restarting
	case u.GetUpgrading():
		st = Upgrading
	case s.HubTooOld:
		st = Old
	case u == nil:
		st = Loading
	case u.GetUpgradeError() != "":
		st = Failed
	case u.GetUnsupportedReason() != "":
		st = Unsupported
	case available:
		st = Available
	case older:
		st = Skew
	default:
		st = Latest
	}

	var notice *Notice
	switch {
	case st == Restarting:
		notice = &Notice{Info, "Hub 正在重启…"}
	case st == Upgrading && percent >= 0:
		notice = &Notice{Info, fmt.Sprintf("Hub 升级中 %d%%", percent)}
	case st == Upgrading:
		notice = &Notice{Info, "Hub 升级中…"}
	case s.HubTooOld || older:
		notice = &Notice{Warning, "Hub 版本过旧，需要升级"}
	case available:
		notice = &Notice{Info, "Hub 可升级到 " + u.GetAvailableVersion()}
	}
	return Derived{st, needs, older, percent, target, st == Upgrading || (st != Restarting && needs), notice}
}
