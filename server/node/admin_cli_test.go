package node

import (
	"strings"
	"testing"
)

// TestAdminCLIFlowWithFakeClaude approves a pending tool call with the owner
// CLI alone, and the session goes on.
func TestAdminCLIFlowWithFakeClaude(t *testing.T) {
	fakeClaude(t)
	layout := serveDaemon(t)
	name := startSession(t, layout, "please run it")

	var item string
	eventually(t, "the prompt in admin prompts", func() bool {
		for line := range strings.Lines(admin(t, layout, "prompts")) {
			if f := strings.Fields(line); len(f) > 1 && f[0] == name {
				item = f[1]
			}
		}
		return item != ""
	})
	admin(t, layout, "answer", name, item)
	eventually(t, "the turn to end", func() bool {
		return strings.Contains(admin(t, layout, "show", name), "[轮次结束]")
	})
}
