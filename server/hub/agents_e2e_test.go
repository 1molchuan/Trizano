package hub_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

// TestCodexThroughHub starts a Codex session with an effort and Fast through
// the hub, against fakecodex answering from the real probe fixture.
func TestCodexThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "codex"), "./testdata/fakecodex")
	logPath := filepath.Join(t.TempDir(), "fakecodex.jsonl")
	t.Setenv("FAKECODEX_LOG", logPath)
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	a := probedAgent(t, th, "codex", 14)
	if a.Warning == "" || !a.SupportsPlan || a.DefaultModel != "gpt-6.2-sol" {
		t.Errorf("codex agent %v", a)
	}

	view := runSession(t, th, &nodev1.CreateSessionRequest{
		Agent:   "codex",
		Model:   "gpt-6.2-astra",
		Options: map[string]string{"reasoningEffort": "high", "serviceTier": "priority"},
		Text:    "hello",
	})
	if view.Session.ResolvedModel != "gpt-6.2-astra" {
		t.Errorf("resolved model %q", view.Session.ResolvedModel)
	}
	assertTurnEnd(t, view)

	var turn struct {
		Effort            string `json:"effort"`
		ServiceTier       string `json:"serviceTier"`
		CollaborationMode struct {
			Mode string `json:"mode"`
		} `json:"collaborationMode"`
	}
	if !requestParams(t, logPath, "turn/start", &turn) {
		t.Fatal("no turn/start")
	}
	if turn.Effort != "high" || turn.ServiceTier != "priority" || turn.CollaborationMode.Mode != "default" {
		t.Errorf("turn/start %+v", turn)
	}
}

func TestCodexSubagentThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "codex"), "./testdata/fakecodex")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	probedAgent(t, th, "codex", 14)
	view := runSession(t, th, &nodev1.CreateSessionRequest{Agent: "codex", Text: "agent v2"})
	assertTurnEnd(t, view)
	// User, spawning card, child answer, parent answer, end.
	if len(view.Items) != 5 {
		t.Fatalf("timeline = %v", view.Items)
	}
	card, reply := view.Items[1], view.Items[2]
	call := card.GetTool()
	if call.GetKind() != nodev1.ToolKind_TOOL_KIND_TASK || call.GetSubagent().GetSubagentId() != "agent-v2" ||
		call.Title != "audit" || call.Status != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || call.Output != "Audit done" ||
		reply.ParentToolId != card.Id || reply.GetText().GetText() != call.Output || reply.Turn != card.Turn {
		t.Fatalf("card = %v, child = %v", card, reply)
	}
	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/" + th.local))
	list, err := sessions.ListTasks(th.ctx, &nodev1.ListTasksRequest{Session: view.Session.Name})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Tasks) != 1 || list.Tasks[0].ToolItem != card.Id || list.Tasks[0].Summary != call.Output ||
		list.Tasks[0].State != nodev1.TaskState_TASK_STATE_COMPLETED {
		t.Fatalf("tasks = %v", list.Tasks)
	}
}

// Codex 0.177 sends async questions as completed agent messages while the
// turn continues. Answering must steer that turn and leave Plan enabled.
func TestCodexAsyncPlanThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "codex"), "./testdata/fakecodex")
	logPath := filepath.Join(t.TempDir(), "fakecodex.jsonl")
	t.Setenv("FAKECODEX_LOG", logPath)
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	probedAgent(t, th, "codex", 14)
	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	sessions := nodev1connect.NewSessionServiceClient(api)
	created, err := sessions.CreateSession(th.ctx, &nodev1.CreateSessionRequest{
		Workspace: ws.Workspace.Name, Agent: "codex", Mode: "full-access", Plan: true, Text: "ask async",
	})
	if err != nil {
		t.Fatal(err)
	}
	name := created.Session.Name
	id := pendingPrompt(t, th, name)
	view := func() *nodev1.GetSessionViewResponse {
		t.Helper()
		v, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := view()
	if !v.Session.Attention || !v.Session.Plan || len(v.Items) < 2 {
		t.Fatalf("missing pending question: %v", v)
	}
	q := v.Items[1].GetPrompt()
	if q.GetKind() != nodev1.PromptKind_PROMPT_KIND_QUESTION || len(q.Questions) != 2 ||
		len(q.Questions[0].Choices) != 2 || q.Questions[0].Choices[1].Label != "蓝" || len(q.Questions[1].Choices) != 0 {
		t.Fatalf("questions = %v", q)
	}
	_, err = sessions.AnswerPrompt(th.ctx, &nodev1.AnswerPromptRequest{
		Session: name, Item: id, Option: "answer",
		Answers: []*nodev1.QuestionAnswer{{Answer: []string{"蓝"}}, {Answer: []string{"小蓝"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "turn end", turnEnded(name))
	waitFor(t, th.events, "idle session", sessionIdle(name))
	v = view()
	assertTurnEnd(t, v)
	if v.Session.Attention || !v.Session.Plan || v.Items[1].GetPrompt().GetState() != nodev1.PromptState_PROMPT_STATE_ANSWERED ||
		!v.Items[len(v.Items)-2].GetText().GetPlan() {
		t.Fatalf("expected an answered prompt and a runnable plan: %v", v)
	}
	var steer struct {
		Input []struct{ Text string }
	}
	if !requestParams(t, logPath, "turn/steer", &steer) || len(steer.Input) != 1 {
		t.Fatal("missing turn/steer")
	}
	body := strings.TrimSuffix(strings.TrimPrefix(steer.Input[0].Text, "<send_user_message_question_reply>\n"), "\n</send_user_message_question_reply>")
	var replies []struct{ QuestionItemID, Question, Answer string }
	if json.Unmarshal([]byte(body), &replies) != nil || len(replies) != 2 ||
		replies[0].QuestionItemID != `["request_user_input_async","call_questions",0]` || replies[0].Answer != "蓝" ||
		replies[1].QuestionItemID != `["request_user_input_async","call_questions",1]` || replies[1].Answer != "小蓝" {
		t.Fatalf("unexpected Codex reply %s", body)
	}
}

// TestACPThroughHub starts an OpenCode session with a mode and an effort
// through the hub, against fakeacp answering from the real session/new fixture.
func TestACPThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "opencode"), "./testdata/fakeacp")
	logPath := filepath.Join(t.TempDir(), "fakeacp.jsonl")
	t.Setenv("FAKEACP_LOG", logPath)
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	a := probedAgent(t, th, "opencode", 11)
	if len(a.Modes) != 2 || a.DefaultMode != "build" {
		t.Errorf("opencode modes %v, default %q", a.Modes, a.DefaultMode)
	}

	view := runSession(t, th, &nodev1.CreateSessionRequest{
		Agent:   "opencode",
		Mode:    "plan",
		Options: map[string]string{"effort": "high"},
		Text:    "hi",
	})
	if view.Session.Mode != "plan" || view.Session.Options["effort"] != "high" || view.Session.Context.GetUsedTokens() != 1500 {
		t.Errorf("session %v", view.Session)
	}
	assertTurnEnd(t, view)

	var sets []string
	for _, line := range logLines(t, logPath) {
		var m struct {
			Method string `json:"method"`
			Params struct {
				ConfigID string `json:"configId"`
				Value    any    `json:"value"`
			} `json:"params"`
		}
		json.Unmarshal([]byte(line), &m)
		if m.Method == "session/set_config_option" {
			sets = append(sets, m.Params.ConfigID+"="+m.Params.Value.(string))
		}
	}
	// The probe sets each model; the session sets effort, then mode.
	if n := len(sets); n < 2 || sets[n-2] != "effort=high" || sets[n-1] != "mode=plan" {
		t.Errorf("set_config_option %v", sets)
	}
}

// TestAntigravityPoolThroughHub sets the node's pool scope to ALL and verifies
// two Antigravity sessions in separate workspaces share one agent process.
func TestAntigravityPoolThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "agy"), "./testdata/fakeacp")
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	probedAgent(t, th, "antigravity", 11)

	api := th.client("/nodes/" + th.local)
	system := nodev1connect.NewSystemServiceClient(api)
	if _, err := system.UpdateSettings(th.ctx, &nodev1.UpdateSettingsRequest{
		Settings: &nodev1.NodeSettings{AgentPoolScope: nodev1.AgentPoolScope_AGENT_POOL_SCOPE_ALL},
	}); err != nil {
		t.Fatal(err)
	}

	view1 := runSession(t, th, &nodev1.CreateSessionRequest{Agent: "antigravity", Text: "report-pid first"})
	assertTurnEnd(t, view1)
	view2 := runSession(t, th, &nodev1.CreateSessionRequest{Agent: "antigravity", Text: "report-pid second"})
	assertTurnEnd(t, view2)

	pidRe := regexp.MustCompile(`\[pid:(\d+)\]`)
	pidOf := func(view *nodev1.GetSessionViewResponse) string {
		for _, it := range view.Items {
			if m := pidRe.FindStringSubmatch(it.GetText().GetText()); len(m) == 2 {
				return m[1]
			}
		}
		t.Fatalf("missing pid in view %v", view.Items)
		return ""
	}
	pid1, pid2 := pidOf(view1), pidOf(view2)
	if pid1 != pid2 {
		t.Fatalf("antigravity sessions used different processes: pid %s vs %s", pid1, pid2)
	}
}

// TestImportACPThroughHub takes over a conversation OpenCode keeps for the
// workspace, through the hub, and goes on with it in OpenCode's own session.
func TestImportACPThroughHub(t *testing.T) {
	bin := tools(t)
	build(t, filepath.Join(bin, "opencode"), "./testdata/fakeacp")
	// The node finds no Claude Code or Codex transcripts there, and real
	// agents on PATH are signed out.
	t.Setenv("HOME", t.TempDir())
	logPath := filepath.Join(t.TempDir(), "fakeacp.jsonl")
	t.Setenv("FAKEACP_LOG", logPath)
	dir := t.TempDir()
	kept, err := json.Marshal([]map[string]any{{
		"sessionId": "ses_kept", "cwd": dir, "title": "修复登录", "updatedAt": "2026-11-30T10:00:00Z",
		"updates": []map[string]any{
			{"sessionUpdate": "user_message_chunk", "messageId": "u1", "content": map[string]any{"type": "text", "text": "修复登录"}},
			{"sessionUpdate": "agent_message_chunk", "messageId": "a1", "content": map[string]any{"type": "text", "text": "好了"}},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	keptPath := filepath.Join(t.TempDir(), "sessions.json")
	if err := os.WriteFile(keptPath, kept, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKEACP_SESSIONS", keptPath)
	th := startHub(t, bin, hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	probedAgent(t, th, "opencode", 11)

	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	sessions := nodev1connect.NewSessionServiceClient(api)
	found, err := sessions.DiscoverNativeSessions(th.ctx, &nodev1.DiscoverNativeSessionsRequest{Workspace: ws.Workspace.Name})
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Sessions) != 1 || found.Sessions[0].Agent != "opencode" || found.Sessions[0].NativeId != "ses_kept" {
		t.Fatalf("discovered %v", found.Sessions)
	}
	imported, err := sessions.ImportNativeSession(th.ctx, &nodev1.ImportNativeSessionRequest{Workspace: ws.Workspace.Name, Agent: "opencode", NativeId: "ses_kept"})
	if err != nil {
		t.Fatal(err)
	}
	name := imported.Session.Name
	if imported.Session.Title != "修复登录" || imported.ImportedItems != 3 {
		t.Errorf("imported %d items into %v", imported.ImportedItems, imported.Session)
	}

	if _, err := sessions.SendMessage(th.ctx, &nodev1.SendMessageRequest{Session: name, Text: "再测一遍"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "turn end", turnEnded(name))
	waitFor(t, th.events, "idle session", sessionIdle(name))
	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, it := range view.Items {
		switch {
		case it.GetUser() != nil:
			said = append(said, "user: "+it.GetUser().Text)
		case it.GetText() != nil:
			said = append(said, "text: "+it.GetText().Text)
		}
	}
	if want := []string{"user: 修复登录", "text: 好了", "user: 再测一遍", "text: 收到：再测一遍"}; !slices.Equal(said, want) {
		t.Errorf("timeline %q", said)
	}
	var resumed struct {
		SessionID string `json:"sessionId"`
	}
	if !requestParams(t, logPath, "session/resume", &resumed) || resumed.SessionID != "ses_kept" {
		t.Errorf("session/resume %+v", resumed)
	}
}

// probedAgent returns the local node's agent id once its probe reported
// models.
func probedAgent(t *testing.T, th *testHub, id string, models int) *nodev1.Agent {
	t.Helper()
	find := func(list []*nodev1.Agent) *nodev1.Agent {
		for _, a := range list {
			if a.Id == id && len(a.Models) == models {
				return a
			}
		}
		return nil
	}
	res, err := nodev1connect.NewAgentServiceClient(th.client("/nodes/"+th.local)).ListAgents(th.ctx, &nodev1.ListAgentsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if a := find(res.Agents); a != nil {
		return a
	}
	ev := waitFor(t, th.events, id+"'s catalog", func(ev *hubv1.Event) bool {
		return find(ev.GetNodeEvent().GetEvent().GetAgents().GetAgents()) != nil
	})
	return find(ev.GetNodeEvent().GetEvent().GetAgents().GetAgents())
}

// runSession creates the session in a new workspace, waits for its first
// turn to end and returns its view.
func runSession(t *testing.T, th *testHub, req *nodev1.CreateSessionRequest) *nodev1.GetSessionViewResponse {
	t.Helper()
	api := th.client("/nodes/" + th.local)
	ws, err := nodev1connect.NewWorkspaceServiceClient(api).CreateWorkspace(th.ctx, &nodev1.CreateWorkspaceRequest{Path: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	req.Workspace = ws.Workspace.Name
	sessions := nodev1connect.NewSessionServiceClient(api)
	created, err := sessions.CreateSession(th.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, th.events, "turn end", turnEnded(created.Session.Name))
	waitFor(t, th.events, "idle session", sessionIdle(created.Session.Name))
	view, err := sessions.GetSessionView(th.ctx, &nodev1.GetSessionViewRequest{Name: created.Session.Name})
	if err != nil {
		t.Fatal(err)
	}
	return view
}

func assertTurnEnd(t *testing.T, view *nodev1.GetSessionViewResponse) {
	t.Helper()
	last := view.Items[len(view.Items)-1].GetTurnEnd()
	if last.GetOutcome() != nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED {
		t.Errorf("last item %v, want a completed turn end", view.Items[len(view.Items)-1])
	}
}

// requestParams decodes the params of the last request named method that a
// fake agent logged.
func requestParams(t *testing.T, path, method string, params any) bool {
	t.Helper()
	lines := logLines(t, path)
	for i := len(lines) - 1; i >= 0; i-- {
		var m struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		json.Unmarshal([]byte(lines[i]), &m)
		if m.Method == method {
			if err := json.Unmarshal(m.Params, params); err != nil {
				t.Fatal(err)
			}
			return true
		}
	}
	return false
}

func logLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
