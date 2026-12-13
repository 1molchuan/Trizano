package settingsui

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// A unified setting: a setting every machine keeps that is meant to be the
// same everywhere is shown once, as the value most machines hold; changing it
// changes the machines that hold the old one, and a machine that holds
// another value stays as it is. Nothing is stored for "personal": a machine
// is personal while its value differs. 个性化 opens the list of the machines,
// each with its own control and a way back to the unified value.

// fleetSetting is one value of the machines' settings.
type fleetSetting[T comparable] struct {
	p *page
	// failure is what a toast says when saving fails.
	failure string
	get     func(*nodev1.NodeSettings) T
	put     func(*nodev1.NodeSettings, T)
	// only, unless nil, says which machines have the setting at all, by their
	// settings: the others are not counted nor written.
	only func(*nodev1.NodeSettings) bool
}

// aligned is what a fleet asks of its settings.
type aligned interface {
	// differs reports whether the machine's value is not the unified one,
	// following both.
	differs(n *state.Node) bool
	// follow is the patch that gives a machine the unified value.
	follow() func(*nodev1.NodeSettings)
}

// settled are the machines online whose settings are loaded, which the
// unified values count.
func (p *page) settled() []*state.Node {
	return slices.DeleteFunc(p.online(), func(n *state.Node) bool { return n.Settings.Get() == nil })
}

// nodes are the machines the setting is of, those online with their settings
// loaded.
func (f fleetSetting[T]) nodes() []*state.Node {
	all := f.p.settled()
	if f.only == nil {
		return all
	}
	return slices.DeleteFunc(all, func(n *state.Node) bool { return !f.only(n.Settings.Get()) })
}

// common is the value most machines hold, the first machine's among equals.
func (f fleetSetting[T]) common() T {
	var best T
	most := 0
	nodes := f.nodes()
	for _, n := range nodes {
		v, count := f.of(n), 0
		for _, x := range nodes {
			if f.of(x) == v {
				count++
			}
		}
		if count > most {
			best, most = v, count
		}
	}
	return best
}

func (f fleetSetting[T]) of(n *state.Node) T { return f.get(n.Settings.Get()) }

func (f fleetSetting[T]) differs(n *state.Node) bool { return f.of(n) != f.common() }

func (f fleetSetting[T]) follow() func(*nodev1.NodeSettings) {
	v := f.common()
	return func(ns *nodev1.NodeSettings) { f.put(ns, v) }
}

// setAll gives v to the machines that hold the unified value, not to the
// personal ones; done gets the outcome once all answered, the first failure
// if any.
func (f fleetSetting[T]) setAll(v T, done func(error)) {
	old := f.common()
	var followers []*state.Node
	for _, n := range f.nodes() {
		if f.of(n) == old {
			followers = append(followers, n)
		}
	}
	f.p.putAll(followers, func(n *state.Node, done func(error)) {
		f.p.putSettings(n, f.failure, func(ns *nodev1.NodeSettings) { f.put(ns, v) }, done)
	}, done)
}

// setOne gives v to one machine.
func (f fleetSetting[T]) setOne(n *state.Node, v T, done func(error)) {
	f.p.putSettings(n, f.failure, func(ns *nodev1.NodeSettings) { f.put(ns, v) }, done)
}

// putAll runs put on each machine and calls done once all answered, with the
// first error.
func (p *page) putAll(nodes []*state.Node, put func(n *state.Node, done func(error)), done func(error)) {
	left := len(nodes)
	var first error
	if left == 0 {
		done(nil)
	}
	for _, n := range nodes {
		put(n, func(err error) {
			if first == nil {
				first = err
			}
			if left--; left == 0 {
				done(first)
			}
		})
	}
}

// fleet is the settings of one block of unified settings.
type fleet []aligned

// personal is how many machines differ from the unified values in any of
// them.
func (f fleet) personal(p *page) int {
	n := 0
	for _, node := range p.settled() {
		if f.differs(node) {
			n++
		}
	}
	return n
}

func (f fleet) differs(n *state.Node) bool {
	return slices.ContainsFunc(f, func(a aligned) bool { return a.differs(n) })
}

// follow gives a machine the unified values.
func (f fleet) follow(p *page, n *state.Node, failure string) {
	patches := make([]func(*nodev1.NodeSettings), len(f))
	for i, a := range f {
		patches[i] = a.follow()
	}
	p.putSettings(n, failure, func(ns *nodev1.NodeSettings) {
		for _, patch := range patches {
			patch(ns)
		}
	}, nil)
}

// personalize is the button that opens the machines' own values, "个性化"
// with the number of machines that have their own; it is not there with
// fewer than two machines to differ. what names the section it is of, for
// a page of several: its label is "个性化：" and what.
func (p *page) personalize(what string, open *ui.Signal[bool], count func() int) {
	p.personalizeAmong(what, p.settled, open, count)
}

// personalizeAmong is personalize for a setting of the machines nodes gives.
func (p *page) personalizeAmong(what string, nodes func() []*state.Node, open *ui.Signal[bool], count func() int) {
	ui.Show(func() bool { return len(nodes()) > 1 }, func() {
		ui.Button("").Label("个性化："+what).Style(theme.Outline, p.xs()).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Text(func() string {
				if n := count(); n > 0 {
					return "个性化 · " + strconv.Itoa(n)
				}
				return "个性化"
			})
			icon.Of(icon.ChevronRight, 12).Style(s.Rotate(func() float32 {
				if open.Get() {
					return 90
				}
				return 0
			}), ui.Animate(&ui.Transition{Pose: true}))
		})
	})
}

// following is the button that gives a machine the unified values back,
// there while it has its own.
func (p *page) following(personal func() bool, follow func()) {
	ui.Show(personal, func() {
		ui.Button("").Label("跟随统一设置").Style(theme.Ghost, p.xs()).OnClick(follow).Children(func() { ui.Text("跟随统一设置") })
	})
}
