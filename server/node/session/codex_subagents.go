package session

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// readCodexSubagents recovers cards omitted by nodes predating multi-agent
// v2. Only the parent's own rollout is needed, including for final answers.
// A function call alone is not evidence that Codex actually started an agent.
func readCodexSubagents(thread string) []*nodev1.Item {
	if thread == "" || strings.ContainsAny(thread, `/\*?[]`) {
		return nil
	}
	root := os.Getenv("CODEX_HOME")
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil
		}
		root = filepath.Join(home, ".codex")
	}
	paths, err := filepath.Glob(filepath.Join(root, "sessions", "*", "*", "*", "rollout-*-"+thread+".jsonl"))
	if err != nil || len(paths) != 1 {
		return nil
	}
	return codexRolloutCards(paths[0], thread)
}

func codexRolloutCards(path, thread string) []*nodev1.Item {
	var cards []*nodev1.Item
	prompts := map[string]string{}
	byThread := map[string]*nodev1.ToolCall{}
	byPath := map[string]*nodev1.ToolCall{}
	err := scanCompleteLines(path, every(func(line []byte) {
		if !bytes.Contains(line, []byte("SubAgentActivity")) && !bytes.Contains(line, []byte("spawn_agent")) && !bytes.Contains(line, []byte("FINAL_ANSWER")) {
			return
		}
		var record struct {
			Timestamp time.Time
			Type      string
			Payload   struct {
				Type, Name, Arguments, Author string
				CallID                        string `json:"call_id"`
				ThreadID                      string `json:"thread_id"`
				Content                       []struct{ Text string }
				Item                          struct {
					Type, ID, Kind, Model string
					AgentThreadID         string `json:"agent_thread_id"`
					AgentPath             string `json:"agent_path"`
				}
			}
		}
		if json.Unmarshal(line, &record) != nil {
			return
		}
		p := record.Payload
		switch record.Type {
		case "response_item":
			switch p.Type {
			case "function_call":
				var args struct{ Message string }
				if p.Name == "spawn_agent" && json.Unmarshal([]byte(p.Arguments), &args) == nil {
					prompts[p.CallID] = capToolOutput(args.Message)
				}
			case "agent_message":
				// Codex delivers the child's final answer to the parent in
				// an envelope, alongside ordinary progress messages.
				if call := byPath[p.Author]; call != nil && p.Author != "" && len(p.Content) > 0 {
					header, body, ok := strings.Cut(p.Content[0].Text, "\nPayload:\n")
					if ok && strings.HasPrefix(header, "Message Type: FINAL_ANSWER\n") {
						call.Output = capToolOutput(body)
					}
				}
			}
		case "event_msg":
			it := p.Item
			id := it.AgentThreadID
			if p.ThreadID != thread || p.Type != "item_completed" || it.Type != "SubAgentActivity" || id == "" || id == thread {
				return
			}
			call := byThread[id]
			switch it.Kind {
			case "started":
				if call != nil || it.ID == "" || record.Timestamp.IsZero() {
					return
				}
				title := it.AgentPath[strings.LastIndexByte(it.AgentPath, '/')+1:]
				call = &nodev1.ToolCall{
					Name: "subAgentActivity", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Title: cmp.Or(title, id),
					Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{
						SubagentId: id, SubagentType: "spawnAgent", Model: it.Model, Prompt: prompts[it.ID], Background: true,
					}},
				}
				byThread[id], byPath[it.AgentPath] = call, call
				cards = append(cards, &nodev1.Item{
					Id: it.ID, CreateTime: timestamppb.New(record.Timestamp),
					Body: &nodev1.Item_Tool{Tool: call},
				})
			case "completed":
				if call != nil {
					call.Status = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
				}
			case "interrupted":
				if call != nil {
					call.Status = nodev1.ToolStatus_TOOL_STATUS_CANCELED
				}
			}
		}
	}))
	if err != nil {
		return nil
	}
	// A partial rollout cannot tell us whether a missing task is still live.
	return slices.DeleteFunc(cards, func(it *nodev1.Item) bool {
		return it.GetTool().Status == nodev1.ToolStatus_TOOL_STATUS_UNSPECIFIED
	})
}

// mergeCodexSubagents augments the returned copy only. Match the time window
// of a visible, closed turn so a tail view or a rewind cannot resurrect
// omitted turns. Native imports already have an ordinary spawn_agent row.
func mergeCodexSubagents(items, cards []*nodev1.Item) []*nodev1.Item {
	if len(cards) == 0 {
		return items
	}
	stored := make(map[string]*nodev1.Item, len(items))
	closed := map[string]bool{}
	for _, it := range items {
		stored[it.Id] = it
		if it.GetTurnEnd() != nil {
			closed[it.Turn] = true
		}
	}
	out := make([]*nodev1.Item, 0, len(items)+len(cards))
	var previous *nodev1.Item
	for _, it := range items {
		if it.ParentToolId != "" || it.CreateTime == nil {
			out = append(out, it)
			continue
		}
		for len(cards) > 0 && !cards[0].CreateTime.AsTime().After(it.CreateTime.AsTime()) {
			card := cards[0]
			cards = cards[1:]
			if stored[card.Id] != nil {
				continue
			}
			if old := stored["imp-tool-"+card.Id]; old != nil && old.GetTool().GetName() == "spawn_agent" {
				old.Body = proto.Clone(card).(*nodev1.Item).Body
				continue
			}
			if previous == nil || previous.Turn != it.Turn || !closed[it.Turn] {
				continue
			}
			recovered := proto.Clone(card).(*nodev1.Item)
			recovered.Turn = it.Turn
			out = append(out, recovered)
		}
		previous = it
		out = append(out, it)
	}
	return out
}
