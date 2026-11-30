package nodes

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/1molchuan/1molchuan-code/server/hub/sshx"
	"github.com/1molchuan/1molchuan-code/server/internal/buildid"
)

// Dist is a directory of the node program built for each platform, named
// molchuan-node_<goos>_<goarch>.
type Dist struct{ Dir string }

func (d Dist) For(goos, goarch string) (string, error) {
	path := filepath.Join(d.Dir, fmt.Sprintf("molchuan-node_%s_%s", goos, goarch))
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("no node program for %s/%s: %w", goos, goarch, err)
	}
	return path, nil
}

// SSHDialer reaches a node on another machine over ssh. It installs the node
// program into RemoteDir/bin/<build>/, an immutable directory per build, and
// keeps the daemon's state in RemoteDir/node.
type SSHDialer struct {
	SSH  *sshx.Client
	Host string
	// RemoteDir is relative to the remote home unless absolute.
	RemoteDir string
	Dist      Dist
}

func (d *SSHDialer) Transport() string { return "ssh " + d.Host }

// Reset ends the master connection: after a network failure it may hold a
// TCP connection that no longer goes anywhere, which every later ssh to the
// host would wait on until ssh's keepalives give up.
func (d *SSHDialer) Reset() { d.SSH.CloseMaster(d.Host) }

func (d *SSHDialer) Dial(ctx context.Context, phase func(string)) (*Link, error) {
	phase("探测 " + d.Host)
	out, err := d.SSH.Run(ctx, d.Host, "uname -sm", nil)
	if err != nil {
		return nil, err
	}
	goos, goarch, err := platform(string(out))
	if err != nil {
		return nil, err
	}
	bin, err := d.Dist.For(goos, goarch)
	if err != nil {
		return nil, err
	}
	sum, err := buildid.Sum(bin)
	if err != nil {
		return nil, err
	}
	build := sum[:12]
	dir := d.RemoteDir + "/bin/" + build
	remoteBin := dir + "/molchuan-node"

	out, err = d.SSH.Run(ctx, d.Host, "test -x "+sshx.Quote(remoteBin)+" && echo installed || echo missing", nil)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(out)) == "missing" {
		phase("安装节点程序 " + build)
		if err := d.install(ctx, bin, sum, dir, remoteBin); err != nil {
			return nil, fmt.Errorf("install node program on %s: %w", d.Host, err)
		}
		d.gcOldBuilds(ctx, build)
	}

	phase("启动节点")
	attach := sshx.Quote(remoteBin) + " attach --root " + sshx.Quote(d.RemoteDir+"/node")
	conn, err := attachCommand("ssh", d.SSH.Args(d.Host, attach)...)
	if err != nil {
		return nil, err
	}
	return &Link{Conn: conn, Build: build}, nil
}

// install streams the program to a partial file, checks its sha256 and moves
// it into place, so a directory holds either nothing or the whole build.
func (d *SSHDialer) install(ctx context.Context, bin, sum, dir, remoteBin string) error {
	f, err := os.Open(bin)
	if err != nil {
		return err
	}
	defer f.Close()
	partial := sshx.Quote(remoteBin + ".partial")
	script := fmt.Sprintf("mkdir -p %s && cat > %s && chmod 700 %s && { sha256sum %s 2>/dev/null || shasum -a 256 %s; }",
		sshx.Quote(dir), partial, partial, partial, partial)
	out, err := d.SSH.Run(ctx, d.Host, script, f)
	if err != nil {
		return err
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 || fields[0] != sum {
		return fmt.Errorf("uploaded program has sha256 %q, want %s", string(out), sum)
	}
	_, err = d.SSH.Run(ctx, d.Host, "mv "+partial+" "+sshx.Quote(remoteBin), nil)
	return err
}

// gcOldBuilds removes stale build directories under RemoteDir/bin while always
// keeping the current build and the most recent prior build for rollback.
func (d *SSHDialer) gcOldBuilds(ctx context.Context, keepBuild string) {
	binRoot := sshx.Quote(d.RemoteDir + "/bin")
	keep := sshx.Quote(keepBuild)
	script := fmt.Sprintf(
		`cd %s 2>/dev/null || exit 0; kept=0; for d in $(ls -1t 2>/dev/null); do [ "$d" = %s ] && continue; case "$d" in *[!0-9a-f]*) continue;; esac; kept=$((kept+1)); [ "$kept" -le 1 ] && continue; rm -rf -- "$d"; done`,
		binRoot, keep,
	)
	_, _ = d.SSH.Run(ctx, d.Host, script, nil)
}

// platform maps `uname -sm` to Go's names.
func platform(uname string) (goos, goarch string, err error) {
	fields := strings.Fields(uname)
	if len(fields) != 2 {
		return "", "", fmt.Errorf("unexpected uname output %q", uname)
	}
	switch fields[0] {
	case "Linux":
		goos = "linux"
	case "Darwin":
		goos = "darwin"
	default:
		return "", "", fmt.Errorf("unsupported system %s", fields[0])
	}
	switch fields[1] {
	case "x86_64", "amd64":
		goarch = "amd64"
	case "aarch64", "arm64":
		goarch = "arm64"
	default:
		return "", "", fmt.Errorf("unsupported architecture %s", fields[1])
	}
	return goos, goarch, nil
}
