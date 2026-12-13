package worklog

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/types/known/durationpb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	kRead   = nodev1.ToolKind_TOOL_KIND_READ
	kSearch = nodev1.ToolKind_TOOL_KIND_SEARCH
	kShell  = nodev1.ToolKind_TOOL_KIND_SHELL
	kEdit   = nodev1.ToolKind_TOOL_KIND_EDIT
	kOther  = nodev1.ToolKind_TOOL_KIND_OTHER
	kSkill  = nodev1.ToolKind_TOOL_KIND_SKILL
	kTask   = nodev1.ToolKind_TOOL_KIND_TASK

	stRunning   = nodev1.ToolStatus_TOOL_STATUS_RUNNING
	stCompleted = nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	stFailed    = nodev1.ToolStatus_TOOL_STATUS_FAILED
	stCanceled  = nodev1.ToolStatus_TOOL_STATUS_CANCELED

	pending  = nodev1.PromptState_PROMPT_STATE_PENDING
	answered = nodev1.PromptState_PROMPT_STATE_ANSWERED

	info    = nodev1.NoticeLevel_NOTICE_LEVEL_INFO
	warning = nodev1.NoticeLevel_NOTICE_LEVEL_WARNING
	errLvl  = nodev1.NoticeLevel_NOTICE_LEVEL_ERROR

	completed   = nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED
	interrupted = nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED
	failed      = nodev1.TurnOutcome_TURN_OUTCOME_FAILED
)

var seq int

func mk(turn string, set func(*nodev1.Item)) *nodev1.Item {
	seq++
	it := &nodev1.Item{Id: fmt.Sprintf("i%d", seq), Turn: turn}
	set(it)
	return it
}

func user(turn string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) { it.Body = &nodev1.Item_User{User: &nodev1.UserMessage{Text: "做点事"}} })
}

func userText(turn, text string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) { it.Body = &nodev1.Item_User{User: &nodev1.UserMessage{Text: text}} })
}

func text(turn string) *nodev1.Item { return textPlan(turn, "好的", false) }

func textPlan(turn, t string, plan bool) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) { it.Body = &nodev1.Item_Text{Text: &nodev1.AssistantText{Text: t, Plan: plan}} })
}

func thought(turn string, ms int) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		r := &nodev1.Reasoning{Text: "想想"}
		if ms > 0 {
			r.Duration = durationpb.New(time.Duration(ms) * time.Millisecond)
		}
		it.Body = &nodev1.Item_Reasoning{Reasoning: r}
	})
}

func notice(turn string, level nodev1.NoticeLevel, t string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) { it.Body = &nodev1.Item_Notice{Notice: &nodev1.Notice{Level: level, Text: t}} })
}

func todos(turn string, done, total int) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		list := &nodev1.TodoList{}
		for i := range total {
			st := nodev1.TodoState_TODO_STATE_PENDING
			if i < done {
				st = nodev1.TodoState_TODO_STATE_COMPLETED
			}
			list.Todos = append(list.Todos, &nodev1.Todo{Text: fmt.Sprintf("第 %d 步", i+1), State: st})
		}
		it.Body = &nodev1.Item_Todos{Todos: list}
	})
}

func end(turn string, outcome nodev1.TurnOutcome) *nodev1.Item { return endMs(turn, outcome, 83_000) }

func endMs(turn string, outcome nodev1.TurnOutcome, ms int) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		it.Body = &nodev1.Item_TurnEnd{TurnEnd: &nodev1.TurnEnd{Outcome: outcome, Duration: durationpb.New(time.Duration(ms) * time.Millisecond)}}
	})
}

func tool(turn string, kind nodev1.ToolKind, title string) *nodev1.Item {
	return toolStatus(turn, kind, title, stCompleted)
}

func toolStatus(turn string, kind nodev1.ToolKind, title string, status nodev1.ToolStatus) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		it.Body = &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: kind.String(), Kind: kind, Title: title, Status: status}}
	})
}

func edit(turn, path, diff string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		it.Body = &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
			Name: "Edit", Kind: kEdit, Title: path, Status: stCompleted,
			Detail: &nodev1.ToolCall_FileChanges{FileChanges: &nodev1.FileChangesDetail{Changes: []*nodev1.FileChange{{Path: path, UnifiedDiff: diff}}}},
		}}
	})
}

func approval(turn string, state nodev1.PromptState, answer string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		it.Body = &nodev1.Item_Prompt{Prompt: &nodev1.Prompt{
			Kind: nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL, State: state, Title: "允许使用 Bash？",
			Options: []*nodev1.PromptOption{
				{Id: "allow", Label: "允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
				{Id: "deny", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
			},
			AnswerOption: answer,
		}}
	})
}

func prompt(turn string, p *nodev1.Prompt) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) { it.Body = &nodev1.Item_Prompt{Prompt: p} })
}

func watchTurn(turn string, sessions ...string) *nodev1.Item {
	return mk(turn, func(it *nodev1.Item) {
		u := &nodev1.UserMessage{Text: "[trizano watch]"}
		for _, s := range sessions {
			u.WatchCallbacks = append(u.WatchCallbacks, &nodev1.WatchCallback{
				NodeId: "n1", Session: s, Title: s, Agent: "claude", Outcome: nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED,
			})
		}
		it.Body = &nodev1.Item_User{User: u}
	})
}

var (
	idle    = &nodev1.Session{State: nodev1.SessionState_SESSION_STATE_IDLE}
	running = &nodev1.Session{State: nodev1.SessionState_SESSION_STATE_RUNNING}
)

func kinds(rows []*Row) []Kind {
	out := make([]Kind, len(rows))
	for i, r := range rows {
		out[i] = r.Kind
	}
	return out
}

func eq[T any](t *testing.T, got, want T) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func items(its ...*nodev1.Item) []*nodev1.Item { return its }

func work(rows []*Row) []*Row {
	var out []*Row
	for _, r := range rows {
		if r.Kind == KindWork {
			out = append(out, r)
		}
	}
	return out
}

func ids(its []*nodev1.Item) []string {
	out := make([]string, len(its))
	for i, it := range its {
		out[i] = it.GetId()
	}
	return out
}

type bucketCount struct {
	Bucket Bucket
	N      int
}

func TestDeriveRows(t *testing.T) {
	t.Run("merges consecutive same-bucket tools, moves sandwiched reasoning after the group, and breaks on text, different buckets, todos and pending prompts", func(t *testing.T) {
		rows := Derive(items(
			user("t1"),
			thought("t1", 2_000),
			tool("t1", kRead, "a.ts"),
			thought("t1", 1_000),
			tool("t1", kSearch, "foo"),
			text("t1"),
			tool("t1", kShell, "列出文件"),
			thought("t1", 1_000),
			tool("t1", kShell, "运行测试"),
			notice("t1", info, "提示"),
			todos("t1", 1, 3),
			tool("t1", kShell, "检查状态"),
			approval("t1", pending, ""),
		), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "work", "work", "work", "assistant", "work", "work", "work", "todos", "work", "approval"})
		groups := work(rows)
		var got []bucketCount
		for _, g := range groups {
			got = append(got, bucketCount{g.Bucket, len(g.Entries)})
		}
		eq(t, got, []bucketCount{
			{BucketReasoning, 1}, {BucketExplore, 2}, {BucketReasoning, 1}, {BucketShell, 2}, {BucketReasoning, 1}, {BucketMisc, 1}, {BucketShell, 1},
		})
		eq(t, groups[1].Summary, EntryLabel{Verb: "探索了", Target: "a.ts、1 次搜索"})
		eq(t, groups[3].Summary, EntryLabel{Verb: "运行了", Target: "2 条命令"})
	})

	t.Run("moves sandwiched reasoning after its tool group in order while keeping leading and trailing reasoning standalone", func(t *testing.T) {
		leading := thought("t1", 1_000)
		cmd1 := tool("t1", kShell, "echo 1")
		mid1 := thought("t1", 2_000)
		cmd2 := tool("t1", kShell, "echo 2")
		mid2 := thought("t1", 3_000)
		cmd3 := tool("t1", kShell, "echo 3")
		trailing := thought("t1", 4_000)
		groups := work(Derive(items(user("t1"), leading, cmd1, mid1, cmd2, mid2, cmd3, trailing), idle, nil, ShownAlone))
		type g struct {
			Bucket  Bucket
			Entries []string
		}
		var got []g
		for _, r := range groups {
			got = append(got, g{r.Bucket, ids(r.Entries)})
		}
		eq(t, got, []g{
			{BucketReasoning, ids(items(leading))},
			{BucketShell, ids(items(cmd1, cmd2, cmd3))},
			{BucketReasoning, ids(items(mid1, mid2, trailing))},
		})
	})

	t.Run("merges adjacent reasoning rows after a tool group and sums their durations", func(t *testing.T) {
		cmd1 := tool("t1", kShell, "echo 1")
		t1 := thought("t1", 2_000)
		cmd2 := tool("t1", kShell, "echo 2")
		t2 := thought("t1", 3_000)
		cmd3 := tool("t1", kShell, "echo 3")
		t3 := thought("t1", 4_000)
		rows := Derive(items(user("t1"), cmd1, t1, cmd2, t2, cmd3, t3), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "work", "work"})
		groups := work(rows)
		eq(t, groups[0].Bucket, BucketShell)
		eq(t, ids(groups[0].Entries), ids(items(cmd1, cmd2, cmd3)))
		eq(t, groups[0].Summary, EntryLabel{Verb: "运行了", Target: "3 条命令"})
		eq(t, groups[1].Bucket, BucketReasoning)
		eq(t, ids(groups[1].Entries), ids(items(t1, t2, t3)))
		eq(t, groups[1].Summary, EntryLabel{Verb: "已思考", Target: "9 秒"})
	})

	t.Run("breaks groups on warnings, errors and the compaction divider", func(t *testing.T) {
		rows := Derive(items(
			user("t1"),
			tool("t1", kRead, "a.ts"),
			notice("t1", warning, "提示"),
			tool("t1", kRead, "b.ts"),
			notice("t1", info, Compacted),
			tool("t1", kRead, "c.ts"),
		), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "work", "notice", "work", "notice", "work"})
	})

	t.Run("keeps answered approvals inside the work group", func(t *testing.T) {
		rows := Derive(items(user("t1"), approval("t1", answered, "allow"), tool("t1", kShell, "ls")), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "work"})
		eq(t, len(rows[1].Entries), 2)
	})

	t.Run("marks only a last text with no work after it as final", func(t *testing.T) {
		finals := func(rows []*Row) []bool {
			var out []bool
			for _, r := range rows {
				if r.Kind == KindAssistant {
					out = append(out, r.Final)
				}
			}
			return out
		}
		finished := Derive(items(user("t1"), textPlan("t1", "一", false), tool("t1", kRead, "a.ts"), textPlan("t1", "二", false)), idle, nil, ShownAlone)
		eq(t, finals(finished), []bool{false, true})
		trailingWork := Derive(items(user("t1"), textPlan("t1", "一", false), tool("t1", kRead, "a.ts")), idle, nil, ShownAlone)
		eq(t, finals(trailingWork), []bool{false})
	})

	t.Run("keeps the last answer of an ended turn in view even when work followed it", func(t *testing.T) {
		rows := Derive(items(
			user("t1"), textPlan("t1", "echo: run ls", false), tool("t1", kShell, "ls"), approval("t1", answered, "allow"), end("t1", completed),
		), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "assistant"})
		eq(t, rows[2].Final, true)
	})

	t.Run("folds a completed turn, todos included, but keeps the prompt, final answer and errors in view", func(t *testing.T) {
		rows := Derive(items(
			user("t1"),
			thought("t1", 0),
			textPlan("t1", "中间", false),
			todos("t1", 2, 2),
			notice("t1", errLvl, "出错了"),
			tool("t1", kShell, "ls"),
			textPlan("t1", "完成", false),
			end("t1", completed),
		), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "notice", "assistant"})
		fold := rows[1]
		eq(t, fold.Turn, "t1")
		eq(t, kinds(fold.Rows), []Kind{"work", "assistant", "todos", "work"})
	})

	t.Run("keeps warnings and the compaction divider in view after the turn folds", func(t *testing.T) {
		rows := Derive(items(
			user("t1"),
			tool("t1", kRead, "a.ts"),
			notice("t1", warning, "快到上限了"),
			notice("t1", info, Compacted),
			tool("t1", kRead, "b.ts"),
			textPlan("t1", "完成", false),
			end("t1", completed),
		), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "notice", "notice", "assistant"})
		eq(t, kinds(rows[1].Rows), []Kind{"work", "work"})
	})

	t.Run("does not fold interrupted or failed turns", func(t *testing.T) {
		stopped := Derive(items(user("t1"), toolStatus("t1", kShell, "sleep 60", stCanceled), endMs("t1", interrupted, 42_000)), idle, nil, ShownAlone)
		eq(t, kinds(stopped), []Kind{"user", "work", "stopped"})

		failedRows := Derive(items(user("t1"), text("t1"), end("t1", failed)), idle, nil, ShownAlone)
		eq(t, kinds(failedRows), []Kind{"user", "assistant"})
	})

	t.Run("keeps a plan in view after the turn folds", func(t *testing.T) {
		rows := Derive(items(user("t1"), thought("t1", 0), textPlan("t1", "1. 改", true), end("t1", completed)), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "plan"})

		asked := tool("t1", kOther, "ExitPlanMode")
		approved := prompt("t1", &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_PLAN, State: answered, ToolItem: asked.Id, Body: "1. 改", AnswerOption: "allow"})
		accepted := Derive(items(user("t1"), text("t1"), asked, approved, end("t1", completed)), idle, nil, ShownAlone)
		eq(t, kinds(accepted), []Kind{"user", "turn-fold", "assistant", "answered"})
	})

	t.Run("drops the tool call a pending question or plan stands for", func(t *testing.T) {
		asked := toolStatus("t1", kOther, "AskUserQuestion", stRunning)
		question := prompt("t1", &nodev1.Prompt{Kind: nodev1.PromptKind_PROMPT_KIND_QUESTION, State: pending, ToolItem: asked.Id})
		rows := Derive(items(user("t1"), text("t1"), asked, question), &nodev1.Session{State: nodev1.SessionState_SESSION_STATE_RUNNING, Attention: true}, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "assistant"})
	})

	t.Run("shows only the last todo list; earlier ones become work entries", func(t *testing.T) {
		rows := Derive(items(user("t1"), todos("t1", 0, 5), tool("t1", kRead, "a.ts"), todos("t1", 3, 5)), idle, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "work", "work", "todos"})
		eq(t, EntryLabelOf(rows[1].Entries[0], nil).Verb, "更新了本轮步骤（0/5）")
	})

	t.Run("keeps a running turn unfolded with flat steps, intermediate text, and a bottom status phase", func(t *testing.T) {
		rows := Derive(items(
			user("t0"), text("t0"), end("t0", completed),
			user("t1"), textPlan("t1", "先看看", false), tool("t1", kRead, "a.ts"), textPlan("t1", "看完了", false),
		), running, nil, ShownAlone)
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "assistant", "user", "assistant", "work", "assistant", "working"})
		eq(t, rows[len(rows)-1].Phase, PhasePlanning)
	})

	t.Run("folds a just-finished turn immediately", func(t *testing.T) {
		rows := Derive(items(
			user("t0"), tool("t0", kRead, "old.ts"), textPlan("t0", "旧答复", false), end("t0", completed),
			user("t1"), tool("t1", kRead, "new.ts"), textPlan("t1", "新答复", false), end("t1", completed),
		), idle, nil, Options{NodeID: "n1", ShowReasoning: true})
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "assistant", "user", "turn-fold", "assistant"})
	})

	t.Run("emits cumulative subagents-finished headers for watch-callback turns and folds without a duplicate turn-fold", func(t *testing.T) {
		rows := Derive(items(
			userText("t1", "启动三个子代理"),
			textPlan("t1", "已启动", false),
			end("t1", completed),
			watchTurn("t2", "sessions/a", "sessions/b"),
			thought("t2", 1_000),
			textPlan("t2", "已完成两个", false),
			end("t2", completed),
			watchTurn("t3", "sessions/c"),
			textPlan("t3", "全部完成", false),
			end("t3", completed),
		), idle, nil, Options{NodeID: "n1", ShowReasoning: true})
		eq(t, kinds(rows), []Kind{"user", "turn-fold", "assistant", "subagents-finished", "assistant", "subagents-finished", "assistant"})
		first, second := rows[3], rows[5]
		eq(t, first.FinishedCount, 2)
		eq(t, kinds(first.Rows), []Kind{"work"})
		eq(t, second.FinishedCount, 3)
	})

	t.Run("marks a group live while one of its tools runs", func(t *testing.T) {
		rows := Derive(items(user("t1"), toolStatus("t1", kShell, "make", stRunning), text("t1")), running, nil, ShownAlone)
		eq(t, rows[1].Kind, KindWork)
		eq(t, rows[1].Live, true)

		done := Derive(items(user("t1"), tool("t1", kShell, "make"), text("t1")), running, nil, ShownAlone)
		eq(t, done[1].Kind, KindWork)
		eq(t, done[1].Live, false)
	})

	t.Run("keeps native subagents as first-class cards, hides their children from top-level rows, and keeps running background subagents unfolded", func(t *testing.T) {
		subTool := func(status nodev1.ToolStatus) *nodev1.Item {
			return &nodev1.Item{Id: "sub1", Turn: "t1", Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
				Name: "Agent", Kind: kTask, Title: "调研子代理协议", Status: status,
				Detail: &nodev1.ToolCall_Subagent{Subagent: &nodev1.SubagentDetail{SubagentType: "Explore", Prompt: "检查协议", Background: true}},
			}}}
		}
		parent := subTool(stRunning)
		childThink := &nodev1.Item{Id: "sub1-think", Turn: "t1", ParentToolId: "sub1",
			Body: &nodev1.Item_Reasoning{Reasoning: &nodev1.Reasoning{Text: "先查看 ACP 驱动代码", Streaming: true}}}
		childRead := &nodev1.Item{Id: "sub1-read", Turn: "t1", ParentToolId: "sub1",
			Body: &nodev1.Item_Tool{Tool: &nodev1.ToolCall{Name: "Read", Kind: kRead, Title: "acp.go", Status: stRunning}}}

		// While running, steps stay unfolded flat and working phase waits for subagent.
		liveRows := Derive(items(user("t1"), tool("t1", kRead, "a.ts"), parent, childThink, childRead), running, nil, ShownAlone)
		eq(t, kinds(liveRows), []Kind{"user", "work", "subagent", "working"})
		eq(t, liveRows[3].Phase, PhaseWaitingSubagent)

		// Background subagent whose task is still running stays visible outside the fold after the turn ends.
		bgDoneTool := subTool(stCompleted)
		bgTask := &nodev1.Task{Name: "t-sub1", Kind: nodev1.TaskKind_TASK_KIND_AGENT, Title: "调研子代理协议", ToolItem: "sub1", State: nodev1.TaskState_TASK_STATE_RUNNING, Background: true}
		afterTurnEnd := Derive(items(user("t1"), bgDoneTool, childThink, textPlan("t1", "已启动后台调研", false), end("t1", completed)), idle, []*nodev1.Task{bgTask}, ShownAlone)
		eq(t, kinds(afterTurnEnd), []Kind{"user", "turn-fold", "subagent", "assistant"})

		// Once both tool and task complete, subagent folds into the fold cleanly.
		finishedTask := &nodev1.Task{Name: bgTask.Name, Kind: bgTask.Kind, Title: bgTask.Title, ToolItem: "sub1", State: nodev1.TaskState_TASK_STATE_COMPLETED, Background: true}
		folded := Derive(items(user("t1"), bgDoneTool, childThink, textPlan("t1", "完成", false), end("t1", completed)), idle, []*nodev1.Task{finishedTask}, ShownAlone)
		eq(t, kinds(folded), []Kind{"user", "turn-fold", "assistant"})
		eq(t, kinds(folded[1].Rows), []Kind{"subagent"})

		// LiveSubagentActivity surfaces the most recent live step (streaming thought or running tool).
		streamed := func(it *nodev1.Item) string { return it.GetReasoning().GetText() }
		eq(t, *LiveSubagentActivity(items(childThink), parent.GetTool(), bgTask, streamed),
			SubagentActivity{Kind: "thinking", Text: "思考中：先查看 ACP 驱动代码", Live: true})
		eq(t, *LiveSubagentActivity(items(childThink, childRead), parent.GetTool(), bgTask, streamed),
			SubagentActivity{Kind: "tool", Text: "正在读取 acp.go", Live: true})
	})
}

func TestSummarize(t *testing.T) {
	t.Run("formats explore groups with file and search counts and switches tense when running", func(t *testing.T) {
		entries := items(tool("t", kRead, "a.ts"), tool("t", kRead, "a.ts"), tool("t", kRead, "b.ts"), tool("t", kSearch, "foo"))
		eq(t, Summarize(entries).Summary, EntryLabel{Verb: "探索了", Target: "2 个文件、1 次搜索"})
		eq(t, Summarize(items(toolStatus("t", kRead, "dir/SKILL.md", stRunning))).Summary, EntryLabel{Verb: "正在探索", Target: "SKILL.md"})
	})

	t.Run("counts an answered approval with the tool it let through", func(t *testing.T) {
		entries := items(tool("t", kShell, "列出当前目录"), approval("t", answered, "allow"))
		eq(t, Summarize(entries).Summary, EntryLabel{Verb: "运行了", Target: "列出当前目录"})
	})

	t.Run("never says a turn took 0 seconds", func(t *testing.T) {
		eq(t, FormatDuration(0.3), "1 秒")
		eq(t, FormatDuration(83), "1 分 23 秒")
	})

	t.Run("formats reasoning with duration when present and without inventing one when absent", func(t *testing.T) {
		eq(t, Summarize(items(thought("t", 0))).Summary, EntryLabel{Verb: "已思考"})
		eq(t, Summarize(items(thought("t", 3_000))).Summary, EntryLabel{Verb: "已思考", Target: "3 秒"})
	})

	t.Run("sums diff lines and failures", func(t *testing.T) {
		entries := items(
			edit("t", "a.ts", "--- a/a.ts\n+++ b/a.ts\n@@ -1,2 +1,3 @@\n-old\n+new\n+more\n ctx"),
			edit("t", "b.ts", "+x"),
		)
		eq(t, Summarize(entries), Digest{Summary: EntryLabel{Verb: "修改了", Target: "2 个文件"}, Failed: 0, Adds: 3, Dels: 1})
		eq(t, Summarize(items(toolStatus("t", kShell, "false", stFailed))).Failed, 1)
	})

	t.Run("formats skill calls and standalone approvals", func(t *testing.T) {
		eq(t, Summarize(items(tool("t", kSkill, "trizano-delegation"))).Summary, EntryLabel{Verb: "使用了", Target: "trizano-delegation"})
		eq(t, Summarize(items(approval("t", answered, "allow"))).Summary, EntryLabel{Verb: "已允许", Target: "允许使用 Bash？"})
	})
}

func TestDiffStat(t *testing.T) {
	t.Run("counts lines whose text starts with ++ or -- inside a hunk", func(t *testing.T) {
		diff := "--- a/x.ts\n+++ b/x.ts\n@@ -1,3 +1,3 @@\n---i\n+++i\n ctx\n-a\n+b"
		eq(t, DiffStat(diff), Stat{Adds: 2, Dels: 2})
	})

	t.Run("skips the headers of each file of a multi-file diff", func(t *testing.T) {
		diff := strings.Join([]string{
			"diff --git a/a b/a", "--- a/a", "+++ b/a", "@@ -1 +1 @@", "-x", "+y",
			"diff --git a/b b/b", "--- a/b", "+++ b/b", "@@ -0,0 +1,2 @@", "+1", "+2",
		}, "\n")
		eq(t, DiffStat(diff), Stat{Adds: 3, Dels: 1})
	})

	t.Run("counts bare added and removed lines with no headers", func(t *testing.T) {
		eq(t, DiffStat("+a\n-b\n+c"), Stat{Adds: 2, Dels: 1})
	})
}

func TestActiveTodos(t *testing.T) {
	t.Run("returns undefined when there are no todos or the latest list is empty", func(t *testing.T) {
		if ActiveTodosOf(nil) != nil {
			t.Error("nil items")
		}
		if ActiveTodosOf(items(user("t1"), text("t1"))) != nil {
			t.Error("no todos")
		}
		if ActiveTodosOf(items(user("t1"), todos("t1", 1, 3), todos("t1", 0, 0))) != nil {
			t.Error("empty latest list")
		}
	})

	t.Run("ignores todos before the last real user message while keeping them across watch callbacks", func(t *testing.T) {
		if ActiveTodosOf(items(user("t1"), todos("t1", 1, 3), user("t2"))) != nil {
			t.Error("todos before a user message")
		}
		res := ActiveTodosOf(items(user("t1"), todos("t1", 3, 7), watchTurn("t2", "sessions/c1")))
		eq(t, res.Label, "本轮步骤 3/7")
	})

	t.Run("ignores subagent todos with a parentToolId", func(t *testing.T) {
		sub := &nodev1.Item{Id: "sub-todos", Turn: "t1", ParentToolId: "sub1",
			Body: &nodev1.Item_Todos{Todos: &nodev1.TodoList{Todos: []*nodev1.Todo{{Text: "子任务", State: nodev1.TodoState_TODO_STATE_PENDING}}}}}
		if ActiveTodosOf(items(user("t1"), sub)) != nil {
			t.Error("subagent todos alone")
		}
		eq(t, ActiveTodosOf(items(user("t1"), todos("t1", 2, 5), sub)).Label, "本轮步骤 2/5")
	})

	t.Run("labels completed lists as 已完成", func(t *testing.T) {
		res := ActiveTodosOf(items(user("t1"), todos("t1", 1, 7), todos("t1", 7, 7)))
		eq(t, res.Label, "已完成 7/7")
		eq(t, len(res.Todos), 7)
	})
}
