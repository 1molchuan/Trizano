package session_test

// A session's page around its timeline, as a user sees it:
//
//  1. The header shows the machine, the workspace and the title; as it
//     narrows the machine goes under 672 and the workspace under 512; the
//     workspace's link starts a session there (TestCrumbsFollowTheWidth).
//  2. A delegated session's "父会话" goes to its parent, a fork's chip to its
//     source, and a worktree's chip names its branch (TestParentForkAndBranchChips).
//  3. The state: a running turn's time ticks each second; a session waiting
//     on a question says "待回答", on an approval "待批准"
//     (TestStatusTellsWhatItWaitsOn).
//  4. The title opens its menu: the timeline's search with its keys, a split
//     with another session, and the session's actions, without opening it
//     beside itself (TestTitleMenuListsTheActions).
//  5. "重命名" edits the title in place: Enter saves, Escape keeps the old one,
//     leaving the field saves (TestRenameInPlace).
//  6. "置顶" pins and turns into "取消置顶"; "归档" archives and offers to undo
//     in a toast, which brings it back (TestPinAndArchive).
//  7. "删除会话" asks first; for a worktree's session it offers to clean the
//     worktree up too, which the delete then asks for; with the setting off
//     and no worktree it deletes at once (TestDeleteAsksFirst).
//  8. "AI 重新生成标题" retitles the session and says so; "复制会话 ID" copies
//     it (TestRegenerateTitleAndCopyID).
//  9. "在终端打开原版 CLI" opens a terminal of the agent and goes to it
//     (TestOpenNativeCLI).
// 10. The split menu lists the other sessions with their machines; one
//     chosen opens beside the pane (TestSplitWithAnotherSession).
// 11. The editor's button opens the workspace over ssh as this device's
//     settings say; another editor chosen in its menu becomes the setting
//     and the button follows; a reverse node without a host says why it
//     cannot (TestOpenInEditor).
// 12. The Git chip shows "+12 −3 ↑1" and opens the Git pane; the IDE button
//     goes to the workspace's IDE window (TestGitChipAndIDE).
// 13. On a phone there is no editor's button, no IDE button, no Git chip and
//     no "在 … 中打开" action (TestPhoneLeavesOutTheEditor).
// 14. A script of the editor's menu runs in a docked terminal shown in the
//     panes; run again, the terminal still running it shows instead
//     (TestRunScriptFromTheMenu).
// 15. "添加项目脚本" opens the scripts with an empty row taking the focus;
//     "保存" waits for a name and a command, then saves the workspace's
//     scripts; the repository's scripts show read-only (TestScriptsDialog).
// 16. "交接上下文…" opens the handoff with another agent than the session's
//     and its default model; another agent and model chosen, "开始交接" makes
//     the session and goes to it (TestHandoff).
// 17. With two machines online the handoff's advanced options switch the
//     machine, which takes its first workspace (TestHandoffToAnotherMachine).
// 18. The native import lists what the CLIs keep with their facts;
//     "导入并接管" imports one and goes to it, "打开" goes to the one imported
//     before (TestImportNative).
// 19. The palette's "显示上下文" opens the context over the composer: how full
//     the window is, its categories, the cache and the speed; "压缩上下文"
//     sends /compact and closes it; Escape closes it; left open as the
//     session goes, it is closed as it comes back (TestContextWindow).
// 20. The context's branch opens the branches; one chosen is switched to
//     once confirmed; a new one is made with Enter (TestBranchMenu).
// 21. The context's sources unfold to their files, which open in the panes;
//     the outputs list the files the turns changed, and the cost what the
//     session spent (TestSourcesOutputsAndCost).
// 22. A change of the title changes the title's text and makes nothing
//     (TestTitleChangeMakesNothing).
// 23. While a title is written, its sparkle and its text pulse in the header
//     and in the sidebar's row (TestTitlePulsesWhileWritten).

import (
	"context"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app"
	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
)

// TestMain keeps the store the views write in a directory of the tests'.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "session-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

var (
	s1 = state.SessionKey{Node: "mac-mini", Session: "s1"}
	s2 = state.SessionKey{Node: "mac-mini", Session: "s2"}
	s3 = state.SessionKey{Node: "mac-mini", Session: "s3"}
)

const scope1 = "mac-mini/sessions/s1"

// spy is the sample actions, which note the deletes asked for.
type spy struct {
	state.Actions
	deletes []*nodev1.DeleteSessionRequest
}

type recorded struct {
	nodev1connect.SessionServiceClient
	sp *spy
}

func (r recorded) DeleteSession(ctx context.Context, req *nodev1.DeleteSessionRequest) (*nodev1.DeleteSessionResponse, error) {
	r.sp.deletes = append(r.sp.deletes, req)
	return r.SessionServiceClient.DeleteSession(ctx, req)
}

func (sp *spy) Node(id string) *state.NodeClients {
	c := sp.Actions.Node(id)
	c.Sessions = recorded{c.Sessions, sp}
	return c
}

// env is a window over the sample data showing a session.
type env struct {
	tt    *ui.Tester
	m     *state.App
	n     *nav.Nav
	sp    *spy
	set   *settings.Settings
	ps    *layout.Panes
	split *layout.Split
	c     *ui.Context
}

// open shows the window at the size, on the session's page, its settings
// as they start.
func open(t *testing.T, w, h float32, key state.SessionKey) *env {
	e := &env{}
	e.tt = ui.NewTester(func() {
		theme.Use()
		e.m, e.n, e.set, e.ps, e.split, e.c = state.New(), nav.Use(), settings.Use(), panes.Use(), layout.UseSplit(), ui.Current()
		e.set.Reset()
		e.sp = &spy{Actions: fixture.NewInstant(e.m)}
		app.Window(e.m, e.sp, func() { connect.View(func(*client.Hub) {}) })
	}, w, h)
	e.tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		for _, where := range slices.Concat(e.tt.Untracked(), e.tt.OwnedWrites(), e.tt.StaticEffects()) {
			if strings.Contains(where, "/session/") {
				t.Errorf("read once, written or static in a view: %s", where)
			}
		}
		e.tt.Close()
	})
	e.tt.Frame()
	e.n.Go(nav.SessionOf(key))
	e.tt.Frame()
	e.tt.Frame()
	return e
}

func (e *env) click(t *testing.T, label string) {
	t.Helper()
	if err := e.tt.Click(label); err != nil {
		t.Fatalf("%v; texts %q", err, e.tt.Texts())
	}
	e.tt.Frame()
}

func (e *env) has(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !e.tt.HasText(text) {
			t.Errorf("no %q in %q", text, e.tt.Texts())
		}
	}
}

func (e *env) hasNot(t *testing.T, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if e.tt.HasText(text) {
			t.Errorf("%q shows", text)
		}
	}
}

func (e *env) info(key state.SessionKey) *nodev1.Session { return e.m.Session(key).Info.Peek() }

// edit changes a session as its node would tell.
func (e *env) edit(key state.SessionKey, change func(*nodev1.Session)) {
	info := proto.Clone(e.info(key)).(*nodev1.Session)
	change(info)
	e.m.Session(key).Info.Set(info)
	e.tt.Frame()
}

func (e *env) at(t *testing.T, want string) {
	t.Helper()
	if got := e.n.Current().String(); got != want {
		t.Fatalf("at %q, want %q", got, want)
	}
}

// menu opens the title's menu of s1.
func (e *env) menu(t *testing.T) {
	t.Helper()
	e.click(t, e.info(s1).GetTitle()+" 的操作")
}

func TestCrumbsFollowTheWidth(t *testing.T) {
	e := open(t, 1000, 800, s1)
	// With the sidebar away the machine's name shows in the header alone.
	e.tt.Key(ui.Ctrl, ui.KeyB)
	e.tt.Frame()
	e.has(t, "Mac mini", "原生界面原型")
	if !e.tt.HasExactText("trizano") {
		t.Fatal("no workspace")
	}
	e.click(t, "在这个工作区新建会话")
	e.at(t, "/?node=mac-mini&workspace=workspaces%2Ftrizano")
	e.n.Back()
	e.tt.Frame()
	e.tt.Resize(640, 800)
	e.tt.Frame()
	if e.tt.HasText("Mac mini") || !e.tt.HasExactText("trizano") {
		t.Fatalf("640 wide: %q", e.tt.Texts())
	}
	e.tt.Resize(480, 800)
	e.tt.Frame()
	if e.tt.HasExactText("trizano") || !e.tt.HasText("原生界面原型") {
		t.Fatalf("480 wide: %q", e.tt.Texts())
	}
}

func TestParentForkAndBranchChips(t *testing.T) {
	e := open(t, 1500, 800, s1)
	e.edit(s1, func(i *nodev1.Session) {
		i.Parent = &nodev1.SessionParent{Session: "sessions/s3"}
		i.ForkedFrom, i.ForkedAtTurn = "sessions/s2", 4
		i.WorktreeBranch, i.WorktreePath = "feat/header", "/Users/me/trizano-wt"
	})
	e.has(t, "父会话", "分叉自第 4 轮", "feat/header")
	e.click(t, "查看分叉源会话")
	e.at(t, "/s/mac-mini/s2")
	e.n.Go(nav.SessionOf(s1))
	e.tt.Frame()
	e.click(t, "返回父会话")
	e.at(t, "/s/mac-mini/s3")
}

func TestStatusTellsWhatItWaitsOn(t *testing.T) {
	e := open(t, 1200, 800, s2)
	// The tester's clock starts at this time.
	e.edit(s2, func(i *nodev1.Session) {
		i.TurnStartTime = timestamppb.New(time.Unix(1_000_000, 0).Add(-134 * time.Second))
	})
	e.has(t, "工作中 2m 14s")
	e.tt.Advance(time.Second)
	e.has(t, "工作中 2m 15s")

	e.n.Go(nav.SessionOf(s3))
	e.tt.Frame()
	e.has(t, "待回答")
	e.n.Go(nav.SessionOf(s1))
	e.tt.Frame()
	e.edit(s1, func(i *nodev1.Session) { i.Attention = true })
	e.has(t, "待批准")
}

func TestTitleMenuListsTheActions(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.has(t, "会话内搜索", keys.Label(keys.KeysOf(keys.SessionSearch)), "与另一会话分屏对比", "重命名", "AI 重新生成标题", "交接上下文…",
		"置顶", "归档", "复制会话 ID", "复制工作目录", "在 VS Code 中打开", "在终端打开原版 CLI", "删除会话")
	e.hasNot(t, "在右侧分屏打开")
	e.click(t, "会话内搜索")
	e.has(t, "在当前会话中查找")
}

func TestRenameInPlace(t *testing.T) {
	e := open(t, 1200, 800, s1)
	rename := func() {
		e.menu(t)
		e.click(t, "重命名")
		if !e.tt.Focused("会话标题") {
			t.Fatal("the title's field has not the focus")
		}
	}
	rename()
	e.tt.Type("新的标题")
	e.tt.Key(0, ui.KeyEnter)
	if got := e.info(s1).GetTitle(); got != "新的标题" {
		t.Fatalf("title %q after Enter", got)
	}
	rename()
	e.tt.Type("不要了")
	e.tt.Key(0, ui.KeyEscape)
	if got := e.info(s1).GetTitle(); got != "新的标题" || e.tt.HasText("会话标题") {
		t.Fatalf("title %q after Escape, field %v", got, e.tt.HasText("会话标题"))
	}
	rename()
	e.tt.Type("离开就保存")
	e.click(t, "IDE")
	if got := e.info(s1).GetTitle(); got != "离开就保存" {
		t.Fatalf("title %q after leaving the field", got)
	}
}

func TestPinAndArchive(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.click(t, "置顶")
	if !e.info(s1).GetPinned() {
		t.Fatal("not pinned")
	}
	e.menu(t)
	e.has(t, "取消置顶")
	e.click(t, "归档")
	if e.info(s1).GetArchiveTime() == nil {
		t.Fatal("not archived")
	}
	e.has(t, "已归档「原生界面原型」")
	e.click(t, "撤销")
	if e.info(s1).GetArchiveTime() != nil {
		t.Fatal("the undo left it archived")
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.edit(s1, func(i *nodev1.Session) { i.WorktreePath, i.WorktreeBranch = "/Users/me/trizano-wt", "feat/header" })
	e.menu(t)
	e.click(t, "删除会话")
	e.has(t, "删除会话「原生界面原型」？", "对话记录会一起删除，无法恢复。", "同时清理 Git Worktree 目录", "仅在无未提交改动时安全移除（feat/header）")
	e.click(t, "同时清理 Git Worktree 目录")
	e.click(t, "删除")
	if len(e.sp.deletes) != 1 || !e.sp.deletes[0].GetRemoveWorktree() || e.m.Session(s1) != nil {
		t.Fatalf("deletes %v, session %v", e.sp.deletes, e.m.Session(s1))
	}

	e.set.ConfirmDelete.Set(false)
	e.n.Go(nav.SessionOf(s3))
	e.tt.Frame()
	e.click(t, "整理周报 的操作")
	e.click(t, "删除会话")
	if len(e.sp.deletes) != 2 || e.m.Session(s3) != nil || e.tt.HasText("删除会话「整理周报」？") {
		t.Fatalf("deleted %d, asked %v", len(e.sp.deletes), e.tt.HasText("删除会话「整理周报」？"))
	}
}

func TestRegenerateTitleAndCopyID(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.click(t, "AI 重新生成标题")
	e.has(t, "会话标题已更新", "把时间线换成原生列表")
	e.click(t, "把时间线换成原生列表 的操作")
	e.click(t, "复制会话 ID")
	if got := e.tt.Clipboard(); got != "s1" {
		t.Fatalf("clipboard %q", got)
	}
	e.has(t, "已复制会话 ID")
}

func TestOpenNativeCLI(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.click(t, "在终端打开原版 CLI")
	if r := e.n.Current(); r.Page != nav.Terminal || r.Node != "mac-mini" || !strings.HasPrefix(r.Terminal, "n") {
		t.Fatalf("at %q", r.String())
	}
}

func TestSplitWithAnotherSession(t *testing.T) {
	e := open(t, 1400, 800, s1)
	e.menu(t)
	e.click(t, "与另一会话分屏对比")
	e.has(t, "修复时间线滚动", "部署脚本", "VPS")
	e.click(t, "部署脚本")
	if leaves := layout.Leaves(e.split.Root.Peek()); len(leaves) != 2 || leaves[1].Content.SessionKey() != (state.SessionKey{Node: "vps", Session: "s5"}) {
		t.Fatalf("leaves %v", leaves)
	}
}

func TestOpenInEditor(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.set.Editors.Set([]settings.ExternalEditor{{ID: settings.EditorVSCode, Title: "VS Code"}, {ID: settings.EditorCursor, Title: "Cursor"}})
	e.set.EditorHosts.Set(map[string]string{"mac-mini": "me@mac"})
	e.tt.Frame()
	e.click(t, "在 VS Code 中打开工作区")
	if urls := e.tt.OpenedURLs(); len(urls) != 1 || urls[0] != "vscode://vscode-remote/ssh-remote+me%40mac/Users/me/trizano?windowId=_blank" {
		t.Fatalf("opened %q", urls)
	}
	e.click(t, "打开方式与项目脚本")
	e.hasNot(t, "Windsurf", "VS Code Insiders", "Zed")
	e.click(t, "Cursor")
	if e.set.Editor.Peek() != settings.EditorCursor || !e.tt.HasText("在 Cursor 中打开工作区") {
		t.Fatalf("editor %q, texts %q", e.set.Editor.Peek(), e.tt.Texts())
	}
	if urls := e.tt.OpenedURLs(); len(urls) != 2 || !strings.HasPrefix(urls[1], "cursor://vscode-remote/") {
		t.Fatalf("opened %q", urls)
	}

	e.set.EditorHosts.Set(map[string]string{})
	mac := e.m.Nodes.Peek()[0]
	info := proto.Clone(mac.Info.Peek()).(*hubv1.Node)
	info.Kind = hubv1.NodeKind_NODE_KIND_REVERSE
	mac.Info.Set(info)
	e.tt.Frame()
	e.click(t, "在 Cursor 中打开工作区")
	e.has(t, "无法在 Cursor 中打开", "主动接入的节点没有默认 SSH 地址")

	e.set.Editors.Set([]settings.ExternalEditor{{ID: settings.EditorZed, Title: "Zed"}})
	e.tt.Frame()
	e.has(t, "在 Zed 中打开工作区")
	if e.set.Editor.Peek() != settings.EditorCursor {
		t.Fatal("detection overwrote the saved preference")
	}
}

func TestGitChipAndIDE(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.has(t, "+13", "−5", "↑2")
	e.click(t, "IDE")
	e.at(t, "/ide/mac-mini/trizano?session=s1")
	e.n.Back()
	e.tt.Frame()
	e.click(t, "查看变更（6 个变更文件 · 领先上游 2 个提交）")
	if !e.ps.IsShown(scope1, layout.Diff) {
		t.Fatal("the Git pane is not shown")
	}
}

func TestPhoneLeavesOutTheEditor(t *testing.T) {
	e := open(t, 390, 800, s1)
	e.tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse})
	e.tt.Frame()
	for _, label := range []string{"在 VS Code 中打开工作区", "IDE", "+13"} {
		if b, ok := e.tt.Find(label); ok && b.W > 0 {
			t.Errorf("%q shows on a phone", label)
		}
	}
	e.menu(t)
	e.has(t, "复制工作目录")
	e.hasNot(t, "在 VS Code 中打开")
}

func TestRunScriptFromTheMenu(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.set.Editors.Set([]settings.ExternalEditor{})
	e.tt.Frame()
	run := func() string {
		e.click(t, "打开方式与项目脚本")
		e.has(t, "未检测到可用的外部编辑器")
		e.has(t, "运行 dev", "运行 test", "运行 lint", "仓库", "添加项目脚本", "编辑脚本…", "在终端窗格中打开")
		e.click(t, "运行 test")
		e.tt.Frame() // The terminal folds the sidebar and the header resizes.
		return e.ps.Terminal("mac-mini/workspaces/trizano")
	}
	first := run()
	if first == "" || !e.ps.IsShown(scope1, layout.Terminal) {
		t.Fatalf("terminal %q, shown %v", first, e.ps.IsShown(scope1, layout.Terminal))
	}
	terminals := len(e.m.Nodes.Peek()[0].Terminals.Peek())
	if again := run(); again != first || len(e.m.Nodes.Peek()[0].Terminals.Peek()) != terminals {
		t.Fatalf("ran again in %q, of %d terminals", again, len(e.m.Nodes.Peek()[0].Terminals.Peek()))
	}
}

func TestScriptsDialog(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.click(t, "打开方式与项目脚本")
	e.click(t, "添加项目脚本")
	e.has(t, "项目脚本", "trizano 的常用命令，在终端窗格里一键运行。", "仓库脚本（只读）", ".trizano/scripts.json", "gofmt -l .")
	if !e.tt.Focused("名称") {
		t.Fatal("the new row's name has not the focus")
	}
	saveOff := func() bool { a, _ := e.tt.AccessByRole(ui.RoleButton, "保存"); return a.Disabled }
	if !saveOff() {
		t.Fatal("保存 is on with an empty row")
	}
	e.tt.Type("build")
	if !saveOff() {
		t.Fatal("保存 is on without a command")
	}
	e.tt.Key(0, ui.KeyTab)
	e.tt.Type("make build")
	e.click(t, "保存")
	ws := e.m.Nodes.Peek()[0].Workspaces.Peek()[0]
	names := []string{}
	for _, sc := range ws.GetScripts() {
		names = append(names, sc.GetName()+"="+sc.GetCommand())
	}
	if !slices.Contains(names, "build=make build") || e.tt.HasText("trizano 的常用命令，在终端窗格里一键运行。") {
		t.Fatalf("scripts %q, dialog open %v", names, e.tt.HasText("项目脚本"))
	}
}

func TestHandoff(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.click(t, "交接上下文…")
	e.has(t, "上下文交接（Context Handoff）", "目标智能体", "Codex", "Antigravity", "模型", "gpt-5.5", "默认")
	if a, _ := e.tt.AccessByRole(ui.RoleButton, "Claude Code"); a.Name == "" {
		t.Fatal("no Claude Code to choose")
	}
	e.click(t, "Antigravity")
	e.click(t, "gemini-3-flash")
	e.click(t, "开始交接")
	r := e.n.Current()
	made := e.m.Session(r.Key())
	if r.Page != nav.Session || made == nil || made.Info.Peek().GetAgent() != "antigravity" || made.Info.Peek().GetModel() != "gemini-3-flash" {
		t.Fatalf("at %q, made %v", r.String(), made)
	}
}

func TestHandoffToAnotherMachine(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.menu(t)
	e.click(t, "交接上下文…")
	e.click(t, "高级选项")
	e.has(t, "高级选项：切换目标机器与工作区（当前：Mac mini）", "目标工作区", "trizano (/Users/me/trizano)")
	e.click(t, "VPS")
	e.has(t, "高级选项：切换目标机器与工作区（当前：VPS）", "site (/srv/site)", "OpenCode")
	e.click(t, "开始交接")
	if r := e.n.Current(); r.Node != "vps" || e.m.Session(r.Key()).Info.Peek().GetWorkspace() != "workspaces/site" {
		t.Fatalf("at %q", r.String())
	}
}

func TestImportNative(t *testing.T) {
	e := open(t, 1200, 800, s1)
	importing := func() {
		session.ImportNative(e.c, "mac-mini", "workspaces/trizano", "trizano", nil)
		e.tt.Frame()
	}
	importing()
	e.has(t, "发现并导入本机 CLI 会话", "扫描工作区「trizano」的本机原生会话，导入后可直接续聊。", "共发现 2 个本机原生会话",
		"重构同步层", "已导入", "Claude Code", "· 14 轮", "· 177.7 KB", "x-91bc", "正在写入", "Codex", "· 3 轮", "· 9.2 KB")
	e.click(t, "导入并接管")
	r := e.n.Current()
	if r.Page != nav.Session || e.m.Session(r.Key()).Info.Peek().GetTitle() != "导入的会话" || e.tt.HasText("共发现") {
		t.Fatalf("at %q, dialog %v", r.String(), e.tt.HasText("共发现"))
	}
	e.has(t, "已导入原生会话", "共载入 12 条记录，可直接继续对话")
	importing()
	e.click(t, "打开")
	e.at(t, "/s/mac-mini/s1")
}

// context opens s1's context by the palette.
func (e *env) context(t *testing.T) {
	t.Helper()
	e.tt.Key(ui.Ctrl, ui.KeyK)
	e.tt.Frame()
	e.tt.Type("显示上下文")
	e.tt.Frame()
	e.tt.Key(0, ui.KeyEnter)
	e.tt.Frame()
	if !e.tt.HasText("缓存命中") {
		t.Fatalf("no context: %q", e.tt.Texts())
	}
}

func TestContextWindow(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.context(t)
	e.has(t, "已使用 31% · 6.1万 / 20万", "系统工具", "1.5万", "消息", "3.9万", "自动压缩缓冲区", "缓存命中", "80%", "42.5 tok/s", "环境", "Mac mini", "/Users/me/trizano")
	e.click(t, "压缩上下文")
	sent := slices.ContainsFunc(e.m.Timeline(s1).Items.Peek(), func(it *state.Item) bool { return it.Value.Peek().GetUser().GetText() == "/compact" })
	if !sent || e.tt.HasText("缓存命中") {
		t.Fatalf("sent %v, open %v", sent, e.tt.HasText("缓存命中"))
	}
	e.context(t)
	e.tt.Key(0, ui.KeyEscape)
	e.tt.Frame()
	e.hasNot(t, "缓存命中")
	// Left open as the session goes, it does not pop up as it comes back.
	e.context(t)
	e.n.Go(nav.SessionOf(s2))
	e.tt.Frame()
	e.n.Go(nav.SessionOf(s1))
	e.tt.Frame()
	e.hasNot(t, "缓存命中")
}

func TestBranchMenu(t *testing.T) {
	e := open(t, 1200, 800, s1)
	e.context(t)
	e.has(t, "feat/native")
	e.click(t, "分支")
	e.has(t, "feat/review", "origin/main", "新建分支…", "查看更改")
	e.click(t, "feat/review")
	e.has(t, "切换到分支 feat/review？")
	e.click(t, "切换")
	e.hasNot(t, "缓存命中")
	e.context(t)
	e.has(t, "feat/review")
	e.click(t, "分支")
	e.click(t, "新建分支…")
	e.tt.Type("fix/header")
	e.tt.Key(0, ui.KeyEnter)
	e.tt.Frame()
	e.context(t)
	e.has(t, "fix/header")
}

func TestSourcesOutputsAndCost(t *testing.T) {
	// Tall enough for the whole popover over the composer and the approval
	// its session waits on.
	e := open(t, 1200, 1200, s1)
	e.context(t)
	e.has(t, "费用", "$0.42", "上下文来源", "技能", "MCP工具", "记忆文件", "输出", "timeline.go")
	e.hasNot(t, "1,500")
	e.click(t, "记忆文件")
	e.has(t, "CLAUDE.md", "1,500", "400")
	e.click(t, "CLAUDE.md")
	// The file opens in the session's files pane, as a tab.
	e.has(t, "打开的文件")
}

func TestTitleChangeMakesNothing(t *testing.T) {
	e := open(t, 1200, 800, s1)
	before := e.tt.Stats()
	e.edit(s1, func(i *nodev1.Session) { i.Title = "改了名字" })
	if made := e.tt.Stats().Made - before.Made; made != 0 || !e.tt.HasText("改了名字") {
		t.Fatalf("made %d, texts %q", made, e.tt.Texts())
	}
}

func TestTitlePulsesWhileWritten(t *testing.T) {
	e := open(t, 1200, 800, s1)
	// The title is told by the node's stream, in the window's own turn.
	info := proto.Clone(e.info(s1)).(*nodev1.Session)
	info.TitleGenerating = true
	e.c.Post(func() { e.m.Session(s1).Info.Set(info) })
	e.tt.Frame()
	sparkle, ok := e.tt.Find("正在自动生成标题")
	if !ok {
		t.Fatalf("no sparkle in %q", e.tt.Texts())
	}
	// The header's sparkle is at its rest, then at half its opacity a second
	// on.
	before := e.tt.Image()
	e.tt.Advance(time.Second)
	after := e.tt.Image()
	if sample(before, sparkle) == sample(after, sparkle) {
		t.Error("the sparkle does not pulse")
	}
}

// sample is what the pixels in r add up to.
func sample(img *image.RGBA, r ui.Rect) (sum uint64) {
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			c := img.RGBAAt(x, y)
			sum += uint64(c.R) + uint64(c.G) + uint64(c.B)
		}
	}
	return sum
}
