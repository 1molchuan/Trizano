package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/1molchuan/1molchuan-code/server/internal/orch"
)

func TestMCPServerRoundTrip(t *testing.T) {
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"molchuan_nodes","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"molchuan_delegate_start","arguments":{"agent":"codex","task":"run tests","watch":true}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"molchuan_thread_cancel","arguments":{"ref":"vps-89/sessions/s9"}}}`,
	}, "\n") + "\n"

	var called []string
	invoke := func(ctx context.Context, method string, body any, out any) error {
		called = append(called, method)
		switch method {
		case orch.MethodNodesList:
			*(out.(*orch.NodesListResponse)) = orch.NodesListResponse{
				LocalNodeID: "local",
				Nodes:       []orch.NodeSummary{{ID: "local", Title: "Mac mini", Online: true}},
			}
			return nil
		case orch.MethodDelegateStart:
			req := body.(orch.DelegateStartRequest)
			if req.Agent != "codex" || req.Task != "run tests" || !req.Watch {
				t.Fatalf("unexpected delegate req: %+v", req)
			}
			*(out.(*orch.DelegateStartResponse)) = orch.DelegateStartResponse{
				NodeID: "local", Session: "sessions/c1", Agent: "codex", WatchState: "watching",
			}
			return nil
		case orch.MethodThreadCancel:
			return errors.New("session not running")
		default:
			t.Fatalf("unexpected method %s", method)
			return nil
		}
	}

	var out bytes.Buffer
	if err := runMCPServer(context.Background(), strings.NewReader(input), &out, invoke); err != nil {
		t.Fatalf("runMCPServer: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d responses, want 5:\n%s", len(lines), out.String())
	}
	if len(called) != 3 {
		t.Fatalf("called = %v", called)
	}
	// Verify tools/list returns all 10 tools.
	var listResp struct {
		Result struct {
			Tools []mcpTool `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Result.Tools) != 10 {
		t.Fatalf("tools count = %d, want 10", len(listResp.Result.Tools))
	}
	// Verify error tool call sets isError: true cleanly.
	var errResp struct {
		Result mcpCallResult `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[4]), &errResp); err != nil {
		t.Fatal(err)
	}
	if !errResp.Result.IsError || !strings.Contains(errResp.Result.Content[0].Text, "session not running") {
		t.Fatalf("errResp = %+v", errResp.Result)
	}
}
