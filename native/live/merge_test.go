package live

import (
	"maps"
	"slices"
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// item makes an item created at second at.
func item(id string, at int64, body any) *nodev1.Item {
	it := &nodev1.Item{Id: id, CreateTime: &timestamppb.Timestamp{Seconds: at}}
	switch b := body.(type) {
	case *nodev1.UserMessage:
		it.Body = &nodev1.Item_User{User: b}
	case *nodev1.AssistantText:
		it.Body = &nodev1.Item_Text{Text: b}
	case *nodev1.Reasoning:
		it.Body = &nodev1.Item_Reasoning{Reasoning: b}
	case *nodev1.ToolCall:
		it.Body = &nodev1.Item_Tool{Tool: b}
	}
	return it
}

func TestMerge(t *testing.T) {
	held := func() []*nodev1.Item {
		return []*nodev1.Item{
			item("u1", 1, &nodev1.UserMessage{Text: "hi"}),
			item("r1", 2, &nodev1.Reasoning{Text: "Thin"}),
			item("k1", 3, &nodev1.ToolCall{Output: "ou"}),
			item("a1", 4, &nodev1.AssistantText{Text: "Hel"}),
		}
	}
	items := func(rev uint64, remove []string, upsert ...*nodev1.Item) *nodev1.ItemsChanged {
		return &nodev1.ItemsChanged{Rev: rev, Remove: remove, Upsert: upsert}
	}
	delta := func(id, text string) *nodev1.ItemDelta { return &nodev1.ItemDelta{Rev: 6, Item: id, Text: text} }
	for _, tc := range []struct {
		name    string
		earlier int
		items   *nodev1.ItemsChanged
		delta   *nodev1.ItemDelta
		want    order
		ids     []string
		// texts are the streamed texts of the items that changed.
		texts map[string]string
	}{
		{name: "same rev", items: items(5, nil, item("n1", 5, &nodev1.UserMessage{})), want: stale},
		{name: "older rev", items: items(4, []string{"u1"}), want: stale},
		{name: "skipped rev", items: items(7, nil, item("n1", 5, &nodev1.UserMessage{})), want: gap},
		{
			name:  "upsert replaces and appends",
			items: items(6, nil, item("a1", 4, &nodev1.AssistantText{Text: "Hello!"}), item("n1", 5, &nodev1.UserMessage{})),
			want:  next, ids: []string{"u1", "r1", "k1", "a1", "n1"}, texts: map[string]string{"a1": "Hello!"},
		},
		{name: "remove", items: items(6, []string{"r1", "k1"}), want: next, ids: []string{"u1", "a1"}},
		{name: "remove on a truncated timeline", earlier: 3, items: items(6, []string{"r1"}), want: gap},
		{
			name: "earlier turn on a truncated timeline", earlier: 3,
			items: items(6, nil, item("e1", 0, &nodev1.UserMessage{}), item("n1", 5, &nodev1.UserMessage{})),
			want:  next, ids: []string{"u1", "r1", "k1", "a1", "n1"},
		},
		{name: "delta to text", delta: delta("a1", "lo"), want: next, ids: []string{"u1", "r1", "k1", "a1"}, texts: map[string]string{"a1": "Hello"}},
		{name: "delta to reasoning", delta: delta("r1", "king"), want: next, ids: []string{"u1", "r1", "k1", "a1"}, texts: map[string]string{"r1": "Thinking"}},
		{name: "delta to tool output", delta: delta("k1", "t"), want: next, ids: []string{"u1", "r1", "k1", "a1"}, texts: map[string]string{"k1": "out"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := reconcile(nil, held())
			texts := map[string]string{}
			for _, it := range before {
				texts[it.ID] = it.Text.Peek()
			}
			maps.Copy(texts, tc.texts)
			got, o := before, order(0)
			if tc.delta != nil {
				o = applyDelta(5, before, tc.delta)
			} else {
				got, o = applyItems(5, tc.earlier, before, tc.items)
			}
			if o != tc.want {
				t.Fatalf("order %d, want %d", o, tc.want)
			}
			if o != next {
				return
			}
			var ids []string
			for _, it := range got {
				ids = append(ids, it.ID)
				if i := slices.IndexFunc(before, func(b *state.Item) bool { return b.ID == it.ID }); i >= 0 && before[i] != it {
					t.Errorf("%s is a new item", it.ID)
				}
				if it.Text.Peek() != texts[it.ID] {
					t.Errorf("%s text %q, want %q", it.ID, it.Text.Peek(), texts[it.ID])
				}
			}
			if !slices.Equal(ids, tc.ids) {
				t.Errorf("ids %v, want %v", ids, tc.ids)
			}
		})
	}
}
