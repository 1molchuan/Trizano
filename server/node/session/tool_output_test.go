package session

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func TestToolOutputCap(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, p := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	toolItem := func(id, out string, status nodev1.ToolStatus) *nodev1.Item {
		return &nodev1.Item{Id: id, Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "commandExecution", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: status, Output: out,
		}}}
	}

	// Build a ~2 MiB UTF-8 payload with distinct head/tail markers and multi-byte
	// runes crossing the 32 KiB head and 224 KiB tail cut boundaries.
	const headMark = "HEAD-START-中文开头\n"
	const tailMark = "\nTAIL-END-中文结尾"
	const chunkSize = 64 << 10
	line := "日志输出-0123456789abcdef\n"
	var b strings.Builder
	b.Grow(2 << 20)
	b.WriteString(headMark)
	for b.Len()+len(tailMark) < 2<<20 {
		b.WriteString(line)
	}
	b.WriteString(tailMark)
	full := b.String()

	deltasFor := func(itemID string) []*nodev1.ItemDelta {
		var out []*nodev1.ItemDelta
		for _, ev := range p.matching(func(ev *nodev1.Event) bool {
			return ev.GetDelta().GetItem() == itemID
		}) {
			out = append(out, ev.GetDelta())
		}
		return out
	}

	c.emit(
		driver.Upsert{Item: toolItem("big-stream", "", nodev1.ToolStatus_TOOL_STATUS_RUNNING)},
		driver.Upsert{Item: toolItem("big-upsert", "", nodev1.ToolStatus_TOOL_STATUS_RUNNING)},
		driver.Upsert{Item: toolItem("small", "", nodev1.ToolStatus_TOOL_STATUS_RUNNING)},
		driver.Delta{Item: "big-stream", Text: full[:chunkSize]},
	)
	eventually(t, "initial under-cap delta", func() bool { return len(deltasFor("big-stream")) == 1 })

	// Cross maxToolOutputBytes and flush a delta on "small" as a barrier.
	crossEnd := 5 * chunkSize
	c.emit(
		driver.Delta{Item: "big-stream", Text: full[chunkSize:crossEnd]},
		driver.Delta{Item: "small", Text: "short output "},
	)
	eventually(t, "small delta #1", func() bool { return len(deltasFor("small")) == 1 })
	deltasAtCross := len(deltasFor("big-stream"))

	// Stream the rest of the 2 MiB payload in chunks, then flush another "small" delta.
	var rest []driver.Event
	for off := crossEnd; off < len(full); off += chunkSize {
		end := min(off+chunkSize, len(full))
		rest = append(rest, driver.Delta{Item: "big-stream", Text: full[off:end]})
	}
	rest = append(rest,
		driver.Delta{Item: "big-upsert", Text: full[:crossEnd]},
		driver.Upsert{Item: toolItem("big-upsert", full, nodev1.ToolStatus_TOOL_STATUS_COMPLETED)},
		driver.Delta{Item: "small", Text: "正常输出\n"},
	)
	c.emit(rest...)
	eventually(t, "small delta #2", func() bool { return len(deltasFor("small")) == 2 })

	// (1) No ItemDelta is published for "big-stream" after exceeding the cap.
	bigDeltas := deltasFor("big-stream")
	if len(bigDeltas) != deltasAtCross {
		t.Fatalf("big-stream emitted %d deltas after cap (had %d at cross)", len(bigDeltas)-deltasAtCross, deltasAtCross)
	}

	c.emit(driver.TurnEnded{})
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	// Collect last published upsert for each tool item.
	lastPublished := map[string]string{}
	for _, ev := range p.matching(func(ev *nodev1.Event) bool { return ev.GetItems() != nil }) {
		for _, it := range ev.GetItems().Upsert {
			if tool := it.GetTool(); tool != nil {
				lastPublished[it.Id] = tool.Output
			}
		}
	}

	view, err := s.View(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := st.Items(s.id)
	if err != nil {
		t.Fatal(err)
	}
	byID := func(items []*nodev1.Item) map[string]string {
		m := make(map[string]string, len(items))
		for _, it := range items {
			if tool := it.GetTool(); tool != nil {
				m[it.Id] = tool.Output
			}
		}
		return m
	}
	viewedOut := byID(view.Items)
	storedOut := byID(stored)

	// (2) Final stored, viewed, and published outputs are capped with head + marker + tail.
	wantHead := cutUTF8Prefix(full, toolOutputHeadBytes)
	wantTail := cutUTF8Suffix(full, toolOutputTailBytes)
	wantMarker := fmt.Sprintf("\n…（已省略 %d 字节）…\n", len(full)-len(wantHead)-len(wantTail))
	for _, id := range []string{"big-stream", "big-upsert"} {
		for source, got := range map[string]string{
			"published": lastPublished[id],
			"view":      viewedOut[id],
			"store":     storedOut[id],
		} {
			if !utf8.ValidString(got) {
				t.Errorf("%s (%s): invalid UTF-8", id, source)
			}
			if len(got) > maxToolOutputBytes+len(wantMarker) {
				t.Errorf("%s (%s): len = %d, exceeds cap+marker (%d)", id, source, len(got), maxToolOutputBytes+len(wantMarker))
			}
			if !strings.HasPrefix(got, wantHead) {
				t.Errorf("%s (%s): head mismatch", id, source)
			}
			if !strings.HasSuffix(got, wantTail) {
				t.Errorf("%s (%s): tail mismatch", id, source)
			}
			if !strings.Contains(got, wantMarker) {
				t.Errorf("%s (%s): missing omission marker %q", id, source, wantMarker)
			}
		}
	}

	// (3) Under-cap output is preserved verbatim.
	const wantSmall = "short output 正常输出\n"
	if viewedOut["small"] != wantSmall || storedOut["small"] != wantSmall {
		t.Errorf("small output view=%q store=%q, want %q", viewedOut["small"], storedOut["small"], wantSmall)
	}
}

func TestToolInputStrip(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, p := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	makeInput := func(kv map[string]any) *structpb.Struct {
		st, err := structpb.NewStruct(kv)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	keptInput := makeInput(map[string]any{"file_path": "missing.go", "old_string": "a", "new_string": "b"})

	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "edit-changes", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Edit",
			Kind:   nodev1.ToolKind_TOOL_KIND_EDIT,
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Input:  makeInput(map[string]any{"file_path": "a.go", "content": "big payload"}),
			Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{
				Changes: []*nodev1.FileChange{{Path: "a.go", UnifiedDiff: "+x\n"}},
			}},
		}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "shell-cmd", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Bash",
			Kind:   nodev1.ToolKind_TOOL_KIND_SHELL,
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Input:  makeInput(map[string]any{"command": "go test ./..."}),
			Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "go test ./..."}},
		}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "input-only", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Edit",
			Kind:   nodev1.ToolKind_TOOL_KIND_EDIT,
			Status: nodev1.ToolStatus_TOOL_STATUS_FAILED,
			Input:  proto.Clone(keptInput).(*structpb.Struct),
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	published := map[string]*nodev1.ToolCall{}
	for _, ev := range p.matching(func(ev *nodev1.Event) bool { return ev.GetItems() != nil }) {
		for _, it := range ev.GetItems().Upsert {
			if tool := it.GetTool(); tool != nil {
				published[it.Id] = tool
			}
		}
	}
	storedItems, err := st.Items(s.id)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]*nodev1.ToolCall{}
	for _, it := range storedItems {
		if tool := it.GetTool(); tool != nil {
			stored[it.Id] = tool
		}
	}

	for source, byID := range map[string]map[string]*nodev1.ToolCall{"published": published, "store": stored} {
		for _, id := range []string{"edit-changes", "shell-cmd"} {
			tool := byID[id]
			if tool == nil {
				t.Fatalf("%s[%s] missing", source, id)
			}
			if tool.Input != nil {
				t.Errorf("%s[%s].Input = %v, want nil", source, id, tool.Input)
			}
		}
		kept := byID["input-only"]
		if kept == nil {
			t.Fatalf("%s[input-only] missing", source)
		}
		if !proto.Equal(kept.Input, keptInput) {
			t.Errorf("%s[input-only].Input = %v, want %v", source, kept.Input, keptInput)
		}
	}
}
