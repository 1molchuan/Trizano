// Package details loads the whole of the tool items a timeline holds in
// brief (SessionService.GetItemDetails) as views open them, and keeps the
// last ones of each session: web/src/state/itemDetails.ts.
//
// A view showing a tool open takes a Handle (Open) and binds its Detail;
// Fetch loads the whole item once, whoever asks while it comes waits for the
// same answer. What a node tells of an item drops its whole copy, unless the
// tool was shown open while it ran and its streamed output is the whole of
// what the brief form cut. A reset of the model or a node loaded again
// drops what was kept of it.
package details

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// MaxItems caps the whole items kept per session at 32: enough to revisit
	// recent reads and commands without holding a long session's history.
	MaxItems = 32
	// MaxBytes caps their payloads per session at 4 MiB (~16 max-sized
	// 256 KiB outputs), bounding memory while accommodating large diffs.
	MaxBytes = 4 << 20
)

// Detail is what a view shows of an item's whole: the item once loaded,
// whether a load is under way, and why the last one failed.
type Detail struct {
	Item    *nodev1.Item
	Loading bool
	Error   string
}

type ref struct {
	key  state.SessionKey
	item string
}

type cached struct {
	id    string
	item  *nodev1.Item
	bytes int
}

// cache is a session's whole items, the least recently used first.
type cache struct {
	items []cached
	bytes int
}

type waiter struct {
	h    *Handle
	done func(*nodev1.Item, error)
}

// flight is a load under way, in the scope of the handle by.
type flight struct {
	by      *Handle
	waiters []waiter
}

// opened is a tool shown open by n views, and what it was as last told.
type opened struct {
	n       int
	it      *state.Item
	running bool
	total   int64
	output  string
}

// Details is the item details of one window's model. Get it with For.
type Details struct {
	m       *state.App
	act     state.Actions
	epoch   int
	caches  map[state.SessionKey]*cache
	shown   map[ref]*ui.Signal[Detail]
	flights map[ref]*flight
	open    map[ref]*opened
}

var (
	allMu sync.Mutex
	all   = map[*state.App]*Details{}
)

// For returns the item details of the window whose view is being made.
// Windows are few and last as long as the program, so none is dropped, nor
// are the hooks of the nodes' events.
func For(m *state.App, act state.Actions) *Details {
	allMu.Lock()
	defer allMu.Unlock()
	if d, ok := all[m]; ok {
		return d
	}
	d := &Details{m: m, act: act, epoch: m.Epoch.Peek(), caches: map[state.SessionKey]*cache{},
		shown: map[ref]*ui.Signal[Detail]{}, flights: map[ref]*flight{}, open: map[ref]*opened{}}
	act.OnNodeEvent(d.onEvent)
	act.OnNodeReloaded(func(node string, _ bool) { d.forget(func(k state.SessionKey) bool { return k.Node == node }) })
	all[m] = d
	return d
}

// Handle is a view's hold on an item's whole: Detail follows it, Fetch
// loads it.
type Handle struct {
	d      *Details
	r      ref
	scope  state.Scope
	Detail *ui.Signal[Detail]
}

// Open tells that the view being made shows a tool of a session open until
// it goes, and returns its handle.
func (d *Details) Open(key state.SessionKey, it *state.Item) *Handle {
	r := ref{key, it.ID}
	h := &Handle{d: d, r: r, scope: d.act.Scope(), Detail: d.signal(r)}
	o, ok := d.open[r]
	if !ok {
		o = &opened{it: it}
		o.take(it.Value.Peek(), it.Text.Peek())
		d.open[r] = o
	}
	o.n++
	// A reset forgets what was kept, as the view learns; the watch's first
	// apply, at once, may write signals as the view's body may not.
	ui.Watch(d.m.Epoch.Get, func(int, int) { d.sync() })
	ui.OnCleanup(func() { d.leave(h) })
	return h
}

// Fetch loads the whole item, unless it is kept, and then calls done, if
// given, with it or why it could not be loaded.
func (h *Handle) Fetch(done func(*nodev1.Item, error)) {
	d := h.d
	d.sync()
	if it := d.cached(h.r); it != nil {
		if done != nil {
			done(it, nil)
		}
		return
	}
	if f, ok := d.flights[h.r]; ok {
		f.waiters = append(f.waiters, waiter{h, done})
		return
	}
	d.start(h, []waiter{{h, done}})
}

func (d *Details) start(h *Handle, waiters []waiter) {
	r := h.r
	f := &flight{by: h, waiters: waiters}
	d.flights[r] = f
	d.signal(r).Set(Detail{Loading: true})
	var found *nodev1.Item
	h.scope.Do(func(ctx context.Context) error {
		res, err := d.act.Node(r.key.Node).Sessions.GetItemDetails(ctx, &nodev1.GetItemDetailsRequest{Session: "sessions/" + r.key.Session, ItemIds: []string{r.item}})
		if err != nil {
			return err
		}
		for _, it := range res.GetItems() {
			if it.GetId() == r.item {
				found = it
			}
		}
		if found == nil {
			return connect.NewError(connect.CodeNotFound, "节点未返回该条目的完整内容")
		}
		return nil
	}, func(err error) {
		if d.flights[r] != f {
			return
		}
		delete(d.flights, r)
		if err != nil {
			d.signal(r).Set(Detail{Error: message(err)})
		} else {
			d.put(r, found)
		}
		for _, w := range f.waiters {
			if w.done != nil {
				w.done(found, err)
			}
		}
	})
}

// leave ends a view's showing of a tool. A load in its scope never
// answers: one waiting in another view's loads again.
func (d *Details) leave(h *Handle) {
	o := d.open[h.r]
	if o.n--; o.n == 0 {
		delete(d.open, h.r)
	}
	f, ok := d.flights[h.r]
	if !ok {
		return
	}
	f.waiters = slices.DeleteFunc(f.waiters, func(w waiter) bool { return w.h == h })
	if f.by != h {
		return
	}
	delete(d.flights, h.r)
	if len(f.waiters) > 0 {
		d.start(f.waiters[0].h, f.waiters)
	} else {
		d.signal(h.r).Set(Detail{})
	}
}

func message(err error) string {
	if ce := new(connect.Error); errors.As(err, &ce) {
		return ce.Message()
	}
	return err.Error()
}

// signal returns the detail views of an item bind, made empty the first
// time.
func (d *Details) signal(r ref) *ui.Signal[Detail] {
	sig, ok := d.shown[r]
	if !ok {
		sig = ui.NewSignal(Detail{})
		d.shown[r] = sig
	}
	return sig
}

// cached returns the item kept, as the one most recently used, or nil.
func (d *Details) cached(r ref) *nodev1.Item {
	c := d.caches[r.key]
	if c == nil {
		return nil
	}
	i := slices.IndexFunc(c.items, func(e cached) bool { return e.id == r.item })
	if i < 0 {
		return nil
	}
	e := c.items[i]
	c.items = append(slices.Delete(c.items, i, i+1), e)
	return e.item
}

// put keeps an item's whole, dropping the least recently used past the caps.
func (d *Details) put(r ref, it *nodev1.Item) {
	c := d.caches[r.key]
	if c == nil {
		c = &cache{}
		d.caches[r.key] = c
	}
	d.remove(r)
	e := cached{r.item, it, bytesOf(it)}
	c.items = append(c.items, e)
	c.bytes += e.bytes
	for len(c.items) > 1 && (len(c.items) > MaxItems || c.bytes > MaxBytes) {
		old := c.items[0]
		c.items = c.items[1:]
		c.bytes -= old.bytes
		d.signal(ref{r.key, old.id}).Set(Detail{})
	}
	d.signal(r).Set(Detail{Item: it})
}

// remove takes an item out of its session's cache.
func (d *Details) remove(r ref) {
	c := d.caches[r.key]
	if c == nil {
		return
	}
	if i := slices.IndexFunc(c.items, func(e cached) bool { return e.id == r.item }); i >= 0 {
		c.bytes -= c.items[i].bytes
		c.items = slices.Delete(c.items, i, i+1)
	}
}

// drop forgets an item's whole, as the node told of the item again.
func (d *Details) drop(r ref) {
	d.remove(r)
	if sig, ok := d.shown[r]; ok && !sig.Peek().Loading {
		sig.Set(Detail{})
	}
}

// bytesOf is what an item's whole weighs: its output and its diffs.
func bytesOf(it *nodev1.Item) int {
	t := it.GetTool()
	n := len(t.GetOutput())
	for _, c := range t.GetFileChanges().GetChanges() {
		n += len(c.GetUnifiedDiff())
	}
	return n
}

// BriefDiff says a file change of the call left its diff out.
func BriefDiff(call *nodev1.ToolCall) bool {
	return slices.ContainsFunc(call.GetFileChanges().GetChanges(), func(c *nodev1.FileChange) bool { return c.GetDiffBytes() > 0 })
}

// Brief says the call is in brief: its output or a diff was cut.
func Brief(call *nodev1.ToolCall) bool { return call.GetOutputTotalBytes() > 0 || BriefDiff(call) }

func (o *opened) take(v *nodev1.Item, text string) {
	o.running = v.GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
	o.total = v.GetTool().GetOutputTotalBytes()
	o.output = text
}

func (d *Details) onEvent(node string, ev *nodev1.Event) {
	d.sync()
	switch k := ev.GetKind().(type) {
	case *nodev1.Event_Items:
		key := state.KeyOf(node, k.Items.GetSession())
		for _, v := range k.Items.GetUpsert() {
			d.replaced(ref{key, v.GetId()}, v)
		}
		for _, id := range k.Items.GetRemove() {
			d.drop(ref{key, id})
		}
	case *nodev1.Event_Delta:
		if o, ok := d.open[ref{state.KeyOf(node, k.Delta.GetSession()), k.Delta.GetItem()}]; ok {
			o.output = o.it.Text.Peek()
		}
	}
}

// replaced drops an item's whole as the node sends the item again; but a
// tool shown open while it ran, whose brief form cut no more than what it
// streamed, keeps that output whole, with no call.
func (d *Details) replaced(r ref, next *nodev1.Item) {
	o, ok := d.open[r]
	if !ok {
		d.drop(r)
		return
	}
	running, total, output := o.running, o.total, o.output
	o.take(next, state.StreamedText(next))
	t := next.GetTool()
	if running && total == 0 && output != "" && t.GetOutputTotalBytes() > 0 && !BriefDiff(t) &&
		int64(len(output)) == t.GetOutputTotalBytes() && strings.HasPrefix(output, t.GetOutput()) && strings.HasSuffix(output, t.GetOutputTail()) {
		whole := proto.Clone(next).(*nodev1.Item)
		wt := whole.GetTool()
		wt.Output, wt.OutputTail, wt.OutputTotalBytes = output, "", 0
		d.put(r, whole)
		return
	}
	d.drop(r)
}

// sync forgets everything once the model was reset: the hub may be another.
func (d *Details) sync() {
	if epoch := d.m.Epoch.Peek(); epoch != d.epoch {
		d.epoch = epoch
		d.forget(func(state.SessionKey) bool { return true })
	}
}

// forget drops what is kept of the sessions of, and the loads under way for
// them, whose answers go nowhere.
func (d *Details) forget(of func(state.SessionKey) bool) {
	for k := range d.caches {
		if of(k) {
			delete(d.caches, k)
		}
	}
	for r := range d.flights {
		if of(r.key) {
			delete(d.flights, r)
		}
	}
	for r, sig := range d.shown {
		if of(r.key) {
			sig.Set(Detail{})
		}
	}
}
