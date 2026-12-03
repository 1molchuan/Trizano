package hub_test

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"golang.org/x/net/http2"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
	"github.com/1molchuan/1molchuan-code/server/node"
)

// TestReverseNodeAutoUpdate runs a reverse node on an older build while the
// hub's dist holds a newer build: when idle, the hub pushes the new build over
// SystemService.InstallBuild, the node execs into it keeping its PID, and
// reconnects reporting the new build with pending_build cleared (S17).
func TestReverseNodeAutoUpdate(t *testing.T) {
	oldDir := t.TempDir()
	oldBin := filepath.Join(oldDir, "molchuan-node"+exe)
	build(t, oldBin, "../cmd/molchuan-node", "-ldflags", "-X github.com/1molchuan/1molchuan-code/server/internal/version.Version=0.1.0-old")
	oldBuild, err := buildid.Of(oldBin)
	if err != nil {
		t.Fatal(err)
	}

	distDir := t.TempDir()
	distBin := filepath.Join(distDir, fmt.Sprintf("molchuan-node_%s_%s%s", runtime.GOOS, runtime.GOARCH, exe))
	build(t, distBin, "../cmd/molchuan-node", "-ldflags", "-X github.com/1molchuan/1molchuan-code/server/internal/version.Version=0.1.0-new")
	newBuild, err := buildid.Of(distBin)
	if err != nil {
		t.Fatal(err)
	}
	if newBuild == oldBuild {
		t.Fatal("rebuilt node binary kept the same build id")
	}

	th := startHub(t, oldDir, hub.Config{NoLocalNode: true, Dist: nodes.Dist{Dir: distDir}})

	revLayout := node.Layout{Root: t.TempDir()}
	codes := make(chan string, 1)
	joined := make(chan error, 1)
	var entries node.Entries
	go func() {
		var err error
		entries, err = node.Join(th.ctx, revLayout, node.JoinOptions{
			HubURL: th.url,
			Title:  "Auto Update Box",
			Out:    io.Discard,
			OnCode: func(code, _ string) { codes <- code },
		})
		joined <- err
	}()
	var code string
	select {
	case code = <-codes:
	case err := <-joined:
		t.Fatalf("node join ended before its code: %v", err)
	}
	hubNodes := hubv1connect.NewNodeServiceClient(th.client(""))
	if _, err := hubNodes.DecideNodeEnrollment(th.ctx, &hubv1.DecideNodeEnrollmentRequest{
		Enrollment: code, Code: code, Approve: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := <-joined; err != nil {
		t.Fatal(err)
	}
	nodeID := entries.Bootstrap.NodeID
	oldPID := serveNode(t, oldDir, revLayout)

	ev := waitFor(t, th.events, "reverse node online on new build", func(ev *hubv1.Event) bool {
		n := ev.GetNode().GetNode()
		return n.GetName() == "nodes/"+nodeID &&
			n.GetState() == hubv1.NodeState_NODE_STATE_ONLINE &&
			n.GetInfo().GetBuild() == newBuild
	})
	got := ev.GetNode().GetNode()
	if got.GetInfo().GetVersion() != "0.1.0-new" {
		t.Errorf("version = %q, want 0.1.0-new", got.GetInfo().GetVersion())
	}
	if got.GetPendingBuild() != "" {
		t.Errorf("pending_build = %q, want empty", got.GetPendingBuild())
	}
	if runtime.GOOS != "windows" {
		afterPID, err := revLayout.PID()
		if err != nil {
			t.Fatalf("read node pid: %v", err)
		}
		if afterPID != oldPID {
			t.Errorf("pid changed from %d to %d after InstallBuild", oldPID, afterPID)
		}
	}
}

// TestInstallBuildRejectsBadChecksum sends a binary whose sha256 does not
// match InstallBuildStart: the node returns InvalidArgument, removes the temp
// file, and keeps running the old build (S17).
func TestInstallBuildRejectsBadChecksum(t *testing.T) {
	oldDir := t.TempDir()
	oldBin := filepath.Join(oldDir, "molchuan-node"+exe)
	build(t, oldBin, "../cmd/molchuan-node", "-ldflags", "-X github.com/1molchuan/1molchuan-code/server/internal/version.Version=0.1.0-old")
	oldBuild, err := buildid.Of(oldBin)
	if err != nil {
		t.Fatal(err)
	}

	layout := node.Layout{Root: t.TempDir()}
	oldPID := serveNode(t, oldDir, layout)
	var conn net.Conn
	eventually(t, "node.sock to accept", func() bool {
		var dialErr error
		conn, dialErr = net.Dial("unix", layout.Socket())
		return dialErr == nil
	})
	cc, err := (&http2.Transport{AllowHTTP: true}).NewClientConn(conn)
	if err != nil {
		conn.Close()
		t.Fatal(err)
	}
	defer cc.Close()
	system := nodev1connect.NewSystemServiceClient(connect.NewClient(connecthttp.NewTransport(&http.Client{Transport: cc}, "http://node")))

	payload := []byte("corrupted node binary payload")
	badBuild := "0123456789ab"
	stream, err := system.InstallBuild(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&nodev1.InstallBuildRequest{
		Kind: &nodev1.InstallBuildRequest_Start{
			Start: &nodev1.InstallBuildStart{
				Version: "0.1.0-bad",
				Build:   badBuild,
				Sha256:  bytes.Repeat([]byte{0xaa}, 32),
				Size:    uint64(len(payload)),
			},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&nodev1.InstallBuildRequest{
		Kind: &nodev1.InstallBuildRequest_Chunk{Chunk: payload},
	}); err != nil {
		t.Fatal(err)
	}
	_, err = stream.CloseAndReceive()
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("InstallBuild with bad sha256: %v, want InvalidArgument", err)
	}

	// Wait past shutdownDelay to confirm the daemon did not schedule an exit.
	time.Sleep(300 * time.Millisecond)
	info, err := system.GetInfo(t.Context(), &nodev1.GetInfoRequest{})
	if err != nil {
		t.Fatalf("GetInfo after rejected InstallBuild: %v", err)
	}
	if info.Info.Build != oldBuild {
		t.Errorf("build = %q, want %q", info.Info.Build, oldBuild)
	}
	if runtime.GOOS != "windows" {
		if pid, err := layout.PID(); err != nil || pid != oldPID {
			t.Errorf("pid = %d (err=%v), want %d", pid, err, oldPID)
		}
	}
	dirEntries, err := os.ReadDir(filepath.Dir(layout.BuildBin(badBuild)))
	if err == nil && len(dirEntries) != 0 {
		t.Errorf("leftover files after rejected InstallBuild: %v", dirEntries)
	}
}
