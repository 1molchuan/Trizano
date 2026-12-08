//go:build !js

package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func edit(m *state.App, id string, f func(*nodev1.Session)) {
	key := state.SessionKey{Node: "mac-mini", Session: id}
	info := proto.Clone(m.Session(key).Info.Peek()).(*nodev1.Session)
	f(info)
	m.Session(key).Info.Set(info)
}

// TestSummaryFollowsModel: over the fixture's sessions (s2 running, s3 waiting
// with a question, all on mac-mini), the summary counts the sessions that
// wait and run, lists those that wait with the latest first, and follows
// the model as a session starts to wait or is archived.
func TestSummaryFollowsModel(t *testing.T) {
	m := state.New()
	tt := ui.NewTester(func() { fixture.NewInstant(m) }, 400, 300)
	defer tt.Close()

	sum := SummaryOf(m)
	if sum.Waiting != 1 || sum.Running != 1 || len(sum.Items) != 1 || sum.Items[0].Key.Session != "s3" {
		t.Fatalf("at the start: %+v", sum)
	}
	if sum.Items[0].Title != "整理周报" || sum.Items[0].NodeTitle == "" {
		t.Errorf("titles: %+v", sum.Items[0])
	}

	edit(m, "s2", func(se *nodev1.Session) {
		se.Attention = true
		se.UpdateTime = timestamppb.Now()
	})
	sum = SummaryOf(m)
	if sum.Waiting != 2 || sum.Items[0].Key.Session != "s2" || sum.Items[1].Key.Session != "s3" {
		t.Errorf("s2 waits, being the latest: %+v", sum)
	}

	edit(m, "s3", func(se *nodev1.Session) { se.ArchiveTime = timestamppb.Now() })
	sum = SummaryOf(m)
	if sum.Waiting != 1 || sum.Items[0].Key.Session != "s2" {
		t.Errorf("s3 archived: %+v", sum)
	}
}

// TestSessionOfTag: a notification's id names its session.
func TestSessionOfTag(t *testing.T) {
	key, ok := SessionOfTag("mac-mini/sessions/s3")
	if !ok || key != (state.SessionKey{Node: "mac-mini", Session: "s3"}) {
		t.Errorf("got %v, %v", key, ok)
	}
	for _, id := range []string{"", "trizano-test", "mac-mini/sessions/", "/sessions/s3"} {
		if _, ok := SessionOfTag(id); ok {
			t.Errorf("%q names a session", id)
		}
	}
}
