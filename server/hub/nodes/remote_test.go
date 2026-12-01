package nodes

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/1molchuan/1molchuan-code/server/hub/sshx"
)

func TestPlatform(t *testing.T) {
	cases := map[string][2]string{
		"Linux x86_64\n": {"linux", "amd64"},
		"Linux aarch64":  {"linux", "arm64"},
		"Darwin arm64\n": {"darwin", "arm64"},
		"Darwin x86_64":  {"darwin", "amd64"},
	}
	for uname, want := range cases {
		goos, goarch, err := platform(uname)
		if err != nil || goos != want[0] || goarch != want[1] {
			t.Errorf("platform(%q) = %s %s %v, want %v", uname, goos, goarch, err, want)
		}
	}
	for _, uname := range []string{"FreeBSD amd64", "Linux riscv64", "garbage"} {
		if _, _, err := platform(uname); err == nil {
			t.Errorf("platform(%q) accepted", uname)
		}
	}
}

func TestCommand(t *testing.T) {
	ssh := &sshx.Client{ControlDir: t.TempDir()}
	tail := func(cmd *exec.Cmd) string { return cmd.Args[len(cmd.Args)-1] }

	cmd, err := (&RemoteDialer{SSH: ssh, Host: "vps"}).command(t.Context(), "dd", "of=/a b/x.partial", "bs=65536")
	if err != nil || cmd.Args[0] != "ssh" || tail(cmd) != `'dd' 'of=/a b/x.partial' 'bs=65536'` {
		t.Errorf("ssh command %q, %v", cmd.Args, err)
	}

	cmd, err = (&RemoteDialer{Distro: "Ubuntu"}).command(t.Context(), "uname", "-sm")
	if want := []string{"wsl.exe", "-d", "Ubuntu", "--exec", "uname", "-sm"}; err != nil || !slices.Equal(cmd.Args, want) || !slices.Contains(cmd.Env, "WSL_UTF8=1") {
		t.Errorf("local WSL command %q, %v; want %q with WSL_UTF8=1", cmd.Args, err, want)
	}

	sshWSL := &RemoteDialer{SSH: ssh, Host: "win-pc", Distro: "Ubuntu"}
	cmd, err = sshWSL.command(t.Context(), "dd", "of=/home/me/.1molchuan/bin/0123456789ab/molchuan-node.partial", "bs=65536")
	if want := "wsl.exe -d Ubuntu --exec dd of=/home/me/.1molchuan/bin/0123456789ab/molchuan-node.partial bs=65536"; err != nil || tail(cmd) != want {
		t.Errorf("ssh WSL command %q, %v; want %s", cmd.Args, err, want)
	}
	// cmd.exe would take these apart: no quoting serves it and PowerShell.
	for _, word := range []string{"/a b", `a"b`, "a&b", "%PATH%", "a|b", "$HOME", "a^b", "~"} {
		if _, err := sshWSL.command(t.Context(), "test", "-x", word); err == nil {
			t.Errorf("ssh WSL command took %q", word)
		}
	}
}

func TestPowerShellCommand(t *testing.T) {
	line := powerShellCommand("'中文' + $env:X")
	encoded, ok := strings.CutPrefix(line, "powershell -NoProfile -NonInteractive -EncodedCommand ")
	if !ok || strings.ContainsAny(encoded, " \"'%&|^$") {
		t.Fatalf("command line %s", line)
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatal(err)
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	if got := string(utf16.Decode(units)); got != "'中文' + $env:X" {
		t.Fatalf("decoded %q", got)
	}
}

func TestParseWindowsProbe(t *testing.T) {
	w, err := parseWindowsProbe("#< CLIXML\r\n__MOLCHUAN_WINDOWS__ ARM64\r\n__MOLCHUAN_SHELL__ \r\n__MOLCHUAN_WSL__ Ubuntu-24.04\r\n__MOLCHUAN_WSL__ docker-desktop-data\r\n__MOLCHUAN_WSL__ Debian\r\n")
	if err != nil || w.arch != "ARM64" || w.shell != "" || !slices.Equal(w.distros, []string{"Ubuntu-24.04", "Debian"}) {
		t.Fatalf("probe %+v, %v", w, err)
	}
	if _, err := parseWindowsProbe("powershell: command not found\n"); !errors.Is(err, errNotWindows) {
		t.Fatalf("a machine without PowerShell: %v", err)
	}
}

func TestWindowsExplain(t *testing.T) {
	failure := errors.New("ssh win-pc: 'uname' �")
	w := windowsHost{arch: "AMD64", distros: []string{"Ubuntu-24.04", "Debian"}}
	for _, tc := range []struct {
		distro, shell string
		want          []string
	}{
		{"", "", []string{"win-pc 是 Windows 主机（AMD64）", "可用的 WSL 分发：Ubuntu-24.04、Debian"}},
		{"Alpine", "", []string{"没有名为 Alpine 的 WSL 分发", "可用的 WSL 分发：Ubuntu-24.04、Debian"}},
		{"ubuntu-24.04", `C:\Program Files\PowerShell\7\pwsh.exe`, []string{`默认 shell 是 C:\Program Files\PowerShell\7\pwsh.exe`, "DefaultShell", "'uname' �"}},
		{"Debian", "", []string{"ssh win-pc: 'uname' �"}},
	} {
		w.shell = tc.shell
		msg := w.explain("win-pc", tc.distro, failure).Error()
		for _, want := range tc.want {
			if !strings.Contains(msg, want) {
				t.Errorf("distro %q shell %q: %s, want %q in it", tc.distro, tc.shell, msg, want)
			}
		}
	}
	if msg := (windowsHost{arch: "AMD64"}).explain("win-pc", "", failure).Error(); !strings.Contains(msg, "还没有 WSL 分发") {
		t.Errorf("no distributions: %s", msg)
	}
}

// A machine ssh could not reach is not asked again whether it runs Windows;
// one whose shell failed the command is.
func TestExplainAsksOnlyMachinesThatAnswered(t *testing.T) {
	bin := t.TempDir()
	calls := filepath.Join(bin, "calls")
	script := "#!/bin/sh\necho \"$@\" >> " + calls + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	d := &RemoteDialer{SSH: &sshx.Client{ControlDir: t.TempDir()}, Host: "vps"}
	exitWith := func(code int) error {
		err := exec.Command("sh", "-c", fmt.Sprintf("exit %d", code)).Run()
		return fmt.Errorf("install node program on vps: %w", &sshx.Error{What: "ssh vps", Err: err})
	}

	unreachable := exitWith(255)
	if err := d.explain(t.Context(), unreachable); err != unreachable {
		t.Fatalf("explain = %v", err)
	}
	if _, err := os.Stat(calls); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("asked a machine ssh could not reach")
	}
	failed := exitWith(1)
	if err := d.explain(t.Context(), failed); err != failed {
		t.Fatalf("explain = %v", err)
	}
	if b, _ := os.ReadFile(calls); !strings.Contains(string(b), "powershell -NoProfile") {
		t.Fatalf("ssh calls %q, want the PowerShell probe", b)
	}
}
