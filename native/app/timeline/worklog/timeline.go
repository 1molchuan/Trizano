package worklog

import (
	"slices"
	"strconv"
	"strings"
	"time"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What follows is the logic web/src/components/session/timeline keeps beside
// the rows (Timeline.tsx, TurnFold.tsx, WorkGroup.tsx): the views take rows
// through these, and draw them.

// Key identifies a row at position i of the timeline, for a list to keep
// what it laid out. It stays as items are appended to the row's group or turn
// (a group is named by its first entry, a fold by its turn); only the rows of
// no item are named by their place.
func Key(r *Row, i int) string {
	switch r.Kind {
	case KindWork:
		return "work:" + r.ID
	case KindTurnFold:
		return "fold:" + r.Turn
	case KindStopped, KindWorking:
		return string(r.Kind) + ":" + strconv.Itoa(i)
	}
	return r.Item.GetId()
}

// ItemID is the item a row stands for, so a view elsewhere can scroll it into
// sight; a work group goes by its first entry. Empty for rows of no item.
func ItemID(r *Row) string {
	switch r.Kind {
	case KindWork:
		return r.Entries[0].GetId()
	case KindTurnFold, KindStopped, KindWorking:
		return ""
	}
	return r.Item.GetId()
}

// Contains says whether a row, or what it folds, holds an item; childrenByParent
// is the subagents' child items by their spawning tool's id.
func Contains(r *Row, itemID string, childrenByParent map[string][]*nodev1.Item) bool {
	switch r.Kind {
	case KindWork:
		for _, e := range r.Entries {
			if e.GetId() == itemID {
				return true
			}
		}
		return false
	case KindSubagent:
		if r.Item.GetId() == itemID {
			return true
		}
		for _, c := range childrenByParent[r.Item.GetId()] {
			if c.GetId() == itemID {
				return true
			}
		}
		return false
	case KindTurnFold:
		return anyContains(r.Rows, itemID, childrenByParent)
	case KindSubagentsFinished:
		return r.Item.GetId() == itemID || anyContains(r.Rows, itemID, childrenByParent)
	case KindStopped, KindWorking:
		return false
	}
	return r.Item.GetId() == itemID
}

func anyContains(rows []*Row, itemID string, childrenByParent map[string][]*nodev1.Item) bool {
	for _, r := range rows {
		if Contains(r, itemID, childrenByParent) {
			return true
		}
	}
	return false
}

// Section is the rows from one real user message to the next, as the timeline
// sticks the message at the top until the next pushes it away; auto-resumed
// watch turns remain under the same one.
type Section struct {
	Key  string
	Rows []*Row
	// First is the index in the timeline's rows of the section's first row.
	First int
}

func Sections(rows []*Row) []Section {
	var out []Section
	for i, r := range rows {
		if r.Kind == KindUser || len(out) == 0 {
			out = append(out, Section{Key: Key(r, i), First: i})
		}
		s := &out[len(out)-1]
		s.Rows = append(s.Rows, r)
	}
	return out
}

// Active says a tool is still running or a thought still streaming.
func Active(it *nodev1.Item) bool {
	return it.GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING || it.GetReasoning().GetStreaming()
}

// TurnIndices numbers the turns as the node numbers them for fork and edit;
// earlier is the count of turns before items that are not loaded.
func TurnIndices(items []*nodev1.Item, earlier int) map[string]int {
	out := map[string]int{}
	n := earlier
	for _, it := range items {
		if it.GetParentToolId() != "" || (it.GetTurn() == "" && it.GetNotice() != nil) {
			continue
		}
		tid := it.GetTurn()
		if tid == "" {
			tid = it.GetId()
		}
		if _, ok := out[tid]; !ok {
			n++
			out[tid] = n
		}
	}
	return out
}

// EditableUserIDs are the first non-callback user message of each turn, the
// only ones that can be edited.
func EditableUserIDs(items []*nodev1.Item) map[string]bool {
	ids := map[string]bool{}
	seen := map[string]bool{}
	for _, it := range items {
		u := it.GetUser()
		if it.GetParentToolId() != "" || u == nil {
			continue
		}
		tid := it.GetTurn()
		if tid == "" {
			tid = it.GetId()
		}
		if seen[tid] {
			continue
		}
		seen[tid] = true
		if len(u.GetWatchCallbacks()) == 0 {
			ids[it.GetId()] = true
		}
	}
	return ids
}

// LatestNeedsInput is, per delegated child ("node/session"), the watch-callback
// item that last said it needs input, until the child completed, failed or was
// stopped.
func LatestNeedsInput(items []*nodev1.Item, nodeID string) map[string]string {
	out := map[string]string{}
	for _, it := range items {
		for _, cb := range it.GetUser().GetWatchCallbacks() {
			node := cb.GetNodeId()
			if node == "" {
				node = nodeID
			}
			key := node + "/" + cb.GetSession()
			switch cb.GetOutcome() {
			case nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT:
				out[key] = it.GetId()
			case nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED, nodev1.WatchOutcome_WATCH_OUTCOME_FAILED, nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED:
				delete(out, key)
			}
		}
	}
	return out
}

// TerminalOutcomeSuffix follows a finished child's name in a watch header.
func TerminalOutcomeSuffix(o nodev1.WatchOutcome) string {
	switch o {
	case nodev1.WatchOutcome_WATCH_OUTCOME_FAILED:
		return "（失败）"
	case nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED:
		return "（已停止）"
	case nodev1.WatchOutcome_WATCH_OUTCOME_TIMED_OUT:
		return "（超时）"
	}
	return ""
}

// Tone is how strongly a watch alert's label reads.
type Tone int

const (
	ToneMuted Tone = iota
	ToneWarning
)

// WatchAlert is the label and tone of a watch alert line (NEEDS_INPUT,
// STALLED, others). isLatestForChild is whether the item is LatestNeedsInput of
// its child; live is the child's session as the model holds it, nil when it
// does not; parentRunning is whether the shown session is running.
func WatchAlert(o nodev1.WatchOutcome, isLatestForChild bool, live *nodev1.Session, parentRunning bool) (string, Tone) {
	switch o {
	case nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT:
		switch {
		case !isLatestForChild:
			return "已处理", ToneMuted
		case live == nil:
			return "已请求确认", ToneMuted
		case live.GetAttention():
			if parentRunning {
				return "主代理处理中", ToneWarning
			}
			return "等待回答", ToneWarning
		}
		return "已处理", ToneMuted
	case nodev1.WatchOutcome_WATCH_OUTCOME_STALLED:
		return "长时间无进展", ToneWarning
	}
	return "已更新", ToneMuted
}

// TurnStats sums each completed turn's file changes over all the timeline's
// items, subagents' included; a turn that changed no line has no entry. The
// key is the item's TurnEnd, as Row.End is.
func TurnStats(items []*nodev1.Item) map[*nodev1.TurnEnd]Stat {
	out := map[*nodev1.TurnEnd]Stat{}
	var turn string
	var sum Stat
	for i, it := range items {
		if i == 0 || it.GetTurn() != turn {
			turn, sum = it.GetTurn(), Stat{}
		}
		if t := it.GetTool(); t != nil {
			s := SumStats(ChangesOf(t))
			sum.Adds += s.Adds
			sum.Dels += s.Dels
		} else if e := it.GetTurnEnd(); e != nil && sum.Adds+sum.Dels > 0 {
			out[e] = sum
		}
	}
	return out
}

// CompactCount is a token count as "950" or "1.2k".
func CompactCount(n int64) string {
	if n < 1000 {
		return strconv.FormatInt(n, 10)
	}
	k := float64(n) / 1000
	if n%500 == 250 {
		// An exact tie, which JS's toFixed rounds up and Go to even.
		k = float64(n+50) / 1000
	}
	return strings.TrimSuffix(strconv.FormatFloat(k, 'f', 1, 64), ".0") + "k"
}

// Output is a file a session produced, and when it was last touched.
type Output struct {
	Path string
	Time time.Time
}

// SessionOutputs are the files a session's edits added or changed and did not
// delete later, most recently touched first (web/src/lib/sessionOutputs.ts).
func SessionOutputs(items []*nodev1.Item) []Output {
	var touched []Output
	for _, it := range items {
		t := it.GetTool()
		if t == nil || t.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED {
			continue
		}
		for _, c := range t.GetFileChanges().GetChanges() {
			// Deleting and adding again moves the path to the end, so the list
			// stays in order of last touch.
			touched = slices.DeleteFunc(touched, func(o Output) bool { return o.Path == c.GetPath() })
			if c.GetKind() != nodev1.FileChangeKind_FILE_CHANGE_KIND_DELETE {
				touched = append(touched, Output{c.GetPath(), it.GetCreateTime().AsTime()})
			}
		}
	}
	slices.Reverse(touched)
	return touched
}
