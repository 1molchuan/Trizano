package session

import (
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

// Text streamed in quick succession goes out as one event per item, before
// whatever happens next, and views agree with the events.
func TestStreamedTextGathers(t *testing.T) {
	d := &fakeDriver{catalog: testCatalog()}
	m, p := startManager(t, openStore(t), d)
	eventually(t, "the probe", func() bool {
		a, _ := m.agent("fake")
		return len(a.Models) > 0
	})
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)
	text := func(id string) *nodev1.Item {
		return &nodev1.Item{Id: id, Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Streaming: true}}}
	}
	c.emit(
		driver.Upsert{Item: text("a")},
		driver.Upsert{Item: text("b")},
		driver.Delta{Item: "a", Text: "one "},
		driver.Delta{Item: "b", Text: "x"},
		driver.Delta{Item: "a", Text: "two "},
		driver.Delta{Item: "a", Text: "three"},
	)
	deltas := func() []*nodev1.ItemDelta {
		var out []*nodev1.ItemDelta
		for _, ev := range p.matching(func(ev *nodev1.Event) bool { return ev.GetDelta() != nil }) {
			out = append(out, ev.GetDelta())
		}
		return out
	}
	eventually(t, "the streamed text", func() bool { return len(deltas()) == 2 })
	got := deltas()
	if got[0].Item != "a" || got[0].Text != "one two three" || got[1].Item != "b" || got[1].Text != "x" || got[1].Rev != got[0].Rev+1 {
		t.Fatalf("deltas %v", got)
	}
	view, err := s.View(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if view.Session.Rev != got[1].Rev {
		t.Errorf("view at rev %d, last delta at %d", view.Session.Rev, got[1].Rev)
	}

	// Text still gathering goes out before the next change, not after it.
	c.emit(driver.Delta{Item: "a", Text: "!"}, driver.Upsert{Item: text("c")})
	var order []string
	eventually(t, "the next item", func() bool {
		order = order[:0]
		for _, ev := range p.matching(func(ev *nodev1.Event) bool { return ev.GetDelta() != nil || ev.GetItems() != nil }) {
			switch {
			case ev.GetDelta() != nil:
				order = append(order, "delta "+ev.GetDelta().Text)
			default:
				order = append(order, "item "+ev.GetItems().Upsert[0].Id)
			}
		}
		return len(order) > 0 && order[len(order)-1] == "item c"
	})
	if len(order) < 2 || order[len(order)-2] != "delta !" {
		t.Errorf("events end %v", order)
	}
	view, err = s.View(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range view.Items {
		if it.Id == "a" && it.GetText().Text != "one two three!" {
			t.Errorf("item a %q", it.GetText().Text)
		}
	}
}
