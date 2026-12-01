package nodes

import "testing"

func TestNodeSshHost(t *testing.T) {
	if got := (&Node{id: "vps", dialer: &RemoteDialer{Host: "vps-hk"}}).proto(); got.SshHost != "vps-hk" || got.WslDistro != "" || got.Transport != "ssh vps-hk" {
		t.Errorf("ssh node: %v", got)
	}
	if got := (&Node{id: "win", dialer: &RemoteDialer{Host: "win-pc", Distro: "Ubuntu"}}).proto(); got.SshHost != "win-pc" || got.WslDistro != "Ubuntu" || got.Transport != "ssh win-pc · WSL Ubuntu" {
		t.Errorf("ssh WSL node: %v", got)
	}
	if got := (&Node{id: "wsl", dialer: &RemoteDialer{Distro: "Ubuntu"}}).proto(); got.SshHost != "" || got.WslDistro != "Ubuntu" || got.Transport != "WSL Ubuntu" {
		t.Errorf("local WSL node: %v", got)
	}
	if got := (&Node{id: "local", dialer: LocalDialer{}}).proto(); got.SshHost != "" {
		t.Errorf("local node: ssh_host %q, want empty", got.SshHost)
	}
}
