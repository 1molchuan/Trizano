package pi

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

func fakePi(t *testing.T) (bin, logPath string) {
	t.Helper()
	dir := t.TempDir()
	name := "pi"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin = filepath.Join(dir, name)
	cmd := exec.Command("go", "build", "-o", bin, "../../../hub/testdata/fakepi")
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("build fakepi: %v", err)
	}
	logPath = filepath.Join(dir, "fakepi.jsonl")
	t.Setenv("FAKEPI_LOG", logPath)
	return bin, logPath
}

func readLog(t *testing.T, path string) []map[string]any {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func TestProbe(t *testing.T) {
	bin, logPath := fakePi(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	agent, err := New("", bin).Probe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if agent.Id != "pi" || agent.Title != "Pi" || agent.Version != "1.8.0" || agent.Warning != "" {
		t.Fatalf("agent = %+v", agent)
	}
	if agent.DefaultModel != "deepseek-custom/deepseek-flash" || agent.DefaultMode != modeDefault {
		t.Fatalf("defaults: model=%q mode=%q", agent.DefaultModel, agent.DefaultMode)
	}
	if len(agent.Modes) != 3 ||
		agent.Modes[0].Id != modeDefault || agent.Modes[0].Level != nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS ||
		agent.Modes[1].Id != modeAsk || agent.Modes[1].Level != nodev1.ModeLevel_MODE_LEVEL_ASK ||
		agent.Modes[2].Id != modeReadOnly || agent.Modes[2].Level != nodev1.ModeLevel_MODE_LEVEL_READ_ONLY {
		t.Fatalf("modes = %+v", agent.Modes)
	}
	if len(agent.Models) != 5 {
		t.Fatalf("models count = %d, want 5", len(agent.Models))
	}

	byID := make(map[string]*nodev1.AgentModel, len(agent.Models))
	for _, m := range agent.Models {
		byID[m.Id] = m
	}
	choiceIDs := func(id string) ([]string, string) {
		m := byID[id]
		if m == nil || len(m.Options) == 0 {
			return nil, ""
		}
		var ids []string
		for _, c := range m.Options[0].Choices {
			ids = append(ids, c.Id)
		}
		return ids, m.Options[0].DefaultValue
	}
	if ids, def := choiceIDs("deepseek/deepseek-flash"); !slices.Equal(ids, []string{"off", "low", "high", "max"}) || def != "low" {
		t.Fatalf("deepseek/deepseek-flash thinking = %v def=%q", ids, def)
	}
	if ids, def := choiceIDs("deepseek/deepseek-v4-pro"); !slices.Equal(ids, []string{"off", "high", "max"}) || def != "high" {
		t.Fatalf("deepseek/deepseek-v4-pro thinking = %v def=%q", ids, def)
	}
	if ids, def := choiceIDs("deepseek-custom/deepseek-flash"); !slices.Equal(ids, []string{"off", "minimal", "low", "medium", "high"}) || def != "low" {
		t.Fatalf("deepseek-custom/deepseek-flash thinking = %v def=%q", ids, def)
	}
	if ids, _ := choiceIDs("openai/gpt-4o-mini"); len(ids) != 0 {
		t.Fatalf("non-reasoning model got thinking choices %v", ids)
	}

	if len(agent.Commands) != 3 || agent.Commands[0].Name != "llama" || agent.Commands[2].Name != "skill:trizano-delegation" {
		t.Fatalf("commands = %+v", agent.Commands)
	}

	recs := readLog(t, logPath)
	argv := recs[0]["argv"].([]any)
	for _, flag := range []string{"--mode", "rpc", "--no-themes", "--no-session", "--offline"} {
		if !slices.Contains(argv, any(flag)) {
			t.Fatalf("probe argv missing %q: %v", flag, argv)
		}
	}
}

func TestTextAndErrorTurns(t *testing.T) {
	bin, _ := fakePi(t)
	conn, err := New("", bin).Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Mode: modeDefault},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	// Turn 1: streaming text + agent_settled + usage.
	if err := conn.Send(driver.Input{Text: "只回复 OK"}); err != nil {
		t.Fatal(err)
	}
	var streamed strings.Builder
	var finalText string
	var ended driver.TurnEnded
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Delta:
			streamed.WriteString(ev.Text)
		case driver.Upsert:
			if txt := ev.Item.GetText(); txt != nil && !txt.Streaming {
				finalText = txt.Text
			}
		case driver.TurnEnded:
			ended = ev
			goto turn1Done
		}
	}
	t.Fatal("events closed before turn 1 settled")
turn1Done:
	if ended.Err != nil {
		t.Fatalf("turn 1 err = %v", ended.Err)
	}
	if streamed.String() != "OK" || finalText != "OK" {
		t.Fatalf("streamed=%q final=%q", streamed.String(), finalText)
	}
	if ended.Usage.InputTokens != 1658 || ended.Usage.OutputTokens != 2 || ended.Usage.CostUSD == 0 || ended.Usage.GenerationDuration != 534*time.Millisecond {
		t.Fatalf("usage = %+v", ended.Usage)
	}

	// Turn 2: 401 error structure.
	if err := conn.Send(driver.Input{Text: "trigger error"}); err != nil {
		t.Fatal(err)
	}
	for ev := range conn.Events() {
		if te, ok := ev.(driver.TurnEnded); ok {
			if te.Err == nil || !strings.Contains(te.Err.Error(), "OpenAI API error (401)") {
				t.Fatalf("turn 2 err = %v, want 401 error", te.Err)
			}
			return
		}
	}
	t.Fatal("events closed before turn 2 settled")
}

func TestAskModeToolApproval(t *testing.T) {
	bin, logPath := fakePi(t)
	guardPath := filepath.Join(t.TempDir(), "trizano-guard.js")
	if err := os.WriteFile(guardPath, GuardScript, 0o644); err != nil {
		t.Fatal(err)
	}

	conn, err := New(guardPath, bin).Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Mode: modeAsk},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := conn.Send(driver.Input{Text: "run tools"}); err != nil {
		t.Fatal(err)
	}

	tools := make(map[string]*nodev1.ToolCall)
	approvals := 0
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Upsert:
			if tc := ev.Item.GetTool(); tc != nil {
				tools[ev.Item.Id] = tc
			}
			if p := ev.Item.GetPrompt(); p != nil && p.State == nodev1.PromptState_PROMPT_STATE_PENDING {
				if p.Kind != nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
					t.Fatalf("prompt kind = %v, want TOOL_APPROVAL", p.Kind)
				}
				linked := tools[p.ToolItem]
				if linked == nil || linked.Kind != nodev1.ToolKind_TOOL_KIND_SHELL || linked.GetShell().GetCommand() == "" {
					t.Fatalf("prompt %s linked tool %q = %+v, want shell tool with command", ev.Item.Id, p.ToolItem, linked)
				}
				approvals++
				opt := optionAllow
				if approvals == 2 {
					opt = optionDeny
				}
				if err := conn.Answer(ev.Item, opt, ""); err != nil {
					t.Fatalf("answer %d: %v", approvals, err)
				}
			}
		case driver.TurnEnded:
			if ev.Err != nil {
				t.Fatalf("turn ended with err: %v", ev.Err)
			}
			goto done
		}
	}
	t.Fatal("events closed before turn ended")
done:
	if approvals != 2 {
		t.Fatalf("approvals = %d, want 2", approvals)
	}
	if r := tools["call_read_1"]; r == nil || r.Kind != nodev1.ToolKind_TOOL_KIND_READ || r.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED {
		t.Fatalf("read tool = %+v", r)
	}
	if b1 := tools["call_bash_1"]; b1 == nil || b1.Kind != nodev1.ToolKind_TOOL_KIND_SHELL ||
		b1.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || b1.Output != "approved_ok\n" || b1.GetShell().GetExitCode() != 0 {
		t.Fatalf("approved bash = %+v", b1)
	}
	if b2 := tools["call_bash_2"]; b2 == nil || b2.Kind != nodev1.ToolKind_TOOL_KIND_SHELL ||
		b2.Status != nodev1.ToolStatus_TOOL_STATUS_FAILED || b2.Output != "Denied by user" {
		t.Fatalf("denied bash = %+v", b2)
	}

	recs := readLog(t, logPath)
	argv := recs[0]["argv"].([]any)
	idx := slices.Index(argv, any("-e"))
	if idx < 0 || idx+1 >= len(argv) || argv[idx+1] != guardPath {
		t.Fatalf("ask mode argv missing -e %s: %v", guardPath, argv)
	}
}

func TestAbort(t *testing.T) {
	bin, logPath := fakePi(t)
	conn, err := New("", bin).Start(context.Background(), driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Mode: modeDefault},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := conn.Send(driver.Input{Text: "count abort"}); err != nil {
		t.Fatal(err)
	}

	interrupted := false
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Delta:
			if !interrupted {
				interrupted = true
				if err := conn.Interrupt(); err != nil {
					t.Fatal(err)
				}
			}
		case driver.TurnEnded:
			if ev.Err != nil {
				t.Fatalf("aborted turn err = %v, want nil", ev.Err)
			}
			goto done
		}
	}
	t.Fatal("events closed before abort settled")
done:
	if !interrupted {
		t.Fatal("never triggered Interrupt")
	}
	var sawAbort bool
	for _, r := range readLog(t, logPath)[1:] {
		if r["type"] == "abort" {
			sawAbort = true
			break
		}
	}
	if !sawAbort {
		t.Fatal("abort command was not sent to pi")
	}
}

func TestResumeSession(t *testing.T) {
	bin, logPath := fakePi(t)
	ws := t.TempDir()
	sessionFile := filepath.Join(ws, "2026-12-06T08-10-20-841Z_01a24a67-6928-771b-8ce7-f4aac1f0bd4b.jsonl")

	conn, err := New("", bin).Start(context.Background(), driver.Spec{
		Cwd:      ws,
		Resume:   sessionFile,
		Settings: driver.Settings{Mode: modeDefault},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if err := conn.Send(driver.Input{Text: "我刚才让你记住的暗号是什么？只回复暗号。"}); err != nil {
		t.Fatal(err)
	}

	var handle string
	var deltas strings.Builder
	var finalText string
	var ended driver.TurnEnded
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Handle:
			handle = ev.Value
		case driver.Delta:
			deltas.WriteString(ev.Text)
		case driver.Upsert:
			if txt := ev.Item.GetText(); txt != nil && !txt.Streaming {
				finalText = txt.Text
			}
		case driver.TurnEnded:
			ended = ev
			goto done
		}
	}
	t.Fatal("events closed before resumed turn settled")
done:
	if handle != sessionFile {
		t.Fatalf("handle = %q, want %q", handle, sessionFile)
	}
	if deltas.String() != "BLUE42" || finalText != "BLUE42" {
		t.Fatalf("deltas=%q final=%q, want BLUE42", deltas.String(), finalText)
	}
	if ended.Err != nil || ended.Usage.InputTokens != 1835 || ended.Usage.CacheReadTokens != 1664 || ended.Usage.OutputTokens != 4 {
		t.Fatalf("ended = %+v", ended)
	}
	recs := readLog(t, logPath)
	argv := recs[0]["argv"].([]any)
	idx := slices.Index(argv, any("--session"))
	if idx < 0 || idx+1 >= len(argv) || argv[idx+1] != sessionFile {
		t.Fatalf("resume argv missing --session %s: %v", sessionFile, argv)
	}
}

func TestImporter(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("PI_CODING_AGENT_DIR", agentDir)

	ws := filepath.Join(t.TempDir(), "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	sessDir := filepath.Join(agentDir, "sessions", encodeCwdRaw(ws))
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		t.Fatal(err)
	}

	// Sanitized fixture from real Pi v3 session recording (06-resume).
	cwdJSON, _ := json.Marshal(ws)
	fixture := strings.Join([]string{
		`{"type":"session","version":3,"id":"01a24a67-6928-771b-8ce7-f4aac1f0bd4b","timestamp":"2026-12-06T08:10:20.841Z","cwd":` + string(cwdJSON) + `}`,
		`{"type":"model_change","id":"3c84ae4a","parentId":null,"timestamp":"2026-12-06T08:10:21.050Z","provider":"deepseek-custom","modelId":"deepseek-flash"}`,
		`{"type":"thinking_level_change","id":"296f988d","parentId":"3c84ae4a","timestamp":"2026-12-06T08:10:21.050Z","thinkingLevel":"low"}`,
		`{"type":"message","id":"15f7a16f","parentId":"296f988d","timestamp":"2026-12-06T08:10:21.068Z","message":{"role":"system","content":"","timestamp":1796544621067}}`,
		`{"type":"message","id":"4e43da60","parentId":"15f7a16f","timestamp":"2026-12-06T08:10:21.068Z","message":{"role":"user","content":[{"type":"text","text":"记住暗号 BLUE42，只回复 OK。"}],"timestamp":1796544621066}}`,
		`{"type":"message","id":"4ad010bb","parentId":"4e43da60","timestamp":"2026-12-06T08:10:22.609Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Remember BLUE42 and reply OK."},{"type":"text","text":"OK"}],"provider":"deepseek-custom","model":"deepseek-flash","stopReason":"stop","timestamp":1796544621079}}`,
		`{"type":"message","id":"f8c37049","parentId":"4ad010bb","timestamp":"2026-12-06T08:10:24.200Z","message":{"role":"user","content":[{"type":"text","text":"我刚才让你记住的暗号是什么？只回复暗号。"}],"timestamp":1796544624197}}`,
		`{"type":"message","id":"b7dfd173","parentId":"f8c37049","timestamp":"2026-12-06T08:10:24.804Z","message":{"role":"assistant","content":[{"type":"text","text":"BLUE42"}],"provider":"deepseek-custom","model":"deepseek-flash","stopReason":"stop","timestamp":1796544624214}}`,
	}, "\n") + "\n"

	sessFile := filepath.Join(sessDir, "2026-12-06T08-10-20-841Z_01a24a67-6928-771b-8ce7-f4aac1f0bd4b.jsonl")
	if err := os.WriteFile(sessFile, []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}

	d := New("", "pi")
	convs, err := d.Conversations(context.Background(), ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(convs) != 1 {
		t.Fatalf("conversations = %+v, want 1", convs)
	}
	if convs[0].Handle != sessFile || convs[0].Cwd != ws || convs[0].Title != "记住暗号 BLUE42，只回复 OK。" {
		t.Fatalf("conv = %+v", convs[0])
	}

	items, err := d.Read(context.Background(), ws, convs[0].Handle)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("items count = %d (%+v), want 5", len(items), items)
	}
	if items[0].GetUser().GetText() != "记住暗号 BLUE42，只回复 OK。" ||
		items[1].GetReasoning().GetText() != "Remember BLUE42 and reply OK." ||
		items[2].GetText().GetText() != "OK" ||
		items[3].GetUser().GetText() != "我刚才让你记住的暗号是什么？只回复暗号。" ||
		items[4].GetText().GetText() != "BLUE42" {
		t.Fatalf("unexpected imported items: %+v", items)
	}
}

func TestPruneToolsAfterTurn(t *testing.T) {
	c := newConn(nil, driver.Spec{}, modeDefault)
	longOut, _ := json.Marshal(strings.Repeat("a", 100<<10))
	feed := func(lines ...string) []driver.Event {
		t.Helper()
		for _, line := range lines {
			if err := c.handle([]byte(line)); err != nil {
				t.Fatal(err)
			}
		}
		var out []driver.Event
		for {
			select {
			case ev := <-c.events:
				out = append(out, ev)
			default:
				return out
			}
		}
	}

	c.beginTurn()
	feed(
		`{"type":"tool_execution_start","toolCallId":"done_1","toolName":"read","args":{"path":"big.log"}}`,
		`{"type":"tool_execution_end","toolCallId":"done_1","toolName":"read","result":{"content":[{"type":"text","text":`+string(longOut)+`}]},"isError":false}`,
		`{"type":"tool_execution_start","toolCallId":"bg_1","toolName":"bash","args":{"command":"tail -f app.log"}}`,
		`{"type":"agent_settled","aborted":false}`,
	)

	if _, ok := c.tools["done_1"]; ok {
		t.Fatalf("finished tool done_1 still retained in c.tools")
	}
	if _, ok := c.tools["bg_1"]; !ok {
		t.Fatalf("running tool bg_1 was pruned from c.tools")
	}

	c.beginTurn()
	events := feed(
		`{"type":"tool_execution_update","toolCallId":"bg_1","toolName":"bash","partialResult":{"content":[{"type":"text","text":"bg line\n"}]}}`,
		`{"type":"tool_execution_end","toolCallId":"bg_1","toolName":"bash","result":{"content":[{"type":"text","text":"bg done"}]},"isError":false}`,
	)
	if len(events) != 2 {
		t.Fatalf("events = %#v, want 2 upserts", events)
	}
	for i, ev := range events {
		call := ev.(driver.Upsert).Item.GetTool()
		if call.Title != "tail -f app.log" || call.Kind != nodev1.ToolKind_TOOL_KIND_SHELL {
			t.Fatalf("event %d bg_1 = %+v, want original title and kind", i, call)
		}
	}
	final := events[1].(driver.Upsert).Item.GetTool()
	if final.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || final.Output != "bg done" {
		t.Fatalf("final bg_1 = %+v", final)
	}
}
