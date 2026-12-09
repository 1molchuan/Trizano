package node

import (
	"context"
	"runtime"

	"connectrpc.com/connect/v2"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/node/files"
	"github.com/1molchuan/trizano/server/node/format"
	"github.com/1molchuan/trizano/server/node/lsp"
)

// The Connect handlers of FormatService. They only translate requests; the
// behavior lives in format.

type formatService struct{ n *Node }

// formatTarget is what a request is about: the workspace's directory, the file's
// path in it, and the node's formatters with the one that serves the file.
type formatTarget struct {
	dir, file string
	table     map[string]*nodev1.FormatterSettings
	res       format.Resolution
}

func (s formatService) target(workspace, path string) (formatTarget, error) {
	dir, err := s.n.workspaces.Path(workspace)
	if err != nil {
		return formatTarget{}, err
	}
	file, err := files.Resolve(dir, path)
	if err != nil {
		return formatTarget{}, err
	}
	if file == "" {
		return formatTarget{}, connect.Errorf(connect.CodeInvalidArgument, "要格式化的是文件，不是工作区目录")
	}
	ns := s.n.Settings()
	table := format.Table(ns.Formatters)
	lang := lsp.LanguageFor(lsp.Specs(ns.LanguageServers, runtime.GOOS), file)
	installed := func(name string) bool {
		_, err := format.Look(dir, table[name])
		return err == nil
	}
	return formatTarget{dir, file, table, format.Resolve(table, ns.FormatDefault, file, lang, installed)}, nil
}

func (s formatService) FormatFile(ctx context.Context, req *nodev1.FormatFileRequest) (*nodev1.FormatFileResponse, error) {
	if req.TabSize < 1 {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "制表符宽度至少是 1：%d", req.TabSize)
	}
	t, err := s.target(req.Workspace, req.Path)
	if err != nil {
		return nil, err
	}
	name := req.Formatter
	if name == "" {
		if t.res.Err != nil {
			return nil, t.res.Err
		}
		name = t.res.Chosen
	}
	f := t.table[name]
	if f == nil || f.Disabled {
		return nil, connect.Errorf(connect.CodeInvalidArgument, "这台机器上没有可用的格式化器 %q", name)
	}
	text, err := format.Run(ctx, format.Job{Name: name, Formatter: f, Workspace: t.dir, File: t.file, Text: req.Text, TabSize: int(req.TabSize), InsertSpaces: req.InsertSpaces})
	if err != nil {
		return nil, err
	}
	return &nodev1.FormatFileResponse{Text: text, Formatter: name}, nil
}

func (s formatService) ListFormatters(ctx context.Context, req *nodev1.ListFormattersRequest) (*nodev1.ListFormattersResponse, error) {
	t, err := s.target(req.Workspace, req.Path)
	if err != nil {
		return nil, err
	}
	res := &nodev1.ListFormattersResponse{DefaultKey: format.DefaultKey(t.file), Configured: t.res.Configured}
	for _, name := range t.res.Candidates {
		f := t.table[name]
		_, lookErr := format.Look(t.dir, f)
		res.Formatters = append(res.Formatters, &nodev1.FormatterInfo{
			Name: name, Title: format.Title(name), Program: f.Command[0], Installed: lookErr == nil, Selected: name == t.res.Chosen,
		})
	}
	return res, nil
}
