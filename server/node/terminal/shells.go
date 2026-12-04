package terminal

import (
	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

// shellSpec describes a probed interactive shell on the node.
type shellSpec struct {
	ID        string
	Title     string
	IsDefault bool
	Argv      []string
	Env       []string
}

func (s shellSpec) proto() *nodev1.Shell {
	return &nodev1.Shell{
		Id:        s.ID,
		Title:     s.Title,
		IsDefault: s.IsDefault,
	}
}

// ListShells probes and returns the interactive shells available on this node.
func (m *Manager) ListShells() []*nodev1.Shell {
	probed := probeShells()
	out := make([]*nodev1.Shell, len(probed))
	for i, s := range probed {
		out[i] = s.proto()
	}
	return out
}

// resolveShell finds the shell matching id, or the default shell when id is empty.
func resolveShell(shells []shellSpec, id string) (shellSpec, error) {
	if id == "" {
		for _, s := range shells {
			if s.IsDefault {
				return s, nil
			}
		}
		return shellSpec{}, connect.NewError(connect.CodeFailedPrecondition, "未找到可用的 shell")
	}
	for _, s := range shells {
		if s.ID == id {
			return s, nil
		}
	}
	return shellSpec{}, connect.Errorf(connect.CodeInvalidArgument, "未知的 shell %q", id)
}
