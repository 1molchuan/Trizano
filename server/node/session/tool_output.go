package session

import (
	"fmt"
	"strings"
	"unicode/utf8"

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

func capToolItem(it *nodev1.Item) {
	if t := it.GetTool(); t != nil && len(t.Output) > maxToolOutputBytes {
		t.Output = capToolOutput(t.Output)
	}
}

// cappedToolStream tracks a tool item whose streamed output exceeded
// maxToolOutputBytes, keeping only the head and a rolling tail in memory.
type cappedToolStream struct {
	head  string
	tail  []byte
	total int
}

func newCappedToolStream(parts ...string) *cappedToolStream {
	var headBuf strings.Builder
	for _, p := range parts {
		need := toolOutputHeadBytes + 1 - headBuf.Len()
		if need <= 0 {
			break
		}
		if len(p) <= need {
			headBuf.WriteString(p)
		} else {
			headBuf.WriteString(p[:need])
		}
	}
	c := &cappedToolStream{
		head: cutUTF8Prefix(headBuf.String(), toolOutputHeadBytes),
	}
	for _, p := range parts {
		c.write(p)
	}
	return c
}

func (c *cappedToolStream) write(s string) {
	c.total += len(s)
	if len(s) > toolOutputTailBytes {
		c.tail = append(c.tail[:0], cutUTF8Suffix(s, toolOutputTailBytes)...)
		return
	}
	c.tail = append(c.tail, s...)
	if cut := len(c.tail) - toolOutputTailBytes; cut > 0 {
		for cut < len(c.tail) && !utf8.RuneStart(c.tail[cut]) {
			cut++
		}
		copy(c.tail, c.tail[cut:])
		c.tail = c.tail[:len(c.tail)-cut]
	}
}

func (c *cappedToolStream) format() string {
	tail := string(c.tail)
	return formatCappedToolOutput(c.head, c.total-len(c.head)-len(tail), tail)
}
