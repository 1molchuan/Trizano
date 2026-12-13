package worklog

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"google.golang.org/protobuf/types/known/durationpb"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// EntryLabel is a single work entry or group header: a lighter-gray verb, a
// darker-gray target (empty for none).
type EntryLabel struct {
	Verb   string
	Target string
}

// Digest is a group's summary line, its failed tools and its changed lines.
type Digest struct {
	Summary EntryLabel
	Failed  int
	Adds    int
	Dels    int
}

// Category is how a tool call reads in a line of its own.
type Category string

const (
	CategoryShell  Category = "shell"
	CategoryEdit   Category = "edit"
	CategoryRead   Category = "read"
	CategorySearch Category = "search"
	CategoryFetch  Category = "fetch"
	CategoryTask   Category = "task"
	CategoryOther  Category = "other"
)

func CategoryOf(call *nodev1.ToolCall) Category {
	switch call.GetKind() {
	case nodev1.ToolKind_TOOL_KIND_SHELL:
		return CategoryShell
	case nodev1.ToolKind_TOOL_KIND_EDIT:
		return CategoryEdit
	case nodev1.ToolKind_TOOL_KIND_READ:
		return CategoryRead
	case nodev1.ToolKind_TOOL_KIND_SEARCH:
		return CategorySearch
	case nodev1.ToolKind_TOOL_KIND_FETCH:
		return CategoryFetch
	case nodev1.ToolKind_TOOL_KIND_TASK:
		return CategoryTask
	}
	return CategoryOther
}

func bucketOf(call *nodev1.ToolCall) Bucket {
	switch call.GetKind() {
	case nodev1.ToolKind_TOOL_KIND_SHELL:
		return BucketShell
	case nodev1.ToolKind_TOOL_KIND_READ, nodev1.ToolKind_TOOL_KIND_SEARCH:
		return BucketExplore
	case nodev1.ToolKind_TOOL_KIND_EDIT:
		return BucketEdit
	case nodev1.ToolKind_TOOL_KIND_FETCH:
		return BucketFetch
	case nodev1.ToolKind_TOOL_KIND_SKILL:
		return BucketSkill
	}
	return BucketOther
}

func inferBucket(entries []*nodev1.Item) Bucket {
	if tools := toolsOf(entries); len(tools) > 0 {
		return bucketOf(tools[0])
	}
	if !slices.ContainsFunc(entries, func(it *nodev1.Item) bool { return it.GetReasoning() == nil }) {
		return BucketReasoning
	}
	return BucketMisc
}

// Summarize is the digest of a group of entries, as the group's bucket and
// liveness follow from them.
func Summarize(entries []*nodev1.Item) Digest {
	live := slices.ContainsFunc(entries, func(it *nodev1.Item) bool {
		return it.GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
	})
	return summarize(entries, inferBucket(entries), live)
}

func summarize(entries []*nodev1.Item, bucket Bucket, live bool) Digest {
	tools := toolsOf(entries)
	d := Digest{Failed: len(filter(tools, func(t *nodev1.ToolCall) bool { return t.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_FAILED }))}
	for _, t := range tools {
		s := SumStats(ChangesOf(t))
		d.Adds += s.Adds
		d.Dels += s.Dels
	}
	tense := func(running, done string) string {
		if live {
			return running
		}
		return done
	}

	switch bucket {
	case BucketReasoning:
		switch {
		case len(entries) == 1:
			d.Summary = EntryLabelOf(entries[0], nil)
		case live:
			d.Summary = EntryLabel{Verb: "正在思考"}
		default:
			total, timed := 0.0, false
			for _, it := range entries {
				if r := it.GetReasoning(); r.GetDuration() != nil {
					total += Seconds(r.GetDuration())
					timed = true
				}
			}
			d.Summary = EntryLabel{Verb: "已思考"}
			if timed {
				d.Summary.Target = FormatDuration(total)
			}
		}
	case BucketExplore:
		reads := filter(tools, func(t *nodev1.ToolCall) bool { return t.GetKind() == nodev1.ToolKind_TOOL_KIND_READ })
		searches := len(filter(tools, func(t *nodev1.ToolCall) bool { return t.GetKind() == nodev1.ToolKind_TOOL_KIND_SEARCH }))
		var parts []string
		switch readPaths := distinctPaths(reads); {
		case len(readPaths) == 1:
			parts = append(parts, basename(readPaths[0]))
		case len(readPaths) > 1:
			parts = append(parts, fmt.Sprintf("%d 个文件", len(readPaths)))
		case len(reads) > 0:
			parts = append(parts, fmt.Sprintf("%d 个文件", len(reads)))
		}
		if searches > 0 {
			parts = append(parts, fmt.Sprintf("%d 次搜索", searches))
		}
		d.Summary = EntryLabel{Verb: tense("正在探索", "探索了"), Target: strings.Join(parts, "、")}
	case BucketShell:
		target := fmt.Sprintf("%d 条命令", len(tools))
		if len(tools) == 1 {
			target = shellTitle(tools[0])
		}
		d.Summary = EntryLabel{Verb: tense("正在运行", "运行了"), Target: target}
	case BucketEdit:
		paths := distinctPaths(tools)
		target := ""
		switch len(paths) {
		case 1:
			target = basename(paths[0])
		case 0:
			target = fmt.Sprintf("%d 个文件", len(tools))
		default:
			target = fmt.Sprintf("%d 个文件", len(paths))
		}
		d.Summary = EntryLabel{Verb: tense("正在修改", "修改了"), Target: target}
	case BucketFetch:
		target := fmt.Sprintf("%d 次", len(tools))
		if len(tools) == 1 {
			target = tools[0].GetTitle()
		}
		d.Summary = EntryLabel{Verb: tense("正在访问", "访问了"), Target: target}
	case BucketSkill:
		target := fmt.Sprintf("%d 个技能", len(tools))
		if len(tools) == 1 {
			target = firstNonEmpty(tools[0].GetTitle(), tools[0].GetName())
		}
		d.Summary = EntryLabel{Verb: tense("正在使用", "使用了"), Target: target}
	case BucketOther:
		target := fmt.Sprintf("%d 个工具", len(tools))
		if len(tools) == 1 {
			target = firstNonEmpty(tools[0].GetTitle(), tools[0].GetName())
		}
		d.Summary = EntryLabel{Verb: tense("正在使用", "使用了"), Target: target}
	case BucketMisc:
		if len(entries) == 1 {
			d.Summary = EntryLabelOf(entries[0], nil)
		} else {
			d.Summary = EntryLabel{Verb: "处理了", Target: fmt.Sprintf("%d 项操作", len(entries))}
		}
	}
	return d
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func shellTitle(call *nodev1.ToolCall) string {
	return firstNonEmpty(call.GetTitle(), call.GetShell().GetCommand())
}

func distinctPaths(calls []*nodev1.ToolCall) []string {
	var out []string
	for _, c := range calls {
		for _, p := range pathsOf(c) {
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func toolsOf(entries []*nodev1.Item) []*nodev1.ToolCall {
	var out []*nodev1.ToolCall
	for _, it := range entries {
		if t := it.GetTool(); t != nil {
			out = append(out, t)
		}
	}
	return out
}

// ChangesOf is the file changes a tool call made.
func ChangesOf(call *nodev1.ToolCall) []*nodev1.FileChange {
	return call.GetFileChanges().GetChanges()
}

func pathsOf(call *nodev1.ToolCall) []string {
	changes := ChangesOf(call)
	if len(changes) == 0 {
		return []string{call.GetTitle()}
	}
	paths := make([]string, len(changes))
	for i, c := range changes {
		paths[i] = c.GetPath()
	}
	return paths
}

// Stat is lines added and removed.
type Stat struct{ Adds, Dels int }

var hunkHeader = regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+\d+(?:,(\d+))? @@`)

// DiffStat counts the lines added and removed. "+++ " and "--- " are file
// headers only outside a hunk; inside one, as many old and new lines as its @@
// header counts, they are a line that began with "++" or "--".
func DiffStat(unifiedDiff string) Stat {
	var st Stat
	// Old and new lines the current hunk still has; infinite under a bare "@@" with no ranges.
	oldLeft, newLeft := 0.0, 0.0
	for _, line := range strings.Split(unifiedDiff, "\n") {
		if m := hunkHeader.FindStringSubmatch(line); m != nil {
			oldLeft, newLeft = hunkCount(m[1]), hunkCount(m[2])
			continue
		}
		if strings.HasPrefix(line, "@@") {
			oldLeft, newLeft = math.Inf(1), math.Inf(1)
			continue
		}
		inHunk := oldLeft > 0 || newLeft > 0
		switch {
		case strings.HasPrefix(line, "diff ") || (!inHunk && (strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"))):
			oldLeft, newLeft = 0, 0
		case strings.HasPrefix(line, "+"):
			st.Adds++
			newLeft--
		case strings.HasPrefix(line, "-"):
			st.Dels++
			oldLeft--
		case strings.HasPrefix(line, " "):
			oldLeft--
			newLeft--
		}
	}
	return st
}

// hunkCount is the line count of a hunk header's range; a range with no count
// is one line.
func hunkCount(s string) float64 {
	if s == "" {
		return 1
	}
	n, _ := strconv.Atoi(s)
	return float64(n)
}

// ChangeStat is the lines a file change added and removed.
func ChangeStat(c *nodev1.FileChange) Stat {
	// Older nodes do not populate additions/deletions; fall back to counting the inline diff at this proto boundary.
	if c.GetAdditions() > 0 || c.GetDeletions() > 0 || c.GetUnifiedDiff() == "" {
		return Stat{int(c.GetAdditions()), int(c.GetDeletions())}
	}
	return DiffStat(c.GetUnifiedDiff())
}

func SumStats(changes []*nodev1.FileChange) Stat {
	var sum Stat
	for _, c := range changes {
		s := ChangeStat(c)
		sum.Adds += s.Adds
		sum.Dels += s.Dels
	}
	return sum
}

// toolVerbs are the verbs of each category while running and when done.
var toolVerbs = map[Category][2]string{
	CategoryShell:  {"正在运行", "运行了"},
	CategoryRead:   {"正在读取", "读取了"},
	CategoryEdit:   {"正在修改", "修改了"},
	CategorySearch: {"正在搜索", "搜索了"},
	CategoryFetch:  {"正在访问", "访问了"},
	CategoryTask:   {"子智能体：", "子智能体完成："},
	CategoryOther:  {"正在使用", "使用了"},
}

// EntryLabelOf is the line of one work entry. tool is the call a prompt gated,
// when the timeline still holds it, else nil.
func EntryLabelOf(it *nodev1.Item, tool *nodev1.ToolCall) EntryLabel {
	switch b := it.GetBody().(type) {
	case *nodev1.Item_Tool:
		return toolLabel(b.Tool)
	case *nodev1.Item_Reasoning:
		if b.Reasoning.GetStreaming() {
			return EntryLabel{Verb: "正在思考"}
		}
		if d := b.Reasoning.GetDuration(); d != nil {
			return EntryLabel{Verb: "已思考", Target: FormatDuration(Seconds(d))}
		}
		return EntryLabel{Verb: "已思考"}
	case *nodev1.Item_Notice:
		return EntryLabel{Verb: b.Notice.GetText()}
	case *nodev1.Item_Todos:
		list := b.Todos.GetTodos()
		done := len(filter(list, func(t *nodev1.Todo) bool { return t.GetState() == nodev1.TodoState_TODO_STATE_COMPLETED }))
		return EntryLabel{Verb: fmt.Sprintf("更新了本轮步骤（%d/%d）", done, len(list))}
	case *nodev1.Item_Prompt:
		p := b.Prompt
		if p.GetKind() != nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
			return EntryLabel{Verb: answerVerb(p)}
		}
		if tool != nil {
			return EntryLabel{Verb: answerVerb(p), Target: tool.GetName()}
		}
		return EntryLabel{Verb: answerVerb(p), Target: p.GetTitle()}
	}
	return EntryLabel{}
}

func toolLabel(call *nodev1.ToolCall) EntryLabel {
	running := call.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
	if call.GetKind() == nodev1.ToolKind_TOOL_KIND_SKILL {
		return EntryLabel{Verb: tenseOf(running, "正在使用", "使用了"), Target: firstNonEmpty(call.GetTitle(), call.GetName())}
	}
	category := CategoryOf(call)
	verbs := toolVerbs[category]
	verb := verbs[1]
	if running {
		verb = verbs[0]
	}
	switch category {
	case CategoryShell:
		return EntryLabel{Verb: verb, Target: shellTitle(call)}
	case CategoryRead, CategoryEdit:
		paths := pathsOf(call)
		if len(paths) > 1 {
			return EntryLabel{Verb: verb, Target: fmt.Sprintf("%d 个文件", len(paths))}
		}
		return EntryLabel{Verb: verb, Target: basename(paths[0])}
	case CategoryOther:
		return EntryLabel{Verb: verb, Target: firstNonEmpty(call.GetTitle(), call.GetName())}
	}
	return EntryLabel{Verb: verb, Target: call.GetTitle()}
}

func tenseOf(running bool, now, done string) string {
	if running {
		return now
	}
	return done
}

// basename is the last non-empty segment of a path in either separator.
func basename(path string) string {
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) == 0 {
		return path
	}
	return parts[len(parts)-1]
}

// Characters JS's \s and trim() take for white space, which Go's \s does not.
const space = `[\s\p{Z}\x{FEFF}]`

var (
	headingMark = regexp.MustCompile(`^#+` + space + `*`)
	listMark    = regexp.MustCompile(`^[-*>]` + space + `+`)
	boldStars   = regexp.MustCompile(`\*\*(.*?)\*\*`)
	boldUnder   = regexp.MustCompile(`__(.*?)__`)
	codeTicks   = regexp.MustCompile("`([^`]+)`")
)

// trimSpace is JS's trim(): white space and the byte order mark.
func trimSpace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || r == 0xFEFF })
}

// ThoughtPreview is the first non-empty line of a reasoning trace, stripped
// of simple markdown markers, for a single-line row preview; "" for none.
func ThoughtPreview(text string) string {
	for _, raw := range strings.Split(text, "\n") {
		line := trimSpace(raw)
		line = headingMark.ReplaceAllString(line, "")
		line = listMark.ReplaceAllString(line, "")
		line = boldStars.ReplaceAllString(line, "$1")
		line = boldUnder.ReplaceAllString(line, "$1")
		line = codeTicks.ReplaceAllString(line, "$1")
		if line = trimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

// answerVerb is how an answered prompt was resolved, e.g. "已允许", "已回答问题", "已取消".
func answerVerb(p *nodev1.Prompt) string {
	if p.GetState() == nodev1.PromptState_PROMPT_STATE_CANCELED {
		return "已取消"
	}
	chosen := chosenOption(p)
	denied := chosen.GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY
	switch p.GetKind() {
	case nodev1.PromptKind_PROMPT_KIND_QUESTION:
		if denied {
			return "未回答问题"
		}
		return "已回答问题"
	case nodev1.PromptKind_PROMPT_KIND_PLAN:
		if denied {
			return "计划已退回"
		}
		return "已批准计划"
	}
	switch chosen.GetKind() {
	case nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE:
		return "已允许"
	case nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS:
		return "已始终允许"
	case nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY:
		return "已拒绝"
	}
	if chosen != nil {
		return "已选择「" + chosen.GetLabel() + "」"
	}
	return "已选择「" + p.GetAnswerOption() + "」"
}

func chosenOption(p *nodev1.Prompt) *nodev1.PromptOption {
	for _, o := range p.GetOptions() {
		if o.GetId() == p.GetAnswerOption() {
			return o
		}
	}
	return nil
}

// Refused says the prompt was declined, sent back or never answered.
func Refused(p *nodev1.Prompt) bool {
	return p.GetState() == nodev1.PromptState_PROMPT_STATE_CANCELED ||
		chosenOption(p).GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY
}

// Seconds is a duration in seconds.
func Seconds(d *durationpb.Duration) float64 {
	return float64(d.GetSeconds()) + float64(d.GetNanos())/1e9
}

// FormatDuration is like FormatElapsed, but a blink counts as 1 秒, not 0.
func FormatDuration(totalSeconds float64) string {
	return FormatElapsed(max(1, totalSeconds))
}

// SubagentActivity is the line a subagent card's header shows.
type SubagentActivity struct {
	Kind string // "thinking", "tool", "summary" or "text"
	Text string
	Live bool
}

// LiveSubagentActivity picks the single most informative live or latest
// activity line for a subagent card header: active thinking > running tool >
// task/detail progress > latest child step. text gives an item's streamed
// field (state.Item.Text), which the items' values do not hold current; call is
// the spawning call and task its Task, either may be nil. The result is nil
// when there is nothing to say.
func LiveSubagentActivity(children []*nodev1.Item, call *nodev1.ToolCall, task *nodev1.Task, text func(*nodev1.Item) string) *SubagentActivity {
	toolLine := func(it *nodev1.Item, live bool) *SubagentActivity {
		l := EntryLabelOf(it, nil)
		if l.Target != "" {
			return &SubagentActivity{"tool", l.Verb + " " + l.Target, live}
		}
		return &SubagentActivity{"tool", l.Verb, live}
	}
	for i := len(children) - 1; i >= 0; i-- {
		it := children[i]
		if it.GetReasoning().GetStreaming() {
			if preview := ThoughtPreview(text(it)); preview != "" {
				return &SubagentActivity{"thinking", "思考中：" + preview, true}
			}
			return &SubagentActivity{"thinking", "思考中…", true}
		}
		if it.GetTool().GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING {
			return toolLine(it, true)
		}
	}
	sub := call.GetSubagent()
	isRunning := call.GetStatus() == nodev1.ToolStatus_TOOL_STATUS_RUNNING
	if task != nil {
		isRunning = task.GetState() == nodev1.TaskState_TASK_STATE_RUNNING
	}
	progress := firstNonEmpty(sub.GetProgress(), task.GetSummary())
	if isRunning {
		progress = firstNonEmpty(task.GetSummary(), sub.GetProgress())
	}
	if progress = trimSpace(progress); progress != "" {
		return &SubagentActivity{"summary", firstNonEmpty(ThoughtPreview(progress), progress), isRunning}
	}
	for i := len(children) - 1; i >= 0; i-- {
		it := children[i]
		switch {
		case it.GetTool() != nil:
			return toolLine(it, false)
		case it.GetReasoning() != nil:
			if preview := ThoughtPreview(text(it)); preview != "" {
				return &SubagentActivity{"thinking", "思考：" + preview, false}
			}
		case it.GetText() != nil:
			if preview := ThoughtPreview(text(it)); preview != "" {
				return &SubagentActivity{"text", preview, it.GetText().GetStreaming()}
			}
		}
	}
	if preview := ThoughtPreview(call.GetOutput()); preview != "" {
		return &SubagentActivity{"text", preview, false}
	}
	return nil
}

// ActiveTodos is the todo list of the turn in progress and its label.
type ActiveTodos struct {
	Todos []*nodev1.Todo
	Label string
}

// ActiveTodosOf is the latest non-empty root-level todo list after the last
// real user message (watch-callback turns remain under the same user section,
// matching the timeline's turn sections), or nil.
func ActiveTodosOf(items []*nodev1.Item) *ActiveTodos {
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if it.GetParentToolId() != "" {
			continue
		}
		if u := it.GetUser(); u != nil && len(u.GetWatchCallbacks()) == 0 {
			return nil
		}
		if t := it.GetTodos(); t != nil {
			todos := t.GetTodos()
			if len(todos) == 0 {
				return nil
			}
			done := len(filter(todos, func(t *nodev1.Todo) bool { return t.GetState() == nodev1.TodoState_TODO_STATE_COMPLETED }))
			label := fmt.Sprintf("本轮步骤 %d/%d", done, len(todos))
			if done == len(todos) {
				label = fmt.Sprintf("已完成 %d/%d", done, len(todos))
			}
			return &ActiveTodos{todos, label}
		}
	}
	return nil
}
