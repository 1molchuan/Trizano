// Package worklog turns a session's items into the rows of its timeline:
// consecutive tools of one kind grouped, running turns left unfolded and
// finished ones folded behind "已工作 …" or "已完成 N 个子代理". It is
// web/src/lib/workLog.ts, with the helpers web/src/components/session/timeline
// keeps beside it (timeline.go) and web/src/lib/format.ts' formatElapsed.
//
// Nothing here holds a signal: Derive is a function of the items' values.
// Streamed text (state.Item.Text) is not in them, so a delta does not change
// the rows and nothing regroups; a view that is to show a row's streamed text
// reads that item's Text itself. A view memoizes Derive over what it reads of
// Items and each item's Value, and keys what it lays out by Key, which does
// not change as items are appended to a group or a turn.
package worklog

import (
	"slices"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Bucket is what a work group holds: the semantic bucket of its tools, or
// "reasoning" for thoughts and "misc" for notices, todos and approvals.
type Bucket string

const (
	BucketShell     Bucket = "shell"
	BucketExplore   Bucket = "explore"
	BucketEdit      Bucket = "edit"
	BucketFetch     Bucket = "fetch"
	BucketSkill     Bucket = "skill"
	BucketOther     Bucket = "other"
	BucketReasoning Bucket = "reasoning"
	BucketMisc      Bucket = "misc"
)

// Phase is what the bottom row of a running turn says the agent is doing.
type Phase string

const (
	PhaseThinking        Phase = "thinking"
	PhasePlanning        Phase = "planning"
	PhaseWaitingSubagent Phase = "waiting-subagent"
)

// Kind is what a row is.
type Kind string

const (
	KindUser              Kind = "user"
	KindSubagentsFinished Kind = "subagents-finished"
	KindAssistant         Kind = "assistant"
	KindPlan              Kind = "plan"
	KindSubagent          Kind = "subagent"
	KindWork              Kind = "work"
	KindApproval          Kind = "approval"
	KindAnswered          Kind = "answered"
	KindTodos             Kind = "todos"
	KindNotice            Kind = "notice"
	KindDiscussionEntry   Kind = "discussion-entry"
	KindDiscussionProg    Kind = "discussion-progress"
	KindDiscussionGraph   Kind = "discussion-graph"
	KindTurnFold          Kind = "turn-fold"
	KindStopped           Kind = "stopped"
	KindWorking           Kind = "working"
)

// Row is one row of the timeline; which fields it has depends on Kind:
//
//	user, assistant (+Final), plan, subagent, approval, answered, todos,
//	notice, discussion-*    Item
//	subagents-finished      Item, Turn, FinishedCount, Callbacks, and, once
//	                        its turn ended, End and Rows (what is folded)
//	work                    ID, Bucket, Entries, Live, Digest
//	turn-fold               Turn, End, Rows
//	stopped                 End
//	working                 Phase
type Row struct {
	Kind Kind
	Item *nodev1.Item

	Final bool // assistant: the turn's closing answer

	Turn          string
	FinishedCount int
	Callbacks     []*nodev1.WatchCallback
	End           *nodev1.TurnEnd
	Rows          []*Row

	ID      string // work: the first entry's id
	Bucket  Bucket
	Entries []*nodev1.Item
	Live    bool
	Digest

	Phase Phase
}

// Options are what Derive needs besides the items.
type Options struct {
	// NodeID is the shown session's node, which watch callbacks from the same
	// node leave out.
	NodeID string
	// RunningDelegated holds the running delegated child sessions, as
	// "node/session".
	RunningDelegated map[string]bool
	// ShowReasoning is whether finished thoughts are rows.
	ShowReasoning bool
}

// ShownAlone is Options for a session shown with nothing around it.
var ShownAlone = Options{ShowReasoning: true}

// Compacted is the notice Claude's compact_boundary becomes; drawn as a
// divider, never grouped.
const Compacted = "上下文已压缩"

// discussionAgent is the agent id of discussion rooms (web/src/lib/discussion.ts).
const discussionAgent = "discussion"

func IsTerminalWatchOutcome(o nodev1.WatchOutcome) bool {
	switch o {
	case nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED, nodev1.WatchOutcome_WATCH_OUTCOME_FAILED,
		nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED, nodev1.WatchOutcome_WATCH_OUTCOME_TIMED_OUT:
		return true
	}
	return false
}

// Derive is the timeline's rows of a session's items, with its tasks.
func Derive(items []*nodev1.Item, session *nodev1.Session, tasks []*nodev1.Task, opts Options) []*Row {
	var roots []*nodev1.Item
	for _, it := range items {
		if it.GetParentToolId() == "" {
			roots = append(roots, it)
		}
	}
	runningTaskTools := map[string]bool{}
	for _, t := range tasks {
		if t.GetState() == nodev1.TaskState_TASK_STATE_RUNNING && t.GetToolItem() != "" {
			runningTaskTools[t.GetToolItem()] = true
		}
	}
	turns := splitTurns(roots)
	finishedWatchChildren := map[string]bool{}
	discussion := session.GetAgent() == discussionAgent

	var out []*Row
	for i, turn := range turns {
		turnID := turn[0].GetTurn()
		end := endOf(turn)
		live := end == nil && i == len(turns)-1 && session.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING

		finishedCount := 0
		watchIdx := slices.IndexFunc(turn, func(it *nodev1.Item) bool { return len(it.GetUser().GetWatchCallbacks()) > 0 })
		if watchIdx >= 0 {
			sawTerminal := false
			for _, cb := range turn[watchIdx].GetUser().GetWatchCallbacks() {
				if IsTerminalWatchOutcome(cb.GetOutcome()) {
					sawTerminal = true
					node := cb.GetNodeId()
					if node == "" {
						node = opts.NodeID
					}
					finishedWatchChildren[node+"/"+cb.GetSession()] = true
				}
			}
			if sawTerminal {
				finishedCount = len(finishedWatchChildren)
			}
		} else if slices.ContainsFunc(turn, func(it *nodev1.Item) bool { return it.GetUser() != nil }) {
			clear(finishedWatchChildren)
		}

		rows := turnRows(turn, live, end != nil, opts.ShowReasoning, finishedCount, discussion)

		if live {
			out = append(out, rows...)
			if !session.GetAttention() {
				out = append(out, &Row{Kind: KindWorking, Phase: workingPhaseOf(turn, tasks, runningTaskTools, opts.RunningDelegated)})
			}
			continue
		}

		switch end.GetOutcome() {
		case nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED:
			keeps := func(r *Row) bool { return stays(r, runningTaskTools, opts.RunningDelegated) }
			if h := slices.IndexFunc(rows, func(r *Row) bool { return r.Kind == KindSubagentsFinished }); h >= 0 {
				header := *rows[h]
				rest := slices.Delete(slices.Clone(rows), h, h+1)
				header.End = end
				header.Rows = filter(rest, func(r *Row) bool { return !keeps(r) })
				out = append(out, &header)
				out = append(out, filter(rest, keeps)...)
				continue
			}
			kept := filter(rows, keeps)
			out = append(out, filter(kept, func(r *Row) bool { return r.Kind == KindUser })...)
			out = append(out, &Row{Kind: KindTurnFold, Turn: turnID, End: end, Rows: filter(rows, func(r *Row) bool { return !keeps(r) })})
			out = append(out, filter(kept, func(r *Row) bool { return r.Kind != KindUser })...)
		case nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED:
			out = append(out, rows...)
			out = append(out, &Row{Kind: KindStopped, End: end})
		default:
			out = append(out, rows...)
		}
	}
	return out
}

func filter[T any](s []T, keep func(T) bool) []T {
	var out []T
	for _, v := range s {
		if keep(v) {
			out = append(out, v)
		}
	}
	return out
}

func workingPhaseOf(turn []*nodev1.Item, tasks []*nodev1.Task, runningTaskTools, runningDelegated map[string]bool) Phase {
	if slices.ContainsFunc(turn, func(it *nodev1.Item) bool { return it.GetReasoning().GetStreaming() }) {
		return PhaseThinking
	}
	hasStreamingText := slices.ContainsFunc(turn, func(it *nodev1.Item) bool { return it.GetText().GetStreaming() })
	hasRunningRegularTool := slices.ContainsFunc(turn, func(it *nodev1.Item) bool {
		t := it.GetTool()
		return t != nil && t.GetKind() != nodev1.ToolKind_TOOL_KIND_TASK && t.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
	})
	hasRunningSubagent := len(runningDelegated) > 0 ||
		slices.ContainsFunc(tasks, func(t *nodev1.Task) bool {
			return t.GetState() == nodev1.TaskState_TASK_STATE_RUNNING && t.GetKind() == nodev1.TaskKind_TASK_KIND_AGENT
		}) ||
		slices.ContainsFunc(turn, func(it *nodev1.Item) bool {
			return isSubagentItem(it) && isSubagentRunning(it, runningTaskTools, runningDelegated)
		})
	if !hasStreamingText && !hasRunningRegularTool && hasRunningSubagent {
		return PhaseWaitingSubagent
	}
	hasProgress := slices.ContainsFunc(turn, func(it *nodev1.Item) bool {
		u := it.GetUser()
		return u == nil || len(u.GetWatchCallbacks()) > 0
	})
	if hasProgress {
		return PhasePlanning
	}
	return PhaseThinking
}

func splitTurns(items []*nodev1.Item) [][]*nodev1.Item {
	var turns [][]*nodev1.Item
	for _, it := range items {
		if n := len(turns); n > 0 && turns[n-1][0].GetTurn() == it.GetTurn() {
			turns[n-1] = append(turns[n-1], it)
		} else {
			turns = append(turns, []*nodev1.Item{it})
		}
	}
	return turns
}

func endOf(turn []*nodev1.Item) *nodev1.TurnEnd {
	for _, it := range turn {
		if e := it.GetTurnEnd(); e != nil {
			return e
		}
	}
	return nil
}

func findLast(items []*nodev1.Item, pred func(*nodev1.Item) bool) int {
	for i := len(items) - 1; i >= 0; i-- {
		if pred(items[i]) {
			return i
		}
	}
	return -1
}

// group is the run of same-bucket tools turnRows has open.
type group struct {
	bucket  Bucket
	entries []*nodev1.Item
}

// turnRows is the rows of one turn: consecutive tools in the same semantic
// bucket merge into one group; reasoning sandwiched between same-bucket tools
// stays out of the group and appears in order right after it, and adjacent
// reasoning rows merge into one.
func turnRows(all []*nodev1.Item, live, ended, showReasoning bool, finishedCount int, discussion bool) []*Row {
	// A question or a plan stands for the tool call that asked it.
	asked := map[string]bool{}
	for _, it := range all {
		if p := it.GetPrompt(); p != nil && p.GetKind() != nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
			asked[p.GetToolItem()] = true
		}
	}
	turn := filter(all, func(it *nodev1.Item) bool { return !asked[it.GetId()] })

	lastTodos := findLast(turn, func(it *nodev1.Item) bool { return it.GetTodos() != nil })
	lastText := findLast(turn, func(it *nodev1.Item) bool { return it.GetText() != nil && !it.GetText().GetPlan() })
	hasWorkAfterLastText := false
	if lastText != -1 {
		for off, it := range turn[lastText+1:] {
			if isWork(it, lastText+1+off == lastTodos, discussion) || isSubagentItem(it) {
				hasWorkAfterLastText = true
				break
			}
		}
	}
	final := -1
	if ended || !hasWorkAfterLastText {
		final = lastText
	}

	var rows []*Row
	var current *group
	var between, leadingApprovals []*nodev1.Item

	flushLeadingApprovals := func() {
		if len(leadingApprovals) > 0 {
			rows = append(rows, makeWorkRow(leadingApprovals, BucketMisc))
			leadingApprovals = nil
		}
	}
	pushReasoning := func(entries []*nodev1.Item) {
		if n := len(rows); n > 0 && rows[n-1].Kind == KindWork && rows[n-1].Bucket == BucketReasoning {
			rows[n-1] = makeWorkRow(slices.Concat(rows[n-1].Entries, entries), BucketReasoning)
		} else {
			rows = append(rows, makeWorkRow(entries, BucketReasoning))
		}
	}
	flushCurrentAndBetween := func() {
		if current != nil {
			rows = append(rows, makeWorkRow(current.entries, current.bucket))
			current = nil
		}
		if len(between) > 0 {
			pushReasoning(between)
			between = nil
		}
	}

	for i, it := range turn {
		// Live streaming reasoning is surfaced in the bottom row instead of its own line.
		if r := it.GetReasoning(); r != nil {
			if (live && r.GetStreaming()) || !showReasoning {
				continue
			}
			if current != nil {
				between = append(between, it)
			} else {
				flushLeadingApprovals()
				pushReasoning([]*nodev1.Item{it})
			}
			continue
		}

		// Regular tools merge by semantic bucket; sandwiched reasoning stays deferred after the group.
		if t := it.GetTool(); t != nil && t.GetKind() != nodev1.ToolKind_TOOL_KIND_TASK {
			bucket := bucketOf(t)
			if current != nil && current.bucket == bucket {
				current.entries = append(append(current.entries, leadingApprovals...), it)
				leadingApprovals = nil
			} else {
				flushCurrentAndBetween()
				current = &group{bucket, slices.Concat(leadingApprovals, []*nodev1.Item{it})}
				leadingApprovals = nil
			}
			continue
		}

		// Answered tool approvals stay attached to their adjacent tool group.
		if p := it.GetPrompt(); p != nil && p.GetKind() == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL && p.GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
			if current != nil && len(between) == 0 {
				current.entries = append(current.entries, it)
			} else {
				leadingApprovals = append(leadingApprovals, it)
			}
			continue
		}

		// Standalone work entries (earlier todos, info notices).
		if isWork(it, i == lastTodos, discussion) {
			flushCurrentAndBetween()
			flushLeadingApprovals()
			rows = append(rows, makeWorkRow([]*nodev1.Item{it}, BucketMisc))
			continue
		}

		// Non-work rows break any open group.
		flushCurrentAndBetween()
		flushLeadingApprovals()
		if row := rowOf(it, i == final, finishedCount); row != nil {
			rows = append(rows, row)
		}
	}

	flushCurrentAndBetween()
	flushLeadingApprovals()
	return rows
}

func isSubagentItem(it *nodev1.Item) bool {
	return it.GetTool().GetKind() == nodev1.ToolKind_TOOL_KIND_TASK
}

func isSubagentRunning(it *nodev1.Item, runningTaskTools, runningDelegated map[string]bool) bool {
	call := it.GetTool()
	if sub := call.GetSubagent(); sub.GetSession() != "" {
		return runningDelegated[sub.GetNodeId()+"/"+sub.GetSession()]
	}
	return runningTaskTools[it.GetId()] || call.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
}

// isWork says whether an item is a work entry. In a discussion room, info
// notices are the moderator speaking (room.say), so they stay in the chat.
func isWork(it *nodev1.Item, lastTodos, discussion bool) bool {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_Reasoning:
		return true
	case *nodev1.Item_Tool:
		return b.Tool.GetKind() != nodev1.ToolKind_TOOL_KIND_TASK
	case *nodev1.Item_Notice:
		return !discussion && b.Notice.GetLevel() == nodev1.NoticeLevel_NOTICE_LEVEL_INFO && b.Notice.GetText() != Compacted
	case *nodev1.Item_Prompt:
		return b.Prompt.GetKind() == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL && b.Prompt.GetState() != nodev1.PromptState_PROMPT_STATE_PENDING
	case *nodev1.Item_Todos:
		return !lastTodos
	}
	return false
}

// rowOf is the row of an item that is not a work entry, or nil. Pending
// questions and plans belong to the panel above the composer, so they only end
// a group.
func rowOf(it *nodev1.Item, final bool, finishedCount int) *Row {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_User:
		if cbs := b.User.GetWatchCallbacks(); len(cbs) > 0 {
			return &Row{Kind: KindSubagentsFinished, Item: it, Turn: it.GetTurn(), FinishedCount: finishedCount, Callbacks: cbs}
		}
		return &Row{Kind: KindUser, Item: it}
	case *nodev1.Item_Text:
		if b.Text.GetPlan() {
			return &Row{Kind: KindPlan, Item: it}
		}
		return &Row{Kind: KindAssistant, Item: it, Final: final}
	case *nodev1.Item_Tool:
		if b.Tool.GetKind() == nodev1.ToolKind_TOOL_KIND_TASK {
			return &Row{Kind: KindSubagent, Item: it}
		}
	case *nodev1.Item_Prompt:
		if b.Prompt.GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
			return &Row{Kind: KindAnswered, Item: it}
		}
		if b.Prompt.GetKind() == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
			return &Row{Kind: KindApproval, Item: it}
		}
	case *nodev1.Item_Todos:
		return &Row{Kind: KindTodos, Item: it}
	case *nodev1.Item_Notice:
		return &Row{Kind: KindNotice, Item: it}
	case *nodev1.Item_Discussion:
		return &Row{Kind: KindDiscussionEntry, Item: it}
	case *nodev1.Item_DiscussionProgress:
		return &Row{Kind: KindDiscussionProg, Item: it}
	case *nodev1.Item_DiscussionGraph:
		return &Row{Kind: KindDiscussionGraph, Item: it}
	}
	return nil
}

func makeWorkRow(entries []*nodev1.Item, bucket Bucket) *Row {
	live := slices.ContainsFunc(entries, func(it *nodev1.Item) bool {
		return it.GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING || it.GetReasoning().GetStreaming()
	})
	return &Row{Kind: KindWork, ID: entries[0].GetId(), Bucket: bucket, Entries: entries, Live: live, Digest: summarize(entries, bucket, live)}
}

// stays says whether a row stays in view when its turn folds: the turn's
// final answer, active subagents, plans and errors do; the rest goes behind
// the fold.
func stays(r *Row, runningTaskTools, runningDelegated map[string]bool) bool {
	switch r.Kind {
	case KindUser, KindSubagentsFinished, KindApproval, KindPlan, KindDiscussionEntry, KindDiscussionProg, KindDiscussionGraph:
		return true
	case KindSubagent:
		return isSubagentRunning(r.Item, runningTaskTools, runningDelegated)
	case KindAssistant:
		return r.Final
	case KindAnswered:
		return r.Item.GetPrompt().GetKind() == nodev1.PromptKind_PROMPT_KIND_PLAN
	// Notices that are rows at all (warnings, errors, the compaction divider) say something the turn's sum does not.
	case KindNotice:
		return true
	}
	return false
}
