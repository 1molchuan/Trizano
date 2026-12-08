package taskspane

// The background tasks pane, as a user sees it (each test is a line):
//
//  1. Nothing to show says "后台任务会显示在这里" (TestEmpty).
//  2. The running tasks are under "正在运行" and the finished ones under
//     "已完成", each with its count, the latest finished first
//     (TestGroupsAndOrder).
//  3. A group's head folds its tasks and unfolds them (TestGroupFolds).
//  4. Of many finished tasks twenty show, and "显示全部" shows the rest
//     (TestShowAll).
//  5. "清除已完成的任务" hides the finished ones, is disabled with none, and a
//     task that finishes after it shows, whatever the node's clock says
//     (TestClear).
//  6. A card shows the title, a mark for a running, failed or stopped task, and
//     how long it ran, a running one ticking each second (TestCardMarksAndTicks).
//  7. A card opens to what kind of task it is, how long it ran, and its
//     summary (TestOpenShowsDetails).
//  8. A command's output shows with its escape sequences dropped, fetched
//     again every two seconds while it runs (TestOutputPolls).
//  9. An output that fails keeps what it had, says why and offers "重试"
//     (TestOutputFailureRetries).
// 10. "停止此任务" is there for a running task that can stop, stops it, and
//     says why when it cannot (TestStop).
// 11. "在时间线中查看" is there when the tool call that started the task is in the
//     timeline, and takes the panes aside, a sheet back to the chat
//     (TestShowInTimeline).
// 12. A running subagent shows what it does on its closed card; open, its
//     steps, its totals and what it returned (TestSubagent).
// 13. The to-dos of the latest turn show above the tasks, as a card that
//     folds (TestTodos).
// 14. A task that changes changes its own row, and none is made
//     (TestChangeMakesNothing).
// 15. "复制输出" copies the output (TestCopyOutput).
// 16. On a phone the pane shows alone in a sheet, with the same cards
//     (TestPhoneSheet).

import (
	"fmt"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/stage"
	"github.com/1molchuan/trizano/native/app/store"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "taskspane-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}

// epoch is where a tester's clock starts.
var epoch = time.Unix(1_000_000, 0)

type rig struct {
	key state.SessionKey
	t   *testing.T
	tt  *ui.Tester
	m   *state.App
	act state.Actions
	ps  *layout.Panes
	n   *state.Node
}

// newRig is the stage over the sample data with the pane installed, s2 shown
// and its tasks those of the test.
func newRig(t *testing.T, w, h float32, tasks ...*nodev1.Task) *rig {
	return newRigOf(t, s1, w, h, tasks...)
}

func newRigOf(t *testing.T, key state.SessionKey, w, h float32, tasks ...*nodev1.Task) *rig {
	r := &rig{t: t, key: key}
	r.tt = ui.NewTester(func() {
		theme.Use()
		st := store.Use()
		for _, k := range []string{layout.SplitStorageKey, layout.PanesStorageKey} {
			st.Local.Remove(k)
		}
		r.m = state.New()
		n := nav.Use()
		r.act = fixture.NewInstant(r.m)
		r.n = r.m.Nodes.Peek()[0]
		var named []*state.Task
		for _, tk := range tasks {
			named = append(named, state.NewNamed(tk))
		}
		r.n.Tasks.Set(named)
		r.ps = panes.Use()
		stage.Keep(r.m, r.act)
		Install(Hooks{
			OpenFile:   func(panes.Props, string, int) {},
			RunCommand: func(panes.Props, string, bool) {},
			Media:      func(panes.Props, string, bool) string { return "" },
		})
		hooks := stage.Hooks{
			Hooks: panes.Hooks{
				Sidebar: panes.Sidebar{Away: func() bool { return true }, Open: func() bool { return false }, Fold: func(bool) {}, Drawer: func(bool) {}, Trigger: func() {}},
				Pill:    func(*state.Session) {},
				OpenURL: func(panes.Props, string) {},
			},
			Header:     func(state.SessionKey, *stage.Pane, func()) { ui.Text("头部") },
			Timeline:   func(state.SessionKey) { ui.Text("时间线").Style(s.Grow(1)) },
			Composer:   func(state.SessionKey) {},
			NewSession: func(layout.Hints, *stage.Pane, func(state.SessionKey)) {},
		}
		n.View(func() { stage.View(r.m, r.act, hooks) })
		n.Go(nav.SessionOf(r.key))
		keys.Root()
		overlay.Root()
		toast.Viewport()
		toast.Host()
	}, w, h)
	r.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := r.tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		r.tt.Close()
	})
	r.tt.Frame()
	return r
}

// mk is a task of s2 that began at the epoch, ended after d, or still runs.
func mk(id string, kind nodev1.TaskKind, title string, st nodev1.TaskState, d time.Duration) *nodev1.Task {
	t := &nodev1.Task{Name: "sessions/s1/tasks/" + id, Kind: kind, Title: title, State: st, CreateTime: timestamppb.New(epoch)}
	if st != nodev1.TaskState_TASK_STATE_RUNNING {
		t.EndTime = timestamppb.New(epoch.Add(d))
	}
	return t
}

const (
	shell     = nodev1.TaskKind_TASK_KIND_SHELL
	agent     = nodev1.TaskKind_TASK_KIND_AGENT
	runs      = nodev1.TaskState_TASK_STATE_RUNNING
	completed = nodev1.TaskState_TASK_STATE_COMPLETED
	failing   = nodev1.TaskState_TASK_STATE_FAILED
	stopped   = nodev1.TaskState_TASK_STATE_STOPPED
)

func (r *rig) scope() string { return r.key.Node + "/sessions/" + r.key.Session }

func (r *rig) show() {
	r.ps.Open(r.scope(), layout.Tasks)
	r.tt.Frame()
	r.tt.Frame()
}

func (r *rig) has(text string) bool { return r.tt.HasText(text) }

func (r *rig) click(label string) {
	r.t.Helper()
	if err := r.tt.Click(label); err != nil {
		r.t.Fatalf("%v; texts %q", err, r.tt.Texts())
	}
	r.tt.Frame()
}

func (r *rig) y(label string) float32 {
	r.t.Helper()
	b, ok := r.tt.Find(label)
	if !ok {
		r.t.Fatalf("no %q in %q", label, r.tt.Texts())
	}
	return b.Y
}

// withoutTodos takes the to-dos out of s2's timeline.
func (r *rig) withoutTodos() {
	t := r.m.Timeline(r.key)
	var kept []*state.Item
	for _, it := range t.Items.Peek() {
		if it.Value.Peek().GetTodos() == nil {
			kept = append(kept, it)
		}
	}
	t.Items.Set(kept)
	r.tt.Frame()
}

func TestEmpty(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	r.withoutTodos()
	if !r.has("后台任务会显示在这里") {
		t.Errorf("texts %q", r.tt.Texts())
	}
}

func TestGroupsAndOrder(t *testing.T) {
	r := newRig(t, 1400, 800,
		mk("a", shell, "跑单测", runs, 0),
		mk("b", shell, "第一个完成", completed, 10*time.Second),
		mk("c", shell, "第三个完成", completed, 30*time.Second),
		mk("d", shell, "第二个完成", failing, 20*time.Second))
	r.show()
	r.withoutTodos()
	for _, label := range []string{"正在运行 1", "已完成 3"} {
		if _, ok := r.tt.Find(label); !ok {
			t.Fatalf("no %q in %q", label, r.tt.Texts())
		}
	}
	if !(r.y("跑单测") < r.y("第三个完成") && r.y("第三个完成") < r.y("第二个完成") && r.y("第二个完成") < r.y("第一个完成")) {
		t.Errorf("order: %q", r.tt.Texts())
	}
}

func TestGroupFolds(t *testing.T) {
	r := newRig(t, 1400, 800, mk("a", shell, "跑单测", runs, 0), mk("b", shell, "已跑完", completed, time.Second))
	r.show()
	r.click("正在运行 1")
	if r.has("跑单测") || !r.has("已跑完") {
		t.Fatalf("folding one group: %q", r.tt.Texts())
	}
	r.click("正在运行 1")
	if !r.has("跑单测") {
		t.Fatal("the group does not unfold")
	}
}

func TestShowAll(t *testing.T) {
	var tasks []*nodev1.Task
	for i := range 25 {
		tasks = append(tasks, mk(fmt.Sprint("k", i), shell, fmt.Sprintf("任务%02d", i), completed, time.Duration(i+1)*time.Second))
	}
	r := newRig(t, 1400, 2400, tasks...)
	r.show()
	// Latest first: 24 down to 5 show, 4 to 0 wait.
	if !r.has("任务24") || r.has("任务04") {
		t.Fatalf("twenty show: %q", r.tt.Texts())
	}
	r.click("显示全部")
	if !r.has("任务00") || r.has("显示全部") {
		t.Errorf("all show: %q", r.tt.Texts())
	}
}

func TestClear(t *testing.T) {
	r := newRig(t, 1400, 800, mk("a", shell, "旧任务", completed, 10*time.Second), mk("b", shell, "旧任务二", failing, 20*time.Second))
	r.show()
	r.click("清除已完成的任务")
	if r.has("旧任务") || r.has("已完成 ") {
		t.Fatalf("after clearing: %q", r.tt.Texts())
	}
	if a, ok := r.tt.AccessNamed("清除已完成的任务"); !ok || !a.Disabled {
		t.Errorf("the clear button with nothing to clear: %+v", a)
	}
	// A task that ends later than the latest cleared shows, though the
	// node's clock is nowhere near this device's.
	r.n.Tasks.Set(append(r.n.Tasks.Peek(), state.NewNamed(mk("c", shell, "新任务", completed, 25*time.Second))))
	r.tt.Frame()
	if !r.has("新任务") || r.has("旧任务二") {
		t.Errorf("a task finishing later: %q", r.tt.Texts())
	}
}

func TestCardMarksAndTicks(t *testing.T) {
	r := newRig(t, 1400, 800,
		mk("a", shell, "跑着", runs, 0),
		mk("b", shell, "坏了", failing, 65*time.Second),
		mk("c", shell, "停了", stopped, 3700*time.Second),
		mk("d", shell, "瞬间", completed, 100*time.Millisecond))
	r.show()
	r.withoutTodos()
	for _, text := range []string{"正在运行", "失败", "已停止", "1 分 05 秒", "1 小时 01 分", "不到 1 秒"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	r.tt.Advance(5 * time.Second)
	if !r.has("5 秒") && !r.has("6 秒") {
		t.Errorf("the running task does not tick: %q", r.tt.Texts())
	}
}

func TestOpenShowsDetails(t *testing.T) {
	a := mk("a", shell, "构建", completed, 83*time.Second)
	a.Summary = "构建 **成功**"
	r := newRig(t, 1400, 800, a)
	r.show()
	r.click("构建")
	for _, text := range []string{"命令 · 1 分 23 秒", "构建 成功"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
	r.click("构建")
	if r.has("命令 · 1 分 23 秒") {
		t.Error("the card stays open")
	}
}

func TestOutputPolls(t *testing.T) {
	r := newRig(t, 1400, 800, mk("k", shell, "测试", runs, 0))
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "\x1b[32m通过\x1b[0m\n进度 10%\r进度 90%\n", nil)
	r.show()
	r.click("测试")
	if !r.has("通过") || r.has("\x1b") || !r.has("进度 90%") || r.has("进度 10%") {
		t.Fatalf("output: %q", r.tt.Texts())
	}
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "又多了一行", nil)
	r.tt.Advance(2 * time.Second)
	if !r.has("又多了一行") {
		t.Errorf("not fetched again: %q", r.tt.Texts())
	}
	// An ended task is fetched once more, for its last words, and then no
	// more.
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "最后一行", nil)
	done := mk("k", shell, "测试", completed, 9*time.Second)
	r.n.Tasks.Peek()[0].Info.Set(done)
	r.tt.Frame()
	if !r.has("最后一行") {
		t.Fatalf("no last words: %q", r.tt.Texts())
	}
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "不该看到", nil)
	r.tt.Advance(5 * time.Second)
	if r.has("不该看到") {
		t.Error("an ended task is still polled")
	}
}

func TestOutputFailureRetries(t *testing.T) {
	r := newRig(t, 1400, 800, mk("k", shell, "测试", runs, 0))
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "第一段", nil)
	r.show()
	r.click("测试")
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "", connect.NewError(connect.CodeNotFound, "进程已经退出"))
	r.tt.Advance(2 * time.Second)
	if !r.has("第一段") || !r.has("进程已经退出") {
		t.Fatalf("a failure keeps what it had and says why: %q", r.tt.Texts())
	}
	// The polling ended with the failure.
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "恢复了", nil)
	r.tt.Advance(4 * time.Second)
	if r.has("恢复了") {
		t.Fatal("polling goes on after a failure")
	}
	r.click("重试")
	if !r.has("恢复了") || r.has("进程已经退出") {
		t.Errorf("after retrying: %q", r.tt.Texts())
	}
}

func TestStop(t *testing.T) {
	a := mk("a", shell, "能停的", runs, 0)
	a.Stoppable = true
	b := mk("b", shell, "不能停的", runs, 0)
	r := newRig(t, 1400, 800, a, b)
	r.show()
	r.click("不能停的")
	if r.has("停止此任务") {
		t.Fatal("a task that cannot stop offers it")
	}
	r.click("不能停的")
	r.click("能停的")
	fixture.FailStop(r.act, connect.NewError(connect.CodeFailedPrecondition, "任务已经结束"))
	r.click("停止此任务")
	if !r.has("无法停止任务") || !r.has("任务已经结束") {
		t.Fatalf("no failure: %q", r.tt.Texts())
	}
	fixture.FailStop(r.act, nil)
	r.click("停止此任务")
	if got := fixture.Stopped(r.act); len(got) != 1 || got[0] != "sessions/s1/tasks/a" {
		t.Errorf("stopped %v", got)
	}
	if !r.has("已停止") || r.has("停止此任务") {
		t.Errorf("after stopping: %q", r.tt.Texts())
	}
}

func TestShowInTimeline(t *testing.T) {
	a := mk("a", shell, "有来历", completed, time.Second)
	b := mk("b", shell, "没来历", completed, 2*time.Second)
	r := newRig(t, 1400, 800, a, b)
	r.show()
	call := ""
	for _, it := range r.m.Timeline(r.key).Items.Peek() {
		if it.Value.Peek().GetTool().GetName() == "Bash" {
			call = it.ID
		}
	}
	a.ToolItem = call
	r.n.Tasks.Peek()[0].Info.Set(a)
	r.tt.Frame()
	r.click("没来历")
	if r.has("在时间线中查看") {
		t.Fatal("a task of no call offers it")
	}
	r.click("没来历")
	r.ps.Maximize(r.scope(), layout.Tasks)
	r.tt.Frame()
	r.click("有来历")
	r.click("在时间线中查看")
	if got, ok := r.ps.TimelineJump(r.scope()); !ok || got.ItemID != call {
		t.Errorf("jump %+v %v, want %q", got, ok, call)
	}
	if r.ps.Layout(r.scope()).Maximized != "" {
		t.Error("the pane stays maximized over the chat")
	}
}

func TestSubagent(t *testing.T) {
	r := newRigOf(t, state.SessionKey{Node: "mac-mini", Session: "s2"}, 1400, 800)
	r.show()
	// The fixture's s2 has a running subagent task, k2, which the timeline's
	// load tied to its call.
	k2 := r.n.Tasks.Peek()[0]
	for _, tk := range r.n.Tasks.Peek() {
		if tk.Name == "sessions/s1/tasks/k2" {
			k2 = tk
		}
	}
	info := k2.Info.Peek()
	if info.GetToolItem() == "" {
		t.Fatal("the fixture's subagent task has no call")
	}
	if !r.has("正在读取 scroll.go") {
		t.Errorf("no live line on the closed card: %q", r.tt.Texts())
	}
	r.click(info.GetTitle())
	for _, text := range []string{"子代理 · Explore", "1 次工具调用"} {
		if !r.has(text) {
			t.Errorf("no %q in %q", text, r.tt.Texts())
		}
	}
}

func TestTodos(t *testing.T) {
	r := newRig(t, 1400, 800)
	r.show()
	if !r.has("本轮步骤") || !r.has("1/3 已完成") || !r.has("换成原生列表") {
		t.Fatalf("to-dos: %q", r.tt.Texts())
	}
	r.click("本轮步骤")
	if r.has("换成原生列表") {
		t.Error("the card does not fold")
	}
}

func TestChangeMakesNothing(t *testing.T) {
	r := newRig(t, 1400, 800, mk("a", shell, "甲", runs, 0), mk("b", shell, "乙", completed, time.Second))
	r.show()
	r.withoutTodos()
	before := r.tt.Stats()
	changed := mk("a", shell, "甲", runs, 0)
	changed.Summary = "有进展了"
	r.n.Tasks.Peek()[0].Info.Set(changed)
	r.tt.Frame()
	if made := r.tt.Stats().Made - before.Made; made != 0 {
		t.Errorf("a task changed and %d nodes were made", made)
	}
}

func TestCopyOutput(t *testing.T) {
	r := newRig(t, 1400, 800, mk("k", shell, "测试", completed, time.Second))
	fixture.SetTaskOutput(r.act, "sessions/s1/tasks/k", "ok 全部通过", nil)
	r.show()
	r.click("测试")
	r.click("复制输出")
	if got := r.tt.Clipboard(); got != "ok 全部通过" {
		t.Errorf("copied %q", got)
	}
}

func TestPhoneSheet(t *testing.T) {
	r := newRig(t, 390, 800, mk("a", shell, "跑单测", runs, 0))
	r.show()
	if !r.has("返回") || !r.has("跑单测") {
		t.Errorf("sheet: %q", r.tt.Texts())
	}
}
