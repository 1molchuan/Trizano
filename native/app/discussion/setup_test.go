package discussion

// The setup of a discussion room on the new session page, as a user sees it:
//
//  1. The workspace's modes are listed with where each comes from and
//     whether its members may write; the first valid one is chosen; a mode
//     that does not parse is faded, says why, takes no choice and has no
//     menu (TestModesListed).
//  2. Choosing a mode starts the room over from its defaults (participants,
//     roles, chair, rounds), the title typed kept (TestChooseMode).
//  3. "添加参与者" adds one of the next agent in turn, of the role the mode
//     asks for next, under a name of its own, and goes at the mode's most;
//     "移除参与者" shows only above its fewest and passes the chair on
//     (TestParticipants).
//  4. A participant's agent, model and options: another agent gives its
//     default model, a name of its own and no options; another model keeps the
//     options it still has; an option's default is the one the node's settings
//     delegate with (TestAgentModelOptions).
//  5. The crown makes a participant the chair (TestChair).
//  6. A room the mode's role counts do not allow says why, in the setup and in
//     the input's hint, and cannot be made (TestValidation).
//  7. The rounds typed are held to 1 up to the cap; the switch "每轮结束后由我决定"
//     raises them to the cap and back to the mode's; the capsule of the footer
//     tells them (TestRoundsAndCheckpoints).
//  8. The flow preview is asked for 400 ms after the last change, once; the
//     graph before stays while the next is made; a failure shows instead of it
//     (TestPreview).
//  9. "查看流程图" opens the tree in its dialog (TestPreviewDialog).
// 10. The menu of a mode by its source (TestModeMenus).
// 11. "自定义此模式" and "复制到当前仓库以编辑" ask first, copy the mode into the
//     workspace, accept the files for review, list it again and open its
//     script in the IDE (TestOverrideMode).
// 12. "删除模式" and "恢复默认" ask first, delete, list again and close the tabs
//     of what went (TestDeleteAndRestore).
// 13. "在 IDE 中修复" opens what a broken mode fails on (TestRepairBrokenMode).
// 14. The new mode dialog's agent tab: "打开 IDE 开始编写" waits for a
//     description, and hands the IDE the prompt (TestCreateModeWithAgent).
// 15. Its manual tab: the id follows the template until typed, the mode is made
//     and opened in the IDE, and a refusal shows in the dialog (TestCreateModeManually).
// 16. Without a workspace no mode is listed or made (TestNoWorkspace).
// 17. The modes are listed while the room is the kind chosen, again as the
//     workspace changes and as the window is back (TestModesLoading).

import (
	"errors"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func TestModesListed(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	for _, text := range []string{"圆桌会诊", "正反辩论", "方案评审", "一页纸简报", "故障分诊", "坏掉的模式", "内置", "用户", "仓库", "可写（独立分支）", "只读", "成员各自独立作答，再交叉质询，最后由主席总结。", "新建自定义模式", "让智能体编写，或在 IDE 手动创建"} {
		r.has(text, true)
	}
	r.has("正在加载讨论模式…", false)
	r.has(".trizano/modes/broken.star:12:5: undefined: foo", true)
	if got := ui.Untrack(r.room.selected.Get).GetId(); got != "committee" {
		t.Errorf("chosen %q", got)
	}
	if !r.disabled("坏掉的模式") || r.labelled("坏掉的模式 更多操作") || !r.labelled("圆桌会诊 更多操作") {
		t.Errorf("texts %q", r.tt.Texts())
	}
	r.click("坏掉的模式")
	if got := ui.Untrack(r.room.selected.Get).GetId(); got != "committee" {
		t.Errorf("a broken mode was chosen: %q", got)
	}
}

func TestChooseMode(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.type_("讨论标题", "我的讨论")
	r.click("正反辩论")
	d := r.draft()
	if !slices.Equal(r.roles(), []string{"pro", "con", "judge"}) || d.ChairID != "p3" || d.MaxRounds != 3 || d.Title != "我的讨论" || d.Preset != "oxford" {
		t.Errorf("oxford %+v roles %v", d, r.roles())
	}
	r.click("方案评审")
	d = r.draft()
	if !slices.Equal(r.roles(), []string{"author", "reviewer", "reviewer"}) || d.ChairID != "p1" || d.MaxRounds != 4 || d.Title != "我的讨论" {
		t.Errorf("review %+v roles %v", d, r.roles())
	}
	if got := r.room.Summary(); got != "方案评审 · 3 位 · 可写（独立分支） · 最多 4 轮" {
		t.Errorf("summary %q", got)
	}
}

func TestParticipants(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.click("添加参与者")
	d := r.draft()
	if len(d.Participants) != 4 || d.Participants[3].Agent != "claude" || d.Participants[3].Name != "Claude Code #2" || d.Participants[3].Role != "member" || d.Participants[3].Model != "opus" {
		t.Errorf("added %+v", d.Participants)
	}
	r.click("添加参与者")
	r.click("添加参与者")
	r.has("点选皇冠指定主席 · 当前 6 位参与者", true)
	if r.labelled("添加参与者") {
		t.Error("the sixth is the committee's most, and more can be added")
	}
	// The chair goes: the first one left takes the crown.
	r.click("移除参与者")
	if d = r.draft(); len(d.Participants) != 5 || d.ChairID != "p2" {
		t.Errorf("removed: %d chair %s", len(d.Participants), d.ChairID)
	}
	for range 3 {
		r.click("移除参与者")
	}
	if r.labelled("移除参与者") || len(r.draft().Participants) != 2 {
		t.Errorf("at the fewest: %d", len(r.draft().Participants))
	}
}

// pickOf opens a select by its label and chooses an option.
func (r *rig) pickOf(selectLabel, option string) {
	r.t.Helper()
	r.click(selectLabel)
	r.click(option)
}

func TestAgentModelOptions(t *testing.T) {
	r := newRig(t, 1200, 1800, func(r *rig) {
		// What the node delegates with: Claude's effort is high by default.
		for _, n := range r.m.Nodes.Peek() {
			if n.ID == "mac-mini" {
				n.Settings.Set(&nodev1.NodeSettings{Agents: map[string]*nodev1.AgentSettings{"claude": {DelegationOptions: map[string]string{"effort": "high"}}}})
			}
		}
	})
	r.has("默认（高）", true)
	// Another agent: its default model, no options, a name of its own.
	r.pickOf("参与者 1 智能体", "Antigravity")
	if p := r.draft().Participants[0]; p.Agent != "antigravity" || p.Model != "gemini-3-pro" || p.Name != "Antigravity #2" || len(p.Options) != 0 {
		t.Errorf("participant %+v", p)
	}
	r.pickOf("参与者 1 智能体", "Claude Code")
	// An option set, and kept by a model that has it, dropped by one that has not.
	r.pickOf("参与者 1 思考力度", "低")
	if got := r.draft().Participants[0].Options; got["effort"] != "low" {
		t.Errorf("options %v", got)
	}
	r.pickOf("参与者 1 模型", "Claude Sonnet 5.5")
	if got := r.draft().Participants[0].Options; got["effort"] != "low" || r.labelled("参与者 1 Fast") {
		t.Errorf("options %v after sonnet; texts %q", got, r.tt.Texts())
	}
	r.pickOf("参与者 1 模型", "Claude Haiku 5.5")
	if got := r.draft().Participants[0].Options; len(got) != 0 || r.labelled("参与者 1 思考力度") {
		t.Errorf("options %v after haiku", got)
	}
	// "默认模型" is the agent's own, and a switch option offers on and off.
	r.pickOf("参与者 1 模型", "默认模型")
	r.pickOf("参与者 1 Fast", "开")
	if got := r.draft().Participants[0]; got.Model != "" || got.Options["fast"] != "true" {
		t.Errorf("participant %+v", got)
	}
	r.pickOf("参与者 1 Fast", "默认（关）")
	if got := r.draft().Participants[0].Options; len(got) != 0 {
		t.Errorf("options %v", got)
	}
	// The role takes the mode's words, and a participant's name is its own.
	r.type_("参与者 2 名称", " 乙")
	if got := r.draft().Participants[1].Name; got != "Codex 乙" {
		t.Errorf("name %q", got)
	}
}

func TestChair(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	if !r.labelled("当前主席（负责总结）") {
		t.Fatalf("no chair; texts %q", r.tt.Texts())
	}
	r.click("设为主席")
	if got := r.draft().ChairID; got != "p2" {
		t.Errorf("chair %q", got)
	}
}

func TestValidation(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.click("正反辩论")
	if !r.room.Ready() && r.room.Error() != "" {
		t.Fatalf("a mode's own room is not ready: %s", r.room.Error())
	}
	r.pickOf("参与者 3 角色", "正方")
	const why = "「裁判」至少需要 1 位（当前 0 位）"
	r.has(why, true)
	if r.room.Ready() || r.room.Hint() != why {
		t.Errorf("ready %v hint %q", r.room.Ready(), r.room.Hint())
	}
	r.pickOf("参与者 3 角色", "裁判")
	r.has(why, false)
	if !r.room.Ready() || r.room.Hint() != "输入讨论议题，发起「正反辩论」…" {
		t.Errorf("ready %v hint %q", r.room.Ready(), r.room.Hint())
	}
}

func TestRoundsAndCheckpoints(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	rounds := func(typed string) int32 {
		r.t.Helper()
		if err := r.tt.Focus("轮次上限数值"); err != nil {
			r.t.Fatal(err)
		}
		r.tt.Key(ui.Cmd, ui.KeyA)
		if typed == "" {
			r.tt.Key(0, ui.KeyBackspace)
		} else {
			r.tt.Type(typed)
		}
		r.tt.Frame()
		return r.draft().MaxRounds
	}
	for typed, want := range map[string]int32{"8": 8, "99": 16, "": 1, "0": 1} {
		if got := rounds(typed); got != want {
			t.Errorf("typed %q: %d rounds, want %d", typed, got, want)
		}
	}
	r.click("每轮结束后由我决定")
	if d := r.draft(); !d.HumanCheckpoints || d.MaxRounds != 16 {
		t.Errorf("on: %+v", d)
	}
	if got := r.room.Summary(); got != "圆桌会诊 · 3 位 · 只读 · 最多 16 轮" {
		t.Errorf("summary %q", got)
	}
	r.click("每轮结束后由我决定")
	if d := r.draft(); d.HumanCheckpoints || d.MaxRounds != 3 {
		t.Errorf("off: %+v", d)
	}
}

func TestPreview(t *testing.T) {
	r := newRig(t, 1200, 1800, nil)
	r.has("正在生成流程预览…", true)
	r.settle()
	r.has("正在生成流程预览…", false)
	if len(r.asked.previews) != 1 || len(r.asked.previews[0].GetDiscussion().GetParticipants()) != 3 || r.asked.previews[0].GetWorkspace() != "workspaces/trizano" {
		t.Fatalf("previews %v", r.asked.previews)
	}
	for _, text := range []string{"流程预览", "示意，实际以讨论为准", "3 个阶段 · 3 条发言", "独立盲答", "交叉质询", "主席总结", "查看流程图"} {
		r.has(text, true)
	}
	// Three changes in a row are one request, once the wait is over; the graph
	// stays meanwhile.
	r.click("添加参与者")
	r.tt.Advance(previewWait / 2)
	r.click("添加参与者")
	r.tt.Advance(previewWait / 2)
	r.has("独立盲答", true)
	if len(r.asked.previews) != 1 {
		t.Fatalf("asked early: %d", len(r.asked.previews))
	}
	r.settle()
	if len(r.asked.previews) != 2 || len(r.asked.previews[1].GetDiscussion().GetParticipants()) != 5 {
		t.Fatalf("previews %v", r.asked.previews)
	}
	r.has("3 个阶段 · 5 条发言", true)
	// A failure takes the graph's place with what it says.
	r.asked.failPreview = errors.New("流程脚本出错")
	r.click("添加参与者")
	r.settle()
	r.has("流程脚本出错", true)
	r.has("独立盲答", false)
	r.has("查看流程图", false)
	r.asked.failPreview = nil
	r.click("移除参与者")
	r.settle()
	r.has("流程脚本出错", false)
	r.has("独立盲答", true)
}

func TestPreviewDialog(t *testing.T) {
	r := newRig(t, 1200, 1400, nil)
	r.settle()
	r.click("查看流程图")
	r.has("流程预览（示意）", true)
	if !r.labelled("讨论树画布") {
		t.Fatalf("no canvas; texts %q", r.tt.Texts())
	}
	r.tt.Key(0, ui.KeyEscape)
	r.tt.Frame()
	if r.labelled("讨论树画布") {
		t.Error("Escape left the tree open")
	}
}
