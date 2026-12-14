package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestCodexSubagentsInOldViews(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout.jsonl")
	const rollout = `{"type":"session_meta","payload":{"id":"parent","cwd":"/work"}}
{"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"spawn","arguments":"{\"message\":\"Review the changes\"}"}}
{"timestamp":"2026-12-13T01:00:01Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"spawn","kind":"started","agent_thread_id":"child","agent_path":"/root/audit","model":"test-model"}}}
{"timestamp":"2026-12-13T01:00:01Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"spawn","kind":"started","agent_thread_id":"child","agent_path":"/root/audit"}}}
{"type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"done","kind":"completed","agent_thread_id":"child"}}}
{"type":"response_item","payload":{"type":"agent_message","author":"/root/audit","content":[{"type":"input_text","text":"Message Type: FINAL_ANSWER\nTask name: /root\nSender: /root/audit\nPayload:\nReviewed"}]}}
{"timestamp":"2026-12-13T01:00:04Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"second","kind":"started","agent_thread_id":"other","agent_path":"/root/second"}}}
{"type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"stop","kind":"interrupted","agent_thread_id":"other"}}}
{"timestamp":"2026-12-13T01:00:04Z","type":"event_msg","payload":{"type":"item_completed","thread_id":"parent","item":{"type":"SubAgentActivity","id":"lost","kind":"started","agent_thread_id":"lost"}}}
{"type":"event_msg","payload":{"type":"item_completed","thread_id":"unrelated","item":{"type":"SubAgentActivity","id":"end","kind":"completed","agent_thread_id":"lost"}}}
`
	if err := os.WriteFile(path, []byte(rollout), 0600); err != nil {
		t.Fatal(err)
	}
	cards := codexRolloutCards(path, "parent")
	if len(cards) != 2 || cards[1].GetTool().GetStatus() != nodev1.ToolStatus_TOOL_STATUS_CANCELED {
		t.Fatalf("cards = %v", cards)
	}

	mgr, _ := openWave2Mgr(t, &steerFakeDriver{id: "codex"})
	s := newSession(mgr, &nodev1.Session{Name: "sessions/s", Agent: "codex"}, "parent", "", nil)
	s.codexSubagents = func() []*nodev1.Item { return cards }
	at := func(second int) *timestamppb.Timestamp {
		return timestamppb.New(time.Date(2026, 12, 13, 1, 0, second, 0, time.UTC))
	}
	stored := []*nodev1.Item{
		{Id: "u1", Turn: "one", CreateTime: at(0), Body: &nodev1.Item_User{User: &nodev1.UserMessage{}}},
		{Id: "e1", Turn: "one", CreateTime: at(2), Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{}}},
		{Id: "u2", Turn: "two", CreateTime: at(3), Body: &nodev1.Item_User{User: &nodev1.UserMessage{}}},
		{Id: "e2", Turn: "two", CreateTime: at(5), Body: &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{}}},
	}
	if err := mgr.store.PutItems(s.id, stored); err != nil {
		t.Fatal(err)
	}
	go s.run()
	defer s.stop()
	tail, err := s.GetView(t.Context(), 1, true)
	if err != nil || len(tail.Items) != 3 || tail.Items[1].Id != "second" || tail.EarlierTurns != 1 {
		t.Fatalf("tail = %v, err = %v", tail, err)
	}
	full, err := s.View(t.Context(), 0)
	if err != nil || len(full.Items) != 6 || full.Items[1].Turn != "one" || full.Items[4].Turn != "two" {
		t.Fatalf("full = %v, err = %v", full, err)
	}
	call := full.Items[1].GetTool()
	sub := call.GetSubagent()
	if call.GetTitle() != "audit" || call.Output != "Reviewed" || sub.GetSubagentId() != "child" ||
		sub.Model != "test-model" || sub.Prompt != "Review the changes" || !sub.Background {
		t.Fatalf("card = %v", call)
	}
	call.Output = "newer content"
	again := mergeCodexSubagents(full.Items, cards)
	if len(again) != 6 || again[1].GetTool().Output != "newer content" || cards[0].GetTool().Output != "Reviewed" {
		t.Fatalf("overwrote stored data or reused cached messages: %v", again)
	}
}
