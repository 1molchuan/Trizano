package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/driver"
)

var (
	replayBinOnce sync.Once
	replayBinPath string
	replayBinErr  error
)

func buildFakeACPBin(t *testing.T) string {
	t.Helper()
	replayBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "trizano-fakeacp-*")
		if err != nil {
			replayBinErr = err
			return
		}
		replayBinPath = filepath.Join(dir, "fakeacp")
		cmd := exec.Command("go", "build", "-o", replayBinPath, "../../../hub/testdata/fakeacp")
		cmd.Stderr = os.Stderr
		replayBinErr = cmd.Run()
	})
	if replayBinErr != nil {
		t.Fatalf("build fakeacp: %v", replayBinErr)
	}
	return replayBinPath
}

func replayDriver(t *testing.T, agentID, fixture, version string) (*Driver, string, string) {
	t.Helper()
	bin := buildFakeACPBin(t)
	dir := t.TempDir()
	logPath := filepath.Join(dir, "log.jsonl")
	argsLog := filepath.Join(dir, "args.json")
	fixturePath, err := filepath.Abs(filepath.Join("testdata", "real", fixture))
	if err != nil {
		t.Fatal(err)
	}
	a := agentByID(agentID)
	a.Command = bin
	t.Setenv("FAKEACP_VERSION", version)
	a.Env = append(append([]string(nil), a.Env...),
		"FAKEACP_REPLAY="+fixturePath,
		"FAKEACP_LOG="+logPath,
		"FAKEACP_ARGS_LOG="+argsLog,
	)
	return New(a, filepath.Join(dir, "probe"), "").(*Driver), logPath, argsLog
}

func runReplayTurn(t *testing.T, d *Driver, spec driver.Spec, prompt string) (
	handle string, text string, cat driver.Catalog, sel driver.Selection, ctxUsage driver.Context, ended driver.TurnEnded,
) {
	t.Helper()
	conn, err := d.Start(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.Send(driver.Input{Text: prompt}); err != nil {
		t.Fatal(err)
	}
	var gotTurnEnd bool
	for ev := range conn.Events() {
		switch ev := ev.(type) {
		case driver.Handle:
			handle = ev.Value
		case driver.Catalog:
			if ev.Models != nil {
				cat.Models = ev.Models
			}
			if ev.Modes != nil {
				cat.Modes = ev.Modes
			}
			if ev.Options != nil {
				cat.Options = ev.Options
			}
		case driver.Selection:
			if ev.Model != "" {
				sel.Model = ev.Model
			}
			if ev.Mode != "" {
				sel.Mode = ev.Mode
			}
		case driver.Upsert:
			if m := ev.Item.GetText(); m != nil {
				text = m.Text
			}
		case driver.Context:
			ctxUsage = ev
		case driver.TurnEnded:
			ended = ev
			gotTurnEnd = true
			// Allow a brief trailing notification (e.g. Kimi usage_update after prompt result).
			go func() {
				time.Sleep(50 * time.Millisecond)
				conn.Close()
			}()
		}
	}
	if !gotTurnEnd {
		t.Fatalf("stream ended without TurnEnded (conn.Err=%v)", conn.Err())
	}
	return
}

func TestKimiReplay(t *testing.T) {
	d, logPath, _ := replayDriver(t, "kimi", "kimi_01_text.jsonl", "2.9.0")
	handle, text, cat, sel, ctxUsage, ended := runReplayTurn(t, d, driver.Spec{Cwd: t.TempDir()}, "只回复 OK")

	if handle != "session_5e3a8d11-e83f-43dd-a106-3f3e56abd183" {
		t.Errorf("handle = %q", handle)
	}
	if text != "OK" {
		t.Errorf("text = %q, want OK", text)
	}
	if ended.Err != nil {
		t.Errorf("turn err = %v", ended.Err)
	}
	if ended.Usage.InputTokens != 0 || ended.Usage.OutputTokens != 0 {
		t.Errorf("kimi prompt result has no usage, got %+v", ended.Usage)
	}
	if ctxUsage.UsedTokens != 13103 || ctxUsage.WindowTokens != 128000 {
		t.Errorf("context = %+v, want {13103, 128000}", ctxUsage)
	}
	if len(cat.Models) != 2 || sel.Model != "deepseek-flash" || sel.Mode != "default" {
		t.Errorf("models=%v sel=%+v", idsOf(cat.Models), sel)
	}
	// Verify thinking config option (id="thinking", category="thought_level") is attached to current model.
	if len(cat.Models[0].Options) != 1 || cat.Models[0].Options[0].Id != "thinking" || cat.Models[0].Options[0].Role != nodev1.OptionRole_OPTION_ROLE_REASONING {
		t.Errorf("thinking option = %v", cat.Models[0].Options)
	}
	// Verify clientCapabilities.session.notices was advertised in initialize.
	rawLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rawLog, []byte(`"notices":{}`)) {
		t.Errorf("initialize missing session.notices capability: %s", rawLog)
	}
}

func TestGrokReplay(t *testing.T) {
	d, _, _ := replayDriver(t, "grok", "grok_01_text.jsonl", "grok 1.0.104")
	handle, text, cat, sel, _, ended := runReplayTurn(t, d, driver.Spec{Cwd: t.TempDir()}, "只回复 OK")

	if handle != "01a24a6f-7649-7ca0-b223-0be8392dbcbd" {
		t.Errorf("handle = %q", handle)
	}
	if text != "OK" {
		t.Errorf("text = %q, want OK", text)
	}
	if ended.Err != nil {
		t.Errorf("turn err = %v", ended.Err)
	}
	// Cumulative usage comes from result._meta.usage (inputTokens inclusive of cache).
	if ended.Usage.InputTokens != 12047 || ended.Usage.OutputTokens != 2 {
		t.Errorf("usage = %+v, want input=12047 output=2", ended.Usage)
	}
	if len(cat.Models) != 4 || sel.Model != "deepseek-flash" {
		t.Errorf("models=%v sel=%+v", idsOf(cat.Models), sel)
	}
	if !slices.Equal(idsOf(cat.Modes), []string{"default", "plan", "yolo"}) || sel.Mode != "default" {
		t.Errorf("synthetic modes=%v sel.Mode=%q, want [default plan yolo] default", idsOf(cat.Modes), sel.Mode)
	}
	wantLevels := []nodev1.ModeLevel{
		nodev1.ModeLevel_MODE_LEVEL_AUTO,
		nodev1.ModeLevel_MODE_LEVEL_READ_ONLY,
		nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS,
	}
	for i, want := range wantLevels {
		if cat.Modes[i].Level != want {
			t.Errorf("grok mode %q level = %v, want %v", cat.Modes[i].Id, cat.Modes[i].Level, want)
		}
	}

	// Verify Grok Subcommand stays after LaunchMode.Args and --add-dir.
	grokAgent := agentByID("grok")
	gotPlanArgs := buildLaunchArgs(grokAgent, []string{"/extra/dir"}, grokAgent.launchMode("plan"))
	wantPlanArgs := []string{"--no-auto-update", "--permission-mode", "plan", "--add-dir", "/extra/dir", "agent", "stdio"}
	if !slices.Equal(gotPlanArgs, wantPlanArgs) {
		t.Errorf("grok plan launch args = %v, want %v", gotPlanArgs, wantPlanArgs)
	}

	// Verify Grok Probe appends Subcommand ("agent", "stdio").
	dProbe, _, probeArgsLog := replayDriver(t, "grok", "grok_01_text.jsonl", "grok 1.0.104")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := dProbe.Probe(ctx); err != nil {
		t.Fatalf("grok Probe: %v", err)
	}
	rawArgs, err := os.ReadFile(probeArgsLog)
	if err != nil {
		t.Fatal(err)
	}
	var gotProbeArgs []string
	if err := json.Unmarshal(rawArgs, &gotProbeArgs); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotProbeArgs, []string{"--no-auto-update", "agent", "stdio"}) {
		t.Errorf("grok probe args = %v, want [--no-auto-update agent stdio]", gotProbeArgs)
	}

	// Verify yolo mode injects _meta.yoloMode=true into session/new.
	dYolo, logPath, _ := replayDriver(t, "grok", "grok_01_text.jsonl", "grok 1.0.104")
	_, _, _, selYolo, _, _ := runReplayTurn(t, dYolo, driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Mode: "yolo"},
	}, "只回复 OK")
	if selYolo.Mode != "yolo" {
		t.Errorf("yolo sel.Mode = %q, want yolo", selYolo.Mode)
	}
	rawLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rawLog, []byte(`"yoloMode":true`)) {
		t.Errorf("session/new missing _meta.yoloMode=true: %s", rawLog)
	}
}

func TestOmpReplay(t *testing.T) {
	d, _, argsLog := replayDriver(t, "omp", "omp_01_text.jsonl", "omp/19.4.5")
	handle, text, cat, sel, ctxUsage, ended := runReplayTurn(t, d, driver.Spec{
		Cwd:      t.TempDir(),
		Settings: driver.Settings{Model: "deepseek/deepseek-flash"},
	}, "只回复 OK")

	if handle != "01a24a68-a1d0-77be-a987-0ec49a0c75a8" {
		t.Errorf("handle = %q", handle)
	}
	if text != "OK" {
		t.Errorf("text = %q, want OK", text)
	}
	if ended.Err != nil || ended.Usage.InputTokens != 10980 || ended.Usage.OutputTokens != 2 {
		t.Errorf("turn ended = %+v", ended)
	}
	if ctxUsage.UsedTokens != 10980 || ctxUsage.WindowTokens != 1000000 {
		t.Errorf("context = %+v", ctxUsage)
	}
	if sel.Model != "deepseek/deepseek-flash" || !slices.Equal(idsOf(cat.Modes), []string{"default", "plan"}) {
		t.Errorf("sel=%+v modes=%v", sel, idsOf(cat.Modes))
	}

	// Verify Probe passes --session-dir <probeDir>.
	dProbe, _, probeArgsLog := replayDriver(t, "omp", "omp_01_text.jsonl", "omp/19.4.5")
	_ = argsLog
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := dProbe.Probe(ctx); err != nil {
		t.Fatalf("omp Probe: %v", err)
	}
	rawArgs, err := os.ReadFile(probeArgsLog)
	if err != nil {
		t.Fatal(err)
	}
	var gotArgs []string
	if err := json.Unmarshal(rawArgs, &gotArgs); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotArgs, []string{"acp", "--session-dir", dProbe.probeDir}) {
		t.Errorf("omp probe args = %v, want [acp --session-dir %s]", gotArgs, dProbe.probeDir)
	}
}

func TestHermesReplay(t *testing.T) {
	d, _, _ := replayDriver(t, "hermes", "hermes_01_text.jsonl", "Hermes Agent v0.23.6")
	handle, text, cat, sel, ctxUsage, ended := runReplayTurn(t, d, driver.Spec{Cwd: t.TempDir()}, "只回复 OK")

	if handle != "local-87f1f0db844e9fec5d747e6e6a4900313213714fec063f9ed4edab3a42ccce07" {
		t.Errorf("handle = %q", handle)
	}
	if text != "OK" {
		t.Errorf("text = %q, want OK", text)
	}
	if ended.Err != nil || ended.Usage.InputTokens != 10959 || ended.Usage.OutputTokens != 2 {
		t.Errorf("turn ended = %+v", ended)
	}
	if ctxUsage.UsedTokens != 10961 || ctxUsage.WindowTokens != 1048576 {
		t.Errorf("context = %+v", ctxUsage)
	}
	if sel.Model != "deepseek:deepseek-flash" || sel.Mode != "ask" || !slices.Equal(idsOf(cat.Modes), []string{"ask", "workspace_session", "session"}) {
		t.Errorf("sel=%+v modes=%v", sel, idsOf(cat.Modes))
	}

	// Verify Hermes usage from real/hermes/06-resume.jsonl L258: thoughtTokens is
	// already included in outputTokens and must not be double-counted.
	in, out, cr, cw := normalizeACPUsage(agentByID("hermes").InputTokensExcludeCache, &promptUsage{
		InputTokens:      450,
		OutputTokens:     217,
		ThoughtTokens:    210,
		CachedReadTokens: 21504,
		TotalTokens:      22171,
	})
	if in != 21954 || out != 217 || cr != 21504 || cw != 0 {
		t.Errorf("hermes normalized usage = (%d,%d,%d,%d), want (21954,217,21504,0)", in, out, cr, cw)
	}
}

func TestZCodeHandshakeReplay(t *testing.T) {
	d, _, _ := replayDriver(t, "zcode", "zcode_01_handshake.jsonl", "0.106.0")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	agent, err := d.Probe(ctx)
	if err != nil {
		t.Fatalf("zcode Probe: %v", err)
	}
	if agent.Version != "0.106.0" || len(agent.Models) != 1 || agent.DefaultMode != "yolo" {
		t.Fatalf("zcode agent = %v", agent)
	}
	if !slices.Equal(idsOf(agent.Modes), []string{"plan", "build", "edit", "guarded", "yolo"}) {
		t.Errorf("zcode modes = %v", idsOf(agent.Modes))
	}
	if !slices.Equal(d.Interactive(), []string{"zcode-acp"}) {
		t.Errorf("zcode Interactive() = %v, want [zcode-acp]", d.Interactive())
	}
}

func TestNewAgentModeLevels(t *testing.T) {
	cases := []struct {
		agent string
		mode  string
		want  nodev1.ModeLevel
	}{
		{"kimi", "default", nodev1.ModeLevel_MODE_LEVEL_ASK},
		{"kimi", "plan", nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		{"kimi", "yolo", nodev1.ModeLevel_MODE_LEVEL_AUTO},
		{"kimi", "auto", nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},

		{"grok", "default", nodev1.ModeLevel_MODE_LEVEL_AUTO},
		{"grok", "plan", nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},

		{"hermes", "ask", nodev1.ModeLevel_MODE_LEVEL_ASK},
		{"hermes", "workspace_session", nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
		{"hermes", "session", nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},

		{"zcode", "plan", nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
		{"zcode", "build", nodev1.ModeLevel_MODE_LEVEL_ASK},
		{"zcode", "edit", nodev1.ModeLevel_MODE_LEVEL_ACCEPT_EDITS},
		{"zcode", "guarded", nodev1.ModeLevel_MODE_LEVEL_AUTO},
		{"zcode", "yolo", nodev1.ModeLevel_MODE_LEVEL_FULL_ACCESS},

		{"omp", "default", nodev1.ModeLevel_MODE_LEVEL_ASK},
		{"omp", "plan", nodev1.ModeLevel_MODE_LEVEL_READ_ONLY},
	}
	for _, tc := range cases {
		t.Run(tc.agent+"/"+tc.mode, func(t *testing.T) {
			got := modeLevel(agentByID(tc.agent).ModeLevels, tc.mode)
			if got != tc.want {
				t.Fatalf("modeLevel(%s, %q) = %v, want %v", tc.agent, tc.mode, got, tc.want)
			}
		})
	}
}

func TestNoticeUpdate(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "real", "kimi_08_notice.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	c := newConn(nil, nil, driver.Spec{})
	c.agent = agentByID("kimi")
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var row struct {
			Dir string          `json:"dir"`
			Msg json.RawMessage `json:"msg"`
		}
		if json.Unmarshal(sc.Bytes(), &row) != nil || row.Dir != "<<" {
			continue
		}
		if err := c.peer.Dispatch(row.Msg, c); err != nil {
			t.Fatal(err)
		}
	}
	close(c.events)

	var notices []*nodev1.Notice
	for ev := range c.events {
		if up, ok := ev.(driver.Upsert); ok {
			if n := up.Item.GetNotice(); n != nil {
				notices = append(notices, n)
			}
		}
	}
	if len(notices) != 1 {
		t.Fatalf("got %d notices: %v", len(notices), notices)
	}
	if notices[0].Level != nodev1.NoticeLevel_NOTICE_LEVEL_WARNING ||
		!strings.Contains(notices[0].Text, "Model request failed; retrying (attempt 2)") ||
		!strings.Contains(notices[0].Text, "rate_limit") {
		t.Fatalf("notice = %v", notices[0])
	}
}

func TestIdleStreamClosesOnAutonomousTurn(t *testing.T) {
	// 1. Kimi autonomous turn ends with session/update usage_update while idle.
	f, err := os.Open(filepath.Join("testdata", "real", "kimi_07_autonomous.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	c := newConn(nil, nil, driver.Spec{})
	c.agent = agentByID("kimi")
	c.sessionID = "session_a426d1eb-e39d-4d8f-b23a-5b0095069aa4"
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var row struct {
			Dir string          `json:"dir"`
			Msg json.RawMessage `json:"msg"`
		}
		if json.Unmarshal(sc.Bytes(), &row) != nil || row.Dir != "<<" {
			continue
		}
		// Skip the RPC error response for the concurrent prompt in the recording;
		// only dispatch the agent notifications.
		var m struct {
			Method string `json:"method"`
		}
		if json.Unmarshal(row.Msg, &m) != nil || m.Method == "" {
			continue
		}
		if err := c.peer.Dispatch(row.Msg, c); err != nil {
			t.Fatal(err)
		}
	}
	close(c.events)

	var lastText *nodev1.AssistantText
	for ev := range c.events {
		if up, ok := ev.(driver.Upsert); ok {
			if txt := up.Item.GetText(); txt != nil {
				lastText = txt
			}
		}
	}
	if lastText == nil {
		t.Fatal("expected assistant text item from autonomous turn")
	}
	if lastText.Streaming {
		t.Fatalf("expected idle stream to close on usage_update, still Streaming=true (text=%q)", lastText.Text)
	}
	if !strings.Contains(lastText.Text, "bg_done") {
		t.Fatalf("unexpected autonomous turn text: %q", lastText.Text)
	}

	// 2. Grok autonomous turn ends with top-level _x.ai/session_notification turn_completed while idle.
	cg := newConn(nil, nil, driver.Spec{})
	cg.agent = agentByID("grok")
	cg.sessionID = "01a24a70-be0e-7982-9d25-472d6c7807fa"
	for _, line := range []string{
		`{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"01a24a70-be0e-7982-9d25-472d6c7807fa","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"后台完成"}}}}`,
		`{"jsonrpc":"2.0","method":"_x.ai/session_notification","params":{"sessionId":"01a24a70-be0e-7982-9d25-472d6c7807fa","update":{"sessionUpdate":"turn_completed","prompt_id":"task-completed-1","stop_reason":"end_turn"}}}`,
	} {
		if err := cg.peer.Dispatch([]byte(line), cg); err != nil {
			t.Fatal(err)
		}
	}
	close(cg.events)
	var grokText *nodev1.AssistantText
	for ev := range cg.events {
		if up, ok := ev.(driver.Upsert); ok {
			if txt := up.Item.GetText(); txt != nil {
				grokText = txt
			}
		}
	}
	if grokText == nil || grokText.Streaming || grokText.Text != "后台完成" {
		t.Fatalf("grok idle stream = %v, want closed text '后台完成'", grokText)
	}
}

func TestGrokExitPlanModeRejected(t *testing.T) {
	w := &captureWriter{}
	c := newConn(w, nil, driver.Spec{})
	c.agent = agentByID("grok")

	// Reverse RPC shape from real/grok/11-plan-exit-reject.jsonl L431.
	req := `{"jsonrpc":"2.0","id":0,"method":"_x.ai/exit_plan_mode","params":{"sessionId":"01a24a8f-31cd-7c93-bb47-21999c65760b","toolCallId":"call_00_ET_FpHnz2bQHzZVsTYKkfdJ1713","planContent":"# Plan"}}`
	if err := c.peer.Dispatch([]byte(req), c); err != nil {
		t.Fatalf("dispatch _x.ai/exit_plan_mode: %v", err)
	}
	if len(w.lines) != 1 {
		t.Fatalf("got %d replies, want 1: %v", len(w.lines), w.lines)
	}
	if w.lines[0]["error"] != nil {
		t.Fatalf("unexpected error reply: %v", w.lines[0])
	}
	res, ok := w.lines[0]["result"].(map[string]any)
	if !ok || res["approved"] != false || res["abandoned"] != false {
		t.Fatalf("reply result = %v, want {approved:false, abandoned:false}", w.lines[0]["result"])
	}
}
