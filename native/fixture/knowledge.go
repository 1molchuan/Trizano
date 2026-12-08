package fixture

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// The project knowledge of the sample workspaces: trizano on the Mac mini
// has notes, todos, two plans and its agents' memory files; the others have
// none. Every change tells KnowledgeChanged, as a node does.

// lore is a node's knowledge: the workspaces' notes, todos and plans, the
// plans' files, and the agents' files by path.
type lore struct {
	notes map[string][]*nodev1.Note
	todos map[string][]*nodev1.ProjectTodo
	plans map[string][]*nodev1.Plan
	// texts are the plans' and the agents' files by path.
	texts  map[string]string
	memory map[string][]*nodev1.AgentMemoryFile
}

const (
	repo  = "/Users/me/trizano"
	trizn = "workspaces/trizano"
)

// The plans' files as the samples start.
const (
	nativePlan  = "# 原生界面迁移\n\n把网页的界面逐块搬到 MyGo 原生绘制，按网页 1:1。\n\n## Steps\n- [x] 原型验证\n- [x] 外壳与侧栏\n- [ ] 时间线\n- [ ] 输入框\n- [ ] 面板\n"
	releasePlan = "# 发版清单\n\n## Steps\n- [x] 改版本号\n- [x] 打标签\n- [x] 写更新说明\n"
)

func sampleLore(now time.Time) *lore {
	ago := func(d time.Duration) *timestamppb.Timestamp { return timestamppb.New(now.Add(-d)) }
	plan := func(id, title string, done, total int32, session string, age time.Duration) *nodev1.Plan {
		return &nodev1.Plan{
			Name: trizn + "/plans/" + id, Title: title, Path: repo + "/.trizano/plans/" + id + ".md",
			Progress: &nodev1.PlanProgress{Done: done, Total: total}, Session: session, CreateTime: ago(age + time.Hour), UpdateTime: ago(age),
		}
	}
	todo := func(id, text string, done bool, plan string, deps ...string) *nodev1.ProjectTodo {
		return &nodev1.ProjectTodo{Name: trizn + "/todos/" + id, Text: text, Done: done, Plan: plan, DependsOn: deps, CreateTime: ago(time.Hour)}
	}
	mem := func(agent string, scope nodev1.AgentMemoryScope, kind nodev1.AgentMemoryKind, path string, exists bool) *nodev1.AgentMemoryFile {
		f := &nodev1.AgentMemoryFile{Agent: agent, Scope: scope, Kind: kind, Path: path, Exists: exists}
		if exists {
			f.Size, f.ModifyTime = 120, ago(3*time.Hour)
		}
		return f
	}
	const (
		global, project = nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_GLOBAL, nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_PROJECT
		instr, rule     = nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_INSTRUCTIONS, nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_RULE
		memo            = nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_MEMORY
	)
	native := trizn + "/plans/native-ui"
	return &lore{
		notes: map[string][]*nodev1.Note{trizn: {
			{Name: trizn + "/notes/n1", Body: "# Windows 锁文件方案\n进程退出前释放文件锁，否则升级时替换会失败。\n\n用作业对象管理子进程。", Source: nodev1.NoteSource_NOTE_SOURCE_MANUAL, Plan: native, CreateTime: ago(time.Hour), UpdateTime: ago(20 * time.Minute)},
			{Name: trizn + "/notes/n2", Body: "WebKit 的 :has() 很慢\n大列表里避免使用。", Source: nodev1.NoteSource_NOTE_SOURCE_SELECTION, OriginSession: "sessions/s1", CreateTime: ago(3 * time.Hour), UpdateTime: ago(2 * time.Hour)},
			{Name: trizn + "/notes/n3", Body: "发版前跑一遍 make test", Source: nodev1.NoteSource_NOTE_SOURCE_MANUAL, CreateTime: ago(50 * time.Hour), UpdateTime: ago(49 * time.Hour)},
		}},
		todos: map[string][]*nodev1.ProjectTodo{trizn: {
			todo("t1", "补齐知识面板的对拍场景", false, native),
			todo("t2", "接上新建会话的钩子", false, native, trizn+"/todos/t1"),
			todo("t3", "更新 wiki 截图", false, ""),
			todo("t4", "修复侧栏滚动抖动", true, ""),
		}},
		plans: map[string][]*nodev1.Plan{trizn: {
			plan("native-ui", "原生界面迁移", 2, 5, "sessions/s2", time.Hour),
			plan("release", "发版清单", 3, 3, "", 72*time.Hour),
		}},
		texts: map[string]string{
			repo + "/.trizano/plans/native-ui.md":                           nativePlan,
			repo + "/.trizano/plans/release.md":                             releasePlan,
			"/Users/me/.claude/CLAUDE.md":                                   "# 全局约定\n\n始终用中文回答。\n",
			repo + "/CLAUDE.md":                                             "# CLAUDE.md\n\n不写防御性代码。\n",
			repo + "/.claude/rules/ui.md":                                   "界面文案用中文。\n",
			"/Users/me/.claude/projects/-Users-me-trizano/memory/MEMORY.md": "- 主工作区常有别的会话在改\n",
			"/Users/me/.codex/AGENTS.md":                                    "# 全局 Codex 约定\n",
		},
		memory: map[string][]*nodev1.AgentMemoryFile{trizn: {
			mem("claude", global, instr, "/Users/me/.claude/CLAUDE.md", true),
			mem("claude", project, instr, repo+"/CLAUDE.md", true),
			mem("claude", project, rule, repo+"/.claude/rules/ui.md", true),
			mem("claude", project, memo, "/Users/me/.claude/projects/-Users-me-trizano/memory/MEMORY.md", true),
			mem("codex", global, instr, "/Users/me/.codex/AGENTS.md", true),
			mem("codex", project, instr, repo+"/AGENTS.md", false),
		}},
	}
}

// lores are the nodes' knowledge, made as first asked for.
func (a *actions) lore(n *state.Node) *lore {
	if a.lores == nil {
		a.lores = map[string]*lore{}
	}
	if a.lores[n.ID] == nil {
		a.lores[n.ID] = &lore{notes: map[string][]*nodev1.Note{}, todos: map[string][]*nodev1.ProjectTodo{}, plans: map[string][]*nodev1.Plan{}, texts: map[string]string{}, memory: map[string][]*nodev1.AgentMemoryFile{}}
		if n.ID == "mac-mini" {
			a.lores[n.ID] = sampleLore(time.Now())
		}
	}
	return a.lores[n.ID]
}

// OnNodeEvent hears the events the fixture tells: KnowledgeChanged alone.
func (a *actions) OnNodeEvent(fn func(string, *nodev1.Event)) func() {
	a.next++
	id := a.next
	a.listeners[id] = fn
	return func() { delete(a.listeners, id) }
}

// changed tells, as the frame ends, that a workspace's knowledge changed.
func (a *actions) changed(node, workspace string) {
	a.c.Post(func() {
		for _, fn := range a.listeners {
			fn(node, &nodev1.Event{Kind: &nodev1.Event_Knowledge{Knowledge: &nodev1.KnowledgeChanged{Workspace: workspace}}})
		}
	})
}

// EditPlan writes a plan's file as an agent would, behind the views' backs.
func EditPlan(act state.Actions, node, name, text string) {
	a := act.(*actions)
	l := a.lore(a.nodeOf(node))
	p := l.plan(name)
	l.texts[p.Path] = text
	l.retitle(p, text)
	a.changed(node, wsOf(name))
}

func (a *actions) nodeOf(id string) *state.Node {
	return a.m.Nodes.Peek()[slices.IndexFunc(a.m.Nodes.Peek(), func(n *state.Node) bool { return n.ID == id })]
}

func (l *lore) plan(name string) *nodev1.Plan {
	for _, ps := range l.plans {
		if i := slices.IndexFunc(ps, func(p *nodev1.Plan) bool { return p.Name == name }); i >= 0 {
			return ps[i]
		}
	}
	return nil
}

var (
	title = regexp.MustCompile(`(?m)^# +(.+)$`)
	steps = regexp.MustCompile(`(?m)^- \[([ x])\]`)
)

// retitle takes a plan's title and progress from its file.
func (l *lore) retitle(p *nodev1.Plan, text string) {
	if m := title.FindStringSubmatch(text); m != nil {
		p.Title = m[1]
	}
	_, list, ok := strings.Cut(text, "## Steps")
	p.Progress = nil
	if ok {
		p.Progress = &nodev1.PlanProgress{}
		for _, m := range steps.FindAllStringSubmatch(list, -1) {
			p.Progress.Total++
			if m[1] == "x" {
				p.Progress.Done++
			}
		}
	}
	p.UpdateTime = timestamppb.Now()
}

func sum(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

// knowledge is the KnowledgeService of a node of the fixture's.
type knowledge struct {
	nodev1connect.KnowledgeServiceClient
	a *actions
	n *state.Node
}

func (k knowledge) l() *lore { return k.a.lore(k.n) }

// wsOf is the workspace a resource name is under.
func wsOf(name string) string {
	ws, _, _ := strings.Cut(strings.TrimPrefix(name, "workspaces/"), "/")
	return "workspaces/" + ws
}

// id numbers what CreateNote, CreateTodo and CreatePlan make.
func (k knowledge) id(kind, workspace string) string {
	k.a.next++
	return fmt.Sprintf("%s/%s/k%d", workspace, kind, k.a.next)
}

func (k knowledge) GetKnowledge(_ context.Context, req *nodev1.GetKnowledgeRequest) (*nodev1.GetKnowledgeResponse, error) {
	l, ws := k.l(), req.GetWorkspace()
	res := &nodev1.GetKnowledgeResponse{}
	for _, n := range l.notes[ws] {
		res.Notes = append(res.Notes, proto.Clone(n).(*nodev1.Note))
	}
	for _, t := range l.todos[ws] {
		res.Todos = append(res.Todos, proto.Clone(t).(*nodev1.ProjectTodo))
	}
	for _, p := range l.plans[ws] {
		res.Plans = append(res.Plans, proto.Clone(p).(*nodev1.Plan))
	}
	return res, nil
}

func (k knowledge) CreateNote(_ context.Context, req *nodev1.CreateNoteRequest) (*nodev1.CreateNoteResponse, error) {
	now := timestamppb.Now()
	n := &nodev1.Note{Name: k.id("notes", req.GetWorkspace()), Body: req.GetBody(), Source: req.GetSource(), CreateTime: now, UpdateTime: now}
	k.l().notes[req.GetWorkspace()] = append([]*nodev1.Note{n}, k.l().notes[req.GetWorkspace()]...)
	k.a.changed(k.n.ID, req.GetWorkspace())
	return &nodev1.CreateNoteResponse{Note: proto.Clone(n).(*nodev1.Note)}, nil
}

func (k knowledge) UpdateNote(_ context.Context, req *nodev1.UpdateNoteRequest) (*nodev1.UpdateNoteResponse, error) {
	ws := wsOf(req.GetName())
	n := k.l().notes[ws][slices.IndexFunc(k.l().notes[ws], func(n *nodev1.Note) bool { return n.Name == req.GetName() })]
	if req.Body != nil {
		n.Body = req.GetBody()
	}
	if req.Plan != nil {
		n.Plan = req.GetPlan()
	}
	n.UpdateTime = timestamppb.Now()
	k.a.changed(k.n.ID, ws)
	return &nodev1.UpdateNoteResponse{Note: proto.Clone(n).(*nodev1.Note)}, nil
}

func (k knowledge) DeleteNote(_ context.Context, req *nodev1.DeleteNoteRequest) (*nodev1.DeleteNoteResponse, error) {
	ws := wsOf(req.GetName())
	k.l().notes[ws] = slices.DeleteFunc(k.l().notes[ws], func(n *nodev1.Note) bool { return n.Name == req.GetName() })
	k.a.changed(k.n.ID, ws)
	return &nodev1.DeleteNoteResponse{}, nil
}

func (k knowledge) CreateTodo(_ context.Context, req *nodev1.CreateTodoRequest) (*nodev1.CreateTodoResponse, error) {
	t := &nodev1.ProjectTodo{Name: k.id("todos", req.GetWorkspace()), Text: req.GetText(), Plan: req.GetPlan(), DependsOn: req.GetDependsOn(), CreateTime: timestamppb.Now()}
	todos := k.l().todos[req.GetWorkspace()]
	// A new todo goes after those not done.
	at := slices.IndexFunc(todos, func(t *nodev1.ProjectTodo) bool { return t.Done })
	if at < 0 {
		at = len(todos)
	}
	k.l().todos[req.GetWorkspace()] = slices.Insert(todos, at, t)
	k.a.changed(k.n.ID, req.GetWorkspace())
	return &nodev1.CreateTodoResponse{Todo: proto.Clone(t).(*nodev1.ProjectTodo)}, nil
}

func (k knowledge) UpdateTodo(_ context.Context, req *nodev1.UpdateTodoRequest) (*nodev1.UpdateTodoResponse, error) {
	ws := wsOf(req.GetName())
	t := k.l().todos[ws][slices.IndexFunc(k.l().todos[ws], func(t *nodev1.ProjectTodo) bool { return t.Name == req.GetName() })]
	if req.Text != nil {
		t.Text = req.GetText()
	}
	if req.Done != nil {
		t.Done = req.GetDone()
	}
	if req.Plan != nil {
		t.Plan = req.GetPlan()
	}
	if req.DependsOn != nil {
		t.DependsOn = req.GetDependsOn().GetNames()
	}
	k.a.changed(k.n.ID, ws)
	return &nodev1.UpdateTodoResponse{Todo: proto.Clone(t).(*nodev1.ProjectTodo)}, nil
}

func (k knowledge) DeleteTodo(_ context.Context, req *nodev1.DeleteTodoRequest) (*nodev1.DeleteTodoResponse, error) {
	ws := wsOf(req.GetName())
	k.l().todos[ws] = slices.DeleteFunc(k.l().todos[ws], func(t *nodev1.ProjectTodo) bool { return t.Name == req.GetName() })
	for _, t := range k.l().todos[ws] {
		t.DependsOn = slices.DeleteFunc(t.DependsOn, func(d string) bool { return d == req.GetName() })
	}
	k.a.changed(k.n.ID, ws)
	return &nodev1.DeleteTodoResponse{}, nil
}

func (k knowledge) ReorderTodos(_ context.Context, req *nodev1.ReorderTodosRequest) (*nodev1.ReorderTodosResponse, error) {
	todos := k.l().todos[req.GetWorkspace()]
	slices.SortStableFunc(todos, func(a, b *nodev1.ProjectTodo) int {
		return slices.Index(req.GetNames(), a.Name) - slices.Index(req.GetNames(), b.Name)
	})
	k.a.changed(k.n.ID, req.GetWorkspace())
	return &nodev1.ReorderTodosResponse{}, nil
}

func (k knowledge) ClearDoneTodos(_ context.Context, req *nodev1.ClearDoneTodosRequest) (*nodev1.ClearDoneTodosResponse, error) {
	before := len(k.l().todos[req.GetWorkspace()])
	k.l().todos[req.GetWorkspace()] = slices.DeleteFunc(k.l().todos[req.GetWorkspace()], func(t *nodev1.ProjectTodo) bool { return t.Done })
	k.a.changed(k.n.ID, req.GetWorkspace())
	return &nodev1.ClearDoneTodosResponse{Removed: int32(before - len(k.l().todos[req.GetWorkspace()]))}, nil
}

func (k knowledge) CreatePlan(_ context.Context, req *nodev1.CreatePlanRequest) (*nodev1.CreatePlanResponse, error) {
	ws, now := req.GetWorkspace(), timestamppb.Now()
	name := k.id("plans", ws)
	p := &nodev1.Plan{Name: name, Path: repo + "/.trizano/plans/" + name[strings.LastIndex(name, "/")+1:] + ".md", CreateTime: now}
	text := "# " + req.GetTitle() + "\n"
	if req.GetBody() != "" {
		text += "\n" + req.GetBody() + "\n"
	}
	k.l().texts[p.Path] = text
	k.l().retitle(p, text)
	k.l().plans[ws] = append([]*nodev1.Plan{p}, k.l().plans[ws]...)
	k.a.changed(k.n.ID, ws)
	return &nodev1.CreatePlanResponse{Plan: proto.Clone(p).(*nodev1.Plan)}, nil
}

func (k knowledge) ReadPlan(_ context.Context, req *nodev1.ReadPlanRequest) (*nodev1.ReadPlanResponse, error) {
	p := k.l().plan(req.GetName())
	text := k.l().texts[p.Path]
	return &nodev1.ReadPlanResponse{Plan: proto.Clone(p).(*nodev1.Plan), Text: text, Sha256: sum(text)}, nil
}

func (k knowledge) WritePlan(_ context.Context, req *nodev1.WritePlanRequest) (*nodev1.WritePlanResponse, error) {
	p := k.l().plan(req.GetName())
	if sum(k.l().texts[p.Path]) != req.GetExpectedSha256() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "计划文件已被修改")
	}
	k.l().texts[p.Path] = req.GetText()
	k.l().retitle(p, req.GetText())
	k.a.changed(k.n.ID, wsOf(p.Name))
	return &nodev1.WritePlanResponse{Plan: proto.Clone(p).(*nodev1.Plan), Sha256: sum(req.GetText())}, nil
}

func (k knowledge) DeletePlan(_ context.Context, req *nodev1.DeletePlanRequest) (*nodev1.DeletePlanResponse, error) {
	ws := wsOf(req.GetName())
	k.l().plans[ws] = slices.DeleteFunc(k.l().plans[ws], func(p *nodev1.Plan) bool { return p.Name == req.GetName() })
	for _, n := range k.l().notes[ws] {
		if n.Plan == req.GetName() {
			n.Plan = ""
		}
	}
	for _, t := range k.l().todos[ws] {
		if t.Plan == req.GetName() {
			t.Plan, t.DependsOn = "", nil
		}
	}
	k.a.changed(k.n.ID, ws)
	return &nodev1.DeletePlanResponse{}, nil
}

func (k knowledge) SetPlanSession(_ context.Context, req *nodev1.SetPlanSessionRequest) (*nodev1.SetPlanSessionResponse, error) {
	p := k.l().plan(req.GetName())
	p.Session = req.GetSession()
	k.a.changed(k.n.ID, wsOf(p.Name))
	return &nodev1.SetPlanSessionResponse{Plan: proto.Clone(p).(*nodev1.Plan)}, nil
}

func (k knowledge) ListAgentMemory(_ context.Context, req *nodev1.ListAgentMemoryRequest) (*nodev1.ListAgentMemoryResponse, error) {
	res := &nodev1.ListAgentMemoryResponse{}
	for _, f := range k.l().memory[req.GetWorkspace()] {
		res.Files = append(res.Files, proto.Clone(f).(*nodev1.AgentMemoryFile))
	}
	return res, nil
}

// The agents' files, which FileService reads and writes: inside a workspace
// and outside alike, by their absolute paths.

func (f files) text(path string) (string, error) {
	text, ok := f.a.lore(f.n).texts[path]
	if !ok {
		return "", connect.NewError(connect.CodeNotFound, "没有这个文件："+path)
	}
	return text, nil
}

// write writes a file unless it is not the one expected, and marks the
// agents' file of its path as there.
func (f files) write(path, text, expected string, force bool) (string, error) {
	l := f.a.lore(f.n)
	if old, ok := l.texts[path]; !force && (ok && sum(old) != expected || !ok && expected != "") {
		return "", connect.NewError(connect.CodeFailedPrecondition, "文件已被修改")
	}
	l.texts[path] = text
	for _, files := range l.memory {
		for _, m := range files {
			if m.Path == path {
				m.Exists, m.Size, m.ModifyTime = true, int64(len(text)), timestamppb.Now()
			}
		}
	}
	return sum(text), nil
}

func (f files) ReadFile(_ context.Context, req *nodev1.ReadFileRequest) (*nodev1.ReadFileResponse, error) {
	text, err := f.text(req.GetPath())
	return &nodev1.ReadFileResponse{Text: text, Sha256: sum(text), MimeType: "text/markdown"}, err
}

func (f files) ReadExternalFile(_ context.Context, req *nodev1.ReadExternalFileRequest) (*nodev1.ReadExternalFileResponse, error) {
	text, err := f.text(req.GetPath())
	return &nodev1.ReadExternalFileResponse{Text: text, Sha256: sum(text), MimeType: "text/markdown"}, err
}

func (f files) WriteFile(_ context.Context, req *nodev1.WriteFileRequest) (*nodev1.WriteFileResponse, error) {
	sha, err := f.write(req.GetPath(), req.GetText(), req.GetExpectedSha256(), req.GetForce())
	return &nodev1.WriteFileResponse{Sha256: sha}, err
}

func (f files) WriteExternalFile(_ context.Context, req *nodev1.WriteExternalFileRequest) (*nodev1.WriteExternalFileResponse, error) {
	sha, err := f.write(req.GetPath(), req.GetText(), req.GetExpectedSha256(), false)
	return &nodev1.WriteExternalFileResponse{Sha256: sha}, err
}
