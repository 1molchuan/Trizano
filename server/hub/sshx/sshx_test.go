package sshx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestConfigHosts(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	os.Mkdir(filepath.Join(dir, "config.d"), 0o700)
	write("config.d/extra", "Host extra\n  HostName 10.0.0.9\n")
	config := write("config", `# comment
Include config.d/*

Host vps-hk vps-hk-alias
    HostName 203.0.113.5
    User root
    Port 2222

Host *.internal !bad
    User nobody

Host=jump
  HostName=jump.example.com

Match host foo
  User ignored

Host vps-hk
  HostName overridden.example.com
`)
	got, err := ConfigHosts(config)
	if err != nil {
		t.Fatal(err)
	}
	want := []Host{
		{Alias: "extra", HostName: "10.0.0.9"},
		{Alias: "vps-hk", HostName: "203.0.113.5", User: "root", Port: "2222"},
		{Alias: "vps-hk-alias", HostName: "203.0.113.5", User: "root", Port: "2222"},
		{Alias: "jump", HostName: "jump.example.com"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"plain":            "'plain'",
		"it's":             `'it'\''s'`,
		"~/.1molchuan/bin": "~/'.1molchuan/bin'",
		"/abs path":        "'/abs path'",
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestArgsDoubleDashBeforeHost(t *testing.T) {
	c := &Client{ControlDir: "/tmp/c"}
	args := c.Args("vps-1", "uname -sm")
	n := len(args)
	if n < 3 || args[n-3] != "--" || args[n-2] != "vps-1" || args[n-1] != "uname -sm" {
		t.Fatalf("expected '-- host cmd' at tail, got %v", args)
	}
}
