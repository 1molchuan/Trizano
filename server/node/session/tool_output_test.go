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

func TestOpenCodeToolResults(t *testing.T) {
	st := openStore(t)
	data := &nodev1.Session{Name: "sessions/oc", Agent: "opencode", State: nodev1.SessionState_SESSION_STATE_IDLE}
	if err := st.PutSession("oc", data, ""); err != nil {
		t.Fatal(err)
	}
	message := func(id, text string, streaming bool) *nodev1.Item {
		return &nodev1.Item{Id: id, Turn: "t", Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: text, Streaming: streaming}}}
	}
	const echo = "[Tool result for read]: Read file a.go\n618: first\n619: sec"
	const continued = "ond\n620: third"
	const answer = "Review of [Tool result for read]:\n1: ordinary answer"
	if err := st.PutItems("oc", []*nodev1.Item{
		message("echo", echo, false),
		{Id: "thought", Turn: "t", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "thinking"}}},
		message("more", continued, false),
		message("answer", answer, false),
	}); err != nil {
		t.Fatal(err)
	}
	m, _ := startManager(t, st, &fakeDriver{catalog: testCatalog()})
	s, err := m.Get(data.Name)
	if err != nil {
		t.Fatal(err)
	}
	for _, turns := range []int{1, 0} {
		v, err := s.GetView(t.Context(), turns, true)
		if err != nil || len(v.Items) != 4 || v.Items[0].GetTool().GetOutput() != echo ||
			v.Items[2].GetTool().GetOutput() != continued || v.Items[3].GetText().GetText() != answer {
			t.Fatalf("turns %d: view = %v, err = %v", turns, v, err)
		}
	}
	if err := s.do(t.Context(), func() error {
		s.upsertFromDriver(message("live", "", true))
		s.delta("live", echo[:9])
		s.flushStreamed()
		s.delta("live", echo[9:])
		s.flushStreamed()
		if tool := s.items[s.index["live"]].GetTool(); tool.GetOutput() != echo || tool.GetStatus() != nodev1.ToolStatus_TOOL_STATUS_RUNNING {
			t.Errorf("streamed result: %v", tool)
		}
		s.upsertFromDriver(message("live", echo, false))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	stored, err := st.Items("oc")
	if err != nil || len(stored) != 5 || stored[0].GetText().GetText() != echo || stored[4].GetTool().GetStatus() != nodev1.ToolStatus_TOOL_STATUS_COMPLETED {
		t.Fatalf("stored = %v, err = %v", stored, err)
	}
}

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

	// (2) Final outputs are capped with head + marker + tail. big-stream stays
	// RUNNING so published/view/store all carry the capped output; big-upsert is
	// COMPLETED so view (non-brief) and item_details carry the capped output
	// while published and items store carry the brief form.
	wantHead := cutUTF8Prefix(full, toolOutputHeadBytes)
	wantTail := cutUTF8Suffix(full, toolOutputTailBytes)
	wantMarker := fmt.Sprintf("\n…（已省略 %d 字节）…\n", len(full)-len(wantHead)-len(wantTail))
	checkCapped := func(id, source, got string) {
		t.Helper()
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
	for source, got := range map[string]string{
		"published": lastPublished["big-stream"],
		"view":      viewedOut["big-stream"],
		"store":     storedOut["big-stream"],
	} {
		checkCapped("big-stream", source, got)
	}
	details, err := st.ItemDetails(s.id, []string{"big-upsert"})
	if err != nil || details["big-upsert"] == nil {
		t.Fatalf("big-upsert item_details = %v, err = %v", details, err)
	}
	checkCapped("big-upsert", "view", viewedOut["big-upsert"])
	checkCapped("big-upsert", "detail", details["big-upsert"].GetTool().Output)
	if len(storedOut["big-upsert"]) > briefToolOutputHeadBytes || len(lastPublished["big-upsert"]) > briefToolOutputHeadBytes {
		t.Errorf("big-upsert not abbreviated in store/published: store=%d published=%d", len(storedOut["big-upsert"]), len(lastPublished["big-upsert"]))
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

func makeUTF8Payload(size int, head, mid, tail string) string {
	var b strings.Builder
	b.Grow(size + len(mid) + len(tail))
	b.WriteString(head)
	chunk := "中文日志0123456789\n"
	half := (size - len(head) - len(mid) - len(tail)) / 2
	for b.Len()-len(head) < half {
		b.WriteString(chunk)
	}
	b.WriteString(mid)
	for b.Len()+len(tail) < size {
		b.WriteString(chunk)
	}
	b.WriteString(tail)
	return b.String()
}

func TestBriefToolOutput(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, p := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	out10K := makeUTF8Payload(10<<10, "START-开头\n", "\nMID-中间\n", "\nEND-结尾")
	out1K := strings.Repeat("short-line\n", 90)
	task10K := makeUTF8Payload(10<<10, "TASK-HEAD\n", "\nTASK-MID\n", "\nTASK-TAIL")

	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "sh-10k", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out10K,
		}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "sh-1k", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out1K,
		}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "task-10k", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Task", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: task10K,
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	published := map[string]*nodev1.ToolCall{}
	for _, ev := range p.matching(func(ev *nodev1.Event) bool { return ev.GetItems() != nil }) {
		for _, it := range ev.GetItems().Upsert {
			if tc := it.GetTool(); tc != nil {
				published[it.Id] = tc
			}
		}
	}
	storedItems, err := st.Items(s.id)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]*nodev1.ToolCall{}
	for _, it := range storedItems {
		if tc := it.GetTool(); tc != nil {
			stored[it.Id] = tc
		}
	}
	inMem := map[string]*nodev1.ToolCall{}
	if err := s.look(t.Context(), func() error {
		for _, it := range s.items {
			if tc := it.GetTool(); tc != nil {
				inMem[it.Id] = proto.Clone(tc).(*nodev1.ToolCall)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	wantHead := cutUTF8Prefix(out10K, briefToolOutputHeadBytes)
	wantTail := cutUTF8Suffix(out10K, briefToolOutputTailBytes)
	for source, byID := range map[string]map[string]*nodev1.ToolCall{"mem": inMem, "store": stored, "event": published} {
		sh := byID["sh-10k"]
		if sh.Output != wantHead || sh.OutputTail != wantTail || sh.OutputTotalBytes != int64(len(out10K)) {
			t.Errorf("%s[sh-10k]: bytes=%d head=%d tail=%d, want bytes=%d head=%d tail=%d",
				source, sh.OutputTotalBytes, len(sh.Output), len(sh.OutputTail), len(out10K), len(wantHead), len(wantTail))
		}
		if !utf8.ValidString(sh.Output) || !utf8.ValidString(sh.OutputTail) {
			t.Errorf("%s[sh-10k]: invalid UTF-8", source)
		}
		if small := byID["sh-1k"]; small.Output != out1K || small.OutputTotalBytes != 0 || small.OutputTail != "" {
			t.Errorf("%s[sh-1k] modified: bytes=%d tail=%q", source, small.OutputTotalBytes, small.OutputTail)
		}
		if task := byID["task-10k"]; task.Output != task10K || task.OutputTotalBytes != 0 || task.OutputTail != "" {
			t.Errorf("%s[task-10k] modified: bytes=%d tail=%q", source, task.OutputTotalBytes, task.OutputTail)
		}
	}

	got, err := s.ItemDetails(t.Context(), []string{"sh-10k"})
	if err != nil || len(got) != 1 || got[0].GetTool().Output != out10K || got[0].GetTool().OutputTotalBytes != 0 {
		t.Fatalf("ItemDetails(sh-10k) = %v, err = %v", got, err)
	}
}

func TestBriefToolDiff(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	var big strings.Builder
	big.WriteString("--- /dev/null\n+++ b/big.txt\n@@ -0,0 +1,401 @@\n")
	big.WriteString("++++ header line inside hunk\n")
	for i := range 400 {
		fmt.Fprintf(&big, "+line %04d: %s\n", i, strings.Repeat("x", 45))
	}
	bigDiff := big.String()
	if len(bigDiff) <= briefFileDiffBytes {
		t.Fatalf("bigDiff len = %d, want > %d", len(bigDiff), briefFileDiffBytes)
	}
	smallDiff := "--- a/small.go\n+++ b/small.go\n@@ -1,2 +1,3 @@\n keep\n-old\n+new1\n+new2\n"

	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "edit-1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Edit",
			Kind:   nodev1.ToolKind_TOOL_KIND_EDIT,
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{
				Changes: []*nodev1.FileChange{
					{Path: "big.txt", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD, UnifiedDiff: bigDiff},
					{Path: "small.go", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE, UnifiedDiff: smallDiff},
				},
			}},
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	briefView, err := s.GetView(t.Context(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	var edit *nodev1.ToolCall
	for _, it := range briefView.Items {
		if it.Id == "edit-1" {
			edit = it.GetTool()
		}
	}
	changes := edit.GetFileChanges().GetChanges()
	if len(changes) != 2 {
		t.Fatalf("changes = %d, want 2", len(changes))
	}
	if changes[0].UnifiedDiff != "" || changes[0].DiffBytes != int64(len(bigDiff)) || changes[0].Additions != 401 || changes[0].Deletions != 0 {
		t.Errorf("big change = %+v", changes[0])
	}
	if changes[1].UnifiedDiff != smallDiff || changes[1].DiffBytes != 0 || changes[1].Additions != 2 || changes[1].Deletions != 1 {
		t.Errorf("small change = %+v", changes[1])
	}

	details, err := s.ItemDetails(t.Context(), []string{"edit-1"})
	if err != nil || len(details) != 1 {
		t.Fatalf("ItemDetails = %v, err = %v", details, err)
	}
	fullChanges := details[0].GetTool().GetFileChanges().GetChanges()
	if fullChanges[0].UnifiedDiff != bigDiff || fullChanges[0].DiffBytes != 0 || fullChanges[0].Additions != 401 {
		t.Errorf("full big change diff_len=%d diff_bytes=%d adds=%d", len(fullChanges[0].UnifiedDiff), fullChanges[0].DiffBytes, fullChanges[0].Additions)
	}
	if fullChanges[1].UnifiedDiff != smallDiff || fullChanges[1].Additions != 2 || fullChanges[1].Deletions != 1 {
		t.Errorf("full small change = %+v", fullChanges[1])
	}
}

func TestBriefToolRunningToTerminal(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	chunk := strings.Repeat("stream-line\n", 150) // ~1.8 KiB
	full := chunk + chunk                         // ~3.6 KiB > 2 KiB

	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "run-1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING,
		}}}},
		driver.Delta{Item: "run-1", Text: chunk},
		driver.Delta{Item: "run-1", Text: chunk},
	)
	eventually(t, "streamed output visible", func() bool {
		v, err := s.GetView(t.Context(), 0, true)
		if err != nil {
			return false
		}
		for _, it := range v.Items {
			if it.Id == "run-1" {
				return it.GetTool().Output == full && it.GetTool().OutputTotalBytes == 0
			}
		}
		return false
	})

	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "run-1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: full,
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	briefView, err := s.GetView(t.Context(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	var got *nodev1.ToolCall
	for _, it := range briefView.Items {
		if it.Id == "run-1" {
			got = it.GetTool()
		}
	}
	if got.OutputTotalBytes != int64(len(full)) || got.Output != cutUTF8Prefix(full, briefToolOutputHeadBytes) || got.OutputTail != cutUTF8Suffix(full, briefToolOutputTailBytes) {
		t.Fatalf("after terminal: bytes=%d head=%d tail=%d", got.OutputTotalBytes, len(got.Output), len(got.OutputTail))
	}
	fullItems, err := s.ItemDetails(t.Context(), []string{"run-1"})
	if err != nil || len(fullItems) != 1 || fullItems[0].GetTool().Output != full {
		t.Fatalf("ItemDetails = %v, err = %v", fullItems, err)
	}
}

func TestViewBriefToolsFlag(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	out := makeUTF8Payload(6<<10, "H-", "-M-", "-T")
	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "t1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out,
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	findTool := func(items []*nodev1.Item) *nodev1.ToolCall {
		for _, it := range items {
			if it.Id == "t1" {
				return it.GetTool()
			}
		}
		t.Fatal("t1 missing")
		return nil
	}

	fullView, err := s.GetView(t.Context(), 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if tc := findTool(fullView.Items); tc.Output != out || tc.OutputTotalBytes != 0 {
		t.Errorf("full View: len=%d bytes=%d", len(tc.Output), tc.OutputTotalBytes)
	}
	briefView, err := s.GetView(t.Context(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if tc := findTool(briefView.Items); tc.OutputTotalBytes != int64(len(out)) || tc.Output == out {
		t.Errorf("brief View: len=%d bytes=%d", len(tc.Output), tc.OutputTotalBytes)
	}
}

func TestLegacyItemLazySplitOnWake(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{})
	m.Close()

	out := makeUTF8Payload(8<<10, "LEGACY-H\n", "\nLEGACY-M\n", "\nLEGACY-T")
	legacy := &nodev1.Item{
		Id:   "legacy-1",
		Turn: "turn-1",
		Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out,
		}},
	}
	if err := st.PutItems(s.id, []*nodev1.Item{legacy}); err != nil {
		t.Fatal(err)
	}

	m2, _ := startManager(t, st, d)
	s2, err := m2.Get(s.data.Name)
	if err != nil {
		t.Fatal(err)
	}
	// Wake via brief view.
	v, err := s2.GetView(t.Context(), 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Items) != 1 || v.Items[0].GetTool().OutputTotalBytes != int64(len(out)) {
		t.Fatalf("woken brief view = %+v", v.Items)
	}
	// Memory holds brief form.
	if err := s2.look(t.Context(), func() error {
		if len(s2.items) != 1 || s2.items[0].GetTool().OutputTotalBytes != int64(len(out)) {
			t.Errorf("in-memory item not brief: %+v", s2.items)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// GetItemDetails retrieves full output.
	got, err := s2.ItemDetails(t.Context(), []string{"legacy-1"})
	if err != nil || len(got) != 1 || got[0].GetTool().Output != out {
		t.Fatalf("ItemDetails = %v, err = %v", got, err)
	}
	// Both tables are now split on disk.
	storedItems, err := st.Items(s.id)
	if err != nil || len(storedItems) != 1 || storedItems[0].GetTool().OutputTotalBytes != int64(len(out)) {
		t.Fatalf("items table not split: %v, err=%v", storedItems, err)
	}
	storedDetails, err := st.ItemDetails(s.id, []string{"legacy-1"})
	if err != nil || storedDetails["legacy-1"].GetTool().Output != out {
		t.Fatalf("item_details table missing full row: %v, err=%v", storedDetails, err)
	}
}

func TestBriefToolForkAndRewind(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	out1 := makeUTF8Payload(6<<10, "T1-H-", "-T1-M-", "-T1-T")
	out2 := makeUTF8Payload(6<<10, "T2-H-", "-T2-M-", "-T2-T")
	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "tool-1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out1,
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	if err := s.Send(t.Context(), "long", nil); err != nil {
		t.Fatal(err)
	}
	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "tool-2", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED, Output: out2,
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	forkedData, err := m.Fork(t.Context(), &nodev1.ForkSessionRequest{Session: s.data.Name})
	if err != nil {
		t.Fatal(err)
	}
	forked, err := m.Get(forkedData.Name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := forked.ItemDetails(t.Context(), []string{"tool-1", "tool-2"})
	if err != nil || len(got) != 2 || got[0].GetTool().Output != out1 || got[1].GetTool().Output != out2 {
		t.Fatalf("forked ItemDetails = %v, err = %v", got, err)
	}

	if _, _, err := s.Rewind(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	details, err := st.ItemDetails(s.id, []string{"tool-1", "tool-2"})
	if err != nil {
		t.Fatal(err)
	}
	if details["tool-1"] == nil || details["tool-2"] != nil {
		t.Fatalf("after rewind item_details = %v, want tool-1 kept and tool-2 removed", details)
	}
}

func TestSearchItems(t *testing.T) {
	st := openStore(t)
	d := &fakeDriver{catalog: testCatalog()}
	m, _ := startManager(t, st, d)
	s, _ := create(t, m, &nodev1.CreateSessionRequest{Text: "long"})
	c := d.conn(0)

	// Turn 1: earlier turn with abbreviated 10 KiB tool output whose needle sits strictly in the omitted middle.
	out10K := makeUTF8Payload(10<<10, "HEAD-", "-NeedleInMiddle-", "-TAIL")
	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "tool-early", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Bash",
			Kind:   nodev1.ToolKind_TOOL_KIND_SHELL,
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Output: out10K,
			Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "grep UniqueCmdFlag ."}},
		}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)

	// Turn 2: top-level reasoning and subagent reasoning.
	if err := s.Send(t.Context(), "long", nil); err != nil {
		t.Fatal(err)
	}
	c.emit(
		driver.Upsert{Item: &nodev1.Item{Id: "reason-top", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "TopThoughtAlpha"}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "sub-task", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Task", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
		}}}},
		driver.Upsert{Item: &nodev1.Item{Id: "reason-sub", ParentToolId: "sub-task", Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "SubTopThoughtAlpha"}}}},
		driver.TurnEnded{},
	)
	waitState(t, s, nodev1.SessionState_SESSION_STATE_IDLE)
	m.Close()

	// Re-open manager so session is asleep; SearchItems must not wake it.
	m2, _ := startManager(t, st, d)
	s2, err := m2.Get(s.data.Name)
	if err != nil {
		t.Fatal(err)
	}

	// Omitted middle of earlier turn's abbreviated tool output, case-insensitive.
	ids, err := s2.SearchItems(t.Context(), "needleinmiddle", false)
	if err != nil || len(ids) != 1 || ids[0] != "tool-early" {
		t.Fatalf("search middle = %v, err = %v", ids, err)
	}
	// Shell command match, case-insensitive.
	ids, err = s2.SearchItems(t.Context(), "uniquecmdflag", false)
	if err != nil || len(ids) != 1 || ids[0] != "tool-early" {
		t.Fatalf("search shell.command = %v, err = %v", ids, err)
	}
	// reasoning=false skips top-level reasoning, keeps subagent reasoning.
	ids, err = s2.SearchItems(t.Context(), "topthoughtalpha", false)
	if err != nil || len(ids) != 1 || ids[0] != "reason-sub" {
		t.Fatalf("search reasoning=false = %v, err = %v", ids, err)
	}
	// reasoning=true returns both in timeline order.
	ids, err = s2.SearchItems(t.Context(), "topthoughtalpha", true)
	if err != nil || len(ids) != 2 || ids[0] != "reason-top" || ids[1] != "reason-sub" {
		t.Fatalf("search reasoning=true = %v, err = %v", ids, err)
	}
	// Session remained asleep throughout SearchItems.
	if err := s2.look(t.Context(), func() error {
		if s2.index != nil {
			t.Errorf("SearchItems woke sleeping session")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
