package knowledge

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The pure logic of the knowledge pane (web/src/components/panes/knowledge/
// logic.ts and the prompts of sessionLaunch.ts).

// Tab is a view of the knowledge pane.
type Tab string

const (
	Notes  Tab = "notes"
	Todos  Tab = "todos"
	Plans  Tab = "plans"
	Memory Tab = "memory"
)

// Tabs are the pane's views in their order.
var Tabs = []Tab{Notes, Todos, Plans, Memory}

var (
	headingPrefix = regexp.MustCompile(`^#{1,6}[ \t]+`)
	planHeading   = regexp.MustCompile(`^#[ \t]+\S`)
	notSlug       = regexp.MustCompile(`[^a-z0-9]+`)
	drive         = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
)

// NoteTitle is a note's first line that is not blank, without the #s of a
// heading.
func NoteTitle(body string) string {
	for raw := range strings.SplitSeq(body, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if stripped := strings.TrimSpace(headingPrefix.ReplaceAllString(line, "")); stripped != "" {
			return stripped
		}
		return line
	}
	return "未命名笔记"
}

// NotePreview is what a note says below its title, its lines joined.
func NotePreview(body string) string {
	var rest []string
	title := false
	for raw := range strings.SplitSeq(body, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case !title:
			title = line != ""
		case line != "":
			rest = append(rest, line)
		}
	}
	return strings.Join(rest, " ")
}

// StripLeadingPlanTitle takes a plan's "# " heading off its Markdown, which
// the detail's bar already shows, with the blank lines after it.
func StripLeadingPlanTitle(text string) string {
	lines := strings.Split(text, "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	if i < len(lines) && planHeading.MatchString(strings.TrimLeft(lines[i], " \t\r\n")) {
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		lines = slices.Delete(lines, i, j)
	}
	return strings.Join(lines, "\n")
}

// SortTodos puts the done todos last, each part in its order.
func SortTodos(todos []*nodev1.ProjectTodo) []*nodev1.ProjectTodo {
	var active, done []*nodev1.ProjectTodo
	for _, t := range todos {
		if t.GetDone() {
			done = append(done, t)
		} else {
			active = append(active, t)
		}
	}
	return append(active, done...)
}

// TodoBlockers are the todos todo depends on that are not done.
func TodoBlockers(todo *nodev1.ProjectTodo, all []*nodev1.ProjectTodo) []*nodev1.ProjectTodo {
	if todo.GetDone() {
		return nil
	}
	var out []*nodev1.ProjectTodo
	for _, dep := range todo.GetDependsOn() {
		if i := slices.IndexFunc(all, func(t *nodev1.ProjectTodo) bool { return t.GetName() == dep }); i >= 0 && !all[i].GetDone() {
			out = append(out, all[i])
		}
	}
	return out
}

// IsTodoLocked reports whether todo waits on others.
func IsTodoLocked(todo *nodev1.ProjectTodo, all []*nodev1.ProjectTodo) bool {
	return len(TodoBlockers(todo, all)) > 0
}

// Found is what a search of the knowledge found, and how much in each view.
type Found struct {
	Notes  []*nodev1.Note
	Todos  []*nodev1.ProjectTodo
	Plans  []*nodev1.Plan
	Memory []*nodev1.AgentMemoryFile
	Counts map[Tab]int
	Total  int
}

// Filter keeps what holds query, whatever its case: all of it for a query
// that is blank.
func Filter(query string, notes []*nodev1.Note, todos []*nodev1.ProjectTodo, plans []*nodev1.Plan, memory []*nodev1.AgentMemoryFile) Found {
	q := strings.ToLower(strings.TrimSpace(query))
	has := func(texts ...string) bool {
		return slices.ContainsFunc(texts, func(t string) bool { return strings.Contains(strings.ToLower(t), q) })
	}
	f := Found{
		Notes:  keep(notes, func(n *nodev1.Note) bool { return has(n.GetBody()) }),
		Todos:  keep(todos, func(t *nodev1.ProjectTodo) bool { return has(t.GetText()) }),
		Plans:  keep(plans, func(p *nodev1.Plan) bool { return has(p.GetTitle(), p.GetPath()) }),
		Memory: keep(memory, func(m *nodev1.AgentMemoryFile) bool { return has(m.GetPath(), m.GetAgent()) }),
	}
	f.Counts = map[Tab]int{Notes: len(f.Notes), Todos: len(f.Todos), Plans: len(f.Plans), Memory: len(f.Memory)}
	f.Total = len(f.Notes) + len(f.Todos) + len(f.Plans) + len(f.Memory)
	return f
}

func keep[T any](xs []T, ok func(T) bool) []T {
	var out []T
	for _, x := range xs {
		if ok(x) {
			out = append(out, x)
		}
	}
	return out
}

// ResolveSearchTab is the first view with hits while a query finds nothing
// in the one shown.
func ResolveSearchTab(current Tab, counts map[Tab]int, query string) Tab {
	if strings.TrimSpace(query) == "" || counts[current] > 0 {
		return current
	}
	if i := slices.IndexFunc(Tabs, func(t Tab) bool { return counts[t] > 0 }); i >= 0 {
		return Tabs[i]
	}
	return current
}

// VisiblePin is a note or a plan pinned to a session that still exists.
type VisiblePin struct {
	Name     string
	Kind     Tab
	Title    string
	Progress *nodev1.PlanProgress
}

// ResolveVisiblePins are a session's pins that name notes or plans the
// workspace still has, each once.
func ResolveVisiblePins(pins []string, notes []*nodev1.Note, plans []*nodev1.Plan) []VisiblePin {
	var out []VisiblePin
	for i, name := range pins {
		if slices.Contains(pins[:i], name) {
			continue
		}
		if j := slices.IndexFunc(notes, func(n *nodev1.Note) bool { return n.GetName() == name }); j >= 0 {
			out = append(out, VisiblePin{Name: name, Kind: Notes, Title: NoteTitle(notes[j].GetBody())})
		} else if j := slices.IndexFunc(plans, func(p *nodev1.Plan) bool { return p.GetName() == name }); j >= 0 {
			out = append(out, VisiblePin{Name: name, Kind: Plans, Title: plans[j].GetTitle(), Progress: plans[j].GetProgress()})
		}
	}
	return out
}

// slashPath is a path as the node writes paths: a Windows drive's with
// forward slashes and the letter in capitals.
func slashPath(p string) string {
	if !drive.MatchString(p) {
		return p
	}
	return strings.ToUpper(p[:1]) + strings.ReplaceAll(p[1:], `\`, "/")
}

// IsMemoryFileInWorkspace reports whether a file lies in the workspace's
// directory.
func IsMemoryFileInWorkspace(file, workspace string) bool {
	f, w := slashPath(file), slashPath(workspace)
	if !strings.HasSuffix(w, "/") {
		w += "/"
	}
	return f == slashPath(workspace) || strings.HasPrefix(f, w)
}

// DisplayMemoryPath is a file's path as "./…" inside the workspace.
func DisplayMemoryPath(file, workspace string) string {
	f, w := slashPath(file), strings.TrimRight(slashPath(workspace), "/")
	if rest, ok := strings.CutPrefix(f, w+"/"); ok {
		return "./" + rest
	}
	return f
}

// WorktreeBranch names the branch of a worktree for a session started from
// a todo or a plan: prefix/the title's ASCII words-suffix, suffix four
// random characters when "".
func WorktreeBranch(prefix, title, suffix string) string {
	slug := strings.Trim(notSlug.ReplaceAllString(strings.ToLower(title), "-"), "-")
	slug = strings.TrimRight(slug[:min(len(slug), 28)], "-")
	if slug == "" {
		slug = "task"
	}
	if suffix == "" {
		// Four base-36 digits, as the web's Math.random().toString(36).slice(2, 6).
		suffix = strconv.FormatUint(rand.Uint64N(35*36*36*36)+36*36*36, 36)
	}
	return fmt.Sprintf("%s/%s-%s", prefix, slug, suffix)
}

// ImplementPrompt asks an agent to carry a plan out.
func ImplementPrompt(p *nodev1.Plan) string {
	return fmt.Sprintf("请按照计划文件 `%s`（%s）进行实施。每完成一步，请在文件的 `## Steps` 小节中勾选对应的复选框。", p.GetPath(), p.GetTitle())
}

// ImprovePrompt asks an agent to improve a plan.
func ImprovePrompt(p *nodev1.Plan) string {
	return fmt.Sprintf("请审阅并完善计划文件 `%s`（%s），补充缺失的步骤或边界情况，并直接更新该计划文件。", p.GetPath(), p.GetTitle())
}
