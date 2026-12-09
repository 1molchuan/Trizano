package keys

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The commands of MyGo's editor that the IDE's menus and its command palette
// offer: what it has for editing, selecting, folding and going about a file,
// whose keys already work while an editor has the focus. Each one runs by its
// name (editor.CommandNamed), and shows the key MyGo's own table binds it to.

// editorCommand is one of them: where it is in the menus, and the editor's
// command it runs. Sub is the submenu it is in, "" for the menu itself, and
// part its group in it.
type editorCommand struct {
	cmd      editor.Command
	menu     IdeMenu
	group    int
	sub      string
	part     int
	title    string
	keywords []string
}

// editorCommands are the commands in the order the menus list them. A group
// is the commands of a menu or a submenu between two separators.
var editorCommands = []editorCommand{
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

	{editor.MoveToBracket, "go", 2, "", 0, "转到配对括号", []string{"bracket", "括号", "匹配"}},
}

// editorKeysOf are the keys of MyGo's table for a command, as IdeCommand.Keys
// has them: the first of its bindings, a chord as its two keys with a space.
// A key the window's shortcuts take first, or the editor's own save and quote,
// is no key of the command, and it has none.
func editorKeysOf(cmd editor.Command) string {
	for _, b := range editor.DefaultBindings() {
		if b.Command != cmd {
			continue
		}
		first := keysOf(b.Mods, b.Key)
		if b.ThenKey == 0 {
			if windowTakes(first) {
				continue
			}
			return first
		}
		return first + " " + keysOf(b.ThenMods, b.ThenKey)
	}
	return ""
}

// editorOwn are the keys the editor takes for the app's own commands before
// its own table: save, and quoting the selection into the chat (view.own).
var editorOwn = []string{"mod+s", "mod+l"}

// windowTakes says the window's shortcuts, or the editor's own, take the keys
// from MyGo's editor while it has the focus. The keys the window leaves to the
// editor (editorKeys) are the editor's.
func windowTakes(keys string) bool {
	if slices.Contains(editorOwn, keys) {
		return true
	}
	return !slices.Contains(editorKeys, keys) && slices.ContainsFunc(Bindings, func(b Binding) bool { return b.Keys == keys && b.When != InTerminal })
}

// keysOf writes MyGo's modifiers and key as keys are written here: mod is
// MyGo's Cmd; Control is ctrl, which in a browser on a Mac MyGo calls Super.
func keysOf(mods ui.Modifiers, key ui.Key) string {
	var out []string
	switch {
	case mods&ui.Cmd != 0:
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

// editorKeyNames are the names of the keys that are not a letter or a digit, those
// MyGo's table binds.
var editorKeyNames = map[ui.Key]string{
	ui.KeyLeft: "arrowleft", ui.KeyRight: "arrowright", ui.KeyUp: "arrowup", ui.KeyDown: "arrowdown",
	ui.KeyHome: "home", ui.KeyEnd: "end", ui.KeyPageUp: "pageup", ui.KeyPageDown: "pagedown",
	ui.KeyEnter: "enter", ui.KeyEscape: "escape", ui.KeyTab: "tab", ui.KeySpace: "space",
	ui.KeyBackspace: "backspace", ui.KeyDelete: "delete", ui.KeyInsert: "insert",
	ui.KeyF2: "f2", ui.KeyF3: "f3", ui.KeyF5: "f5", ui.KeyF8: "f8", ui.KeyF12: "f12",
	ui.KeyBracketLeft: "[", ui.KeyBracketRight: "]", ui.KeyBackslash: "\\", ui.KeySlash: "/", ui.KeySemicolon: ";",
}

func keyName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('a' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	}
	return editorKeyNames[key]
}

// editorIdeCommands are the commands, as the menus and the palette have
// them, each running its editor command through run.
func editorIdeCommands(noEditor bool, run func(name string)) []IdeCommand {
	out := make([]IdeCommand, len(editorCommands))
	for i, c := range editorCommands {
		name := c.cmd.String()
		words := c.keywords
		if c.sub != "" {
			words = append([]string{c.sub}, words...)
		}
		out[i] = IdeCommand{ID: "editor." + name, Menu: c.menu, Group: c.group, Sub: c.sub, Part: c.part, Title: c.title, Keys: editorKeysOf(c.cmd),
			Keywords: words, Disabled: noEditor, Run: func() { run(name) }}
	}
	return out
}
