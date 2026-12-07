package notify

import (
	"context"
	"testing"

	"github.com/1molchuan/trizano/desktop-go/internal/store"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

type recordingSink struct {
	focused   bool
	mode      store.NotifyMode
	notifs    []Notification
	dismissed []string
	waiting   uint32
	running   uint32
	items     []WaitingItem
}

func (s *recordingSink) WindowFocused() bool          { return s.focused }
func (s *recordingSink) NotifyMode() store.NotifyMode { return s.mode }
func (s *recordingSink) Notify(n Notification)        { s.notifs = append(s.notifs, n) }
func (s *recordingSink) Dismiss(tag string)           { s.dismissed = append(s.dismissed, tag) }
func (s *recordingSink) UpdateStatus(waiting, running uint32, items []WaitingItem) {
	s.waiting = waiting
	s.running = running
	s.items = append([]WaitingItem(nil), items...)
}

func sessionEvent(nodeName string, s *nodev1.Session) *hubv1.Event {
	return &hubv1.Event{
		Kind: &hubv1.Event_NodeEvent{
			NodeEvent: &hubv1.NodeEvent{
				Node: nodeName,
				Event: &nodev1.Event{
					Kind: &nodev1.Event_Session{
						Session: &nodev1.SessionChanged{Session: s},
					},
				},
			},
		},
	}
}

func TestTrackerNotificationsAndBadgeMatchWebRules(t *testing.T) {
	ctx := context.Background()
	sink := &recordingSink{mode: store.NotifyBoth}

	var promptFetches []string
	tracker := NewTracker(sink, func(_ context.Context, nodeID, sessionName string) (*nodev1.Prompt, error) {
		promptFetches = append(promptFetches, nodeID+"/"+sessionName)
		return &nodev1.Prompt{
			Kind:  nodev1.PromptKind_PROMPT_KIND_QUESTION,
			State: nodev1.PromptState_PROMPT_STATE_PENDING,
			Title: "提问",
			Questions: []*nodev1.PromptQuestion{
				{Question: "选择认证方式？"},
			},
		}, nil
	})

	parentRef := &nodev1.SessionParent{NodeId: "n1", Session: "sessions/parent"}

	tracker.SetNodes([]*hubv1.Node{{Name: "nodes/n1", Title: "Mac mini"}})
	tracker.SetNodeState(
		"n1",
		[]*nodev1.Workspace{{Name: "workspaces/w1", Title: "repo"}},
		[]*nodev1.Session{
			{Name: "sessions/main", Workspace: "workspaces/w1", Title: "修复登录", State: nodev1.SessionState_SESSION_STATE_RUNNING},
			{Name: "sessions/parent", Workspace: "workspaces/w1", Title: "主任务", State: nodev1.SessionState_SESSION_STATE_RUNNING},
			{Name: "sessions/child", Workspace: "workspaces/w1", Title: "子任务", State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: parentRef},
		},
	)
	tracker.ApplyEvent(ctx, &hubv1.Event{Kind: &hubv1.Event_Hello{Hello: &hubv1.Hello{Boot: "b1"}}})

	if len(sink.notifs) != 0 || sink.waiting != 0 || sink.running != 3 {
		t.Fatalf("after initial load: notifs=%v waiting=%d running=%d", sink.notifs, sink.waiting, sink.running)
	}

	// 1. Top-level session enters attention -> fetches pending prompt on demand, notifies, waiting=1.
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:      "sessions/main",
		Workspace: "workspaces/w1",
		Title:     "修复登录",
		State:     nodev1.SessionState_SESSION_STATE_RUNNING,
		Attention: true,
	}))
	if len(promptFetches) != 1 || promptFetches[0] != "n1/sessions/main" {
		t.Fatalf("prompt fetches = %v, want [n1/sessions/main]", promptFetches)
	}
	if len(sink.notifs) != 1 {
		t.Fatalf("notifs = %+v, want 1", sink.notifs)
	}
	wantInput := Notification{
		Title:  "修复登录 有问题要问你",
		Body:   "选择认证方式？ · Mac mini / repo",
		Tag:    "n1/sessions/main",
		Silent: false,
	}
	if sink.notifs[0] != wantInput {
		t.Fatalf("input notif = %+v, want %+v", sink.notifs[0], wantInput)
	}
	if sink.waiting != 1 || sink.running != 3 || len(sink.items) != 1 || sink.items[0].SessionName != "sessions/main" {
		t.Fatalf("after input: waiting=%d running=%d items=%+v", sink.waiting, sink.running, sink.items)
	}

	// 2. Top-level session completes -> dismisses old prompt notification, notifies completion, waiting=0 running=2.
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:            "sessions/main",
		Workspace:       "workspaces/w1",
		Title:           "修复登录",
		State:           nodev1.SessionState_SESSION_STATE_IDLE,
		Attention:       false,
		LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED,
	}))
	if len(sink.dismissed) != 1 || sink.dismissed[0] != "n1/sessions/main" {
		t.Fatalf("dismissed = %v, want [n1/sessions/main]", sink.dismissed)
	}
	if len(sink.notifs) != 2 {
		t.Fatalf("notifs = %+v, want 2", sink.notifs)
	}
	wantDone := Notification{
		Title:  "修复登录 已完成",
		Body:   "Mac mini / repo",
		Tag:    "n1/sessions/main",
		Silent: false,
	}
	if sink.notifs[1] != wantDone {
		t.Fatalf("completed notif = %+v, want %+v", sink.notifs[1], wantDone)
	}
	if sink.waiting != 0 || sink.running != 2 || len(sink.items) != 0 {
		t.Fatalf("after completion: waiting=%d running=%d items=%+v", sink.waiting, sink.running, sink.items)
	}

	// 3. Delegated child enters attention while parent is active -> no input notification, no prompt fetch, waiting stays 0.
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:      "sessions/child",
		Workspace: "workspaces/w1",
		Title:     "子任务",
		State:     nodev1.SessionState_SESSION_STATE_RUNNING,
		Attention: true,
		Parent:    parentRef,
	}))
	if len(promptFetches) != 1 || len(sink.notifs) != 2 {
		t.Fatalf("delegated child input should be quiet: fetches=%v notifs=%+v", promptFetches, sink.notifs)
	}
	if sink.waiting != 0 || sink.running != 2 || len(sink.items) != 0 {
		t.Fatalf("delegated child with active parent should not count as waiting: waiting=%d running=%d items=%+v", sink.waiting, sink.running, sink.items)
	}

	// 4. Delegated child completes while parent is active -> notifies completion per web/src/lib/notifications.ts.
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:            "sessions/child",
		Workspace:       "workspaces/w1",
		Title:           "子任务",
		State:           nodev1.SessionState_SESSION_STATE_IDLE,
		Attention:       false,
		Parent:          parentRef,
		LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED,
	}))
	if len(sink.notifs) != 3 {
		t.Fatalf("notifs = %+v, want 3", sink.notifs)
	}
	wantChildDone := Notification{
		Title:  "子任务 已完成",
		Body:   "Mac mini / repo",
		Tag:    "n1/sessions/child",
		Silent: false,
	}
	if sink.notifs[2] != wantChildDone {
		t.Fatalf("child completed notif = %+v, want %+v", sink.notifs[2], wantChildDone)
	}
	if sink.waiting != 0 || sink.running != 1 {
		t.Fatalf("after child completion: waiting=%d running=%d", sink.waiting, sink.running)
	}

	// 5. Parent fails -> failure notice carries error; orphaned child waiting now counts in badge.
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:      "sessions/parent",
		Workspace: "workspaces/w1",
		Title:     "主任务",
		State:     nodev1.SessionState_SESSION_STATE_FAILED,
		Error:     "网络断开",
	}))
	if len(sink.notifs) != 4 || sink.notifs[3].Title != "主任务 失败了" || sink.notifs[3].Body != "网络断开" {
		t.Fatalf("failed notif = %+v", sink.notifs)
	}
	tracker.ApplyEvent(ctx, sessionEvent("nodes/n1", &nodev1.Session{
		Name:      "sessions/child",
		Workspace: "workspaces/w1",
		Title:     "子任务",
		State:     nodev1.SessionState_SESSION_STATE_RUNNING,
		Attention: true,
		Parent:    parentRef,
	}))
	if sink.waiting != 1 || sink.running != 1 || len(sink.items) != 1 || sink.items[0].SessionName != "sessions/child" {
		t.Fatalf("orphaned child waiting should count in badge: waiting=%d running=%d items=%+v", sink.waiting, sink.running, sink.items)
	}
}
