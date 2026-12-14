package session

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// maxToolOutputBytes caps stored and broadcast tool output at 256 KiB:
	// production state.db measurements across 38,650 tool items show p99 <= 40 KiB
	// and all non-Codex items <= 69 KiB, while unbounded Codex commands reach 512 KiB+.
	maxToolOutputBytes = 256 << 10
	// toolOutputHeadBytes preserves the leading 32 KiB (command header and early
	// context) while leaving the rest for the tail where errors and summaries appear.
	toolOutputHeadBytes = 32 << 10
	// toolOutputTailBytes is the trailing window kept alongside the head.
	toolOutputTailBytes = maxToolOutputBytes - toolOutputHeadBytes

	// briefToolOutputBytes is the threshold above which a terminal tool's output
	// moves to item_details: half of real tool outputs are <= 2 KiB, so keeping
	// them inline avoids round-trips for the common case.
	briefToolOutputBytes = 2 << 10
	// briefToolOutputHeadBytes and briefToolOutputTailBytes keep 1 KiB from each
	// end of an abbreviated output: headers are at the start and errors at the end.
	briefToolOutputHeadBytes = 1 << 10
	briefToolOutputTailBytes = 1 << 10
	// briefFileDiffBytes is the threshold above which a FileChange.unified_diff
	// moves to item_details: hunks keep only 3 context lines, so diffs past
	// 16 KiB are mostly newly created large files.
	briefFileDiffBytes = 16 << 10
)

var diffHunkRe = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

const openCodeResultName = "opencode_tool_result"

var openCodeResultHeader = regexp.MustCompile(`^\[Tool result for [\w.:-]+\]:`)
var openCodeLineNumber = regexp.MustCompile(`^([0-9]+):`)

// Some OpenCode providers echo tool results as assistant text, sometimes
// interrupted by thoughts mid-line. Only fold a continuation if the next
// numbered source line follows the previous result in the same turn.
func openCodeResult(it *nodev1.Item, previous []*nodev1.Item) bool {
	t := it.GetText()
	if t == nil || t.Plan || it.ParentToolId != "" || t.Text == "" {
		return false
	}
	if !openCodeResultHeader.MatchString(strings.TrimSpace(t.Text)) && !continuesOpenCodeRead(it, previous) {
		return false
	}
	status := nodev1.ToolStatus_TOOL_STATUS_COMPLETED
	if t.Streaming {
		status = nodev1.ToolStatus_TOOL_STATUS_RUNNING
	}
	it.Body = &nodev1.Item_Tool{Tool: &nodev1.ToolCall{
		Kind: nodev1.ToolKind_TOOL_KIND_OTHER, Name: openCodeResultName,
		Title: "OpenCode 工具输出", Output: t.Text, Status: status,
	}}
	return true
}

func continuesOpenCodeRead(it *nodev1.Item, previous []*nodev1.Item) bool {
	for i := len(previous) - 1; i >= 0; i-- {
		prev := previous[i]
		if prev.Turn != it.Turn {
			return false
		}
		if prev.GetReasoning() != nil {
			continue
		}
		tool := prev.GetTool()
		if tool.GetName() != openCodeResultName {
			return false
		}
		output := tool.Output
		if tool.OutputTail != "" {
			output = tool.OutputTail
		}
		_, next, _ := strings.Cut(it.GetText().Text, "\n")
		before := openCodeLineNumber.FindStringSubmatch(output[strings.LastIndexByte(output, '\n')+1:])
		after := openCodeLineNumber.FindStringSubmatch(next)
		if before == nil || after == nil {
			return false
		}
		line, err := strconv.Atoi(before[1])
		return err == nil && strconv.Itoa(line+1) == after[1]
	}
	return false
}

// diffStat counts added and removed lines in a unified diff, matching web's
// workLog.ts diffStat: "+++ " and "--- " are file headers only outside a hunk.
func diffStat(unifiedDiff string) (adds, dels int32) {
	var oldLeft, newLeft int
	var bareHunk bool
	for line := range strings.SplitSeq(unifiedDiff, "\n") {
		if m := diffHunkRe.FindStringSubmatch(line); m != nil {
			bareHunk = false
			oldLeft, newLeft = 1, 1
			if m[1] != "" {
				oldLeft, _ = strconv.Atoi(m[1])
			}
			if m[2] != "" {
				newLeft, _ = strconv.Atoi(m[2])
			}
			continue
		}
		if strings.HasPrefix(line, "@@") {
			bareHunk = true
			continue
		}
		inHunk := bareHunk || oldLeft > 0 || newLeft > 0
		if strings.HasPrefix(line, "diff ") || (!inHunk && (strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"))) {
			bareHunk, oldLeft, newLeft = false, 0, 0
		} else if strings.HasPrefix(line, "+") {
			adds++
			if !bareHunk {
				newLeft--
			}
		} else if strings.HasPrefix(line, "-") {
			dels++
			if !bareHunk {
				oldLeft--
			}
		} else if strings.HasPrefix(line, " ") {
			if !bareHunk {
				oldLeft--
				newLeft--
			}
		}
	}
	return adds, dels
}

// fillDiffStats populates Additions and Deletions on every FileChange whose
// unified_diff is inline.
func fillDiffStats(it *nodev1.Item) {
	for _, c := range it.GetTool().GetFileChanges().GetChanges() {
		if c.UnifiedDiff != "" {
			c.Additions, c.Deletions = diffStat(c.UnifiedDiff)
		}
	}
}

// IsBriefItem reports whether it holds an abbreviated tool item whose full form
// lives in item_details.
func IsBriefItem(it *nodev1.Item) bool {
	t := it.GetTool()
	if t == nil {
		return false
	}
	if t.OutputTotalBytes > 0 {
		return true
	}
	for _, c := range t.GetFileChanges().GetChanges() {
		if c.DiffBytes > 0 {
			return true
		}
	}
	return false
}

// abbreviateItem returns a brief clone of full when it is a terminal tool item
// whose output or diffs exceed the brief thresholds; otherwise it returns full
// unchanged and false.
func abbreviateItem(full *nodev1.Item) (*nodev1.Item, bool) {
	t := full.GetTool()
	if t == nil || t.Status == nodev1.ToolStatus_TOOL_STATUS_RUNNING {
		return full, false
	}
	// Task tools hold a subagent's final reply shown inline in the UI (~0.1 MiB total).
	trimOutput := t.Kind != nodev1.ToolKind_TOOL_KIND_TASK && t.OutputTotalBytes == 0 && len(t.Output) > briefToolOutputBytes
	trimDiff := false
	for _, c := range t.GetFileChanges().GetChanges() {
		if c.DiffBytes == 0 && len(c.UnifiedDiff) > briefFileDiffBytes {
			trimDiff = true
			break
		}
	}
	if !trimOutput && !trimDiff {
		return full, false
	}
	brief := proto.Clone(full).(*nodev1.Item)
	bt := brief.GetTool()
	if trimOutput {
		bt.OutputTotalBytes = int64(len(bt.Output))
		// Clone slices so brief items do not pin the full output's backing array in memory.
		bt.OutputTail = strings.Clone(cutUTF8Suffix(bt.Output, briefToolOutputTailBytes))
		bt.Output = strings.Clone(cutUTF8Prefix(bt.Output, briefToolOutputHeadBytes))
	}
	if trimDiff {
		for _, c := range bt.GetFileChanges().GetChanges() {
			if c.DiffBytes == 0 && len(c.UnifiedDiff) > briefFileDiffBytes {
				c.DiffBytes = int64(len(c.UnifiedDiff))
				c.UnifiedDiff = ""
			}
		}
	}
	return brief, true
}

func containsLower(s, qLower string) bool {
	return s != "" && strings.Contains(strings.ToLower(s), qLower)
}

// itemMatchesQuery matches an item against a trimmed, lowercased substring
// query, mirroring web's TimelineSearchBar searchableText plus shell.command.
func itemMatchesQuery(it *nodev1.Item, qLower string) bool {
	switch b := it.Body.(type) {
	case *nodev1.Item_User:
		return containsLower(b.User.Text, qLower)
	case *nodev1.Item_Text:
		return containsLower(b.Text.Text, qLower)
	case *nodev1.Item_Reasoning:
		return containsLower(b.Reasoning.Text, qLower)
	case *nodev1.Item_Tool:
		t := b.Tool
		if containsLower(t.Title, qLower) || containsLower(t.Name, qLower) || containsLower(t.Output, qLower) {
			return true
		}
		if sh := t.GetShell(); sh != nil && containsLower(sh.Command, qLower) {
			return true
		}
		if sub := t.GetSubagent(); sub != nil {
			return containsLower(sub.SubagentType, qLower) || containsLower(sub.Prompt, qLower) || containsLower(sub.Progress, qLower)
		}
		return false
	case *nodev1.Item_Notice:
		return containsLower(b.Notice.Text, qLower)
	case *nodev1.Item_Prompt:
		return containsLower(b.Prompt.Title, qLower) || containsLower(b.Prompt.Body, qLower)
	case *nodev1.Item_Discussion:
		return containsLower(b.Discussion.ParticipantName, qLower) || containsLower(b.Discussion.Stance, qLower) || containsLower(b.Discussion.Text, qLower)
	default:
		return false
	}
}

func formatCappedToolOutput(head string, omitted int, tail string) string {
	return fmt.Sprintf("%s\n…（已省略 %d 字节）…\n%s", head, omitted, tail)
}

func capToolOutput(s string) string {
	if len(s) <= maxToolOutputBytes {
		return s
	}
	head := cutUTF8Prefix(s, toolOutputHeadBytes)
	tail := cutUTF8Suffix(s, toolOutputTailBytes)
	return formatCappedToolOutput(head, len(s)-len(head)-len(tail), tail)
}

// capToolItem bounds what a tool item carries: output past the cap is cut to
// its head and tail, diff line stats are computed, and the input goes once the
// item holds the diff or the command, which is all a client shows of such a call.
func capToolItem(it *nodev1.Item) {
	t := it.GetTool()
	if t == nil {
		return
	}
	if len(t.Output) > maxToolOutputBytes {
		t.Output = capToolOutput(t.Output)
	}
	fillDiffStats(it)
	if (t.Kind == nodev1.ToolKind_TOOL_KIND_EDIT && len(t.GetFileChanges().GetChanges()) > 0) ||
		strings.TrimSpace(t.GetShell().GetCommand()) != "" {
		t.Input = nil
	}
}

// cappedToolStream tracks a tool item whose streamed output exceeded
// maxToolOutputBytes, keeping only the head and a rolling tail in memory.
type cappedToolStream struct {
	head  string
	tail  []byte
	total int
}

// newCappedToolStream starts from all the output so far, already over the cap.
func newCappedToolStream(output string) *cappedToolStream {
	c := &cappedToolStream{head: cutUTF8Prefix(output, toolOutputHeadBytes)}
	c.write(output)
	return c
}

func (c *cappedToolStream) write(s string) {
	c.total += len(s)
	c.tail = append(c.tail, s...)
	// Trimming only past twice the window keeps appends amortized O(1).
	if len(c.tail) > 2*toolOutputTailBytes {
		c.tail = append(c.tail[:0], cutUTF8Suffix(string(c.tail), toolOutputTailBytes)...)
	}
}

func (c *cappedToolStream) format() string {
	tail := cutUTF8Suffix(string(c.tail), toolOutputTailBytes)
	return formatCappedToolOutput(c.head, c.total-len(c.head)-len(tail), tail)
}
