package acp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"github.com/1molchuan/trizano/server/node/driver"
	"github.com/1molchuan/trizano/server/node/driver/rpc"
	"github.com/1molchuan/trizano/server/node/git"
)

// hermesConversations supplements the ACP-only catalog with the active
// profile's official native picker. The single-use ticket stays in memory.
// Loading and resuming still use ACP, including its runtime capabilities.
func (d *Driver) hermesConversations(ctx context.Context, cwd string) ([]driver.Conversation, error) {
	cmd := exec.CommandContext(ctx, d.agent.Command, "gateway", "attach", "--json", "--start")
	cmd.Dir = cwd
	cmd.Env = append(cmd.Environ(), d.agent.Env...)
	out, err := cmd.Output()
	if err != nil {
		// argparse exits with 2 when an older CLI lacks gateway attach.
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 && len(out) == 0 {
			return nil, nil
		}
		return nil, fmt.Errorf("hermes gateway attach: %w", err)
	}
	var grant struct {
		URL       string
		Protocols []string
		Protocol  string
	}
	if err := json.Unmarshal(out, &grant); err != nil {
		return nil, fmt.Errorf("hermes gateway attach: %w", err)
	}
	ws, _, err := websocket.Dial(ctx, grant.URL, &websocket.DialOptions{Subprotocols: grant.Protocols})
	if err != nil {
		return nil, fmt.Errorf("hermes gateway attach: %w", err)
	}
	defer ws.CloseNow()
	if ws.Subprotocol() != grant.Protocol {
		return nil, fmt.Errorf("Hermes 网关未确认连接协议")
	}
	ws.SetReadLimit(8 << 20) // Hermes' native client frame limit.
	exited := make(chan struct{})
	p := rpc.New(hermesSocket{ctx, ws}, exited, "2.0")
	h := &probe{peer: p}
	go func() {
		defer close(exited)
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if err := p.Dispatch(raw, h); err != nil {
				return
			}
		}
	}()

	raw, err := p.CallContext(ctx, "runtime.describe", map[string]any{})
	if err != nil {
		return nil, err
	}
	var runtime struct {
		Capabilities []string `json:"capabilities"`
	}
	if err := json.Unmarshal(raw, &runtime); err != nil {
		return nil, err
	}
	if !slices.Contains(runtime.Capabilities, "session-list-picker-v1") {
		return nil, nil
	}
	// Hermes indexes git subdirectories by repository root. The importer
	// compares each returned cwd with the exact requested directory.
	root, _ := git.Root(ctx, cwd)
	return hermesPicker(ctx, p, cmp.Or(root, cwd))
}

func hermesPicker(ctx context.Context, p *rpc.Peer, workspace string) ([]driver.Conversation, error) {
	var out []driver.Conversation
	for _, scope := range []string{"stored", "live"} {
		cursor := ""
		for {
			params := map[string]any{"scope": scope, "workspace": workspace, "picker": true, "limit": 200}
			if cursor != "" {
				params["cursor"] = cursor
			}
			raw, err := p.CallContext(ctx, "session.list", params)
			if err != nil {
				return nil, fmt.Errorf("hermes session.list: %w", err)
			}
			var page struct {
				Sessions []struct {
					ID         string  `json:"session_id"`
					Source     string  `json:"source"`
					Count      int     `json:"message_count"`
					Cwd        string  `json:"cwd"`
					Title      string  `json:"title"`
					Preview    string  `json:"preview"`
					LastActive float64 `json:"last_active_at"`
				} `json:"sessions"`
				NextCursor string `json:"next_cursor"`
			}
			if err := json.Unmarshal(raw, &page); err != nil {
				return nil, err
			}
			for _, row := range page.Sessions {
				switch row.Source {
				case "local", "cli", "tui", "acp", "gui", "desktop":
				default:
					continue
				}
				if row.Count == 0 || row.ID == "" {
					continue
				}
				var updated time.Time
				if row.LastActive != 0 {
					updated = time.Unix(0, int64(row.LastActive*1e9))
				}
				out = append(out, driver.Conversation{Handle: row.ID, Cwd: row.Cwd, Title: cmp.Or(row.Title, row.Preview), UpdateTime: updated})
			}
			cursor = page.NextCursor
			if cursor == "" {
				break
			}
		}
	}
	return out, nil
}

type hermesSocket struct {
	ctx context.Context
	ws  *websocket.Conn
}

func (s hermesSocket) WriteJSON(v any) error {
	return wsjson.Write(s.ctx, s.ws, v)
}
