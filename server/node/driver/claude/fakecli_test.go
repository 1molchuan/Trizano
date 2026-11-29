package claude

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver"
)

// fakeClaude builds the hub's fake claude CLI, which logs to the returned file.
func fakeClaude(t *testing.T) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin = filepath.Join(dir, "claude")
	cmd := exec.Command("go", "build", "-o", bin, "../../../hub/testdata/fakeclaude")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build fakeclaude: %v", err)
	}
	log = filepath.Join(dir, "log.jsonl")
	t.Setenv("FAKECLAUDE_LOG", log)
	return bin, log
}

func TestProbe(t *testing.T) {
	bin, log := fakeClaude(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	agent, err := (&Driver{Bin: bin}).Probe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if agent.Id != "claude" || agent.Warning != "" || len(agent.Models) != 3 || len(agent.Modes) != 5 {
		t.Fatalf("agent %v", agent)
	}
	if effort := optionsOf(agent.Models[1])[optEffort]; effort.DefaultValue != "high" {
		t.Fatalf("opus effort %v", effort)
	}
	records := logRecords(t, log)
	if argv := records[0]["argv"].([]any); !slices.Contains(argv, "--no-session-persistence") {
		t.Fatalf("argv %v", argv)
	}
	if len(records) != 3 {
		t.Fatalf("log %v", records)
	}
}

func TestProbeFails(t *testing.T) {
	if _, err := (&Driver{Bin: "/bin/false"}).Probe(context.Background()); err == nil {
		t.Fatal("probed a CLI that exits at once")
	}
}

// TestStart runs a conversation against the fake CLI: the settings reach its
// command line, ultracode its flag settings, and Apply its mode.
func TestStart(t *testing.T) {
	bin, log := fakeClaude(t)
	spec := driver.Spec{Cwd: t.TempDir(), Settings: driver.Settings{
		Model: "claude-opus-5-5[1m]", Mode: "default", Plan: true,
		Options: map[string]string{optEffort: "high", optFast: "true", optUltracode: "true"},
	}}
	conn, err := (&Driver{Bin: bin}).Start(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Send("hello"); err != nil {
		t.Fatal(err)
	}
	var handle string
	var catalog driver.Catalog
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Handle:
			if handle == "" {
				handle = ev.Value
			} else if ev.Value != handle {
				t.Fatalf("handle %s after %s", ev.Value, handle)
			}
		case driver.Catalog:
			catalog = ev
		case driver.Upsert:
			if n := ev.Item.GetNotice(); n != nil {
				t.Fatalf("notice %v", n)
			}
		}
		if _, ok := ev.(driver.TurnEnded); ok {
			break
		}
	}
	if len(handle) != 36 || len(catalog.Models) != 3 {
		t.Fatalf("handle %q, catalog %v", handle, catalog)
	}

	records := logRecords(t, log)
	argv := records[0]["argv"].([]any)
	if i := slices.Index(argv, "--model"); i < 0 || argv[i+1] != "claude-opus-5-5[1m]" || argv[i+2] != "--effort" || argv[i+3] != "high" ||
		argv[i+4] != "--fast-mode" || argv[i+5] != "on" || argv[i+6] != "--permission-mode" || argv[i+7] != "plan" {
		t.Fatalf("argv %v", argv)
	}
	var subtypes []string
	for _, r := range records[1:] {
		subtypes = append(subtypes, r["request"].(map[string]any)["subtype"].(string))
	}
	// get_context_usage may follow, after the turn.
	if want := []string{"initialize", "get_settings", "apply_flag_settings"}; len(subtypes) < 3 || !slices.Equal(subtypes[:3], want) {
		t.Fatalf("control requests %v", subtypes)
	}

	next := spec.Settings
	next.Mode, next.Plan = "acceptEdits", false
	if err := <-conn.Apply(next); err != nil {
		t.Fatal(err)
	}
	for ev := range conn.Events() {
		if s, ok := ev.(driver.Selection); ok && s.Mode == "acceptEdits" && !*s.Plan {
			return
		}
	}
	t.Fatal("no selection of acceptEdits")
}

func logRecords(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []map[string]any
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var m map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

// TestPlanApproval accepts a plan with the suggestion: the CLI leaves plan
// mode for acceptEdits and the conn reports it.
func TestPlanApproval(t *testing.T) {
	bin, _ := fakeClaude(t)
	spec := driver.Spec{Cwd: t.TempDir(), Settings: driver.Settings{Model: "default", Mode: "default", Plan: true}}
	conn, err := (&Driver{Bin: bin}).Start(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Send("plan: edit the file"); err != nil {
		t.Fatal(err)
	}
	var left bool
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Upsert:
			if p := ev.Item.GetPrompt(); p.GetKind() == nodev1.PromptKind_PROMPT_KIND_PLAN {
				if p.Body != "edit the file" || len(p.Options) != 3 {
					t.Fatalf("plan prompt %v", p)
				}
				if err := conn.Answer(ev.Item, optionAllowAlways, ""); err != nil {
					t.Fatal(err)
				}
			}
		case driver.Selection:
			left = left || (ev.Mode == "acceptEdits" && !*ev.Plan)
		case driver.TurnEnded:
			if ev.Err != nil || !left {
				t.Fatalf("turn ended with %v, left plan mode %v", ev.Err, left)
			}
			return
		}
	}
	t.Fatal("events ended before the turn")
}
