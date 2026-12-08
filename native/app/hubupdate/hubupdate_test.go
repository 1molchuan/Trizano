package hubupdate

import (
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"

	"github.com/1molchuan/trizano/native/state"
)

// The cases of web/src/lib/hubUpdate.test.ts, one test each:
//  1. a newer release the hub reports needs an upgrade.
//  2. a desktop newer than the hub needs one.
//  3. a hub without HubService (too old) needs one.
//  4. a browser does not compare versions, a development build is not
//     upgraded, and an embedded standalone hub is hidden.

func snap(patch func(*Snapshot)) Snapshot {
	s := Snapshot{HubUpdate: &hubv1.HubUpdate{CurrentVersion: "0.12.0"}, Stream: state.Live}
	if patch != nil {
		patch(&s)
	}
	return s
}

func TestNewerReleaseNeedsUpgrade(t *testing.T) {
	d := Derive(snap(func(s *Snapshot) {
		s.HubUpdate = &hubv1.HubUpdate{CurrentVersion: "0.12.0", AvailableVersion: "0.12.1"}
	}))
	if !d.NeedsUpgrade || d.State != Available || d.SidebarNotice == nil || *d.SidebarNotice != (Notice{Info, "Hub 可升级到 0.12.1"}) || !d.ShowAboutDot {
		t.Errorf("%+v", d)
	}
}

func TestDesktopNewerThanHubNeedsUpgrade(t *testing.T) {
	d := Derive(snap(func(s *Snapshot) { s.DesktopVersion, s.DesktopMode = "0.12.1", Remote }))
	if !d.NeedsUpgrade || !d.OlderThanDesktop || d.State != Skew || d.SidebarNotice == nil || *d.SidebarNotice != (Notice{Warning, "Hub 版本过旧，需要升级"}) {
		t.Errorf("%+v", d)
	}
}

func TestHubTooOldNeedsUpgrade(t *testing.T) {
	d := Derive(snap(func(s *Snapshot) { s.HubUpdate, s.HubTooOld = nil, true }))
	if !d.NeedsUpgrade || d.State != Old || d.SidebarNotice == nil || *d.SidebarNotice != (Notice{Warning, "Hub 版本过旧，需要升级"}) {
		t.Errorf("%+v", d)
	}
}

func TestVersionsAreNotComparedInBrowserOrOnDevBuilds(t *testing.T) {
	browser := Derive(snap(nil))
	if browser.NeedsUpgrade || browser.State != Latest || browser.SidebarNotice != nil || browser.ShowAboutDot {
		t.Errorf("browser %+v", browser)
	}
	dev := Derive(snap(func(s *Snapshot) {
		s.HubUpdate = &hubv1.HubUpdate{CurrentVersion: "0.0.0-dev", UnsupportedReason: "开发构建不自动升级"}
		s.DesktopVersion, s.DesktopMode = "0.12.1", Remote
	}))
	if dev.NeedsUpgrade || dev.State != Unsupported {
		t.Errorf("dev %+v", dev)
	}
	standalone := Derive(snap(func(s *Snapshot) {
		s.HubUpdate = &hubv1.HubUpdate{CurrentVersion: "0.12.0", UnsupportedReason: "Hub 运行在桌面端里，随桌面端一起更新"}
		s.DesktopVersion, s.DesktopMode = "0.12.1", Standalone
	}))
	if standalone.State != Hidden || standalone.NeedsUpgrade || standalone.SidebarNotice != nil {
		t.Errorf("standalone %+v", standalone)
	}
}
