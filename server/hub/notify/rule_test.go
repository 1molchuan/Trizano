package notify

import (
	"testing"

	"google.golang.org/protobuf/types/known/timestamppb"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestNoticeOf(t *testing.T) {
	running := &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_RUNNING}
	parent := &nodev1.SessionParent{Session: "sessions/parent"}
	archived := timestamppb.Now()

	tests := []struct {
		name string
		prev *nodev1.Session
		next *nodev1.Session
		want hubv1.NoticeKind
	}{
		{
			name: "top-level input",
			prev: running,
			next: &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_RUNNING, Attention: true},
			want: hubv1.NoticeKind_NOTICE_KIND_INPUT,
		},
		{
			name: "top-level completed",
			prev: running,
			next: &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_IDLE, LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED},
			want: hubv1.NoticeKind_NOTICE_KIND_COMPLETED,
		},
		{
			name: "top-level failed",
			prev: running,
			next: &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_FAILED, Error: "boom"},
			want: hubv1.NoticeKind_NOTICE_KIND_FAILED,
		},
		{
			name: "delegated child input ignored",
			prev: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: parent},
			next: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_RUNNING, Attention: true, Parent: parent},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
		{
			name: "delegated child completed ignored",
			prev: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: parent},
			next: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_IDLE, LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED, Parent: parent},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
		{
			name: "delegated child failed ignored",
			prev: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_RUNNING, Parent: parent},
			next: &nodev1.Session{Name: "sessions/c", State: nodev1.SessionState_SESSION_STATE_FAILED, Parent: parent},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
		{
			name: "archived session ignored",
			prev: running,
			next: &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_IDLE, ArchiveTime: archived},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
		{
			name: "manually interrupted ignored",
			prev: running,
			next: &nodev1.Session{Name: "sessions/1", State: nodev1.SessionState_SESSION_STATE_IDLE, LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
		{
			name: "new session without previous state ignored",
			prev: nil,
			next: &nodev1.Session{Name: "sessions/new", State: nodev1.SessionState_SESSION_STATE_IDLE, Attention: true},
			want: hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NoticeOf(tc.prev, tc.next); got != tc.want {
				t.Errorf("NoticeOf() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDiffSnapshotsReconnect(t *testing.T) {
	prev := map[string]*nodev1.Session{
		"sessions/finished": {Name: "sessions/finished", State: nodev1.SessionState_SESSION_STATE_RUNNING},
		"sessions/waiting":  {Name: "sessions/waiting", State: nodev1.SessionState_SESSION_STATE_RUNNING, Attention: true},
	}
	current := []*nodev1.Session{
		{Name: "sessions/finished", State: nodev1.SessionState_SESSION_STATE_IDLE, LastTurnOutcome: nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED},
		{Name: "sessions/waiting", State: nodev1.SessionState_SESSION_STATE_RUNNING, Attention: true},
	}

	got := DiffSnapshots(prev, current)
	if len(got) != 1 {
		t.Fatalf("DiffSnapshots() returned %d transitions, want 1: %+v", len(got), got)
	}
	if got[0].Session.Name != "sessions/finished" || got[0].Kind != hubv1.NoticeKind_NOTICE_KIND_COMPLETED {
		t.Fatalf("got %+v, want sessions/finished COMPLETED", got[0])
	}
}
