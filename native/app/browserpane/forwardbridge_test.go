package browserpane

// The forwarded page's bridge, as the surface of a desktop's tab uses it
// (each test is one line of it):
//
// 30. A call is posted to the page with an id, and the page's answer
//     reaches it once; with no answer in time it fails (TestBridgeCalls).
// 31. What the page tells that is not of the protocol is let go, and its
//     address and history are told (TestBridgeTakesLocation).

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestBridgeCalls(t *testing.T) {
	var posted []string
	var br *bridge
	tt := ui.NewTester(func() { br = newBridge(ui.Current(), func(js string) { posted = append(posted, js) }) }, 100, 100)
	defer tt.Close()
	tt.Frame()
	var got []string
	done := func(res json.RawMessage, err error) {
		if err != nil {
			got = append(got, err.Error())
			return
		}
		got = append(got, string(res))
	}
	br.call(map[string]any{"op": "hit", "x": 1, "y": 2}, askTimeout, done)
	if len(posted) != 1 || !strings.HasPrefix(posted[0], "toPage(") || !strings.Contains(posted[0], `"id":1`) || !strings.Contains(posted[0], `"op":"hit"`) || !strings.Contains(posted[0], `"trizano":1`) {
		t.Fatalf("posted %q", posted)
	}
	br.take(`{"trizano":1,"id":1,"result":{"tag":"h1"}}`)
	br.take(`{"trizano":1,"id":1,"result":{"tag":"again"}}`)
	if len(got) != 1 || got[0] != `{"tag":"h1"}` {
		t.Errorf("answers %q", got)
	}
	br.call(map[string]any{"op": "region"}, askTimeout, done)
	tt.Advance(askTimeout + time.Second)
	if len(got) != 2 || got[1] != errNoAnswer.Error() {
		t.Errorf("answers %q", got)
	}
	// An answer after that is let go.
	br.take(`{"trizano":1,"id":2,"result":null}`)
	if len(got) != 2 {
		t.Errorf("a late answer was told: %q", got)
	}
}

func TestBridgeTakesLocation(t *testing.T) {
	var br *bridge
	tt := ui.NewTester(func() { br = newBridge(ui.Current(), func(string) {}) }, 100, 100)
	defer tt.Close()
	tt.Frame()
	if br.take("not json") != nil || br.take(`{"trizano":1,"id":99}`) != nil {
		t.Error("what is not of the protocol took something")
	}
	loc := br.take(`{"trizano":1,"type":"location","url":"http://127.0.0.1:5173/a","title":"A","canGoBack":true,"canGoForward":false}`)
	if loc == nil || loc.URL != "http://127.0.0.1:5173/a" || loc.Title != "A" || !loc.CanGoBack || loc.CanGoForward {
		t.Errorf("location %+v", loc)
	}
}
