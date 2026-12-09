package knowledgepane

// The knowledge's behavior, as the web's, a test each:
//
//  1. Opening it spins while the first load runs, then lists the notes as
//     cards (title, words, origin, time, plan, pinned), counts each view
//     in its tab, and names the machine and workspace it follows.
//  2. A first load that fails says so with 重试; a node too old adds the
//     upgrade's words and 查看 Hub 更新, which goes to the hub's update.
//  3. A later load that fails keeps what was shown under a banner, which
//     重试 takes away once a load succeeds.
//  4. KnowledgeChanged of the workspace shown loads it again.
//  5. The search floats over the view: its counts are the hits of each
//     view, it marks them, says how many in all, turns to the first view
//     with hits, and Escape closes and clears it.
//  6. The notes' bar adds a note of what was typed, a new line on
//     Shift+Enter, Enter sending; what is typed is a draft that stays.
//  7. A wide pane shows a note beside the list, with a hint while none is
//     open; a narrow one shows it alone, back to the list on 返回 or Esc.
//  8. A note's editor saves 600 ms after the last key, saying 未保存 till
//     then; a double click on the Markdown edits it.
//  9. Pinning a note or a plan from its row or its detail pins it to the
//     session (dropping pins of what is gone), which shows a capsule over
//     the composer; the capsule's × unpins, and the capsule opens it.
// 10. A note's menu copies it and links it to a plan, whose tag then
//     opens the plan.
// 11. Deleting hides the item at once and offers to undo it until 5 s
//     pass; undone, it stays, else it goes.
// 12. The done todos come last, struck; a todo's box finishes it; a todo
//     waiting on others shows a lock, which tells which.
// 13. A todo's words edit in place: Enter saves, Escape leaves them.
// 14. A todo goes to the session shown (queued while it runs), or to a
//     new session, in a new worktree or not, which is then shown.
// 15. A todo's menu moves it, links it to a plan, sets what it waits on,
//     and clears the done ones; its context menu edits, sends, deletes.
// 16. The plans show their progress, green once done, whether pinned and
//     when they changed; a title typed makes a plan, which opens.
// 17. A plan opens as its Markdown without its title; 实施 starts a
//     session on it, in a new worktree or not, records it on the plan and
//     shows it; 在新会话中改进 does so to improve it.
// 18. A plan's editor saves over the file read (Cmd+S too); a file changed
//     since offers to load it again or to write over it.
// 19. A plan lists its todos, done of all, and adds one to it.
// 20. The plans load again every 10 s while they show, the plan open too.
// 21. The agents' files are apart by scope, counted, grouped by agent;
//     each says its kind, whether it exists, and where; a search turns to
//     the scope with hits.
// 22. An agent's file reads and writes in the workspace or outside it; an
//     edit marks it changed, and a missing one is made as saved.
// 23. While the node is away, the knowledge is read only.
// 24. A todo's words changing remakes no row.
// 25. A workspace without sessions shows its knowledge in a dialog.
// 26. A node loaded whole again loads the knowledge watched again, keeping
//     what was held should that fail.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

const (
	ws    = "workspaces/trizano"
	n1    = ws + "/notes/n1"
	plan1 = ws + "/plans/native-ui"
)

// failing are the fixture's actions with the knowledge failing as fail
// says, and the loads counted.
type failing struct {
	state.Actions
	fail  *error
	loads *int
}

func (f failing) Node(id string) *state.NodeClients {
	c := *f.Actions.Node(id)
	c.Knowledge = failingKnowledge{c.Knowledge, f}
	return &c
}

type failingKnowledge struct {
	nodev1connect.KnowledgeServiceClient
	f failing
}

func (k failingKnowledge) GetKnowledge(ctx context.Context, req *nodev1.GetKnowledgeRequest) (*nodev1.GetKnowledgeResponse, error) {
	*k.f.loads++
	if *k.f.fail != nil {
		return nil, *k.f.fail
	}
	return k.KnowledgeServiceClient.GetKnowledge(ctx, req)
}

func failingBench(t *testing.T, err error) (*bench, *error, *int) {
	fail, loads := &err, new(int)
	return open(t, 1200, 800, func(a state.Actions) state.Actions { return failing{a, fail, loads} }), fail, loads
}

func TestOpensListingNotesWithCounts(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.has("笔记", "项目待办", "计划", "记忆与规则", "Mac mini / trizano")
	b.has("Windows 锁文件方案", "进程退出前释放文件锁，否则升级时替换会失败。 用作业对象管理子进程。", "20 分钟前", "原生界面迁移", "已挂到本会话")
	b.has("WebKit 的 :has() 很慢", "来自会话 ↗", "2 小时前", "无正文")
	for tab, n := range map[string]string{"笔记": "3", "项目待办": "4", "计划": "2", "记忆与规则": "6"} {
		if got := b.sh.found.Peek().Counts; got[map[string]knowledge.Tab{"笔记": knowledge.Notes, "项目待办": knowledge.Todos, "计划": knowledge.Plans, "记忆与规则": knowledge.Memory}[tab]] != int(n[0]-'0') {
			t.Errorf("%s counts %v", tab, got)
		}
	}
	// The spinner shows while the first load is under way.
	b.sh.w.Knowledge.Set(&knowledge.Entry{Loading: true})
	b.tt.Frame()
	b.has("加载中")
	b.hasNot("Windows 锁文件方案")
}

func TestFirstLoadFailureOffersRetryAndHubUpdate(t *testing.T) {
	b, fail, _ := failingBench(t, connect.NewError(connect.CodeUnimplemented, "节点版本过旧"))
	b.has("加载项目知识失败：节点版本过旧", "升级 Hub 后，各机器的节点会在任务结束时自动换成新版。")
	b.click("查看 Hub 更新")
	if b.hub != 1 {
		t.Errorf("hub update shown %d times", b.hub)
	}
	*fail = connect.NewError(connect.CodeUnavailable, "节点不可达")
	b.click("重试")
	b.has("加载项目知识失败：节点不可达")
	b.hasNot("升级 Hub 后，各机器的节点会在任务结束时自动换成新版。", "查看 Hub 更新")
	*fail = nil
	b.click("重试")
	b.has("Windows 锁文件方案")
	b.hasNot("加载项目知识失败：节点不可达")
}

func TestRefreshFailureKeepsSnapshot(t *testing.T) {
	b, fail, _ := failingBench(t, nil)
	*fail = connect.NewError(connect.CodeUnavailable, "节点不可达")
	b.sh.refresh()
	b.tt.Frame()
	b.has("刷新项目知识失败（节点不可达），已保留上次内容", "Windows 锁文件方案")
	*fail = nil
	b.click("重试")
	b.hasNot("刷新项目知识失败（节点不可达），已保留上次内容")
}

func TestKnowledgeChangedReloadsWatched(t *testing.T) {
	b, _, loads := failingBench(t, nil)
	before := *loads
	// A note taken elsewhere, as an agent does.
	if _, err := b.act.Node("mac-mini").Knowledge.CreateNote(context.Background(), &nodev1.CreateNoteRequest{Workspace: ws, Body: "别处记下的笔记"}); err != nil {
		t.Fatal(err)
	}
	b.tt.Frame()
	b.has("别处记下的笔记")
	// Another workspace's change loads nothing.
	if _, err := b.act.Node("mac-mini").Knowledge.CreateNote(context.Background(), &nodev1.CreateNoteRequest{Workspace: "workspaces/notes", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	b.tt.Frame()
	if *loads != before+1 {
		t.Errorf("loads %d, want %d", *loads, before+1)
	}
}

func TestSearchCountsJumpsAndEscCloses(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("计划")
	b.click("搜索 trizano")
	if !b.tt.Focused("搜索 trizano 的项目知识") {
		t.Fatal("the search has no focus")
	}
	b.tt.Type("锁")
	b.tt.Frame()
	b.has("共 1 命中")
	if b.sh.tab.Peek() != knowledge.Notes {
		t.Errorf("tab %s, want the notes'", b.sh.tab.Peek())
	}
	b.hasNot("WebKit 的 :has() 很慢")
	if got := b.sh.found.Peek().Counts; got[knowledge.Plans] != 0 || got[knowledge.Notes] != 1 {
		t.Errorf("counts %v", got)
	}
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	if b.sh.searchOpen.Peek() || b.sh.query.Peek() != "" {
		t.Errorf("search open %v, query %q", b.sh.searchOpen.Peek(), b.sh.query.Peek())
	}
	b.has("WebKit 的 :has() 很慢")
}

func TestNoteAdderSubmitsAndKeepsDraft(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("添加笔记…（Shift+Enter 换行）")
	b.tt.Type("# 新的笔记")
	b.tt.Key(ui.Shift, ui.KeyEnter)
	b.tt.Type("第二行")
	b.tt.Frame()
	if raw, _ := store.Use().Session.Get("trizano:draft:knowledge:note:mac-mini/workspaces/trizano"); !strings.Contains(raw, "第二行") {
		t.Errorf("draft %q", raw)
	}
	b.tt.Key(0, ui.KeyEnter)
	b.tt.Frame()
	if n := b.entry().Notes[0]; n.Body != "# 新的笔记\n第二行" || n.Source != nodev1.NoteSource_NOTE_SOURCE_MANUAL {
		t.Errorf("note %v", n)
	}
	b.has("新的笔记", "第二行")
	if raw, ok := store.Use().Session.Get("trizano:draft:knowledge:note:mac-mini/workspaces/trizano"); ok {
		t.Errorf("draft left %q", raw)
	}
}

func TestWideSplitsNarrowStacksAndEscReturns(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.has("选择一条笔记查看或编辑")
	b.click("Windows 锁文件方案")
	b.has("WebKit 的 :has() 很慢", "进程退出前释放文件锁，否则升级时替换会失败。")
	b.hasNot("返回")
	b.tt.Resize(600, 800)
	b.tt.Frame()
	b.hasNot("WebKit 的 :has() 很慢")
	b.click("返回")
	b.has("WebKit 的 :has() 很慢")
	b.click("WebKit 的 :has() 很慢")
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	if b.sh.selNote.Peek() != "" {
		t.Errorf("open %q after Escape", b.sh.selNote.Peek())
	}
	b.has("Windows 锁文件方案")
}

func TestNoteAutosaves(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("Windows 锁文件方案")
	b.click("编辑笔记")
	b.has("· 自动保存")
	b.tt.Type("补充")
	b.tt.Frame()
	b.has("· 未保存")
	b.tt.Advance(700 * time.Millisecond)
	b.tt.Frame()
	if body := b.entry().Notes[0].Body; !strings.Contains(body, "补充") {
		t.Errorf("saved %q", body)
	}
	b.has("· 自动保存")
	b.click("预览笔记")
	b.tt.ClickCount(mid(b, "用作业对象管理子进程。补充"), 2)
	b.tt.Frame()
	if !b.tt.Focused("编辑笔记内容") {
		t.Error("a double click does not edit")
	}
}

func mid(b *bench, label string) ui.Point {
	r, ok := b.tt.Find(label)
	if !ok {
		b.t.Fatalf("no %q in %q", label, b.tt.Texts())
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

func pins(b *bench) []string { return b.m.Session(s1).Info.Peek().GetKnowledgePins() }

func TestPinsToggleAndCapsules(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.has("从本会话移除Windows 锁文件方案", "从本会话移除原生界面迁移")
	b.click("WebKit 的 :has() 很慢")
	b.click("挂到本会话")
	if got := pins(b); !slices.Equal(got, []string{n1, plan1, ws + "/notes/n2"}) {
		t.Errorf("pins %q", got)
	}
	b.has("从本会话移除WebKit 的 :has() 很慢")
	b.click("从本会话移除Windows 锁文件方案")
	if got := pins(b); !slices.Equal(got, []string{plan1, ws + "/notes/n2"}) {
		t.Errorf("pins %q", got)
	}
	b.hasNot("从本会话移除Windows 锁文件方案")
	// The capsule opens its plan in the pane, which opens.
	b.click("计划：原生界面迁移 (2/5)")
	if b.sh.tab.Peek() != knowledge.Plans || b.sh.selPlan.Peek() != plan1 {
		t.Errorf("tab %s, plan %q", b.sh.tab.Peek(), b.sh.selPlan.Peek())
	}
	if !layout.IsOpen(b.ps.Layout("mac-mini/sessions/s1"), layout.Knowledge) {
		t.Error("the pane is not open")
	}
}

func TestNoteMenuCopiesAndLinksPlan(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("WebKit 的 :has() 很慢")
	b.clickNth("更多操作", -1)
	b.click("复制内容")
	if got := b.tt.Clipboard(); got != "WebKit 的 :has() 很慢\n大列表里避免使用。" {
		t.Errorf("clipboard %q", got)
	}
	b.has("已复制笔记内容")
	b.toastsGo()
	b.clickNth("更多操作", -1)
	b.click("关联计划")
	b.click("发版清单")
	b.tt.Frame()
	if b.entry().Notes[1].Plan != ws+"/plans/release" {
		t.Errorf("plan %q", b.entry().Notes[1].Plan)
	}
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	b.click("发版清单")
	if b.sh.tab.Peek() != knowledge.Plans || b.sh.selPlan.Peek() != ws+"/plans/release" {
		t.Errorf("tab %s, plan %q", b.sh.tab.Peek(), b.sh.selPlan.Peek())
	}
}

func TestDeleteHidesUndoesAndFires(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("WebKit 的 :has() 很慢")
	b.clickNth("更多操作", -1)
	b.click("删除")
	b.has("已删除「WebKit 的 :has() 很慢」", "选择一条笔记查看或编辑")
	b.hasNot("来自会话 ↗")
	b.click("撤销")
	b.has("来自会话 ↗")
	b.tt.Advance(6 * time.Second)
	b.tt.Frame()
	if len(b.entry().Notes) != 3 {
		t.Fatalf("notes %d after undo", len(b.entry().Notes))
	}
	b.click("WebKit 的 :has() 很慢")
	b.clickNth("更多操作", -1)
	b.click("删除")
	b.tt.Advance(4 * time.Second)
	if len(b.entry().Notes) != 3 {
		t.Fatal("deleted before the window passed")
	}
	b.tt.Advance(2 * time.Second)
	b.tt.Frame()
	if len(b.entry().Notes) != 2 {
		t.Errorf("notes %d after the window", len(b.entry().Notes))
	}
	b.hasNot("已删除「WebKit 的 :has() 很慢」")
}

func TestTodosSortToggleAndLock(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("项目待办")
	rows := []string{"完成 补齐知识面板的对拍场景", "完成 接上新建会话的钩子", "完成 更新 wiki 截图", "取消完成 修复侧栏滚动抖动"}
	var ys []float32
	for _, r := range rows {
		ys = append(ys, mid(b, r).Y)
	}
	if !slices.IsSorted(ys) {
		t.Errorf("rows at %v", ys)
	}
	b.click("查看前置依赖")
	b.has("等待前置待办完成：补齐知识面板的对拍场景")
	b.click("完成 补齐知识面板的对拍场景")
	if !b.todo("t1").Done {
		t.Fatal("t1 not done")
	}
	b.hasNot("查看前置依赖")
	if mid(b, "取消完成 补齐知识面板的对拍场景").Y < mid(b, "完成 更新 wiki 截图").Y {
		t.Error("a done todo stays above those not done")
	}
}

func TestTodoInlineEdit(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("项目待办")
	b.click("更新 wiki 截图")
	b.has("Enter 保存 · Esc 或清空取消")
	b.tt.Type("和 README")
	b.tt.Key(0, ui.KeyEnter)
	b.tt.Frame()
	if got := b.todo("t3").Text; got != "更新 wiki 截图和 README" {
		t.Errorf("text %q", got)
	}
	b.click("更新 wiki 截图和 README")
	b.tt.Type("不要")
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	if got := b.todo("t3").Text; got != "更新 wiki 截图和 README" {
		t.Errorf("text %q after Escape", got)
	}
	b.hasNot("Enter 保存 · Esc 或清空取消")
}

func TestTodoSendsToSessions(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("项目待办")
	tl := b.m.Timeline(s1)
	b.act.Watch(s1)
	b.tt.Frame()
	before := len(tl.Items.Peek())
	b.clickNth("发送到会话", 2)
	b.click("发到当前会话")
	if len(tl.Items.Peek()) <= before {
		t.Error("nothing sent")
	}
	b.has("已发送到当前会话")
	b.clickNth("发送到会话", 2)
	b.click("发到新 worktree 会话")
	if len(b.sessions) != 1 || !strings.HasPrefix(b.sessions[0], "更新 wiki 截图|todo/wiki-") {
		t.Fatalf("sessions %q", b.sessions)
	}
	if got := b.nav.Current().String(); got != "/s/mac-mini/n9" {
		t.Errorf("at %q", got)
	}
}

func TestTodoMenuReorderDepsAndClear(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("项目待办")
	b.clickNth("待办操作", 2)
	b.hasNot("下移")
	b.click("上移")
	b.tt.Frame()
	if got := names(b.entry().Todos); got[1] != ws+"/todos/t3" {
		t.Errorf("order %q", got)
	}
	// t1 waits on t2 once set, and on nothing once unlinked from its plan.
	b.clickNth("待办操作", 0)
	b.click("前置依赖")
	b.click("接上新建会话的钩子")
	b.tt.Frame()
	if got := b.todo("t1").DependsOn; !slices.Equal(got, []string{ws + "/todos/t2"}) {
		t.Errorf("depends on %q", got)
	}
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	b.clickNth("待办操作", 0)
	b.click("关联计划")
	b.click("不关联计划")
	b.tt.Frame()
	if td := b.todo("t1"); td.Plan != "" || len(td.DependsOn) != 0 {
		t.Errorf("t1 %v", td)
	}
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Key(0, ui.KeyEscape)
	b.tt.Frame()
	if err := b.tt.RightClick("修复侧栏滚动抖动"); err != nil {
		t.Fatal(err)
	}
	b.tt.Frame()
	b.has("编辑", "发到当前会话", "发到新会话", "发到新 worktree 会话", "删除")
	b.click("清除已完成（1）")
	b.has("已清除 1 条已完成待办")
	if len(b.entry().Todos) != 3 {
		t.Errorf("todos %d", len(b.entry().Todos))
	}
}

func TestPlanListAndCreate(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("计划")
	b.has("2/5", "3/3", "3 天前")
	b.click("输入计划标题并创建…")
	b.tt.Type("新计划")
	b.tt.Key(0, ui.KeyEnter)
	b.tt.Frame()
	if b.sh.selPlan.Peek() != b.entry().Plans[0].Name || b.entry().Plans[0].Title != "新计划" {
		t.Errorf("open %q, plans %v", b.sh.selPlan.Peek(), b.entry().Plans)
	}
	b.has("尚无正文，点击右上角编辑按钮开始编写计划和 ## Steps。")
}

func TestPlanLaunches(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("计划")
	b.click("原生界面迁移")
	b.has("把网页的界面逐块搬到 MyGo 原生绘制，按网页 1:1。", "时间线")
	if r, ok := b.tt.Find("原生界面迁移"); !ok || slices.ContainsFunc(b.tt.Texts(), func(s string) bool { return s == "# 原生界面迁移" }) {
		t.Errorf("title %v", r)
	}
	b.click("实施")
	b.click("在新 worktree 中实施")
	if len(b.sessions) != 1 || !strings.HasPrefix(b.sessions[0], knowledge.ImplementPrompt(b.entry().Plans[0])+"|plan/task-") {
		t.Fatalf("sessions %q", b.sessions)
	}
	b.tt.Frame()
	if b.entry().Plans[0].Session != "sessions/n9" {
		t.Errorf("plan's session %q", b.entry().Plans[0].Session)
	}
	if got := b.nav.Current().String(); got != "/s/mac-mini/n9" {
		t.Errorf("at %q", got)
	}
	b.clickNth("计划更多操作", -1)
	b.click("在新会话中改进")
	if len(b.sessions) != 2 || b.sessions[1] != knowledge.ImprovePrompt(b.entry().Plans[0])+"|" {
		t.Errorf("sessions %q", b.sessions)
	}
}

func TestPlanSaveAndConflict(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("计划")
	b.click("原生界面迁移")
	b.click("编辑计划")
	b.tt.Key(ui.Cmd, ui.KeyEnd)
	b.tt.Type("- [x] 文档\n")
	b.tt.Key(ui.Cmd, ui.KeyS)
	b.tt.Frame()
	b.has("计划已保存")
	if pr := b.entry().Plans[0].Progress; pr.Done != 3 || pr.Total != 6 {
		t.Errorf("progress %v", pr)
	}
	fixture.EditPlan(b.fix, "mac-mini", plan1, "# 原生界面迁移\n\n智能体改过。\n")
	b.toastsGo()
	b.tt.Type("再改")
	b.click("保存")
	b.has("磁盘上的文件已被别处修改")
	b.click("仍然覆盖")
	b.hasNot("磁盘上的文件已被别处修改")
	fixture.EditPlan(b.fix, "mac-mini", plan1, "# 原生界面迁移\n\n又被改过。\n")
	b.toastsGo()
	b.click("编辑计划 Markdown")
	b.tt.Type("！")
	b.click("保存")
	b.click("重新载入")
	b.click("预览计划")
	b.has("又被改过。")
}

func TestPlanTodos(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("计划")
	b.click("原生界面迁移")
	b.has("此计划下的项目待办", "0/2", "补齐知识面板的对拍场景", "接上新建会话的钩子")
	b.hasNot("更新 wiki 截图")
	b.click("为此计划添加待办")
	b.tt.Type("写计划的测试")
	b.tt.Key(0, ui.KeyEnter)
	b.tt.Frame()
	b.has("写计划的测试", "0/3")
	if td := b.entry().Todos[slices.IndexFunc(b.entry().Todos, func(t *nodev1.ProjectTodo) bool { return t.Text == "写计划的测试" })]; td.Plan != plan1 {
		t.Errorf("todo %v", td)
	}
}

func TestPlansPollWhileShown(t *testing.T) {
	b, _, loads := failingBench(t, nil)
	b.click("计划")
	b.click("原生界面迁移")
	start := *loads
	fixture.EditPlan(b.fix, "mac-mini", plan1, "# 原生界面迁移\n\n轮询看到的改动。\n")
	b.tt.Frame()
	b.tt.Advance(10 * time.Second)
	b.tt.Frame()
	b.has("轮询看到的改动。")
	if *loads < start+2 {
		t.Errorf("loads %d, from %d", *loads, start)
	}
	b.click("笔记")
	at := *loads
	b.tt.Advance(25 * time.Second)
	if *loads != at {
		t.Errorf("%d loads off the plans", *loads-at)
	}
}

func TestMemoryScopesGroupsAndSearch(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("记忆与规则")
	b.has("当前项目", "全局", "Claude Code", "Codex", "CLAUDE.md", "./CLAUDE.md", "./.claude/rules/ui.md", "规则", "自动记忆",
		"/Users/me/.claude/projects/-Users-me-trizano/memory/MEMORY.md", "未创建", "点击创建", "3 小时前")
	b.hasNot("/Users/me/.codex/AGENTS.md")
	b.click("全局")
	b.has("/Users/me/.codex/AGENTS.md", "/Users/me/.claude/CLAUDE.md")
	b.hasNot("./CLAUDE.md")
	b.click("当前项目")
	b.click("搜索 trizano")
	b.tt.Type(".codex")
	b.tt.Frame()
	b.has("/Users/me/.codex/AGENTS.md")
	b.hasNot("./AGENTS.md")
}

func TestMemoryEditorReadsAndWrites(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("记忆与规则")
	b.click("CLAUDE.md")
	b.has("claude · 指令", "当前项目")
	if a, _ := b.tt.AccessNamed("编辑 CLAUDE.md"); a.Value != "# CLAUDE.md\n\n不写防御性代码。\n" {
		t.Errorf("CLAUDE.md reads %q", a.Value)
	}
	b.click("编辑 CLAUDE.md")
	b.tt.Type("补充")
	b.tt.Frame()
	b.has("有改动")
	b.click("保存")
	b.has("文件已保存")
	b.hasNot("有改动")
	b.toastsGo()
	b.click("AGENTS.md")
	b.has("新建", "创建并保存")
	b.click("编辑 AGENTS.md")
	b.tt.Type("# 约定")
	b.click("创建并保存")
	b.tt.Frame()
	b.hasNot("未创建")
	// Outside the workspace: the global files.
	b.click("全局")
	b.click("/Users/me/.codex/AGENTS.md")
	if a, _ := b.tt.AccessNamed("编辑 AGENTS.md"); a.Value != "# 全局 Codex 约定\n" {
		t.Errorf("the global AGENTS.md reads %q", a.Value)
	}
}

func TestOfflineIsReadOnly(t *testing.T) {
	b, _, loads := failingBench(t, nil)
	mac := b.m.Nodes.Peek()[0]
	info := proto.Clone(mac.Info.Peek()).(*hubv1.Node)
	info.State = hubv1.NodeState_NODE_STATE_OFFLINE
	mac.Info.Set(info)
	b.tt.Frame()
	b.has("只读缓存", "Windows 锁文件方案")
	if r, ok := b.tt.AccessByRole(ui.RoleButton, "添加"); !ok || !r.Disabled {
		t.Errorf("添加 %+v", r)
	}
	b.click("Windows 锁文件方案")
	b.hasNot("编辑笔记", "挂到本会话", "取消挂接")
	if _, ok := b.tt.AccessByRole(ui.RoleButton, "已挂到本会话"); ok {
		t.Error("the detail offers to unpin")
	}
	b.click("项目待办")
	b.hasNot("待办操作", "发送到会话")
	b.click("计划")
	at := *loads
	b.tt.Advance(25 * time.Second)
	if *loads != at {
		t.Errorf("%d loads while offline", *loads-at)
	}
}

func TestOneTodoChangeMakesNoNodes(t *testing.T) {
	b := open(t, 1200, 800, nil)
	b.click("项目待办")
	b.tt.Advance(time.Second)
	text := "更新 wiki 截图（新）"
	before := b.tt.Stats()
	if _, err := b.act.Node("mac-mini").Knowledge.UpdateTodo(context.Background(), &nodev1.UpdateTodoRequest{Name: ws + "/todos/t3", Text: &text}); err != nil {
		t.Fatal(err)
	}
	b.tt.Frame()
	b.has(text)
	if made := b.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("made %d nodes", made)
	}
}

func TestDialogShowsAndCloses(t *testing.T) {
	b := open(t, 1200, 800, nil)
	notes := b.m.Nodes.Peek()[0].Workspaces.Peek()[1]
	b.tt.Frame()
	b.c.Post(func() { ShowDialog("mac-mini", notes) })
	b.tt.Frame()
	b.has("项目知识", "关闭项目知识", "搜索 notes")
	if r, ok := b.tt.Find("项目知识 - notes"); !ok || r.W < 900 {
		t.Errorf("dialog %v", r)
	}
	// DialogPopup's own close button lies over the bar's, as on the web.
	b.click("Close")
	b.hasNot("关闭项目知识")
}

func TestNodeReloadedLoadsWatchedAgain(t *testing.T) {
	b, fail, loads := failingBench(t, nil)
	before := *loads
	fixture.Reload(b.act.(failing).Actions, "mac-mini", false)
	b.tt.Frame()
	if *loads != before+1 {
		t.Fatalf("loads %d, want %d", *loads, before+1)
	}
	// A reload that fails keeps what was held.
	*fail = connect.NewError(connect.CodeUnavailable, "节点不可达")
	fixture.Reload(b.act.(failing).Actions, "mac-mini", false)
	b.tt.Frame()
	b.has("Windows 锁文件方案", "刷新项目知识失败（节点不可达），已保留上次内容")
}
