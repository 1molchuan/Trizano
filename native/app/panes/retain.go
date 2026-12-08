package panes

import (
	"maps"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
)

// RetainFor is how long a retained pane stays mounted out of sight
// (retain.ts): three minutes lets go of a terminal's or a browser's memory
// and still survives quick switches of tabs.
const RetainFor = 3 * time.Minute

// pool is the retained panes of a column mounted out of sight, each until
// RetainFor after it went out of sight; it unmounts sooner as it leaves
// the column. It lasts as long as the component making it.
type pool struct {
	c       *ui.Context
	mounted *ui.Signal[map[layout.Kind]bool]
	timers  map[layout.Kind]func()
}

func newPool() *pool {
	p := &pool{c: ui.Current(), mounted: ui.NewSignalFunc(map[layout.Kind]bool{}, maps.Equal), timers: map[layout.Kind]func(){}}
	ui.OnCleanup(func() {
		for _, cancel := range p.timers {
			cancel()
		}
	})
	return p
}

func (p *pool) stop(k layout.Kind) {
	if cancel, ok := p.timers[k]; ok {
		cancel()
		delete(p.timers, k)
	}
}

// sync keeps active mounted if it retains, starts the time of the retained
// ones out of sight, and lets go of those not retainable any more.
func (p *pool) sync(active layout.Kind, retainable []layout.Kind) {
	m := maps.Clone(p.mounted.Peek())
	if slices.Contains(retainable, active) {
		m[active] = true
		p.stop(active)
	}
	for k := range m {
		switch {
		case !slices.Contains(retainable, k):
			p.stop(k)
			delete(m, k)
		case k != active && p.timers[k] == nil:
			p.timers[k] = p.c.After(RetainFor, func() {
				delete(p.timers, k)
				left := maps.Clone(p.mounted.Peek())
				delete(left, k)
				p.mounted.Set(left)
			})
		}
	}
	p.mounted.Set(m)
}

// isMounted reports whether kind is made: always while active, else while
// the pool retains it.
func (p *pool) isMounted(kind, active layout.Kind) bool {
	return kind == active || p.mounted.Get()[kind]
}
