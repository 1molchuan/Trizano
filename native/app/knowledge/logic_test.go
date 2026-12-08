package knowledge

import (
	"maps"
	"slices"
	"testing"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The cases of web/src/components/panes/knowledge/logic.test.ts, one each.

func note(id, body string) *nodev1.Note {
	return &nodev1.Note{Name: "workspaces/w1/notes/" + id, Body: body}
}

func todo(id, text string, done bool, plan string, deps ...string) *nodev1.ProjectTodo {
	return &nodev1.ProjectTodo{Name: "workspaces/w1/todos/" + id, Text: text, Done: done, Plan: plan, DependsOn: deps}
}

func plan(id, title, path string, progress *nodev1.PlanProgress) *nodev1.Plan {
	return &nodev1.Plan{Name: "workspaces/w1/plans/" + id, Title: title, Path: path, Progress: progress}
}

func mem(agent, path string, scope nodev1.AgentMemoryScope) *nodev1.AgentMemoryFile {
	return &nodev1.AgentMemoryFile{Agent: agent, Path: path, Scope: scope, Kind: nodev1.AgentMemoryKind_AGENT_MEMORY_KIND_INSTRUCTIONS, Exists: true}
}

func names[T interface{ GetName() string }](xs []T) []string {
	var out []string
	for _, x := range xs {
		out = append(out, x.GetName())
	}
	return out
}

func TestNoteTitlePreviewAndPlanHeading(t *testing.T) {
	if got := NoteTitle("\n# Windows 锁文件方案\n正文第一行\n正文第二行"); got != "Windows 锁文件方案" {
		t.Errorf("title %q", got)
	}
	if got := NotePreview("\n# Windows 锁文件方案\n正文第一行\n\n正文第二行"); got != "正文第一行 正文第二行" {
		t.Errorf("preview %q", got)
	}
	if got := StripLeadingPlanTitle("# 计划标题\n\n简介\n## Steps\n- [ ] 第一步"); got != "简介\n## Steps\n- [ ] 第一步" {
		t.Errorf("stripped %q", got)
	}
	if got := StripLeadingPlanTitle("无一级标题\n## Steps"); got != "无一级标题\n## Steps" {
		t.Errorf("kept %q", got)
	}
}

func TestSortTodosSinksDoneKeepingOrder(t *testing.T) {
	t1, t2, t3, t4 := todo("1", "未完成 A", false, ""), todo("2", "已完成 1", true, ""), todo("3", "未完成 B", false, ""), todo("4", "已完成 2", true, "")
	if got := names(SortTodos([]*nodev1.ProjectTodo{t1, t2, t3, t4})); !slices.Equal(got, names([]*nodev1.ProjectTodo{t1, t3, t2, t4})) {
		t.Errorf("sorted %q", got)
	}
}

func TestTodoLockedWhilePrerequisitesUnfinished(t *testing.T) {
	const p1 = "workspaces/w1/plans/p1"
	a, b := todo("a", "前置 A", false, p1), todo("b", "前置 B", true, p1)
	c := todo("c", "下游 C", false, p1, a.Name, b.Name)
	d := todo("d", "已完成的下游 D", true, p1, a.Name)
	all := []*nodev1.ProjectTodo{a, b, c, d}
	if !IsTodoLocked(c, all) || !slices.Equal(names(TodoBlockers(c, all)), []string{a.Name}) {
		t.Errorf("c: blockers %q", names(TodoBlockers(c, all)))
	}
	aDone := todo("a", "前置 A", true, p1)
	if IsTodoLocked(c, []*nodev1.ProjectTodo{aDone, b, c, d}) {
		t.Error("c locked once A is done")
	}
	if IsTodoLocked(d, all) {
		t.Error("a done todo locked")
	}
}

func TestSearchCountsAndJumpsToFirstTabWithHits(t *testing.T) {
	notes := []*nodev1.Note{note("n1", "锁文件方案"), note("n2", "普通笔记")}
	todos := []*nodev1.ProjectTodo{todo("t1", "验证锁文件逻辑", false, ""), todo("t2", "修样式", false, "")}
	plans := []*nodev1.Plan{plan("p1", "M4 知识面板", "/repo/.trizano/plans/p1.md", nil)}
	memory := []*nodev1.AgentMemoryFile{
		mem("claude", "/repo/CLAUDE.md", nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_PROJECT),
		mem("codex", "/home/u/.codex/AGENTS.md", nodev1.AgentMemoryScope_AGENT_MEMORY_SCOPE_GLOBAL),
	}
	res := Filter("锁文件", notes, todos, plans, memory)
	if want := (map[Tab]int{Notes: 1, Todos: 1, Plans: 0, Memory: 0}); !maps.Equal(res.Counts, want) || res.Total != 2 {
		t.Errorf("counts %v total %d", res.Counts, res.Total)
	}
	if ResolveSearchTab(Plans, res.Counts, "锁文件") != Notes || ResolveSearchTab(Todos, res.Counts, "锁文件") != Todos || ResolveSearchTab(Plans, res.Counts, "") != Plans {
		t.Error("search tab")
	}
	only := Filter("claude", notes, todos, plans, memory)
	if want := (map[Tab]int{Notes: 0, Todos: 0, Plans: 0, Memory: 1}); !maps.Equal(only.Counts, want) {
		t.Errorf("memory counts %v", only.Counts)
	}
	if ResolveSearchTab(Notes, only.Counts, "claude") != Memory {
		t.Error("memory tab")
	}
}

func TestVisiblePinsDropDeletedAndRepeated(t *testing.T) {
	n1 := note("n1", "# 笔记一\n内容")
	p1 := plan("p1", "计划一", "/repo/.trizano/plans/p1.md", &nodev1.PlanProgress{Done: 2, Total: 4})
	got := ResolveVisiblePins([]string{n1.Name, "workspaces/w1/notes/deleted", p1.Name, n1.Name, "workspaces/w1/plans/gone"}, []*nodev1.Note{n1}, []*nodev1.Plan{p1})
	want := []VisiblePin{{Name: n1.Name, Kind: Notes, Title: "笔记一"}, {Name: p1.Name, Kind: Plans, Title: "计划一", Progress: p1.Progress}}
	if !slices.Equal(got, want) {
		t.Errorf("pins %+v", got)
	}
}

func TestMemoryPathsAndWorktreeBranches(t *testing.T) {
	for path, in := range map[string]bool{"/repo/CLAUDE.md": true, "/repo/.claude/rules/ui.md": true, "/home/u/.claude/CLAUDE.md": false, "/repo-other/CLAUDE.md": false} {
		if IsMemoryFileInWorkspace(path, "/repo") != in {
			t.Errorf("%s in /repo: %v", path, !in)
		}
	}
	if got := DisplayMemoryPath("/repo/.claude/rules/ui.md", "/repo"); got != "./.claude/rules/ui.md" {
		t.Errorf("inside %q", got)
	}
	if got := DisplayMemoryPath("/home/u/.claude/CLAUDE.md", "/repo"); got != "/home/u/.claude/CLAUDE.md" {
		t.Errorf("outside %q", got)
	}
	if got := WorktreeBranch("plan", "M4 Knowledge Panel!", "ab12"); got != "plan/m4-knowledge-panel-ab12" {
		t.Errorf("plan branch %q", got)
	}
	if got := WorktreeBranch("todo", "修复中文待办", "cd34"); got != "todo/task-cd34" {
		t.Errorf("todo branch %q", got)
	}
}
