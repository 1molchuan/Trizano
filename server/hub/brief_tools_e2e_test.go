package hub_test

import (
	"strings"
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

func TestBriefToolsThroughHub(t *testing.T) {
	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))

	briefEvents := watch(t, th.ctx, hubv1connect.NewEventServiceClient(th.client("")), &hubv1.WatchRequest{BriefTools: true})
	waitFor(t, briefEvents, "brief node hello", func(ev *hubv1.Event) bool {
		ne := ev.GetNodeEvent()
		return ne != nil && ne.Node == "nodes/"+th.local && ne.Event.GetHello() != nil
	})

	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/" + th.local))
	name := createSession(t, th, th.local, "longtool")

	var gotBrief *nodev1.ToolCall
	var toolItemID string
	waitFor(t, briefEvents, "brief completed tool", func(ev *hubv1.Event) bool {
		ne := ev.GetNodeEvent()
		if ne == nil || ne.Node != "nodes/"+th.local {
			return false
		}
		ic := ne.Event.GetItems()
		if ic == nil || ic.Session != name {
			return false
		}
		for _, it := range ic.Upsert {
			if tc := it.GetTool(); tc != nil && tc.Status == nodev1.ToolStatus_TOOL_STATUS_COMPLETED {
				gotBrief = tc
				toolItemID = it.Id
				return true
			}
		}
		return false
	})

	const wantBytes = int64(len("LONG-HEAD-") + 16*400 + len("-LONG-TAIL"))
	if gotBrief.OutputTotalBytes != wantBytes || !strings.HasPrefix(gotBrief.Output, "LONG-HEAD-") || !strings.HasSuffix(gotBrief.OutputTail, "-LONG-TAIL") || len(gotBrief.Output) > 1024 || len(gotBrief.OutputTail) > 1024 {
		t.Fatalf("hub brief Watch got bytes=%d head=%d tail=%d", gotBrief.OutputTotalBytes, len(gotBrief.Output), len(gotBrief.OutputTail))
	}

	details, err := sessions.GetItemDetails(th.ctx, &nodev1.GetItemDetailsRequest{
		Session: name,
		ItemIds: []string{toolItemID},
	})
	if err != nil || len(details.Items) != 1 || int64(len(details.Items[0].GetTool().Output)) != wantBytes {
		t.Fatalf("GetItemDetails through hub = %v, err = %v", details, err)
	}
}
