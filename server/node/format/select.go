// Ported from github.com/Licoy/huncrow internal/format/resolve.go (v0.6.0,
// commit 9d6b5c0), licensed AGPL-3.0; modified for Trizano 2026-12-09.

// Package format runs the command-line formatters of a node and chooses the
// one that formats a file. Running them (run.go) is left out of the browser's
// build, which has no processes: the fake nodes of the native client's tests
// choose formatters with the rest.
package format

import (
	"maps"
	"path"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Table is the node's formatters: the presets, a formatter of the settings
// replacing the preset of its name.
func Table(settings map[string]*nodev1.FormatterSettings) map[string]*nodev1.FormatterSettings {
	table := presets()
	maps.Copy(table, settings)
	return table
}

// Title is what to call a formatter: its tool's name for a preset, else its
// name.
func Title(name string) string {
	if t, ok := titles[name]; ok {
		return t
	}
	return name
}

// NotFound is the error of a formatter whose program is not installed.
func NotFound(name, program string) error {
	what := program
	if name != program {
		what += "（格式化器 " + name + " 要用它）"
	}
	return connect.Errorf(connect.CodeFailedPrecondition, "这台机器上没有找到 %s", what)
}

// Resolution is the formatters that can format a file, and which one does.
type Resolution struct {
	// Key is the format_default key that matched the file, "" when none
	// did; Configured is its value.
	Key, Configured string
	// Candidates are the enabled formatters of the file by name: those the
	// settings' default names, and those that list its name, extension or
	// language.
	Candidates []string
	// Chosen is the formatter to use, "" when none is: see Err.
	Chosen string
	// Err is why Chosen is empty: NOT_FOUND when no formatter applies to
	// the file or formatting is off for it, FAILED_PRECONDITION when one
	// does but cannot be chosen.
	Err error
}

// Keys are where a file's format_default entry is looked up, in order: its
// name, its lowercase extension, its language id; those that are not empty.
func Keys(file, lang string) []string {
	base, ext := path.Base(file), strings.ToLower(path.Ext(file))
	return slices.DeleteFunc([]string{base, ext, lang}, func(k string) bool { return k == "" })
}

// DefaultKey is the key that makes a formatter the default of files like
// file: its extension, else its name.
func DefaultKey(file string) string {
	if ext := path.Ext(file); ext != "" {
		return strings.ToLower(ext)
	}
	return path.Base(file)
}

// Resolve chooses the formatter of file, a slash-separated path with language
// lang ("" when unknown). With no format_default entry among those Keys gives
// the only candidate is chosen; of several, the only one installed.
func Resolve(table map[string]*nodev1.FormatterSettings, defaults map[string]string, file, lang string, installed func(name string) bool) Resolution {
	var r Resolution
	for _, key := range Keys(file, lang) {
		if v, ok := defaults[key]; ok {
			r.Key, r.Configured = key, v
			break
		}
	}
	base, ext := path.Base(file), strings.ToLower(path.Ext(file))
	for _, name := range slices.Sorted(maps.Keys(table)) {
		f := table[name]
		if !f.Disabled && (name == r.Configured || lists(f, base, ext, lang)) {
			r.Candidates = append(r.Candidates, name)
		}
	}
	switch {
	case r.Key != "":
		r.chooseConfigured(table, file)
	case len(r.Candidates) == 1:
		r.Chosen = r.Candidates[0]
	case len(r.Candidates) == 0:
		r.Err = connect.Errorf(connect.CodeNotFound, "没有适用于 %s 的格式化器", file)
	default:
		if have := slices.DeleteFunc(slices.Clone(r.Candidates), func(n string) bool { return !installed(n) }); len(have) == 1 {
			r.Chosen = have[0]
			break
		}
		r.Err = connect.Errorf(connect.CodeFailedPrecondition, "%s 有多个格式化器可用（%s），请选一个并设为这类文件的默认", file, strings.Join(r.Candidates, "、"))
	}
	return r
}

func (r *Resolution) chooseConfigured(table map[string]*nodev1.FormatterSettings, file string) {
	f, known := table[r.Configured]
	switch {
	case r.Configured == "off":
		r.Err = connect.Errorf(connect.CodeNotFound, "节点设置里关闭了 %s 的格式化（format_default 的 %q）", file, r.Key)
	case r.Configured == "lsp":
		r.Err = connect.Errorf(connect.CodeFailedPrecondition, "节点设置里指定 %s 用语言服务器格式化（format_default 的 %q），但这个文件的语言服务器没在运行或不支持格式化", file, r.Key)
	case !known:
		r.Err = connect.Errorf(connect.CodeFailedPrecondition, "节点设置里 format_default 的 %q 指定了不存在的格式化器 %q", r.Key, r.Configured)
	case f.Disabled:
		r.Err = connect.Errorf(connect.CodeFailedPrecondition, "节点设置里 format_default 的 %q 指定的格式化器 %q 已停用", r.Key, r.Configured)
	default:
		r.Chosen = r.Configured
	}
}

// lists reports whether f lists the file by its name or extension (ext is
// lowercase, with the dot) or its language.
func lists(f *nodev1.FormatterSettings, base, ext, lang string) bool {
	if lang != "" && slices.Contains(f.Languages, lang) {
		return true
	}
	return slices.ContainsFunc(f.FileTypes, func(t string) bool {
		if strings.HasPrefix(t, ".") {
			return strings.ToLower(t) == ext
		}
		return t == base
	})
}

// ValidateSettings checks the formatters and defaults of the node's settings
// as a client sent them.
func ValidateSettings(ns *nodev1.NodeSettings) error {
	for name, f := range ns.Formatters {
		switch {
		case strings.TrimSpace(name) == "" || name == "off" || name == "lsp":
			return connect.Errorf(connect.CodeInvalidArgument, "格式化器的名字不能是空的，也不能叫 off 或 lsp：%q", name)
		case !f.Disabled && (len(f.Command) == 0 || strings.TrimSpace(f.Command[0]) == ""):
			return connect.Errorf(connect.CodeInvalidArgument, "格式化器 %q 要给出命令", name)
		case f.Input != "" && f.Input != "stdin" && f.Input != "file":
			return connect.Errorf(connect.CodeInvalidArgument, "格式化器 %q 的输入方式只能是 stdin 或 file：%q", name, f.Input)
		}
		for _, e := range f.Env {
			if strings.IndexByte(e, '=') <= 0 {
				return connect.Errorf(connect.CodeInvalidArgument, "格式化器 %q 的环境变量 %q 格式无效，必须为 KEY=VALUE", name, e)
			}
		}
	}
	for key, name := range ns.FormatDefault {
		if strings.TrimSpace(key) == "" || strings.TrimSpace(name) == "" {
			return connect.Errorf(connect.CodeInvalidArgument, "默认格式化器的键和值都不能是空的")
		}
	}
	return nil
}
