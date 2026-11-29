package codex

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

// fakeCodex builds fakecodex and has it log what it receives.
func fakeCodex(t *testing.T) (*Driver, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "codex")
	if out, err := exec.Command("go", "build", "-o", bin, "../../../hub/testdata/fakecodex").CombinedOutput(); err != nil {
		t.Fatalf("build fakecodex: %v\n%s", err, out)
	}
	log := filepath.Join(dir, "fakecodex.jsonl")
	t.Setenv("FAKECODEX_LOG", log)
	return &Driver{Bin: bin}, log
}

// TestProbe runs Probe against fakecodex, whose model/list pages.
func TestProbe(t *testing.T) {
	d, log := fakeCodex(t)
	agent, err := d.Probe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if agent.Id != "codex" || agent.Version != "codex-cli 0.172.0" || len(agent.Models) != 14 || !agent.SupportsPlan || agent.Warning == "" {
		t.Fatalf("agent %v", agent)
	}
	var modeIDs []string
	for _, m := range agent.Modes {
		modeIDs = append(modeIDs, m.Id)
	}
	if !slices.Equal(modeIDs, []string{"read-only", "default", "auto", "full-access"}) || agent.DefaultMode != "default" {
		t.Errorf("modes %v, default %q", modeIDs, agent.DefaultMode)
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if pages := strings.Count(string(data), `"method":"model/list"`); pages != 3 {
		t.Errorf("%d model/list pages", pages)
	}
}

// TestFakeTurn runs a turn that asks to approve a command.
func TestFakeTurn(t *testing.T) {
	d, log := fakeCodex(t)
	conn, err := d.Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Model: "gpt-5.5", Mode: "default", Options: map[string]string{optEffort: "high", optServiceTier: "priority"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Send("run ls")
	var text strings.Builder
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Upsert:
			if p := ev.Item.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
				if len(p.Options) != 5 || p.Options[4].Label != "拒绝并停止" {
					t.Fatalf("prompt options %v", p.Options)
				}
				if err := conn.Answer(ev.Item, "accept", ""); err != nil {
					t.Fatal(err)
				}
			}
		case driver.Delta:
			text.WriteString(ev.Text)
		case driver.TurnEnded:
			if ev.Err != nil || ev.Usage.InputTokens != 1200 {
				t.Fatalf("turn ended %+v", ev)
			}
			if !strings.Contains(text.String(), "file.txt") {
				t.Fatalf("streamed %q", text.String())
			}
			data, _ := os.ReadFile(log)
			if !strings.Contains(string(data), `"serviceTier":"priority"`) || !strings.Contains(string(data), `"result":{"decision":"accept"}`) {
				t.Fatalf("log %s", data)
			}
			return
		}
	}
	t.Fatalf("events closed: %v", conn.Err())
}
