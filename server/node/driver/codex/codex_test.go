package codex

import (
	"bufio"
	"os"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

func TestTurn(t *testing.T) {
	f, err := os.Open("testdata/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := newConn(nil, nil, driver.Spec{Mode: "default"})
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if err := c.handle(scanner.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	close(c.events)
	var events []driver.Event
	for ev := range c.events {
		events = append(events, ev)
	}

	want := []string{"upsert r1", "delta r1", "upsert r1", "upsert c1", "upsert approval-0", "delta c1", "upsert c1", "upsert m1", "delta m1", "upsert m1", "end", "end"}
	if len(events) != len(want) {
		t.Fatalf("got %d events %#v", len(events), events)
	}
	for i, ev := range events {
		var got string
		switch ev := ev.(type) {
		case driver.Upsert:
			got = "upsert " + ev.Item.Id
		case driver.Delta:
			got = "delta " + ev.Item
		case driver.TurnEnded:
			got = "end"
		}
		if got != want[i] {
			t.Fatalf("event %d is %q, want %q", i, got, want[i])
		}
	}

	prompt := events[4].(driver.Upsert).Item.GetPrompt()
	if prompt.ToolItem != "c1" || prompt.State != nodev1.PromptState_PROMPT_STATE_PENDING || len(prompt.Options) != 3 {
		t.Fatalf("prompt %v", prompt)
	}
	shell := events[6].(driver.Upsert).Item.GetTool()
	if shell.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || shell.GetShell().GetExitCode() != 0 || shell.Output != "file.txt\n" {
		t.Fatalf("shell %v", shell)
	}
	if c.turnID != "turn_1" {
		t.Fatalf("turn id %q", c.turnID)
	}
	if err := events[10].(driver.TurnEnded).Err; err != nil {
		t.Fatalf("completed turn ended with %v", err)
	}
	if err := events[11].(driver.TurnEnded).Err; err == nil || err.Error() != "usage limit reached" {
		t.Fatalf("failed turn ended with %v", err)
	}
}
