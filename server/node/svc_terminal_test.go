package node

import (
	"bytes"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/node/terminal"
)

func TestAttachTerminalFlowControl(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX shell utilities")
	}
	t.Setenv("SHELL", "/bin/sh")
	n := openNode(t, t.TempDir(), newAgentLog())
	// Direct PTY without tmux so tmux's screen coalescing does not shrink the 8 MiB burst.
	n.terminals = terminal.NewManager(n.publish)
	t.Cleanup(func() { n.Close() })

	srv := httptest.NewUnstartedServer(n.Handler())
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)

	client := connect.NewClient(connecthttp.NewTransport(srv.Client(), srv.URL))
	ws, err := nodev1connect.NewWorkspaceServiceClient(client).CreateWorkspace(t.Context(), &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	terminals := nodev1connect.NewTerminalServiceClient(client)
	created, err := terminals.CreateTerminal(t.Context(), &nodev1.CreateTerminalRequest{
		Workspace: ws.Workspace.Name,
		Size:      &nodev1.TerminalSize{Cols: 80, Rows: 24},
	})
	if err != nil {
		t.Fatal(err)
	}

	stream, err := terminals.AttachTerminal(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stream.Close() })

	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Start{
			Start: &nodev1.AttachTerminalStart{
				Name:        created.Terminal.Name,
				Size:        &nodev1.TerminalSize{Cols: 80, Rows: 24},
				FlowControl: true,
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	type item struct {
		res *nodev1.AttachTerminalResponse
		err error
	}
	recv := make(chan item, 64)
	go func() {
		for {
			res, err := stream.Receive()
			recv <- item{res: res, err: err}
			if err != nil {
				return
			}
		}
	}()

	first := <-recv
	if first.err != nil {
		t.Fatalf("first receive: %v", first.err)
	}
	snap, ok := first.res.Kind.(*nodev1.AttachTerminalResponse_Snapshot)
	if !ok {
		t.Fatalf("first response %T, want Snapshot", first.res.Kind)
	}
	received := uint64(len(snap.Snapshot))

	// First produce 1.5 MiB without acking: exceeds the 1 MiB flow window
	// while staying under viewerBacklog (512 chunks) so delivery pauses cleanly.
	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Input{
			Input: []byte("head -c 1500000 /dev/zero | tr '\\0' 'a'\n"),
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Drain until delivery pauses near terminalFlowWindow.
	deadline := time.After(15 * time.Second)
	quiet := time.NewTimer(300 * time.Millisecond)
	defer quiet.Stop()
	paused := false
	for !paused {
		select {
		case it := <-recv:
			if it.err != nil {
				t.Fatalf("stream ended while paused: %v", it.err)
			}
			out, ok := it.res.Kind.(*nodev1.AttachTerminalResponse_Output)
			if !ok {
				t.Fatalf("unexpected response %T before ack", it.res.Kind)
			}
			received += uint64(len(out.Output))
			if !quiet.Stop() {
				select {
				case <-quiet.C:
				default:
				}
			}
			quiet.Reset(300 * time.Millisecond)
		case <-quiet.C:
			if received >= terminalFlowWindow {
				paused = true
			} else {
				quiet.Reset(300 * time.Millisecond)
			}
		case <-deadline:
			t.Fatalf("did not reach flow window; received %d bytes", received)
		}
	}
	// Each PTY read is at most 32 KiB, so delivery must stop within one chunk
	// past the 1 MiB window (far below the 1.5 MiB produced).
	if received < terminalFlowWindow || received > terminalFlowWindow+(64<<10) {
		t.Fatalf("received %d bytes while paused, want within [%d, %d]", received, terminalFlowWindow, terminalFlowWindow+(64<<10))
	}

	// Now overflow viewerBacklog while still paused with an 8 MiB burst, then
	// ack what we received and expect an in-band Resync instead of stream error.
	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Input{
			Input: []byte("head -c 8000000 /dev/zero | tr '\\0' 'a'; echo; echo BURST_DONE\n"),
		},
	}); err != nil {
		t.Fatal(err)
	}
	term, err := n.terminals.Get(created.Terminal.Name)
	if err != nil {
		t.Fatal(err)
	}
	eventually(t, "burst output to finish", func() bool {
		snap, _, _, detach := term.Attach()
		detach()
		return bytes.Contains(snap, []byte("BURST_DONE"))
	})
	select {
	case it := <-recv:
		t.Fatalf("received response %T (err=%v) while still paused before ack", it.res.GetKind(), it.err)
	default:
	}

	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Acked{Acked: received},
	}); err != nil {
		t.Fatal(err)
	}

	select {
	case it := <-recv:
		if it.err != nil {
			t.Fatalf("stream ended after overflow: %v", it.err)
		}
		resync, ok := it.res.Kind.(*nodev1.AttachTerminalResponse_Resync)
		if !ok {
			t.Fatalf("response after overflow = %T, want Resync", it.res.Kind)
		}
		if !bytes.Contains(resync.Resync, []byte("BURST_DONE")) {
			t.Fatalf("Resync missing fresh post-overflow output: %q", resync.Resync)
		}
		received += uint64(len(resync.Resync))
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting for Resync")
	}

	// Resume normal acking, run a follow-up command, and verify live output and clean exit.
	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Acked{Acked: received},
	}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&nodev1.AttachTerminalRequest{
		Kind: &nodev1.AttachTerminalRequest_Input{Input: []byte("echo AFTER_RESYNC; exit 0\n")},
	}); err != nil {
		t.Fatal(err)
	}

	var tail []byte
	exitDeadline := time.After(10 * time.Second)
	for {
		select {
		case it := <-recv:
			if it.err != nil {
				t.Fatalf("stream error before Exited: %v", it.err)
			}
			switch k := it.res.Kind.(type) {
			case *nodev1.AttachTerminalResponse_Output:
				tail = append(tail, k.Output...)
				received += uint64(len(k.Output))
				// The shell may exit and the node end the stream before this ack
				// lands; how the stream ends shows in Receive, not here.
				_ = stream.Send(&nodev1.AttachTerminalRequest{
					Kind: &nodev1.AttachTerminalRequest_Acked{Acked: received},
				})
			case *nodev1.AttachTerminalResponse_Exited:
				if k.Exited.ExitCode != 0 {
					t.Fatalf("exit code %d, want 0", k.Exited.ExitCode)
				}
				if !bytes.Contains(tail, []byte("AFTER_RESYNC")) {
					t.Fatalf("post-resync output missing AFTER_RESYNC: %q", tail)
				}
				return
			default:
				t.Fatalf("unexpected response %T after resync", it.res.Kind)
			}
		case <-exitDeadline:
			t.Fatalf("timed out waiting for Exited; tail=%q", tail)
		}
	}
}
