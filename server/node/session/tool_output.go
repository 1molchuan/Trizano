package session

import (
	"fmt"
	"strings"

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
)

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
// its head and tail, and the input goes once the item holds the diff or the
// command, which is all a client shows of such a call.
func capToolItem(it *nodev1.Item) {
	t := it.GetTool()
	if t == nil {
		return
	}
	if len(t.Output) > maxToolOutputBytes {
		t.Output = capToolOutput(t.Output)
	}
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
