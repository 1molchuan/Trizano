package vim

import "strings"

// MessageCode names why a command did not run.
type MessageCode string

const (
	UnknownCommand      MessageCode = "UnknownCommand"
	UnsupportedCount    MessageCode = "UnsupportedCount"
	UnsupportedArgument MessageCode = "UnsupportedArgument"
	NoPreviousCharFind  MessageCode = "NoPreviousCharFind"
	NoPreviousSearch    MessageCode = "NoPreviousSearch"
	NoUndo              MessageCode = "NoUndo"
	NoRedo              MessageCode = "NoRedo"
	NoRegister          MessageCode = "NoRegister"
	NoMatch             MessageCode = "NoMatch"
	NotFound            MessageCode = "NotFound"
	NotEditorCommand    MessageCode = "NotEditorCommand"
)

// Message is what the mode indicator tells of a command that did not run;
// the zero value is no message.
type Message struct {
	Code MessageCode
	Args []string
}

// Text is the message in the words the user reads.
func (m Message) Text() string {
	arg := strings.Join(m.Args, "")
	switch m.Code {
	case UnknownCommand:
		return "不支持的命令：" + arg
	case UnsupportedCount:
		return "这个命令不能带数字：" + arg
	case UnsupportedArgument:
		return "不能用这个字符：" + arg
	case NoPreviousCharFind:
		return "还没有用 f / t 查找过"
	case NoPreviousSearch:
		return "还没有搜索过"
	case NoUndo:
		return "没有可撤销的操作"
	case NoRedo:
		return "没有可重做的操作"
	case NoRegister:
		return "剪贴板里没有可粘贴的文字"
	case NoMatch:
		return "没有匹配的位置"
	case NotFound:
		return "没有找到：" + arg
	case NotEditorCommand:
		return "不是编辑器命令：" + arg
	}
	return ""
}

// CommandError is a command that was rejected or failed, with its message.
type CommandError struct{ Message }

func (e *CommandError) Error() string { return string(e.Code) + ": " + e.Text() }

func commandError(code MessageCode, args ...string) *CommandError {
	return &CommandError{Message{Code: code, Args: args}}
}
