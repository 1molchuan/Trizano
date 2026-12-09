package keys

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The commands of MyGo's editor in the table of actions (table.go): those the
// IDE's menus and its command palette offer, for editing, selecting, folding
// and going about a file, and those whose keys the IDE's own commands show
// or the window's shortcuts take. Each runs by its name
// (editor.CommandNamed); its default keys are those MyGo's own table binds
// it to, which work while an editor has the focus. Adding one is a row here.

// editorCommand is one of them: where it is in the menus, and the editor's
// command it runs. Group 0 is in no menu as itself (an IDE command of its own
// shows its keys, or none does); the settings list it under its menu. Sub is
// the submenu it is in, "" for the menu itself, and part its group in it.
type editorCommand struct {
	cmd      editor.Command
	menu     IdeMenu
	group    int
	sub      string
	part     int
	title    string
	keywords []string
}

// editorCommands are the commands in the order the settings list them, and
// those of the menus in the order the menus do. A group is the commands of a
// menu or a submenu between two separators.
var editorCommands = []editorCommand{
	{editor.Undo, "edit", 0, "", 0, "撤销", nil},
	{editor.Redo, "edit", 0, "", 0, "重做", nil},
	{editor.Find, "edit", 0, "", 0, "查找", nil},
	{editor.FindReplace, "edit", 0, "", 0, "替换", nil},
	{editor.RevertHunk, "edit", 0, "", 0, "还原此处改动", nil},
	{editor.ShowHover, "edit", 0, "", 0, "显示悬停", nil},
	{editor.SelectAll, "selection", 0, "", 0, "全选", nil},
	{editor.SelectNext, "selection", 0, "", 0, "选择下一个相同词", nil},
	{editor.AddCursorBelow, "selection", 0, "", 0, "向下添加光标", nil},

	{editor.FindNext, "edit", 2, "", 0, "查找下一个", []string{"find next"}},
	{editor.FindPrevious, "edit", 2, "", 0, "查找上一个", []string{"find previous"}},
	{editor.ShowCompletions, "edit", 4, "", 0, "触发补全", []string{"completion", "suggest", "提示"}},
	{editor.ToggleComment, "edit", 4, "", 0, "切换行注释", []string{"comment", "注释"}},
	{editor.ToggleBlockComment, "edit", 4, "", 0, "切换块注释", []string{"block comment", "注释"}},
	{editor.Indent, "edit", 4, "", 0, "增加缩进", []string{"indent", "缩进"}},
	{editor.Outdent, "edit", 4, "", 0, "减少缩进", []string{"outdent", "缩进"}},

	{editor.MoveLinesUp, "edit", 5, "行操作", 1, "向上移动行", []string{"move line", "移动"}},
	{editor.MoveLinesDown, "edit", 5, "行操作", 1, "向下移动行", []string{"move line", "移动"}},
	{editor.DuplicateLinesUp, "edit", 5, "行操作", 1, "向上复制行", []string{"copy line", "duplicate", "复制"}},
	{editor.DuplicateLinesDown, "edit", 5, "行操作", 1, "向下复制行", []string{"copy line", "duplicate", "复制"}},
	{editor.DuplicateSelection, "edit", 5, "行操作", 1, "重复所选内容", []string{"duplicate selection", "复制"}},
	{editor.DeleteLine, "edit", 5, "行操作", 2, "删除行", []string{"delete line"}},
	{editor.NewlineBelow, "edit", 5, "行操作", 2, "在下方插入行", []string{"insert line", "新行"}},
	{editor.NewlineAbove, "edit", 5, "行操作", 2, "在上方插入行", []string{"insert line", "新行"}},
	{editor.JoinLines, "edit", 5, "行操作", 3, "合并行", []string{"join lines"}},
	{editor.SortLines, "edit", 5, "行操作", 3, "排序行", []string{"sort lines", "升序"}},
	{editor.SortLinesCaseInsensitive, "edit", 5, "行操作", 3, "排序行（忽略大小写）", []string{"sort lines", "升序"}},
	{editor.ReverseLines, "edit", 5, "行操作", 3, "反转行", []string{"reverse lines", "倒序"}},
	{editor.UniqueLines, "edit", 5, "行操作", 3, "去除重复行", []string{"unique lines", "dedupe", "去重"}},
	{editor.TrimTrailingWhitespace, "edit", 5, "行操作", 3, "删除行尾空白", []string{"trim", "whitespace", "空格"}},

	{editor.Uppercase, "edit", 5, "转换", 1, "转为大写", []string{"uppercase", "大小写"}},
	{editor.Lowercase, "edit", 5, "转换", 1, "转为小写", []string{"lowercase", "大小写"}},
	{editor.TitleCase, "edit", 5, "转换", 1, "转为标题格式", []string{"title case", "大小写"}},
	{editor.SnakeCase, "edit", 5, "转换", 2, "转为 snake_case", []string{"snake case", "下划线"}},
	{editor.KebabCase, "edit", 5, "转换", 2, "转为 kebab-case", []string{"kebab case", "连字符"}},
	{editor.CamelCase, "edit", 5, "转换", 2, "转为 camelCase", []string{"camel case", "驼峰"}},
	{editor.PascalCase, "edit", 5, "转换", 2, "转为 PascalCase", []string{"pascal case", "驼峰"}},
	{editor.Transpose, "edit", 5, "转换", 3, "交换光标两侧的字符", []string{"transpose", "交换"}},

	{editor.SelectLine, "selection", 1, "", 0, "选择整行", []string{"select line"}},
	{editor.SelectAllMatches, "selection", 2, "", 0, "选择所有相同词", []string{"select all occurrences", "全部匹配"}},
	{editor.AddCursorAbove, "selection", 3, "", 0, "向上添加光标", []string{"add cursor", "多光标"}},
	{editor.SplitSelectionIntoLines, "selection", 3, "", 0, "将选区拆成每行一个光标", []string{"split selection", "多光标"}},
	{editor.SelectLarger, "selection", 4, "", 0, "扩大选区", []string{"expand selection"}},
	{editor.SelectSmaller, "selection", 4, "", 0, "缩小选区", []string{"shrink selection"}},
	{editor.UndoSelection, "selection", 4, "", 0, "撤销选区操作", []string{"undo selection"}},
	{editor.RedoSelection, "selection", 4, "", 0, "重做选区操作", []string{"redo selection"}},
	{editor.UseSelectionForFind, "selection", 5, "", 0, "用选中内容查找", []string{"use selection for find"}},
	{editor.FindInSelection, "selection", 5, "", 0, "在选区内查找", []string{"find in selection"}},

	{editor.Fold, "view", 5, "折叠", 1, "折叠", []string{"fold"}},
	{editor.Unfold, "view", 5, "折叠", 1, "展开", []string{"unfold"}},
	{editor.ToggleFold, "view", 5, "折叠", 1, "切换折叠", []string{"toggle fold"}},
	{editor.FoldRecursive, "view", 5, "折叠", 2, "递归折叠", []string{"fold recursively"}},
	{editor.UnfoldRecursive, "view", 5, "折叠", 2, "递归展开", []string{"unfold recursively"}},
	{editor.FoldSelection, "view", 5, "折叠", 2, "折叠所选区域", []string{"fold selection"}},
	{editor.FoldAll, "view", 5, "折叠", 3, "全部折叠", []string{"fold all"}},
	{editor.UnfoldAll, "view", 5, "折叠", 3, "全部展开", []string{"unfold all"}},

	{editor.GoToLine, "go", 0, "", 0, "转到行", nil},
	{editor.GoToDefinition, "go", 0, "", 0, "转到定义", nil},
	{editor.NextHunk, "go", 0, "", 0, "下一处改动", nil},
	{editor.PreviousHunk, "go", 0, "", 0, "上一处改动", nil},
	{editor.MoveWordLeft, "go", 0, "", 0, "光标移到上一个词", nil},
	{editor.MoveWordRight, "go", 0, "", 0, "光标移到下一个词", nil},
	{editor.MoveSubwordLeft, "go", 0, "", 0, "光标移到上一个词段", nil},
	{editor.MoveSubwordRight, "go", 0, "", 0, "光标移到下一个词段", nil},
	{editor.MoveToBracket, "go", 2, "", 0, "转到配对括号", []string{"bracket", "括号", "匹配"}},
}

// editorDefaultBindings are MyGo's table of keys: a var for the tests to
// take a Mac's.
var editorDefaultBindings = editor.DefaultBindings

// editorID is the id of the action of a command of MyGo's editor.
func editorID(cmd editor.Command) Command { return Command("editor." + cmd.String()) }

// menuLabel is the label of a menu, the group the settings list its
// commands in.
func menuLabel(m IdeMenu) string {
	for _, x := range IdeMenus {
		if x.ID == m {
			return x.Label
		}
	}
	panic("no menu " + m)
}

// editorDefaults are the keys MyGo's table binds each command to, as keys
// writes them, a chord as its two strokes with a space.
func editorDefaults() map[editor.Command][]string {
	out := map[editor.Command][]string{}
	for _, b := range editorDefaultBindings() {
		keys := keysOf(b.Mods, b.Key)
		if b.ThenKey != 0 {
			keys += " " + keysOf(b.ThenMods, b.ThenKey)
		}
		out[b.Command] = append(out[b.Command], keys)
	}
	return out
}

// binding is keys as a binding of MyGo's editor to cmd.
func binding(keys string, cmd editor.Command) editor.Binding {
	strokes := strings.Fields(keys)
	b := editor.Binding{Command: cmd}
	b.Mods, b.Key = combo(strokes[0])
	if len(strokes) > 1 {
		b.ThenMods, b.ThenKey = combo(strokes[1])
	}
	return b
}

// EditorBindings are the user's changes to the keys of MyGo's commands, as
// its editors take them (State.Bindings, DiffState.Bindings): a key given
// runs its command, a default key taken away nothing.
func (t *Table) EditorBindings() []editor.Binding {
	var given, taken []editor.Binding
	for _, a := range t.Actions {
		if a.Editor == editor.NoCommand || !t.Changed(a.ID) {
			continue
		}
		now := t.keys[a.ID]
		for _, k := range now {
			if !slices.ContainsFunc(a.Defaults, func(d string) bool { return canon(d) == canon(k.Keys) }) {
				given = append(given, binding(k.Keys, a.Editor))
			}
		}
		for _, d := range a.Defaults {
			if !slices.ContainsFunc(now, func(k *Key) bool { return canon(k.Keys) == canon(d) }) {
				taken = append(taken, binding(d, editor.NoCommand))
			}
		}
	}
	return append(given, taken...)
}

// WindowBindings are the keys of the window's shortcuts and the views' own
// that work in an editor, as bindings of MyGo's editor to nothing: a diff's
// editors, which take their keys before the view's OnKey, leave them to it.
func (t *Table) WindowBindings() []editor.Binding {
	var out []editor.Binding
	for _, k := range t.window {
		if k.works(inEditor) {
			out = append(out, binding(k.Keys, editor.NoCommand))
		}
	}
	return out
}

// keysOf writes MyGo's modifiers and key as keys are written here: mod is
// MyGo's Cmd; Control is ctrl, which in a browser on a Mac MyGo calls Super.
func keysOf(mods ui.Modifiers, key ui.Key) string {
	var out []string
	if mods&ui.Cmd != 0 {
		out = append(out, "mod")
	}
	if mods&ui.Ctrl != 0 && ui.Cmd != ui.Ctrl {
		out = append(out, "ctrl")
	}
	if mods&ui.Super != 0 && ui.Cmd != ui.Super {
		out = append(out, map[bool]string{true: "ctrl", false: "meta"}[macBrowser])
	}
	if mods&ui.Alt != 0 {
		out = append(out, "alt")
	}
	if mods&ui.Shift != 0 {
		out = append(out, "shift")
	}
	return strings.Join(append(out, keyName(key)), "+")
}

// editorIdeCommands are the commands of the menus, as the menus and the
// palette have them, each running its editor command through run.
func editorIdeCommands(noEditor bool, run func(name string)) []IdeCommand {
	var out []IdeCommand
	for _, c := range editorCommands {
		if c.group == 0 {
			continue
		}
		name := c.cmd.String()
		words := c.keywords
		if c.sub != "" {
			words = append([]string{c.sub}, words...)
		}
		out = append(out, IdeCommand{ID: "editor." + name, Menu: c.menu, Group: c.group, Sub: c.sub, Part: c.part, Title: c.title, Keys: KeysOf(editorID(c.cmd)),
			Keywords: words, Disabled: noEditor, Run: func() { run(name) }})
	}
	return out
}
