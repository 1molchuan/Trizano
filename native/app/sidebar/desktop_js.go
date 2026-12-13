package sidebar

import "github.com/1molchuan/trizano/native/app/hubupdate"

// A browser has no desktop app: no mode bar, no desktop release.
func desktopInfo() (string, hubupdate.Mode) { return "", hubupdate.Browser }

func (sb *side) modeBar() {}

func (sb *side) streamHint(label string) string { return label }
