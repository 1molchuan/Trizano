package node

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/node/driver"
)

type briefFakeDriver struct {
	output string
}

func (d *briefFakeDriver) Agent(context.Context) *nodev1.Agent {
	return &nodev1.Agent{Id: "fake", Title: "Fake", Version: "1.0"}
}

func (d *briefFakeDriver) Probe(context.Context) (*nodev1.Agent, error) {
	return &nodev1.Agent{
		Models:       []*nodev1.AgentModel{{Id: "m1"}},
		Modes:        []*nodev1.AgentMode{{Id: "default"}},
		DefaultModel: "m1",
		DefaultMode:  "default",
	}, nil
}

func (d *briefFakeDriver) Start(context.Context, driver.Spec) (driver.Conn, error) {
	return &briefFakeConn{output: d.output, events: make(chan driver.Event, 8)}, nil
}

func (d *briefFakeDriver) Interactive() []string { return nil }

type briefFakeConn struct {
	output string
	events chan driver.Event
}

func (c *briefFakeConn) Events() <-chan driver.Event { return c.events }
func (c *briefFakeConn) Err() error                  { return nil }
func (c *briefFakeConn) Resumable() bool             { return true }
func (c *briefFakeConn) Interrupt() error            { return nil }
func (c *briefFakeConn) Answer(*nodev1.Item, string, string) error {
	return nil
}
func (c *briefFakeConn) Apply(driver.Settings) <-chan error {
	ch := make(chan error, 1)
	ch <- nil
	return ch
}
func (c *briefFakeConn) Send(driver.Input) error {
	c.events <- driver.Upsert{Item: &nodev1.Item{
		Id: "tool-long",
		Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name:   "Bash",
			Kind:   nodev1.ToolKind_TOOL_KIND_SHELL,
			Status: nodev1.ToolStatus_TOOL_STATUS_COMPLETED,
			Output: c.output,
		}},
	}}
	c.events <- driver.TurnEnded{}
	return nil
}
func (c *briefFakeConn) Close() error {
	close(c.events)
	return nil
}

func TestWatchBriefTools(t *testing.T) {
	longOut := "HEAD-" + strings.Repeat("0123456789abcdef", 640) + "-TAIL"
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	fs := map[string]factory{"fake": func(string) driver.Driver { return &briefFakeDriver{output: longOut} }}
	n, err := open(ctx, Layout{Root: t.TempDir()}, stop, fs, []string{"fake"})
	if err != nil {
		t.Fatal(err)
	}
	defer n.Close()

	srv := httptest.NewServer(n.Handler())
	defer srv.Close()
	c := connect.NewClient(connecthttp.NewTransport(srv.Client(), srv.URL))
	wsClient := nodev1connect.NewWorkspaceServiceClient(c)
	sessClient := nodev1connect.NewSessionServiceClient(c)
	evClient := nodev1connect.NewEventServiceClient(c)

	ws, err := wsClient.CreateWorkspace(ctx, &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	fullStream, err := evClient.Watch(ctx, &nodev1.WatchRequest{BriefTools: false})
	if err != nil {
		t.Fatal(err)
	}
	defer fullStream.Close()
	briefStream, err := evClient.Watch(ctx, &nodev1.WatchRequest{BriefTools: true})
	if err != nil {
		t.Fatal(err)
	}
	defer briefStream.Close()
	if _, err := fullStream.Receive(); err != nil {
		t.Fatal(err)
	}
	if _, err := briefStream.Receive(); err != nil {
		t.Fatal(err)
	}

	if _, err := sessClient.CreateSession(ctx, &nodev1.CreateSessionRequest{
		Workspace: ws.Workspace.Name,
		Agent:     "fake",
		Text:      "go",
	}); err != nil {
		t.Fatal(err)
	}

	waitTool := func(stream nodev1connect.EventServiceWatchClientStream) *nodev1.ToolCall {
		t.Helper()
		for {
			msg, err := stream.Receive()
			if err != nil {
				t.Fatal(err)
			}
			for _, it := range msg.Event.GetItems().GetUpsert() {
				if it.Id == "tool-long" {
					return it.GetTool()
				}
			}
		}
	}

	gotFull := waitTool(fullStream)
	gotBrief := waitTool(briefStream)
	if gotFull.Output != longOut || gotFull.OutputTotalBytes != 0 || gotFull.OutputTail != "" {
		t.Fatalf("legacy Watch got len=%d bytes=%d tail=%d, want full %d", len(gotFull.Output), gotFull.OutputTotalBytes, len(gotFull.OutputTail), len(longOut))
	}
	if gotBrief.OutputTotalBytes != int64(len(longOut)) || !strings.HasPrefix(gotBrief.Output, "HEAD-") || !strings.HasSuffix(gotBrief.OutputTail, "-TAIL") || len(gotBrief.Output) > 1024 || len(gotBrief.OutputTail) > 1024 {
		t.Fatalf("brief Watch got bytes=%d head=%d tail=%d", gotBrief.OutputTotalBytes, len(gotBrief.Output), len(gotBrief.OutputTail))
	}
}
