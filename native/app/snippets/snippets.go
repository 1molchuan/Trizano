// Package snippets is the IDE's code snippets, in the format of VS Code's
// snippet files (*.code-snippets): each member of the file's object is a
// snippet with a "prefix" (a string or an array of them), a "body" (a string
// or an array of lines), a "description" and a "scope", the languages it is
// for, separated by commas, all of them when it has none.
//
// There are two levels. The user's are the one document this device keeps
// (settings.SnippetsPath, edited in the IDE's editor), and the workspace's are
// the *.code-snippets files of its .vscode folder, read from the node. A
// snippet of a workspace is offered before one of the user's with the same
// prefix.
//
// The parsing of the files and the variables of a body are huncrow's; what
// the editor does with them (the completions, the commands) is the editor's
// and the IDE's.
package snippets

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Ext is the extension of a snippet file.
const Ext = ".code-snippets"

// Dir is the folder of a workspace the snippet files are in, as VS Code's.
const Dir = ".vscode"

// Level is where a snippet comes from.
type Level uint8

const (
	// Workspace snippets are read from the workspace's .vscode folder.
	Workspace Level = iota
	// User snippets are the device's.
	User
)

// Snippet is one member of a snippet file.
type Snippet struct {
	Name        string
	Prefixes    []string
	Body        string
	Description string
	// Languages are the scope's, in VS Code's names, none for all.
	Languages []string
	Level     Level
	// File is the path of the file it is of.
	File string
}

// Problem is what is wrong with a file or, with a Name, with one snippet of
// it; the other snippets of the file still count.
type Problem struct {
	Name string
	Err  error
}

func (p Problem) Error() string {
	if p.Name == "" {
		return p.Err.Error()
	}
	return fmt.Sprintf("「%s」：%v", p.Name, p.Err)
}

// ParseFile reads the snippets of a file's text and what is wrong with it.
// A file that is no JSON object has no snippets; a member that is no snippet
// is a problem of its own and leaves the others.
func ParseFile(text, file string, level Level) ([]Snippet, []Problem) {
	props, err := parseObject([]byte(text))
	if err != nil {
		return nil, []Problem{{Err: fmt.Errorf("JSON 语法错误：%v", err)}}
	}
	var out []Snippet
	var problems []Problem
	for _, p := range props {
		sn, err := decode(p, level, file)
		if err != nil {
			problems = append(problems, Problem{p.name, err})
			continue
		}
		if err := parseSnippet(sn.Body).err; err != nil {
			problems = append(problems, Problem{p.name, fmt.Errorf("正文的片段语法有误，按原文插入（%v）", err)})
		}
		out = append(out, sn)
	}
	return out, problems
}

func decode(p property, level Level, file string) (Snippet, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(p.value, &fields); err != nil || fields == nil {
		return Snippet{}, errors.New("必须是一个对象")
	}
	prefixes, err := stringList(fields["prefix"])
	if err != nil || len(prefixes) == 0 {
		return Snippet{}, errors.New("prefix 必须是字符串，或非空的字符串数组")
	}
	body, err := stringList(fields["body"])
	if err != nil {
		return Snippet{}, fmt.Errorf("body %v", err)
	}
	description, err := optionalString(fields["description"])
	if err != nil {
		return Snippet{}, fmt.Errorf("description %v", err)
	}
	scope, err := optionalString(fields["scope"])
	if err != nil {
		return Snippet{}, fmt.Errorf("scope %v", err)
	}
	var languages []string
	for l := range strings.SplitSeq(scope, ",") {
		if l = strings.TrimSpace(l); l != "" {
			languages = append(languages, l)
		}
	}
	return Snippet{p.name, prefixes, strings.Join(body, "\n"), description, languages, level, file}, nil
}

var errStrings = errors.New("必须是字符串，或字符串数组")

// stringList is a string, or an array of them, as the file has it.
func stringList(raw json.RawMessage) ([]string, error) {
	if len(raw) > 0 && raw[0] == '"' {
		var one string
		if json.Unmarshal(raw, &one) != nil {
			return nil, errStrings
		}
		return []string{one}, nil
	}
	var many []string
	if json.Unmarshal(raw, &many) != nil || many == nil {
		return nil, errStrings
	}
	return many, nil
}

func optionalString(raw json.RawMessage) (string, error) {
	if raw == nil {
		return "", nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", errors.New("必须是字符串")
	}
	return s, nil
}

// Problems is what a file's text has wrong, for the bar over its editor: "" for
// nothing, else the first and how many more.
func Problems(text, file string) string {
	_, problems := ParseFile(text, file, Workspace)
	switch len(problems) {
	case 0:
		return ""
	case 1:
		return problems[0].Error()
	}
	return fmt.Sprintf("%v（共 %d 处）", problems[0], len(problems))
}

// WrapsSelection reports whether the snippet has the selection in its body,
// which wrapping the selection in it needs.
func (s Snippet) WrapsSelection() bool { return UsesSelection(s.Body) }

// Uses reports whether the snippet's body has the variable.
func (s Snippet) Uses(variable string) bool { return usesVariable(s.Body, variable) }
