package pi

import (
	"context"
	"encoding/json"
	"errors"
	"os"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver/proc"
)

// probeArgs launch a short-lived offline RPC process without persisting a
// session file, while keeping the user's own extensions, skills, and prompts
// intact so get_commands and get_available_models report the real setup.
var probeArgs = []string{
	"--mode", "rpc",
	"--no-themes",
	"--no-session",
	"--offline",
}

var errProbeDone = errors.New("probe requests answered")

type probeReq struct {
	id  string
	typ string
	dst any
}

// Probe asks Pi for its state, available models, and slash commands.
func (d *Driver) Probe(ctx context.Context) (*nodev1.Agent, error) {
	agent := d.Agent(ctx)
	if agent.UnavailableReason != "" {
		return nil, connect.NewError(connect.CodeUnavailable, agent.UnavailableReason)
	}
	var (
		state  stateData
		models availableModelsData
		cmds   commandsData
	)
	err := d.probeRPC(ctx, []probeReq{
		{id: "probe-state", typ: "get_state", dst: &state},
		{id: "probe-models", typ: "get_available_models", dst: &models},
		{id: "probe-commands", typ: "get_commands", dst: &cmds},
	})
	if err != nil {
		return nil, err
	}
	proto.Merge(agent, catalog(&state, models.Models, cmds.Commands))
	return agent, nil
}

func (d *Driver) probeRPC(ctx context.Context, reqs []probeReq) error {
	dir, err := os.MkdirTemp("", "trizano-pi-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	p, err := proc.Start(dir, d.Bin, probeArgs...)
	if err != nil {
		return connect.Errorf(connect.CodeUnavailable, "start pi: %v", err)
	}
	defer p.Close()
	defer context.AfterFunc(ctx, func() { p.Close() })()

	targets := make(map[string]any, len(reqs))
	for _, r := range reqs {
		targets[r.id] = r.dst
		if err := p.WriteJSON(map[string]any{"id": r.id, "type": r.typ}); err != nil {
			return connect.Errorf(connect.CodeUnavailable, "write pi %s: %v", r.typ, err)
		}
	}

	err = p.ReadLines(func(line []byte) error {
		var rec rpcRecord
		if err := json.Unmarshal(line, &rec); err != nil {
			return connect.Errorf(connect.CodeInternal, "pi wrote invalid JSON: %v", err)
		}
		if rec.Type != "response" {
			return nil
		}
		var env rpcEnvelope
		if err := json.Unmarshal(line, &env); err != nil {
			return connect.Errorf(connect.CodeInternal, "pi wrote invalid response JSON: %v", err)
		}
		dst, ok := targets[env.ID]
		if !ok {
			return nil
		}
		if !env.Success {
			return connect.Errorf(connect.CodeUnavailable, "pi %s: %s", env.Command, env.Error)
		}
		if len(env.Data) > 0 {
			if err := json.Unmarshal(env.Data, dst); err != nil {
				return connect.Errorf(connect.CodeInternal, "pi %s response: %v", env.Command, err)
			}
		}
		delete(targets, env.ID)
		if len(targets) == 0 {
			return errProbeDone
		}
		return nil
	})
	switch {
	case errors.Is(err, errProbeDone):
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return err
	}
	p.Close()
	if waitErr := p.Wait(); waitErr != nil {
		return connect.Errorf(connect.CodeUnavailable, "pi exited without answering: %v", waitErr)
	}
	return connect.NewError(connect.CodeUnavailable, "pi exited without answering")
}
