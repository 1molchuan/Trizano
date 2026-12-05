package service

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestRenderSystemdUnit(t *testing.T) {
	got := renderSystemdUnit(Unit{
		Name: "trizano-carbon",
		Exe:  "/home/dev/.trizano/app/trizano-carbon",
		Args: []string{"--origin", "https://code.example.com", "--data", "/home/dev/my hub/100%"},
	})

	wantContains := []string{
		"Description=Trizano Hub (trizano-carbon)\n",
		"After=network-online.target\n",
		"Wants=network-online.target\n",
		"Type=simple\n",
		`ExecStart=/home/dev/.trizano/app/trizano-carbon --origin https://code.example.com --data "/home/dev/my hub/100%%"` + "\n",
		"Restart=on-failure\n",
		"RestartSec=5\n",
		"WantedBy=default.target\n",
	}
	for _, want := range wantContains {
		if !strings.Contains(got, want) {
			t.Errorf("systemd unit missing %q:\n%s", want, got)
		}
	}

	nodeUnit := renderSystemdUnit(Unit{
		Name: "trizano-h3",
		Exe:  "/home/dev/.trizano/app/trizano-h3",
		Args: []string{"serve"},
	})
	if !strings.Contains(nodeUnit, "Description=Trizano Node (trizano-h3)\n") {
		t.Errorf("node systemd unit missing description:\n%s", nodeUnit)
	}
	if !strings.Contains(nodeUnit, "ExecStart=/home/dev/.trizano/app/trizano-h3 serve\n") {
		t.Errorf("node systemd unit missing ExecStart:\n%s", nodeUnit)
	}
}

func TestRenderLaunchdPlist(t *testing.T) {
	logPath := launchdLogPath("/Users/dev", "trizano-carbon")
	if want := "/Users/dev/Library/Logs/Trizano/trizano-carbon.log"; logPath != want {
		t.Fatalf("launchdLogPath = %q, want %q", logPath, want)
	}
	plistPath := launchdPlistPath("/Users/dev", "trizano-carbon")
	if want := "/Users/dev/Library/LaunchAgents/top.onemolchuan.trizano-carbon.plist"; plistPath != want {
		t.Fatalf("launchdPlistPath = %q, want %q", plistPath, want)
	}

	got := renderLaunchdPlist(Unit{
		Name: "trizano-carbon",
		Exe:  "/Users/dev/.trizano/app/trizano-carbon",
		Args: []string{"--origin", "https://code.example.com?a=1&b=2", "--no-local-node"},
	}, logPath)

	// Verify well-formed XML.
	var v any
	if err := xml.Unmarshal([]byte(got), &v); err != nil {
		t.Fatalf("launchd plist is not valid XML: %v\n%s", err, got)
	}

	wantContains := []string{
		"<key>Label</key>\n  <string>top.onemolchuan.trizano-carbon</string>",
		"<string>/Users/dev/.trizano/app/trizano-carbon</string>",
		"<string>--origin</string>",
		"<string>https://code.example.com?a=1&amp;b=2</string>",
		"<string>--no-local-node</string>",
		"<key>RunAtLoad</key>\n  <true/>",
		"<key>KeepAlive</key>\n  <true/>",
		"<key>StandardOutPath</key>\n  <string>/Users/dev/Library/Logs/Trizano/trizano-carbon.log</string>",
		"<key>StandardErrorPath</key>\n  <string>/Users/dev/Library/Logs/Trizano/trizano-carbon.log</string>",
	}
	for _, want := range wantContains {
		if !strings.Contains(got, want) {
			t.Errorf("launchd plist missing %q:\n%s", want, got)
		}
	}
}
