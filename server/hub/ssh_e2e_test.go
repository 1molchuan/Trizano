package hub_test

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1/nodev1connect"
	"github.com/1molchuan/1molchuan-code/server/hub"
	"github.com/1molchuan/1molchuan-code/server/hub/nodes"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
	"github.com/1molchuan/1molchuan-code/server/node"
)

// TestSSHNode adds a machine over ssh — a throwaway sshd on 127.0.0.1 — and
// checks that the hub installs the node program, runs a session there, and
// replaces the daemon when the hub ships another build. It starts daemons,
// so it runs only with MOLCHUAN_TEST_SSHD=1.
func TestSSHNode(t *testing.T) {
	if os.Getenv("MOLCHUAN_TEST_SSHD") != "1" {
		t.Skip("set MOLCHUAN_TEST_SSHD=1 to run a temporary sshd")
	}
	dir := t.TempDir()
	dist := filepath.Join(dir, "dist")
	distBin := filepath.Join(dist, fmt.Sprintf("molchuan-node_%s_%s", runtime.GOOS, runtime.GOARCH))
	build(t, distBin, "../cmd/molchuan-node")

	bin := tools(t)
	sshConfig := startSSHD(t, dir, bin)
	remoteDir := filepath.Join(dir, "remote")
	t.Cleanup(func() { stopDaemon(t, node.Layout{Root: filepath.Join(remoteDir, "node")}) })
	sshHub := startHub(t, bin, hub.Config{Dist: nodes.Dist{Dir: dist}, RemoteDir: remoteDir, SSHConfig: sshConfig})
	nodesAPI := hubv1connect.NewNodeServiceClient(sshHub.client(""))

	hosts, err := nodesAPI.ListSshHosts(sshHub.ctx, &hubv1.ListSshHostsRequest{})
	if err != nil || len(hosts.Hosts) != 1 || hosts.Hosts[0].Alias != "test-vps" {
		t.Fatalf("ssh hosts %v, %v", hosts, err)
	}
	added, err := nodesAPI.AddNode(sshHub.ctx, &hubv1.AddNodeRequest{SshHost: "test-vps"})
	if err != nil {
		t.Fatal(err)
	}
	if added.Node.Name != "nodes/test-vps" {
		t.Fatalf("node %v", added.Node)
	}
	var installed bool
	online := waitFor(t, sshHub.events, "ssh node online", func(ev *hubv1.Event) bool {
		n := ev.GetNode().GetNode()
		if n.GetName() == "nodes/test-vps" && strings.HasPrefix(n.GetPhase(), "安装节点程序") {
			installed = true
		}
		return nodeOnline("nodes/test-vps")(ev)
	})
	firstBuild, _ := buildid.Of(distBin)
	if !installed || online.GetNode().GetNode().GetInfo().GetBuild() != firstBuild {
		t.Fatalf("installed=%v node %v, want build %s", installed, online.GetNode().GetNode(), firstBuild)
	}

	name := createSession(t, sshHub, "test-vps", "hello over ssh")
	waitFor(t, sshHub.events, "remote echo", itemText("echo: hello over ssh"))
	waitFor(t, sshHub.events, "remote session idle", sessionIdle(name))

	// Ship another build: re-adding the machine installs it and replaces the
	// running daemon, whose sessions survive in its state directory.
	build(t, distBin, "../cmd/molchuan-node", "-ldflags", "-X github.com/1molchuan/1molchuan-code/server/internal/version.Version=0.1.0-next")
	nextBuild, _ := buildid.Of(distBin)
	if nextBuild == firstBuild {
		t.Fatal("rebuild kept the build id")
	}
	if _, err := nodesAPI.RemoveNode(sshHub.ctx, &hubv1.RemoveNodeRequest{Name: "nodes/test-vps"}); err != nil {
		t.Fatal(err)
	}
	if _, err := nodesAPI.AddNode(sshHub.ctx, &hubv1.AddNodeRequest{SshHost: "test-vps"}); err != nil {
		t.Fatal(err)
	}
	var replaced bool
	online = waitFor(t, sshHub.events, "upgraded node online", func(ev *hubv1.Event) bool {
		n := ev.GetNode().GetNode()
		if n.GetName() == "nodes/test-vps" && strings.HasPrefix(n.GetPhase(), "更新节点程序") {
			replaced = true
		}
		return nodeOnline("nodes/test-vps")(ev)
	})
	info := online.GetNode().GetNode().GetInfo()
	if !replaced || info.GetBuild() != nextBuild || info.GetVersion() != "0.1.0-next" {
		t.Fatalf("replaced=%v info %v, want build %s", replaced, info, nextBuild)
	}
	list, err := nodev1connect.NewSessionServiceClient(sshHub.client("/nodes/test-vps")).ListSessions(sshHub.ctx, &nodev1.ListSessionsRequest{})
	if err != nil || len(list.Sessions) != 1 || list.Sessions[0].Name != name {
		t.Fatalf("sessions after upgrade %v, %v", list, err)
	}
}

// startSSHD runs sshd on a free 127.0.0.1 port, accepting a key made for the
// test, and returns an ssh config whose host "test-vps" reaches it. Sessions
// get pathPrefix in front of PATH, so the remote node finds the fake claude,
// and a home of their own: the login shell would read the real one's rc
// files, which put the directories of the installed agents first.
func startSSHD(t *testing.T, dir, pathPrefix string) string {
	t.Helper()
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		sshd = "/usr/sbin/sshd"
	}
	if _, err := os.Stat(sshd); err != nil {
		t.Skip("sshd is not installed")
	}
	keygen := func(path string) {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", path).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v %s", err, out)
		}
	}
	hostKey, clientKey := filepath.Join(dir, "host_key"), filepath.Join(dir, "client_key")
	keygen(hostKey)
	keygen(clientKey)
	pub, err := os.ReadFile(clientKey + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	authorized := filepath.Join(dir, "authorized_keys")
	if err := os.WriteFile(authorized, pub, 0o600); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	sshdConfig := filepath.Join(dir, "sshd_config")
	writeFile(t, sshdConfig, fmt.Sprintf(`Port %d
ListenAddress 127.0.0.1
HostKey %s
PidFile %s
AuthorizedKeysFile %s
PasswordAuthentication no
KbdInteractiveAuthentication no
UsePAM no
StrictModes no
PermitRootLogin yes
SetEnv PATH=%s:/usr/local/bin:/usr/bin:/bin HOME=%s
`, port, hostKey, filepath.Join(dir, "sshd.pid"), authorized, pathPrefix, t.TempDir()))
	logFile, err := os.Create(filepath.Join(dir, "sshd.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	cmd := exec.Command(sshd, "-D", "-e", "-f", sshdConfig)
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	waitPort(t, port)

	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	sshConfig := filepath.Join(dir, "ssh_config")
	writeFile(t, sshConfig, fmt.Sprintf(`Host test-vps
  HostName 127.0.0.1
  Port %d
  User %s
  IdentityFile %s
  IdentitiesOnly yes
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
`, port, me.Username, clientKey))
	return sshConfig
}

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitPort(t *testing.T, port int) {
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if c, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port)); err == nil {
			c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("sshd did not listen on %d", port)
}

func writeFile(t *testing.T, path, content string) {
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
