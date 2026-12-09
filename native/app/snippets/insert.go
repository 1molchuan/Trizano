package snippets

import "strings"

// Layout is where a snippet is put: the indentation of the line it goes in,
// and how the file indents.
type Layout struct {
	LineIndent string
	Tabs       bool
	TabSize    int
}

// Source is the snippet as editor.ParseSnippet reads it, for a place: the
// lines of its body after the first are indented as the line it goes in, and
// the variables are read from v, now. The text a variable stands for is put in
// as it is.
func (s Snippet) Source(v Vars, l Layout) string {
	return Expand(Reindent(s.Body, l.LineIndent, l.Tabs, l.TabSize), v)
}

// Example is what the user's snippets document shows while it is empty: all of
// it comment, so that saving it makes no snippet.
var Example = strings.Join([]string{
	`{`,
	`  // 这里放你自己的代码片段，格式和 VS Code 的片段文件相同，`,
	`  // 可以把 VS Code 里的片段原样粘贴进来。每个片段有一个名字，以及：`,
	`  //   prefix       输入这个前缀，补全里就有它（字符串，或字符串数组）`,
	`  //   body         要插入的内容（字符串，或每行一项的数组）`,
	`  //   description  补全菜单里显示的说明`,
	`  //   scope        适用的语言，逗号分隔，不写就是所有语言`,
	`  //                （语言名同 VS Code：typescript、shellscript、go……）`,
	`  // 正文里 $1、$2 是按 Tab 依次跳到的位置，${1:默认值} 带默认文字，`,
	`  // ${1|甲,乙|} 是选择项，$0 是最后停下的位置；还可以用变量，`,
	`  // 如 $TM_FILENAME、$CURRENT_YEAR、$CLIPBOARD、$TM_SELECTED_TEXT。`,
	`  //`,
	`  // "打印日志": {`,
	`  //   "scope": "javascript,typescript",`,
	`  //   "prefix": "log",`,
	`  //   "body": ["console.log('$1');", "$0"],`,
	`  //   "description": "输出到控制台"`,
	`  // }`,
	`}`,
	``,
}, "\n")
