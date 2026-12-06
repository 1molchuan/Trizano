package claude

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Claude Code keeps its to-do list with TaskCreate and TaskUpdate, which change
// one task at a time, and stores the list as one JSON file per task under
// <config dir>/tasks/<session id>; a deleted task loses its file. After each
// change the conn reads the list back and shows it whole as the turn's todo
// item, so the list is complete after a --resume too.

func isTaskListTool(name string) bool { return name == "TaskCreate" || name == "TaskUpdate" }

// claudeDir is the state directory of the CLI started with env added to ours.
func claudeDir(env []string) (string, error) {
	all := append(os.Environ(), env...)
	for _, kv := range slices.Backward(all) {
		if dir, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok {
			return dir, nil
		}
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".claude"), err
}

// taskTodos reads the task list kept in dir, in the order the tasks were made.
func taskTodos(dir string) (*nodev1.TodoList, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	type task struct{ ID, Subject, Status string }
	tasks := make([]task, 0, len(paths))
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var t task
		if err := json.Unmarshal(b, &t); err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		tasks = append(tasks, t)
	}
	// Ids count up from 1.
	slices.SortFunc(tasks, func(a, b task) int { return cmp.Or(cmp.Compare(len(a.ID), len(b.ID)), strings.Compare(a.ID, b.ID)) })
	list := &nodev1.TodoList{}
	for _, t := range tasks {
		list.Todos = append(list.Todos, &nodev1.Todo{Text: t.Subject, State: todoState(t.Status)})
	}
	return list, nil
}

// showTaskList shows the session's task list after the call toolID changed it.
func (c *conn) showTaskList(toolID string) {
	list, err := taskTodos(filepath.Join(c.claudeDir, "tasks", c.sessionID))
	if err != nil {
		c.emitItem(notice(nodev1.NoticeLevel_NOTICE_LEVEL_WARNING, "读取 Claude 的待办失败："+err.Error()))
		return
	}
	if c.todoItem == "" {
		c.todoItem = "todos-" + toolID
	}
	c.emitItem(&nodev1.Item{Id: c.todoItem, Body: &nodev1.Item_Todos{Todos: list}})
}
