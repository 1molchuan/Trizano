package node

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

// agentLog records what the node asks of the settings tests' agents.
type agentLog struct {
	mu sync.Mutex
	// probes counts Probe calls by agent id.
	probes map[string]int
	// starts lists the command of each process started, by agent id.
	starts map[string][]string
}

func (l *agentLog) probed(id string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.probes[id]
}

func (l *agentLog) started(id string) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.starts[id]
}

// commandDriver is an agent that runs command. Its processes fail to start
// once recorded.
type commandDriver struct {
	id, command string
	log         *agentLog
}

func (d commandDriver) Agent(ctx context.Context) *nodev1.Agent {
	return &nodev1.Agent{Id: d.id, Title: d.id, Version: "1.0"}
}

func (d commandDriver) Probe(ctx context.Context) (*nodev1.Agent, error) {
	d.log.mu.Lock()
	defer d.log.mu.Unlock()
	d.log.probes[d.id]++
	return &nodev1.Agent{Models: []*nodev1.AgentModel{{Id: "m"}}, DefaultModel: "m"}, nil
}

func (d commandDriver) Start(ctx context.Context, spec driver.Spec) (driver.Conn, error) {
	d.log.mu.Lock()
	defer d.log.mu.Unlock()
	d.log.starts[d.id] = append(d.log.starts[d.id], d.command)
	return nil, errors.New("not started")
}

func (d commandDriver) Interactive() []string { return []string{d.command} }

// openNode opens a node on root whose agents are "one" and "two".
func openNode(t *testing.T, root string, log *agentLog) *Node {
	t.Helper()
	fs := make(map[string]factory)
	for _, id := range []string{"one", "two"} {
		fs[id] = func(c string) driver.Driver { return commandDriver{id: id, command: c, log: log} }
	}
	n, err := open(t.Context(), Layout{Root: root}, func() {}, fs, []string{"one", "two"})
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func newAgentLog() *agentLog {
	return &agentLog{probes: make(map[string]int), starts: make(map[string][]string)}
}

// agentOf returns the agent the node offers.
func agentOf(t *testing.T, n *Node, id string) *nodev1.Agent {
	t.Helper()
	for _, a := range n.sessions.RefreshAgents(t.Context(), false) {
		if a.Id == id {
			return a
		}
	}
	t.Fatalf("no agent %q", id)
	return nil
}

// waitProbed waits until the agent's catalog came in.
func waitProbed(t *testing.T, n *Node, id string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for agentOf(t, n, id).CatalogTime == nil {
		if time.Now().After(deadline) {
			t.Fatalf("%s was not probed", id)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDisabledAgent(t *testing.T) {
	log := newAgentLog()
	root := t.TempDir()
	n := openNode(t, root, log)
	waitProbed(t, n, "one")
	waitProbed(t, n, "two")
	settings := &nodev1.NodeSettings{Agents: map[string]*nodev1.AgentSettings{"one": {Disabled: true}}}
	if _, err := n.UpdateSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	if a := agentOf(t, n, "one"); a.UnavailableReason != "已在设置中停用" {
		t.Errorf("disabled agent %v", a)
	}
	if a := agentOf(t, n, "two"); a.UnavailableReason != "" {
		t.Errorf("enabled agent %v", a)
	}
	n.sessions.RefreshAgents(t.Context(), true)
	n.Close()
	if got := log.probed("one"); got != 1 {
		t.Errorf("the disabled agent was probed %d times", got)
	}
	if got := log.probed("two"); got != 2 {
		t.Errorf("the enabled agent was probed %d times", got)
	}

	// The settings outlive the node.
	n = openNode(t, root, log)
	defer n.Close()
	if !n.Settings().Agents["one"].GetDisabled() {
		t.Errorf("settings after a restart %v", n.Settings())
	}
	if a := agentOf(t, n, "one"); a.UnavailableReason != "已在设置中停用" {
		t.Errorf("disabled agent after a restart %v", a)
	}
}

func TestAgentCommand(t *testing.T) {
	log := newAgentLog()
	root := t.TempDir()
	n := openNode(t, root, log)
	ws, err := n.workspaces.create(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	settings := &nodev1.NodeSettings{Agents: map[string]*nodev1.AgentSettings{"one": {Command: "/bin/sh"}}}
	if _, err := n.UpdateSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	if _, err := n.sessions.Create(t.Context(), &nodev1.CreateSessionRequest{Workspace: ws.Name, Agent: "one", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if got := log.started("one"); len(got) != 1 || got[0] != "/bin/sh" {
		t.Errorf("started %q", got)
	}
	n.Close()

	n = openNode(t, root, log)
	defer n.Close()
	if _, argv, err := n.sessions.Interactive("one"); err != nil || argv[0] != "/bin/sh" {
		t.Errorf("command after a restart %q, %v", argv, err)
	}
}

func TestRejectedSettings(t *testing.T) {
	n := openNode(t, t.TempDir(), newAgentLog())
	defer n.Close()
	for name, agents := range map[string]map[string]*nodev1.AgentSettings{
		"unknown agent":               {"three": {}},
		"missing command":             {"one": {Command: "/nonexistent/claude"}},
		"empty delegation option key": {"one": {DelegationOptions: map[string]string{"": "high"}}},
		"empty delegation option val": {"one": {DelegationOptions: map[string]string{"effort": ""}}},
	} {
		_, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{Agents: agents})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(n.Settings().Agents) != 0 {
		t.Errorf("settings after rejections %v", n.Settings())
	}
}

func TestSettingsChanged(t *testing.T) {
	n := openNode(t, t.TempDir(), newAgentLog())
	defer n.Close()
	sub := n.events.Subscribe(n.events.Head(), n.events.Boot())
	defer sub.Close()
	settings := &nodev1.NodeSettings{Agents: map[string]*nodev1.AgentSettings{"two": {Disabled: true}}}
	if _, err := n.UpdateSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case ev := <-sub.C():
			if s := ev.GetSettings(); s != nil {
				if !s.Settings.Agents["two"].GetDisabled() {
					t.Errorf("published %v", s)
				}
				return
			}
		case <-time.After(5 * time.Second):
			t.Fatal("no SettingsChanged")
		}
	}
}

func buildFakeACP(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fakeacp")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "../hub/testdata/fakeacp")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build fakeacp: %v", err)
	}
	return bin
}

func TestCustomAgentAddAndRemove(t *testing.T) {
	bin := buildFakeACP(t)
	n := openNode(t, t.TempDir(), newAgentLog())
	defer n.Close()

	_, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{
		CustomAgents: []*nodev1.CustomAgent{{
			Id:      "my-acp",
			Title:   "My ACP",
			Command: bin,
			Args:    []string{"acp"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	waitProbed(t, n, "my-acp")
	got := agentOf(t, n, "my-acp")
	if got.Title != "My ACP" || got.UnavailableReason != "" || len(got.Models) == 0 || len(got.Modes) == 0 {
		t.Fatalf("probed custom agent = %v", got)
	}

	if _, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{}); err != nil {
		t.Fatal(err)
	}
	for _, a := range n.sessions.RefreshAgents(t.Context(), false) {
		if a.Id == "my-acp" {
			t.Fatalf("deleted custom agent still listed: %v", a)
		}
	}
}

func TestCustomAgentValidation(t *testing.T) {
	n := openNode(t, t.TempDir(), newAgentLog())
	defer n.Close()

	cases := map[string]*nodev1.CustomAgent{
		"duplicate builtin id": {Id: "one", Title: "One", Command: "/bin/sh"},
		"invalid id format":    {Id: "My_Agent", Title: "Bad", Command: "/bin/sh"},
		"missing command":      {Id: "my-acp", Title: "Missing", Command: "/nonexistent/custom-acp"},
	}
	for name, ca := range cases {
		_, err := n.UpdateSettings(t.Context(), &nodev1.NodeSettings{CustomAgents: []*nodev1.CustomAgent{ca}})
		if connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Errorf("%s: got %v, want InvalidArgument", name, err)
		}
	}
}
