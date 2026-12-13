package worklog

import (
	"slices"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// TurnChanges reads one session's timeline, newest report first. Only a
// root item selects the turn: a background tool can finish in a later turn.
func TurnChanges(items []*nodev1.Item) []*nodev1.FileChange {
	var turn string
	for _, it := range slices.Backward(items) {
		if it.GetParentToolId() == "" && it.GetTurn() != "" {
			turn = it.GetTurn()
			break
		}
	}
	if turn == "" {
		return nil
	}
	var changes []*nodev1.FileChange
	seen := make(map[string]bool)
	for _, it := range slices.Backward(items) {
		if it.GetTurn() != turn || seen[it.GetId()] {
			continue
		}
		seen[it.GetId()] = true
		if tool := it.GetTool(); tool.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_COMPLETED {
			changes = append(changes, ChangesOf(tool)...)
		}
	}
	return changes
}
