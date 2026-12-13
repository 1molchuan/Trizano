package timeline

// The cases of web/src/components/session/timeline/TimelineSearchBar.test.ts,
// TurnMinimap.test.ts and composer/EditConfirmDialog.test.tsx's
// editConfirmSpec, one for one.

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func searchItem(id string, it *nodev1.Item, parent string) *state.Item {
	it.Id, it.Turn, it.ParentToolId = id, "t1", parent
	return state.NewItem(it)
}

func ids(items []*state.Item) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

var searchItems = []*state.Item{
	searchItem("u", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "查一下 Token 用量"}}}, ""),
	searchItem("r", &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "先看 token 统计"}}}, ""),
	searchItem("sub", &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Agent", Kind: nodev1.ToolKind_TOOL_KIND_TASK, Title: "子代理", Status: nodev1.ToolStatus_TOOL_STATUS_RUNNING}}}, ""),
	searchItem("sr", &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "子代理在想 token"}}}, "sub"),
	searchItem("t", &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "grep", Output: "TOKEN=1"}}}, ""),
	searchItem("cmd", &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "检查环境",
		Detail: &nodev1.ToolCall_Shell{Shell: &nodev1.ShellDetail{Command: "env | grep TOKEN"}}}}}, ""),
}

func TestFindsTheQueryInAnyCaseAcrossMessagesThoughtsShellCommandAndToolOutput(t *testing.T) {
	if got := searchMatches(searchItems, " token ", true); !slices.Equal(got, []string{"u", "r", "sr", "t", "cmd"}) {
		t.Errorf("%q", got)
	}
}

func TestLeavesOutTheThoughtsTheTimelineHidesButNotASubagents(t *testing.T) {
	if got := searchMatches(searchItems, "token", false); !slices.Equal(got, []string{"u", "sr", "t", "cmd"}) {
		t.Errorf("%q", got)
	}
}

func TestFindsNothingForABlankQuery(t *testing.T) {
	if got := searchMatches(searchItems, "  ", true); len(got) != 0 {
		t.Errorf("%q", got)
	}
}

func TestIncludesEarlierHitsInTotalCountAndLoadsOnSteppingPrevFromFirstLoadedHit(t *testing.T) {
	earlier := []*state.Item{
		searchItem("old-1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "first needle"}}}, ""),
		searchItem("old-2", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "second needle"}}}, ""),
	}
	loaded := []*state.Item{
		searchItem("i1", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "hello"}}}, ""),
		searchItem("i2", &nodev1.Item{Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Bash", Kind: nodev1.ToolKind_TOOL_KIND_SHELL, Title: "logs", Output: "head", OutputTail: "tail", OutputTotalBytes: 8192}}}, ""),
		searchItem("i3", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "needle here"}}}, ""),
	}
	local := searchMatches(loaded, "needle", true)
	if !slices.Equal(local, []string{"i3"}) {
		t.Fatalf("local %q", local)
	}
	// The node found two earlier hits, the cut middle of i2, and i3.
	m := mergeMatches(ids(loaded), local, []string{"old-1", "old-2", "i2", "i3"}, 2)
	if !slices.Equal(m.matches, []string{"i2", "i3"}) || !slices.Equal(m.earlier, []string{"old-1", "old-2"}) || !slices.Equal(m.all, []string{"old-1", "old-2", "i2", "i3"}) {
		t.Fatalf("merged %+v", m)
	}
	// The first loaded hit is chosen (3/4), without loading.
	initial := &selectedHit{m.matches[0], slices.Index(m.all, m.matches[0])}
	if got := matchIndex(m.all, initial); got != 2 {
		t.Errorf("initial %d", got)
	}
	// Back from it is the last earlier hit, which needs loading.
	prev, _ := stepSearch(m, matchIndex(m.all, initial), -1)
	if prev != (searchStep{"old-2", 1, true}) {
		t.Errorf("prev %+v", prev)
	}
	// Once loaded, the hit waited for is 2/4.
	all := append(slices.Clone(earlier), loaded...)
	after := mergeMatches(ids(all), searchMatches(all, "needle", true), []string{"old-1", "old-2", "i2", "i3"}, 0)
	if len(after.earlier) != 0 || !slices.Equal(after.all, []string{"old-1", "old-2", "i2", "i3"}) || matchIndex(after.all, &selectedHit{prev.id, slices.Index(after.all, prev.id)}) != 1 {
		t.Errorf("after %+v", after)
	}
	// From the last loaded hit, on is the first earlier one.
	if next, _ := stepSearch(m, 3, 1); next != (searchStep{"old-1", 0, true}) {
		t.Errorf("wrapped %+v", next)
	}
	// With earlier hits alone, none is chosen until a step.
	only := mergeMatches(ids(loaded), nil, []string{"old-1", "old-2"}, 2)
	if len(only.matches) != 0 || !slices.Equal(only.all, []string{"old-1", "old-2"}) || matchIndex(only.all, nil) != -1 {
		t.Errorf("earlier only %+v", only)
	}
	if st, _ := stepSearch(only, -1, -1); st != (searchStep{"old-2", 1, true}) {
		t.Errorf("back %+v", st)
	}
	if st, _ := stepSearch(only, -1, 1); st != (searchStep{"old-1", 0, true}) {
		t.Errorf("on %+v", st)
	}
}

func TestMatchIndexFollowsTheSelectedMatchWhenEarlierTurnsLoadInFrontOfIt(t *testing.T) {
	if matchIndex([]string{"a", "b", "c"}, &selectedHit{"b", 1}) != 1 || matchIndex([]string{"x", "y", "a", "b", "c"}, &selectedHit{"b", 1}) != 3 {
		t.Error("lost the match")
	}
}

func TestMatchIndexKeepsThePlaceWithinTheMatchesOnceTheSelectedOneIsGone(t *testing.T) {
	if matchIndex([]string{"a", "b"}, &selectedHit{"z", 3}) != 1 || matchIndex([]string{"a", "b", "c"}, &selectedHit{"z", 1}) != 1 {
		t.Error("lost the place")
	}
}

func TestMatchIndexIsMinusOneWithNothingSelectedOrNothingMatched(t *testing.T) {
	if matchIndex([]string{"a"}, nil) != -1 || matchIndex(nil, &selectedHit{"a", 0}) != -1 {
		t.Error("not -1")
	}
}

func TestPlainSnippetDropsHeadingsEmphasisInlineCodeAndLinkTargets(t *testing.T) {
	if got := plainSnippet("## **修复** `Timeline.tsx` 的 [滚动](https://x.dev/a) 问题", 72); got != "修复 Timeline.tsx 的 滚动 问题" {
		t.Errorf("%q", got)
	}
}

func TestPlainSnippetSkipsFencesAndRulesForTheFirstLineWithText(t *testing.T) {
	if got := plainSnippet("```ts\nconst a = 1;\n```", 72); got != "const a = 1;" {
		t.Errorf("%q", got)
	}
	if got := plainSnippet("---\n\n> - [x] 已完成第一步", 72); got != "已完成第一步" {
		t.Errorf("%q", got)
	}
}

func TestPlainSnippetKeepsUnderscoresInsideWordsAndImagesByTheirAltText(t *testing.T) {
	if got := plainSnippet("改 snake_case_name 与 _重点_", 72); got != "改 snake_case_name 与 重点" {
		t.Errorf("%q", got)
	}
	if got := plainSnippet("![截图](shot.png) 见上", 72); got != "截图 见上" {
		t.Errorf("%q", got)
	}
}

func TestPlainSnippetCutsLongLinesWithAnEllipsis(t *testing.T) {
	if got := plainSnippet(strings.Repeat("一", 10), 5); got != "一一一一…" {
		t.Errorf("%q", got)
	}
}

func turnItem(id, turn string, it *nodev1.Item) *nodev1.Item {
	it.Id, it.Turn = id, turn
	return it
}

func TestPreviewsEachTurnsMessageAndAnswerAsPlainText(t *testing.T) {
	got := minimapTurns([]*nodev1.Item{
		turnItem("u1", "t1", &nodev1.Item{Body: &nodev1.Item_User{User: &nodev1.UserMessage{Text: "**看看** `a.ts`"}}}),
		turnItem("a1", "t1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "# 结论\n没问题"}}}),
	}, 2)
	if want := []minimapTurn{{index: 3, turn: "t1", anchor: "u1", user: "看看 a.ts", assistant: "结论"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestAnchorsAUserlessTurnOnItsLastNonPlanReplyOrItsFirstItem(t *testing.T) {
	got := minimapTurns([]*nodev1.Item{
		turnItem("r1", "t1", &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "思考中"}}}),
		turnItem("a1", "t1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "中间回复"}}}),
		turnItem("a2", "t1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "最终回复"}}}),
		turnItem("p1", "t1", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "计划内容", Plan: true}}}),
		turnItem("r2", "t2", &nodev1.Item{Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "仅思考"}}}),
		turnItem("p2", "t2", &nodev1.Item{Body: &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: "仅计划", Plan: true}}}),
	}, 0)
	if len(got) != 2 || got[0].turn != "t1" || got[0].anchor != "a2" || got[1].turn != "t2" || got[1].anchor != "r2" {
		t.Errorf("%+v", got)
	}
}

func TestTickAtMapsAPointToTheNearestTick(t *testing.T) {
	if tickAt(0, 0, 50) != 0 || tickAt(14, 0, 50) != 0 || tickAt(24, 0, 50) != 1 || tickAt(10+14*7+4, 0, 50) != 7 {
		t.Error("wrong tick")
	}
}

func TestTickAtCountsTheTicksScrolledPast(t *testing.T) {
	if got := tickAt(24, 14*20, 50); got != 21 {
		t.Errorf("%d", got)
	}
}

func TestTickAtStaysWithinTheTicks(t *testing.T) {
	if tickAt(-40, 0, 5) != 0 || tickAt(5000, 0, 5) != 4 {
		t.Error("out of the ticks")
	}
}

func editPreview(p *nodev1.PreviewEditResponse) *nodev1.PreviewEditResponse {
	if p.DroppedTurns == 0 {
		p.DroppedTurns = 1
	}
	if p.Truncation == 0 {
		p.Truncation = nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_NATIVE
	}
	if p.FilesAvailability == 0 {
		p.FilesAvailability = nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_AVAILABLE
	}
	return p
}

func TestSkipsConfirmationForAPlainSingleTurnEdit(t *testing.T) {
	if editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{}), false, 2, "Claude Code") != nil ||
		editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{Truncation: nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_RESET}), false, 1, "OpenCode") != nil {
		t.Error("asks")
	}
}

func TestAlwaysLightlyConfirmsPureWithdrawal(t *testing.T) {
	got := editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{}), true, 1, "Claude Code")
	if want := (&editSpec{title: "撤回这条消息？", confirm: "撤回", destructive: true}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
}

func TestListsChangedFilesWithRestoreChoicesWhenCheckpointsAreAvailable(t *testing.T) {
	files := []*nodev1.ReviewFile{
		{Path: "src/a.ts", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE, Added: 5, Removed: 2},
		{Path: "img.png", Kind: nodev1.FileChangeKind_FILE_CHANGE_KIND_ADD, Binary: true},
	}
	got := editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{Files: files}), false, 2, "Claude Code")
	if !got.restore || !slices.Equal(got.files, files) {
		t.Errorf("%+v", got)
	}
}

func TestCoversMultiTurnDropRunningTurnQueuedMessagesRebuildAndUnavailableCheckpoints(t *testing.T) {
	multi := editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{DroppedTurns: 3, Running: true, QueuedMessages: 2, Truncation: nodev1.ConversationTruncation_CONVERSATION_TRUNCATION_REBUILD}), false, 3, "OpenCode")
	if !slices.Equal(multi.notices, []string{"将清掉之后的 2 轮对话", "会先停止当前这一轮", "排队中的 2 条消息也会清掉", "OpenCode 不支持原生截断，会开新会话并用前 2 轮记录重建上下文"}) || multi.confirm != "确定" {
		t.Errorf("multi %+v", multi)
	}
	large := editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{FilesAvailability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_TOO_LARGE, FilesUnavailableReason: "目录过大"}), false, 1, "Claude Code")
	if !slices.Equal(large.notices, []string{"无法回退文件：目录过大"}) || large.confirm != "仅截断对话" || large.restore {
		t.Errorf("too large %+v", large)
	}
	gone := editConfirmSpec(editPreview(&nodev1.PreviewEditResponse{FilesAvailability: nodev1.CheckpointAvailability_CHECKPOINT_AVAILABILITY_UNAVAILABLE, FilesUnavailableReason: "旧轮次无快照"}), true, 2, "Claude Code")
	if gone.title != "撤回这条消息？" || !slices.Equal(gone.notices, []string{"无法回退文件：旧轮次无快照"}) || gone.confirm != "仅截断对话" {
		t.Errorf("unavailable %+v", gone)
	}
}
