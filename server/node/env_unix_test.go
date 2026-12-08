//go:build !windows

package node

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "dump-env" {
		if err := DumpEnv(os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestLoginEnvUnix(t *testing.T) {
	home := t.TempDir()
	profile := "echo noise\nexport FAKE_LOGIN_KEY=abc\n"
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(profile), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/bash")

	env, err := loginEnv(nil)
	if err != nil {
		t.Fatalf("loginEnv: %v", err)
	}
	if env["FAKE_LOGIN_KEY"] != "abc" {
		t.Fatalf("FAKE_LOGIN_KEY = %q, want %q", env["FAKE_LOGIN_KEY"], "abc")
	}
}
