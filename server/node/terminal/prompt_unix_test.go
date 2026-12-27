//go:build !windows

package terminal

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestScriptWaitsForPrompt starts a shell that prints long before its prompt,
// as one that sets the window title does: the command must show once.
func TestScriptWaitsForPrompt(t *testing.T) {
	if _, err := os.Stat("/bin/bash"); err != nil {
		t.Skip("bash not installed")
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte("echo early; sleep 0.7; PS1='ready> '\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, st := newTmuxManager(t)
	t.Setenv("SHELL", "/bin/bash")
	t.Setenv("HOME", home)
	created, err := m.Create(Spec{
		Workspace: "workspaces/w", Dir: t.TempDir(), Size: &nodev1.TerminalSize{Cols: 80, Rows: 24},
		Script: &nodev1.ProjectScript{Id: "s1", Name: "s", Command: "echo ran-$((6*7))"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tt := &tmuxTerminal{t: t, m: m, st: st, name: created.Name}
	tt.term, _ = m.Get(created.Name)
	tt.waitScreen("ran-42")
	if screen := tt.screen(); strings.Count(screen, "echo ran-") != 1 || !strings.Contains(screen, "ready> echo ran-") {
		t.Errorf("the command is not shown once, at the prompt:\n%s", screen)
	}
}

// TestAgentIsTheOneTheNodeFound keeps a shell's startup files from putting
// another CLI of the same name first.
func TestAgentIsTheOneTheNodeFound(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("zsh not installed")
	}
	cli := func(says string) string {
		dir := filepath.Join(t.TempDir(), "it's a dir")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "agentcli"), []byte("#!/bin/sh\necho "+says+"; sleep 20\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshenv"), []byte(`PATH="`+cli("wrong-one")+`:$PATH"`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m, st := newTmuxManager(t)
	t.Setenv("SHELL", zsh)
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", home)
	t.Setenv("PATH", cli("right-one")+":"+os.Getenv("PATH"))
	created, err := m.Create(Spec{
		Workspace: "workspaces/w", Dir: t.TempDir(), Size: &nodev1.TerminalSize{Cols: 80, Rows: 24},
		Agent: &nodev1.Agent{Id: "a", Title: "A"}, Argv: []string{"agentcli"},
	})
	if err != nil {
		t.Fatal(err)
	}
	tt := &tmuxTerminal{t: t, m: m, st: st, name: created.Name}
	tt.term, _ = m.Get(created.Name)
	tt.waitScreen("-one")
	if screen := tt.screen(); !strings.Contains(screen, "right-one") {
		t.Errorf("ran another CLI:\n%s", screen)
	}
}
