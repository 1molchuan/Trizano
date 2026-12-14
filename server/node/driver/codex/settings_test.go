package codex

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/1molchuan/trizano/server/node/driver"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestServiceTierInPlanMode(t *testing.T) {
	for tier, wire := range map[string]string{"fast": "priority", "priority": "priority", "ultrafast": "ultrafast"} {
		settings := driver.Settings{Plan: true, Options: map[string]string{optServiceTier: tier}}
		start := threadParams(driver.Spec{Settings: settings})
		update := settingsParams("thread", settings, "model")
		turn := turnParams("thread", textInput("hi"), settings, "model", "auto")
		if start.ServiceTier != wire || update.ServiceTier != wire || turn.ServiceTier != wire || turn.CollaborationMode.Mode != "plan" {
			t.Errorf("incorrect tier in Plan mode for %q: %v, %v, %v", tier, start, update, turn)
		}
	}
	var n threadSettingsNotification
	if err := json.Unmarshal([]byte(`{"threadSettings":{"serviceTier":"fast"}}`), &n); err != nil {
		t.Fatal(err)
	}
	if got := settingsSelection(&n); got.Plan != nil || got.Options[optServiceTier] != "priority" {
		t.Errorf("partial speed update changed Plan or lost tier: %+v", got)
	}
}

// TestTurnParams pins turn/start for every mode, with and without Plan, at
// Standard and Fast speed.
func TestTurnParams(t *testing.T) {
	var got bytes.Buffer
	for _, mode := range []string{"read-only", "default", "auto", "full-access"} {
		for _, plan := range []bool{false, true} {
			for _, tier := range []string{standardTier, "priority"} {
				s := driver.Settings{Model: "gpt-6.2-sol", Mode: mode, Plan: plan, Options: map[string]string{optEffort: "high", optServiceTier: tier}}
				line, err := json.Marshal(turnParams("th", textInput("hi"), s, "gpt-6.2-sol", "auto"))
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(&got, "%s plan=%v %s\n%s\n", mode, plan, tier, line)
			}
		}
	}
	// No model chosen: collaborationMode needs the thread's.
	line, _ := json.Marshal(turnParams("th", textInput("hi"), driver.Settings{Mode: "default"}, "gpt-6-sol", "auto"))
	fmt.Fprintf(&got, "no model, no options\n%s\n", line)

	const golden = "testdata/turn_start.golden"
	if *update {
		if err := os.WriteFile(golden, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("turn/start params changed; run with -update and review the diff:\n%s", got.Bytes())
	}
}
