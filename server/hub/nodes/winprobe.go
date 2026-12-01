package nodes

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"

	"github.com/1molchuan/1molchuan-code/server/hub/sshx"
)

// windowsProbe is the PowerShell script that tells about a Windows machine.
// It writes UTF-8, whatever the console's code page, one marked line per
// fact: the architecture, OpenSSH's default shell (empty for cmd.exe) and
// each registered WSL distribution, read from the registry, which unlike
// `wsl --list` starts no distribution and writes no UTF-16.
const windowsProbe = `$ProgressPreference = 'SilentlyContinue'
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
$arch = $env:PROCESSOR_ARCHITEW6432
if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
$shell = (Get-ItemProperty -Path 'HKLM:\SOFTWARE\OpenSSH' -Name DefaultShell -ErrorAction SilentlyContinue).DefaultShell
'` + probeWindowsMark + ` ' + $arch
'` + probeShellMark + ` ' + $shell
Get-ChildItem -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Lxss' -ErrorAction SilentlyContinue | ForEach-Object { '` + probeWSLMark + ` ' + $_.GetValue('DistributionName') }
`

const (
	probeWindowsMark = "__MOLCHUAN_WINDOWS__"
	probeShellMark   = "__MOLCHUAN_SHELL__"
	probeWSLMark     = "__MOLCHUAN_WSL__"
)

// powerShellCommand is a command line that runs script in Windows
// PowerShell. The script travels base64-encoded, which any default shell of
// OpenSSH (cmd.exe, PowerShell, a POSIX shell) passes on unchanged.
func powerShellCommand(script string) string {
	units := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[2*i:], u)
	}
	return "powershell -NoProfile -NonInteractive -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}

// windowsHost is what windowsProbe found.
type windowsHost struct {
	// arch is PROCESSOR_ARCHITECTURE, like AMD64 or ARM64.
	arch string
	// shell is the default shell OpenSSH runs commands in; empty for cmd.exe.
	shell string
	// distros are the WSL distributions, Docker Desktop's left out.
	distros []string
}

var errNotWindows = errors.New("no Windows PowerShell answered")

// probeWindows runs windowsProbe on host.
func probeWindows(ctx context.Context, ssh *sshx.Client, host string) (windowsHost, error) {
	out, err := ssh.Run(ctx, host, powerShellCommand(windowsProbe), nil)
	if err != nil {
		return windowsHost{}, err
	}
	return parseWindowsProbe(strings.ToValidUTF8(string(out), "\uFFFD"))
}

func parseWindowsProbe(out string) (windowsHost, error) {
	var w windowsHost
	windows := false
	for line := range strings.Lines(out) {
		mark, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		value = strings.TrimSpace(value)
		switch mark {
		case probeWindowsMark:
			windows, w.arch = true, value
		case probeShellMark:
			w.shell = value
		case probeWSLMark:
			if value != "" && !strings.HasPrefix(strings.ToLower(value), "docker-desktop") {
				w.distros = append(w.distros, value)
			}
		}
	}
	if !windows {
		return windowsHost{}, errNotWindows
	}
	return w, nil
}

// explainWSL says what to do about failure, a node in host's distro that
// could not be probed or installed.
func (w windowsHost) explainWSL(host, distro string, failure error) error {
	if !slices.ContainsFunc(w.distros, func(d string) bool { return strings.EqualFold(d, distro) }) {
		return fmt.Errorf("%s 上没有名为 %s 的 WSL 分发。%s", host, distro, w.distroHint())
	}
	return failure
}

// goarch is Go's name for the machine's architecture.
func (w windowsHost) goarch() (string, error) {
	switch strings.ToUpper(w.arch) {
	case "AMD64":
		return "amd64", nil
	case "ARM64":
		return "arm64", nil
	}
	return "", fmt.Errorf("不支持 %s 架构的 Windows", w.arch)
}

// nativeShell refuses a default shell of OpenSSH that the node's
// connection cannot run through. cmd.exe, Windows PowerShell and
// PowerShell 7 pass its binary data unchanged, as the CI measured; others,
// like Git Bash's, read the command line their own way.
func (w windowsHost) nativeShell(host string) error {
	switch strings.ToLower(w.shell[strings.LastIndexAny(w.shell, `\/`)+1:]) {
	case "", "cmd.exe", "powershell.exe", "pwsh.exe":
		return nil
	}
	return fmt.Errorf("%s 的 OpenSSH 默认 shell 是 %s；节点直接运行在 Windows 上需要默认的 cmd.exe 或 PowerShell：删除注册表 HKLM\\SOFTWARE\\OpenSSH 下的 DefaultShell，或改成其中之一", host, w.shell)
}

func (w windowsHost) distroHint() string {
	if len(w.distros) == 0 {
		return "这台机器还没有 WSL 分发：装好一个（如 wsl --install -d Ubuntu）后移除本节点，填上分发名重新添加。"
	}
	return "可用的 WSL 分发：" + strings.Join(w.distros, "、") + "。移除本节点后填上其中一个重新添加。"
}
