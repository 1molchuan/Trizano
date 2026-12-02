//go:build windows

package terminal

import (
	"cmp"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"
)

func probeShells() []shellSpec {
	var out []shellSpec
	add := func(id, title string, argv, env []string) {
		out = append(out, shellSpec{
			ID:        id,
			Title:     title,
			IsDefault: len(out) == 0,
			Argv:      argv,
			Env:       env,
		})
	}

	if p := findPwsh(); p != "" {
		add("pwsh", "PowerShell", []string{p, "-NoLogo"}, nil)
	}
	if p := findWindowsPowerShell(); p != "" {
		add("powershell", "Windows PowerShell", []string{p, "-NoLogo"}, nil)
	}
	if p := findCmd(); p != "" {
		add("cmd", "Command Prompt", []string{p}, nil)
	}
	if p := findGitBash(); p != "" {
		// CHERE_INVOKING=1 tells Git Bash's /etc/profile to stay in cmd.Dir instead of cd'ing to $HOME.
		add("git-bash", "Git Bash", []string{p, "--login", "-i"}, []string{"CHERE_INVOKING=1"})
	}
	if wsl, err := exec.LookPath("wsl.exe"); err == nil {
		for _, distro := range listWSLDistros() {
			add("wsl:"+distro, distro+" (WSL)", []string{wsl, "-d", distro}, nil)
		}
	}
	return out
}

func isRegularFile(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func findPwsh() string {
	if p, err := exec.LookPath("pwsh.exe"); err == nil {
		return p
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\pwsh.exe`, registry.QUERY_VALUE); err == nil {
		p, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && isRegularFile(p) {
			return p
		}
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		p := filepath.Join(pf, "PowerShell", "7", "pwsh.exe")
		if isRegularFile(p) {
			return p
		}
	}
	return ""
}

func findWindowsPowerShell() string {
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p
	}
	if sr := os.Getenv("SystemRoot"); sr != "" {
		p := filepath.Join(sr, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if isRegularFile(p) {
			return p
		}
	}
	return ""
}

func findCmd() string {
	if p := os.Getenv("ComSpec"); isRegularFile(p) {
		return p
	}
	if p, err := exec.LookPath("cmd.exe"); err == nil {
		return p
	}
	sr := cmp.Or(os.Getenv("SystemRoot"), `C:\Windows`)
	return filepath.Join(sr, "System32", "cmd.exe")
}

func findGitBash() string {
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(root, `SOFTWARE\GitForWindows`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		install, _, err := k.GetStringValue("InstallPath")
		k.Close()
		if err == nil && install != "" {
			p := filepath.Join(install, "bin", "bash.exe")
			if isRegularFile(p) {
				return p
			}
		}
	}
	if gitPath, err := exec.LookPath("git.exe"); err == nil {
		// git.exe usually sits in <Git>\cmd\git.exe or <Git>\bin\git.exe.
		p := filepath.Join(filepath.Dir(filepath.Dir(gitPath)), "bin", "bash.exe")
		if isRegularFile(p) {
			return p
		}
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		p := filepath.Join(pf, "Git", "bin", "bash.exe")
		if isRegularFile(p) {
			return p
		}
	}
	return ""
}

func listWSLDistros() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Lxss`, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil
	}
	defer k.Close()
	subkeys, err := k.ReadSubKeyNames(-1)
	if err != nil {
		return nil
	}
	var out []string
	for _, sub := range subkeys {
		sk, err := registry.OpenKey(k, sub, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, err := sk.GetStringValue("DistributionName")
		sk.Close()
		name = strings.TrimSpace(name)
		if err != nil || name == "" || strings.HasPrefix(strings.ToLower(name), "docker-desktop") {
			continue
		}
		out = append(out, name)
	}
	slices.SortFunc(out, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return out
}
