//go:build !windows

package hub_test

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/node"
)

func freeLoopbackAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

func startHubProcess(t *testing.T, hubBin, nodeBin, dataDir, nodeRoot, addr string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(hubBin,
		"--listen", addr,
		"--data", dataDir,
		"--node-bin", nodeBin,
		"--node-root", nodeRoot,
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start hub process: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil && cmd.ProcessState == nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
			done := make(chan struct{})
			go func() {
				_ = cmd.Wait()
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				<-done
			}
		}
	})

	// Wait until admin.sock accepts connections and TCP port is listening.
	sock := hub.AdminSocket(dataDir)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		c1, err1 := net.DialTimeout("unix", sock, 200*time.Millisecond)
		c2, err2 := net.DialTimeout("tcp", addr, 200*time.Millisecond)
		if err1 == nil {
			c1.Close()
		}
		if err2 == nil {
			c2.Close()
		}
		if err1 == nil && err2 == nil {
			return cmd
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("hub process did not listen within timeout; stderr:\n%s", stderr.String())
	return nil
}

func waitNodeOnline(t *testing.T, th *testHub, name string) {
	t.Helper()
	api := hubv1connect.NewNodeServiceClient(th.client(""))
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		res, err := api.ListNodes(th.ctx, &hubv1.ListNodesRequest{})
		if err == nil {
			for _, n := range res.Nodes {
				if n.Name == name && n.State == hubv1.NodeState_NODE_STATE_ONLINE {
					return
				}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("node %s did not come online", name)
}

// TestHubKill9NodeSessionContinues verifies S14 P0 regression #1:
// kill -9 on the hub process leaves the node daemon and its running session
// alive, the session continues producing events while no hub is running, and
// restarting the hub makes those events visible to clients.
func TestHubKill9NodeSessionContinues(t *testing.T) {
	bin := tools(t)
	hubBin := filepath.Join(bin, "molchuan")
	build(t, hubBin, "../cmd/molchuan")
	nodeBin := filepath.Join(bin, "molchuan-node")

	dataDir := t.TempDir()
	local := node.Layout{Root: t.TempDir()}
	t.Cleanup(func() { stopDaemon(t, local) })

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	addr1 := freeLoopbackAddr(t)
	proc1 := startHubProcess(t, hubBin, nodeBin, dataDir, local.Root, addr1)

	th1 := &testHub{
		url:     "http://" + addr1,
		dataDir: dataDir,
		admin:   adminClient(hub.AdminSocket(dataDir)),
		ctx:     ctx,
	}
	_, signIn := pairDevice(t, th1, "resilience client")
	th1.token = signIn.Token
	th1.events = watch(t, ctx, hubv1connect.NewEventServiceClient(th1.client("")))
	waitNodeOnline(t, th1, "nodes/local")

	nodePIDBefore, err := local.PID()
	if err != nil {
		t.Fatalf("node PID before kill -9: %v", err)
	}

	sessName := createSession(t, th1, "local", "please run it")
	var promptID string
	waitFor(t, th1.events, "pending prompt on hub #1", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				promptID = it.Id
				return true
			}
		}
		return false
	})

	// Hard-kill the hub with SIGKILL (kill -9).
	if err := proc1.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL hub: %v", err)
	}
	_ = proc1.Wait()

	// While hub is dead, approve the prompt via owner emergency CLI so the
	// running session produces completion events without any hub connected.
	var out bytes.Buffer
	if err := node.RunAdminCLI(ctx, []string{"--root", local.Root, "answer", sessName, promptID}, &out); err != nil {
		t.Fatalf("admin answer while hub dead: %v", err)
	}
	// Wait until the session completes its turn on the node while hub is still dead.
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		out.Reset()
		if err := node.RunAdminCLI(ctx, []string{"--root", local.Root, "sessions"}, &out); err == nil && strings.Contains(out.String(), "空闲") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(out.String(), "空闲") {
		t.Fatalf("session did not finish turn while hub was dead:\n%s", out.String())
	}

	// Start a fresh hub process on the same dataDir and nodeRoot.
	addr2 := freeLoopbackAddr(t)
	_ = startHubProcess(t, hubBin, nodeBin, dataDir, local.Root, addr2)

	th2 := &testHub{
		url:     "http://" + addr2,
		dataDir: dataDir,
		token:   signIn.Token,
		admin:   adminClient(hub.AdminSocket(dataDir)),
		ctx:     ctx,
	}
	th2.events = watch(t, ctx, hubv1connect.NewEventServiceClient(th2.client("")))
	waitNodeOnline(t, th2, "nodes/local")

	nodePIDAfter, err := local.PID()
	if err != nil {
		t.Fatalf("node PID after restart: %v", err)
	}
	if nodePIDAfter != nodePIDBefore {
		t.Errorf("node daemon restarted across hub kill -9: pid %d -> %d", nodePIDBefore, nodePIDAfter)
	}

	// Client sees the completed session and events produced while the hub was dead.
	view, err := nodev1connect.NewSessionServiceClient(th2.client("/nodes/local")).GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: sessName})
	if err != nil {
		t.Fatalf("GetSessionView after hub restart: %v", err)
	}
	if view.Session.State != nodev1.SessionState_SESSION_STATE_IDLE {
		t.Fatalf("session state after restart = %v, want IDLE", view.Session.State)
	}
	var sawAnswered, sawTurnEnd bool
	for _, it := range view.Items {
		if it.Id == promptID && it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_ANSWERED {
			sawAnswered = true
		}
		if it.GetTurnEnd() != nil {
			sawTurnEnd = true
		}
	}
	if !sawAnswered || !sawTurnEnd {
		t.Fatalf("missing items produced during hub outage: sawAnswered=%v sawTurnEnd=%v items=%v", sawAnswered, sawTurnEnd, view.Items)
	}
}

// TestHubDisconnectPendingPromptWaitsWithoutAutoDeny verifies S14 P0 regression #2:
// while the hub is disconnected, a pending approval item stays pending without
// timing out or auto-denying, and can be answered once the hub returns.
func TestHubDisconnectPendingPromptWaitsWithoutAutoDeny(t *testing.T) {
	bin := tools(t)
	hubBin := filepath.Join(bin, "molchuan")
	build(t, hubBin, "../cmd/molchuan")
	nodeBin := filepath.Join(bin, "molchuan-node")

	dataDir := t.TempDir()
	local := node.Layout{Root: t.TempDir()}
	t.Cleanup(func() { stopDaemon(t, local) })

	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	addr1 := freeLoopbackAddr(t)
	proc1 := startHubProcess(t, hubBin, nodeBin, dataDir, local.Root, addr1)

	th1 := &testHub{
		url:     "http://" + addr1,
		dataDir: dataDir,
		admin:   adminClient(hub.AdminSocket(dataDir)),
		ctx:     ctx,
	}
	_, signIn := pairDevice(t, th1, "approval client")
	th1.token = signIn.Token
	th1.events = watch(t, ctx, hubv1connect.NewEventServiceClient(th1.client("")))
	waitNodeOnline(t, th1, "nodes/local")

	sessName := createSession(t, th1, "local", "please run it")
	var promptID string
	waitFor(t, th1.events, "pending prompt on hub #1", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				promptID = it.Id
				return true
			}
		}
		return false
	})

	// Kill hub and keep it down for 1.5s while the prompt waits.
	if err := proc1.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("SIGKILL hub: %v", err)
	}
	_ = proc1.Wait()
	time.Sleep(1500 * time.Millisecond)

	// Restart hub and verify the prompt is still PENDING (not auto-denied or canceled).
	addr2 := freeLoopbackAddr(t)
	_ = startHubProcess(t, hubBin, nodeBin, dataDir, local.Root, addr2)

	th2 := &testHub{
		url:     "http://" + addr2,
		dataDir: dataDir,
		token:   signIn.Token,
		admin:   adminClient(hub.AdminSocket(dataDir)),
		ctx:     ctx,
	}
	th2.events = watch(t, ctx, hubv1connect.NewEventServiceClient(th2.client("")))
	waitNodeOnline(t, th2, "nodes/local")

	sessions := nodev1connect.NewSessionServiceClient(th2.client("/nodes/local"))
	view, err := sessions.GetSessionView(ctx, &nodev1.GetSessionViewRequest{Name: sessName})
	if err != nil {
		t.Fatalf("GetSessionView: %v", err)
	}
	var pendingStill bool
	for _, it := range view.Items {
		if it.Id == promptID {
			if it.GetPrompt().GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
				t.Fatalf("prompt state after hub outage = %v, want PENDING", it.GetPrompt().GetState())
			}
			pendingStill = true
		}
	}
	if !pendingStill {
		t.Fatalf("prompt %s missing after hub restart", promptID)
	}

	// Answer the prompt through the restarted hub and confirm the session completes.
	if _, err := sessions.AnswerPrompt(ctx, &nodev1.AnswerPromptRequest{
		Session: sessName,
		Item:    promptID,
		Option:  "allow",
	}); err != nil {
		t.Fatalf("AnswerPrompt after hub restart: %v", err)
	}
	waitFor(t, th2.events, fmt.Sprintf("session %s idle after approval", sessName), sessionIdle(sessName))
}
