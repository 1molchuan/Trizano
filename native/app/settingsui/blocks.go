package settingsui

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the pages of the machines, the agents, the workspaces and the
// archived sessions share: blocks whose titles follow a machine's, rows
// whose titles and descriptions are made of parts (an icon, badges, words
// in their colors), and the calls that change a machine's settings.

var (
	// A block's description: mb-3 px-3 (px-4 from sm), text-xs muted; the
	// head above it then mb-1.
	blockDesc = s.Of(s.Margin(0, 0, 12, 0), theme.TextXS, muted)
	headTight = s.Margin(0, 0, 4, 0)
	// A group's empty state of py-6.
	emptyShort = s.Of(s.Padding(24, 16), s.Align(s.Center))
	// Under sm: badges h-5.5 text-sm; icon-xs buttons size-7; sm buttons h-8
	// and the default ones and fields h-9, text-base.
	badgeNarrow   = s.Of(s.Height(22), s.MinWidth(22), theme.TextSM)
	iconXSNarrow  = s.Of(s.Width(28), s.Height(28), s.Padding(0), s.Radius(theme.RadiusMD))
	smNarrow      = s.Of(s.Height(32), s.FontSize(16), s.FixedLineHeight(24))
	defaultNarrow = s.Of(s.Height(36), s.FontSize(16), s.FixedLineHeight(24))
	// The muted icon buttons of a row, as the web's text-muted-foreground.
	mutedIcon = s.Of(theme.Ghost, theme.ButtonIconXS, muted)
	// A status dot: size-1.5.
	dotOn  = s.Of(theme.Dot, s.Background(s.Palette.Success))
	dotOff = s.Of(theme.Dot, s.Background(s.Palette.TextMuted.Alpha(0.4)))
	// Words of a description that wrap: flex-wrap gap-x-2 gap-y-0.5.
	wrapped = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.GapX(8), s.GapY(2))
	mono    = theme.Mono
)

// block is a titled block of rows (SettingsSection) whose title follows
// title, and which explains desc under its head unless it is "".
func (p *page) block(id string, title func() string, desc string, action func(), rows func()) {
	pad := pick(p.sm, padWide, padNarrow)
	el := ui.Column().Style(s.When(p.flashes(id), flash)).Children(func() {
		ui.Row().Style(sectionHead, pad, s.When(func() bool { return desc != "" }, headTight)).Children(func() {
			ui.Text(title).Style(sectionTitle)
			if action != nil {
				action()
			}
		})
		if desc != "" {
			ui.Text(desc).Style(blockDesc, pad)
		}
		p.group(rows)
	})
	if id != "" {
		p.rows[id] = el
	}
}

// line is a row whose title and description are made of parts
// (SettingsRow given nodes).
type line struct {
	id string
	// title makes the parts of the title; desc those of the description,
	// nil for none.
	title, desc func()
	// control makes the control, nil for none; toggle says it is a switch,
	// which stays beside the title in a narrow row.
	control func()
	toggle  bool
	// under makes what shows under the row, nil for nothing.
	under func()
}

func (p *page) line(l line) ui.Element {
	el := ui.Column().Style(rowBox, pick(p.sm, padWide, padNarrow), s.When(p.flashes(l.id), flash)).Children(func() {
		ui.Box().Style(s.Dynamic(func() s.Attr {
			switch {
			case p.roomy():
				return besideWide
			case l.toggle:
				return beside
			}
			return stacked
		})).Children(func() {
			ui.Column().Style(lead).Children(func() {
				ui.Row().Style(titleRow, titleText).Children(l.title)
				if l.desc != nil {
					ui.Column().Style(descText).Children(l.desc)
				}
			})
			if l.control != nil {
				ui.Row().Style(controlBox, s.When(func() bool { return l.toggle || p.roomy() }, atEnd)).Children(l.control)
			}
		})
		if l.under != nil {
			l.under()
		}
	})
	p.rows[l.id] = el
	return el
}

// badge is a badge of a variant (Badge), bigger under sm.
func (p *page) badge(look s.Attr, text any) ui.Element {
	return ui.Box().Style(theme.Badge, look, pick(p.sm, none, badgeNarrow)).Children(func() { label(text) })
}

// iconXS is the size of an icon-xs button, bigger under sm.
func (p *page) iconXS() s.Attr { return pick(p.sm, none, iconXSNarrow) }

// attempt is the done of a call whose failure a toast tells under title,
// as the web's attempt; then, unless nil, runs once the call succeeded.
func (p *page) attempt(title string, then func()) func(error) {
	return func(err error) {
		if err != nil {
			toast.Show(p.c, toast.Toast{Title: title, Description: toast.Message(err), Tone: toast.Error})
			return
		}
		if then != nil {
			then()
		}
	}
}

// putSettings replaces a machine's settings with a copy of them that patch
// changed, keeping the rest as the web's patchNodeSettings does, and takes
// the answer at once; a failure is toasted under failure. done, unless nil,
// gets the outcome.
func (p *page) putSettings(n *state.Node, failure string, patch func(*nodev1.NodeSettings), done func(error)) {
	next := proto.CloneOf(n.Settings.Peek())
	patch(next)
	var got *nodev1.NodeSettings
	p.scope.Do(func(ctx context.Context) error {
		res, err := p.act.Node(n.ID).System.UpdateSettings(ctx, &nodev1.UpdateSettingsRequest{Settings: next})
		got = res.GetSettings()
		return err
	}, func(err error) {
		p.attempt(failure, func() { n.Settings.Set(got) })(err)
		if done != nil {
			done(err)
		}
	})
}

// patchAgent changes one agent's settings among a machine's, made for it
// when it has none (buildAgentSettings).
func patchAgent(id string, change func(*nodev1.AgentSettings)) func(*nodev1.NodeSettings) {
	return func(ns *nodev1.NodeSettings) {
		if ns.Agents == nil {
			ns.Agents = map[string]*nodev1.AgentSettings{}
		}
		a := ns.Agents[id]
		if a == nil {
			a = &nodev1.AgentSettings{}
		}
		change(a)
		ns.Agents[id] = a
	}
}

// tildePath is path with the home directory written as ~ (tildePath).
func tildePath(path, home string) string {
	if home != "" && (path == home || strings.HasPrefix(path, home+"/")) {
		return "~" + path[len(home):]
	}
	return path
}

// phoneMax is the width under which a window with a coarse pointer alone
// is a phone's, which has no editor to open (Tailwind's md).
const phoneMax = 768

// canOpenIn reports whether this device offers to open in an editor: not
// on a phone (useCanOpenIn).
func (sh *shell) canOpenIn() bool {
	return sh.c.Size().Get().Width >= phoneMax || sh.c.Preferences().Pointer != ui.PointerCoarse
}
