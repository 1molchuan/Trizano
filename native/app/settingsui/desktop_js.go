package settingsui

// A browser has no desktop app: its sections are not there, and the entries
// of the roster always show.
func (p *page) desktopSections(string) {}

func showEntries() bool { return true }
