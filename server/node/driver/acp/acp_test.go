package acp

import (
	"bufio"
	"os"
	"reflect"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

func TestTurn(t *testing.T) {
	f, err := os.Open("testdata/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := newConn(nil, nil, driver.Spec{})
	planID := "plan-x"
	c.planID.Store(&planID)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		if err := c.peer.Dispatch(scanner.Bytes(), c); err != nil {
			t.Fatal(err)
		}
	}
	c.endStream()
	close(c.events)

	var items []*nodev1.Item
	byID := map[string]*nodev1.Item{}
	var deltas []string
	var catalogs []driver.Catalog
	var selections []driver.Selection
	var contexts []driver.Context
	for ev := range c.events {
		switch ev := ev.(type) {
		case driver.Upsert:
			if _, seen := byID[ev.Item.Id]; !seen {
				items = append(items, ev.Item)
			}
			byID[ev.Item.Id] = ev.Item
		case driver.Delta:
			deltas = append(deltas, ev.Text)
		case driver.Catalog:
			catalogs = append(catalogs, ev)
		case driver.Selection:
			selections = append(selections, ev)
		case driver.Context:
			contexts = append(contexts, ev)
		}
	}
	final := func(i int) *nodev1.Item { return byID[items[i].Id] }

	if len(items) != 7 {
		t.Fatalf("got %d items: %v", len(items), items)
	}
	if r := final(0).GetReasoning(); r.Text != "Need to list files." || r.Streaming {
		t.Errorf("thought %v", r)
	}
	if m := final(1).GetText(); m.Text != "Listing." || m.Streaming {
		t.Errorf("message %v", m)
	}
	shell := final(2).GetTool()
	if shell.Kind != nodev1.ToolKind_TOOL_KIND_SHELL || shell.GetShell().Command != "ls -la" || shell.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || shell.Output != "file.txt" {
		t.Errorf("shell %v", shell)
	}
	prompt := final(3).GetPrompt()
	if final(3).Id != "perm-7" || prompt.ToolItem != "call_1" || len(prompt.Options) != 3 || prompt.Options[2].Kind != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY {
		t.Errorf("prompt %v", final(3))
	}
	edit := final(4).GetTool().GetFileChanges().GetChanges()
	if len(edit) != 1 || edit[0].Path != "a.txt" || edit[0].UnifiedDiff == "" {
		t.Errorf("edit %v", final(4))
	}
	if todos := final(5).GetTodos().GetTodos(); final(5).Id != "plan-x" || len(todos) != 2 || todos[1].State != nodev1.TodoState_TODO_STATE_IN_PROGRESS {
		t.Errorf("plan %v", final(5))
	}
	if m := final(6).GetText(); m.Text != "Done." || m.Streaming {
		t.Errorf("second message %v", m)
	}
	if len(deltas) != 5 {
		t.Errorf("deltas %v", deltas)
	}
	if len(selections) != 2 || selections[0].Mode != "plan" || selections[1].Model != "b" {
		t.Errorf("selections %+v", selections)
	}
	if len(catalogs) != 1 || len(catalogs[0].Models) != 2 || catalogs[0].Modes != nil {
		t.Errorf("catalogs %+v", catalogs)
	}
	if len(contexts) != 1 || !reflect.DeepEqual(contexts[0], driver.Context{UsedTokens: 5300, WindowTokens: 1048576}) || c.cost != 0.25 {
		t.Errorf("contexts %+v, cost %v", contexts, c.cost)
	}
}

// The commands count even while session/load replays the conversation.
func TestCommandsUpdate(t *testing.T) {
	c := newConn(nil, nil, driver.Spec{})
	c.loading.Store(true)
	for _, line := range []string{
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"old"}}}}`,
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"available_commands_update","availableCommands":[{"name":"web","description":"Search the web","input":{"hint":"<query>"}},{"name":"init","description":"Write AGENTS.md","input":null}]}}}`,
	} {
		if err := c.peer.Dispatch([]byte(line), c); err != nil {
			t.Fatal(err)
		}
	}
	close(c.events)
	var events []driver.Event
	for ev := range c.events {
		events = append(events, ev)
	}
	want := []*nodev1.SlashCommand{{Name: "web", Description: "Search the web", ArgumentHint: "<query>"}, {Name: "init", Description: "Write AGENTS.md"}}
	if len(events) != 1 {
		t.Fatalf("events %v", events)
	}
	if got := events[0].(driver.Commands).List; !slices.EqualFunc(got, want, func(a, b *nodev1.SlashCommand) bool { return proto.Equal(a, b) }) {
		t.Errorf("commands %v", got)
	}
}
