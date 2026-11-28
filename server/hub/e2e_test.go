package hub_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/node"
)

// TestSessionThroughHub drives a session the way the web client does: JSON
// over HTTP/1.1 to the hub, proxied to a real node daemon running a fake
// claude CLI.
func TestSessionThroughHub(t *testing.T) {
	bin := t.TempDir()
	build(t, filepath.Join(bin, "molchuan-node"), "../cmd/molchuan-node")
	build(t, filepath.Join(bin, "claude"), "./testdata/fakeclaude")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	layout := node.Layout{Root: t.TempDir()}
	t.Cleanup(func() { stopDaemon(t, layout) })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	h := hub.New()
	h.AddNode(ctx, "local", "test", nodes.CommandDialer{
		Name: filepath.Join(bin, "molchuan-node"), Args: []string{"attach", "--root", layout.Root}, Description: "local",
	})
	srv := httptest.NewServer(h.Handler())
	// Cleanups run after defers, so cancel ends the event stream first.
	t.Cleanup(srv.Close)

	hubClient := client(srv.URL)
	events := watch(t, ctx, hubv1connect.NewEventServiceClient(hubClient))
	waitFor(t, events, "node online", func(ev *hubv1.Event) bool {
		return ev.GetNode().GetNode().GetState() == hubv1.NodeState_NODE_STATE_ONLINE
	})

	nodeClient := client(srv.URL + "/nodes/local")
	work := t.TempDir()
	ws, err := nodev1connect.NewWorkspaceServiceClient(nodeClient).CreateWorkspace(ctx, &nodev1.CreateWorkspaceRequest{Path: work})
	if err != nil {
		t.Fatal(err)
	}
	sessions := nodev1connect.NewSessionServiceClient(nodeClient)
	created, err := sessions.CreateSession(ctx, &nodev1.CreateSessionRequest{
		Workspace: ws.Workspace.Name, Agent: "claude", Text: "please run it",
	})
	if err != nil {
		t.Fatal(err)
	}
	name := created.Session.Name

	var promptID string
	waitFor(t, events, "pending prompt", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				promptID = it.Id
				return true
			}
		}
		return false
	})
	if _, err := sessions.AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{Session: name, Item: promptID, Option: "allow"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, events, "idle session", func(ev *hubv1.Event) bool {
		s := ev.GetNodeEvent().GetEvent().GetSession().GetSession()
		return s.GetName() == name && s.GetState() == nodev1.SessionState_SESSION_STATE_IDLE
	})

	view, err := sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	var user, text, tool, prompt *nodev1.Item
	for _, it := range view.Items {
		switch {
		case it.GetUser() != nil:
			user = it
		case it.GetText() != nil:
			text = it
		case it.GetTool() != nil:
			tool = it
		case it.GetPrompt() != nil:
			prompt = it
		}
	}
	if user.GetUser().Text != "please run it" {
		t.Errorf("user item %v", user)
	}
	if text.GetText().Text != "echo: please run it" || text.GetText().Streaming {
		t.Errorf("text item %v", text)
	}
	if tool.GetTool().Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || tool.GetTool().Output != "hi" {
		t.Errorf("tool item %v", tool)
	}
	if prompt.GetPrompt().State != nodev1.PromptState_PROMPT_STATE_ANSWERED || prompt.GetPrompt().AnswerOption != "allow" {
		t.Errorf("prompt item %v", prompt)
	}
	if view.Session.Title != "please run it" || view.Session.Attention {
		t.Errorf("session %v", view.Session)
	}

	// A second turn reuses the running agent process.
	if _, err := sessions.SendMessage(ctx, &nodev1.SendMessageRequest{Session: name, Text: "again"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, events, "second turn text", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.GetText().GetText() == "echo: again" {
				return true
			}
		}
		return false
	})
}

// client speaks JSON, as the web client does.
func client(baseURL string) *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(http.DefaultClient, baseURL,
		connecthttp.WithCodecs(connectproto.NewJSONCodec(), connectproto.NewBinaryCodec())))
}

func watch(t *testing.T, ctx context.Context, c hubv1connect.EventServiceClient) <-chan *hubv1.Event {
	stream, err := c.Watch(ctx, &hubv1.WatchRequest{})
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan *hubv1.Event, 1024)
	go func() {
		defer close(events)
		for {
			msg, err := stream.Receive()
			if err != nil {
				return
			}
			events <- msg.Event
		}
	}()
	return events
}

func waitFor(t *testing.T, events <-chan *hubv1.Event, what string, match func(*hubv1.Event) bool) {
	t.Helper()
	for ev := range events {
		if match(ev) {
			return
		}
	}
	t.Fatalf("event stream ended before %s", what)
}

func build(t *testing.T, out, pkg string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", out, pkg)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build %s: %v", pkg, err)
	}
}

func stopDaemon(t *testing.T, layout node.Layout) {
	pid, err := layout.PID()
	if err != nil {
		t.Logf("node daemon pid: %v", err)
		return
	}
	syscall.Kill(pid, syscall.SIGTERM)
}
