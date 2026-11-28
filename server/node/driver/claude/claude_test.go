package claude

import (
	"bufio"
	"os"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

// replay feeds a recorded stdout through the conn and returns what it emitted.
func replay(t *testing.T, path string) []driver.Event {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := newConn(nil)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if err := c.handle(scanner.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	close(c.events)
	var out []driver.Event
	for ev := range c.events {
		out = append(out, ev)
	}
	return out
}

func TestTurn(t *testing.T) {
	events := replay(t, "testdata/turn.jsonl")
	var i int
	next := func() driver.Event {
		t.Helper()
		if i == len(events) {
			t.Fatal("ran out of events")
		}
		i++
		return events[i-1]
	}
	upsert := func() *nodev1.Item {
		t.Helper()
		ev, ok := next().(driver.Upsert)
		if !ok {
			t.Fatalf("event %d is %T, want Upsert", i-1, events[i-1])
		}
		return ev.Item
	}
	delta := func(item, text string) {
		t.Helper()
		ev, ok := next().(driver.Delta)
		if !ok || ev.Item != item || ev.Text != text {
			t.Fatalf("event %d is %#v, want Delta{%s %q}", i-1, events[i-1], item, text)
		}
	}

	if h, ok := next().(driver.Handle); !ok || h.Value != "sess-1" {
		t.Fatalf("first event %#v", events[0])
	}

	if it := upsert(); it.Id != "msg_1-0" || !it.GetReasoning().Streaming {
		t.Fatalf("reasoning placeholder %v", it)
	}
	delta("msg_1-0", "List the ")
	delta("msg_1-0", "files.")
	if it := upsert(); it.Id != "msg_1-0" || it.GetReasoning().Text != "List the files." || it.GetReasoning().Streaming {
		t.Fatalf("final reasoning %v", it)
	}

	if it := upsert(); it.Id != "msg_1-1" || !it.GetText().Streaming {
		t.Fatalf("text placeholder %v", it)
	}
	delta("msg_1-1", "Listing.")
	if it := upsert(); it.Id != "msg_1-1" || it.GetText().Text != "Listing." {
		t.Fatalf("final text %v", it)
	}

	tool := upsert().GetTool()
	if tool.Kind != nodev1.ToolKind_TOOL_KIND_SHELL || tool.Title != "ls" || tool.Status != nodev1.ToolStatus_TOOL_STATUS_RUNNING {
		t.Fatalf("tool %v", tool)
	}

	promptItem := upsert()
	prompt := promptItem.GetPrompt()
	if promptItem.Id != "perm-req_1" || prompt.ToolItem != "toolu_1" || prompt.State != nodev1.PromptState_PROMPT_STATE_PENDING {
		t.Fatalf("prompt %v", promptItem)
	}
	var optionIDs []string
	for _, o := range prompt.Options {
		optionIDs = append(optionIDs, o.Id)
	}
	if len(optionIDs) != 3 || optionIDs[1] != optionAllowAlways {
		t.Fatalf("options %v", optionIDs)
	}

	done := upsert().GetTool()
	if done.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || done.Output != "file.txt" {
		t.Fatalf("tool result %v", done)
	}

	if ev, ok := next().(driver.TurnEnded); !ok || ev.Err != nil {
		t.Fatalf("turn end %#v", events[i-1])
	}

	if it := upsert(); it.GetText().Text != "Not logged in · Please run /login" {
		t.Fatalf("api error text %v", it)
	}
	if ev, ok := next().(driver.TurnEnded); !ok || ev.Err == nil || ev.Err.Error() != "Not logged in · Please run /login" {
		t.Fatalf("failed turn end %#v", events[i-1])
	}
	if i != len(events) {
		t.Fatalf("%d unexpected trailing events: %#v", len(events)-i, events[i:])
	}
}
