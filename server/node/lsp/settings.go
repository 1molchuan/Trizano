package lsp

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// ValidateSettings checks the language servers of the node's settings as a
// client sent them.
func ValidateSettings(ns *nodev1.NodeSettings) error {
	if ns.MaxLanguageServers < 0 || ns.LanguageServerMemoryLimit < 0 {
		return connect.Errorf(connect.CodeInvalidArgument, "语言服务器的上限不能是负数")
	}
	known := table(runtime.GOOS)
	for name, s := range ns.LanguageServers {
		inTable := slices.ContainsFunc(known, func(spec ServerSpec) bool { return spec.Name == name })
		switch {
		case strings.TrimSpace(name) == "":
			return connect.Errorf(connect.CodeInvalidArgument, "语言服务器的名字不能为空")
		case s.Command == "" && len(s.Args) != 0:
			return connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %q 只给了参数，没给命令", name)
		case !inTable && s.Command == "":
			return connect.Errorf(connect.CodeInvalidArgument, "添加的语言服务器 %q 要给出命令", name)
		case !inTable && len(s.Languages) == 0 && len(s.FileTypes) == 0:
			return connect.Errorf(connect.CodeInvalidArgument, "添加的语言服务器 %q 要给出语言或文件类型", name)
		case s.InitializationOptions != "" && !json.Valid([]byte(s.InitializationOptions)):
			return connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %q 的初始化选项不是有效的 JSON", name)
		}
		if _, err := decodeConfiguration(json.RawMessage(s.Settings)); err != nil {
			return connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %q 的设置要是一个 JSON 对象：%v", name, err)
		}
		for _, e := range s.Env {
			if strings.IndexByte(e, '=') <= 0 {
				return connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %q 的环境变量 %q 格式无效，必须为 KEY=VALUE", name, e)
			}
		}
		for _, marker := range s.RootMarkers {
			if !filepath.IsLocal(marker) {
				return connect.Errorf(connect.CodeInvalidArgument, "语言服务器 %q 的根标记 %q 要是工作区里的文件名", name, marker)
			}
		}
	}
	return nil
}
