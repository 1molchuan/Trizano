package nodes

import "testing"

func TestNodeSshHost(t *testing.T) {
	if got := (&Node{id: "vps", dialer: &SSHDialer{Host: "vps-hk"}}).proto(); got.SshHost != "vps-hk" {
		t.Errorf("ssh node: ssh_host %q, want vps-hk", got.SshHost)
	}
	if got := (&Node{id: "local", dialer: LocalDialer{}}).proto(); got.SshHost != "" {
		t.Errorf("local node: ssh_host %q, want empty", got.SshHost)
	}
}
