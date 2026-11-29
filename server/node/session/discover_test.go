package session

import (
	"os"
	"path/filepath"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

func TestDiscoverAndImportNativeSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	drv := &steerFakeDriver{id: "claude", nativeSteer: true}
	mgr, wsDir := openWave2Mgr(t, drv)

	// Write a fake Claude Code native transcript matching wsDir.
	claudeDir := filepath.Join(home, ".claude", "projects", "-tmp-ws")
	if err := os.MkdirAll(claudeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	claudeFile := filepath.Join(claudeDir, "11111111-2222-3333-4444-555555555555.jsonl")
	claudeContent := `{"type":"user","uuid":"u1","sessionId":"11111111-2222-3333-4444-555555555555","cwd":` + jsonQuote(wsDir) + `,"timestamp":"2026-11-29T10:00:00Z","message":{"role":"user","content":"Audit auth middleware"}}
{"type":"assistant","uuid":"a1","sessionId":"11111111-2222-3333-4444-555555555555","cwd":` + jsonQuote(wsDir) + `,"timestamp":"2026-11-29T10:00:05Z","message":{"role":"assistant","content":[{"type":"text","text":"Checked auth middleware; looks solid."}]}}
`
	if err := os.WriteFile(claudeFile, []byte(claudeContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write a fake Codex native transcript matching wsDir.
	codexDir := filepath.Join(home, ".codex", "sessions", "2026", "11", "29")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	codexFile := filepath.Join(codexDir, "rollout-2026-11-29.jsonl")
	codexContent := `{"timestamp":"2026-11-29T11:00:00Z","type":"session_meta","payload":{"id":"codex-native-42","cwd":` + jsonQuote(wsDir) + `}}
{"timestamp":"2026-11-29T11:00:01Z","type":"event_msg","payload":{"type":"user_message","message":"Optimize SQLite query"}}
{"timestamp":"2026-11-29T11:00:03Z","type":"event_msg","payload":{"type":"agent_message","message":"Added index on usage_records."}}
`
	if err := os.WriteFile(codexFile, []byte(codexContent), 0o644); err != nil {
		t.Fatal(err)
	}

	found, err := mgr.DiscoverNative(t.Context(), "workspaces/w")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 {
		t.Fatalf("discovered = %d (%+v), want 2", len(found), found)
	}

	// Import the Claude native session.
	imported, count, err := mgr.ImportNative(t.Context(), &nodev1.ImportNativeSessionRequest{
		Workspace: "workspaces/w",
		Agent:     "claude",
		NativeId:  "11111111-2222-3333-4444-555555555555",
	})
	if err != nil {
		t.Fatal(err)
	}
	if count < 2 || imported.Title != "Audit auth middleware" {
		t.Fatalf("imported = %+v count=%d", imported, count)
	}

	// Re-discover marks it already_imported.
	found2, err := mgr.DiscoverNative(t.Context(), "workspaces/w")
	if err != nil {
		t.Fatal(err)
	}
	var matched bool
	for _, f := range found2 {
		if f.NativeId == "11111111-2222-3333-4444-555555555555" && f.AlreadyImported && f.ImportedSession == imported.Name {
			matched = true
		}
	}
	if !matched {
		t.Fatalf("expected already_imported match in %+v", found2)
	}

	// Append a second turn on disk and refresh (observe).
	extra := `{"type":"user","uuid":"u2","sessionId":"11111111-2222-3333-4444-555555555555","cwd":` + jsonQuote(wsDir) + `,"timestamp":"2026-11-29T10:05:00Z","message":{"role":"user","content":"Also check tests"}}
{"type":"assistant","uuid":"a2","sessionId":"11111111-2222-3333-4444-555555555555","cwd":` + jsonQuote(wsDir) + `,"timestamp":"2026-11-29T10:05:05Z","message":{"role":"assistant","content":[{"type":"text","text":"All auth tests pass."}]}}
`
	if err := os.WriteFile(claudeFile, []byte(claudeContent+extra), 0o644); err != nil {
		t.Fatal(err)
	}
	_, added, err := mgr.ImportNative(t.Context(), &nodev1.ImportNativeSessionRequest{
		Workspace: "workspaces/w",
		Agent:     "claude",
		NativeId:  "11111111-2222-3333-4444-555555555555",
		Refresh:   true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if added < 2 {
		t.Fatalf("refresh added = %d, want >= 2", added)
	}
}

func jsonQuote(s string) string {
	b := []byte{'"'}
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' || s[i] == '"' {
			b = append(b, '\\')
		}
		b = append(b, s[i])
	}
	return string(append(b, '"'))
}
