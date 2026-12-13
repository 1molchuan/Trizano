package live

import (
	"slices"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// order is where a timeline event stands against the revision of the
// timeline it is applied to.
type order int

const (
	// next moves the timeline on by one revision.
	next order = iota
	// stale is reflected in the timeline already.
	stale
	// gap follows events that were missed: the timeline must be loaded again.
	gap
)

func position(rev, ev uint64) order {
	switch {
	case ev <= rev:
		return stale
	case ev == rev+1:
		return next
	}
	return gap
}

// applyItems returns the items of a timeline at rev, after ev, whose turns
// before its items are not loaded when earlier > 0. Removals on such a
// timeline are a gap, so that earlier stays right; of an upsert it lacks,
// one created before its first item is of those turns and stays out. An
// upsert of an item it holds replaces the item's value, keeping the item.
func applyItems(rev uint64, earlier int, items []*state.Item, ev *nodev1.ItemsChanged) ([]*state.Item, order) {
	if o := position(rev, ev.GetRev()); o != next {
		return nil, o
	}
	if earlier > 0 && len(ev.GetRemove()) > 0 {
		return nil, gap
	}
	out := slices.DeleteFunc(slices.Clone(items), func(it *state.Item) bool { return slices.Contains(ev.GetRemove(), it.ID) })
	for _, v := range ev.GetUpsert() {
		if i := slices.IndexFunc(out, func(it *state.Item) bool { return it.ID == v.GetId() }); i >= 0 {
			put(out[i], v)
		} else if earlier == 0 || len(out) == 0 || v.GetCreateTime().AsTime().Compare(out[0].Value.Peek().GetCreateTime().AsTime()) >= 0 {
			out = append(out, state.NewItem(v))
		}
	}
	return out, next
}

// applyDelta streams ev into the text of the item it names, of a timeline
// at rev. Nodes stream into the items whose state.Item.Text takes it only.
func applyDelta(rev uint64, items []*state.Item, ev *nodev1.ItemDelta) order {
	o := position(rev, ev.GetRev())
	if o != next {
		return o
	}
	for _, it := range items {
		if it.ID == ev.GetItem() {
			it.Text.Set(it.Text.Peek() + ev.GetText())
		}
	}
	return next
}

// reconcile returns the items of values, keeping the held item of each id.
func reconcile(held []*state.Item, values []*nodev1.Item) []*state.Item {
	byID := make(map[string]*state.Item, len(held))
	for _, it := range held {
		byID[it.ID] = it
	}
	out := make([]*state.Item, len(values))
	for i, v := range values {
		it, ok := byID[v.GetId()]
		if !ok {
			it = state.NewItem(v)
		} else {
			put(it, v)
		}
		out[i] = it
	}
	return out
}

// put gives an item the value v, sent whole.
func put(it *state.Item, v *nodev1.Item) {
	it.Value.Set(v)
	it.Text.Set(state.StreamedText(v))
}
