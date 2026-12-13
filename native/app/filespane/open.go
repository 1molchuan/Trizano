package filespane

import (
	"context"
	"strings"
	"time"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Opening a path an agent mentioned (openFile.ts): a workspace file in the
// files pane's tree, any other file the node lets this device read as a
// read-only tab, and one it cannot read with a way out: copy the path or open
// it in the editor.

// scopeOf is a session's key in the panes, "<node>/sessions/<id>".
func scopeOf(key state.SessionKey) string { return key.Node + "/sessions/" + key.Session }

func (f *Files) nodeOf(id string) *state.Node {
	for _, n := range f.m.Nodes.Peek() {
		if n.ID == id {
			return n
		}
	}
	return nil
}

func workspaceOf(n *state.Node, name string) *nodev1.Workspace {
	for _, w := range n.Workspaces.Peek() {
		if w.GetName() == name {
			return w
		}
	}
	return nil
}

// absolute is the path with "~" as the node user's home directory, as
// editors want it.
func absolute(node *hubv1.Node, path string) string {
	home := node.GetInfo().GetHomeDir()
	if strings.HasPrefix(path, "~/") && home != "" {
		return home + path[1:]
	}
	return path
}

// Open opens a path of the session in its panes, at line unless 0: a path in
// the workspace goes to the files pane's tree, one outside it opens read
// only; a path naming no file opens nothing. A session in a worktree names
// its files relative to it.
func (f *Files) Open(key state.SessionKey, path string, line int) { f.OpenAs(key, key, path, line) }

// OpenAs opens a path in the panes of the session key, as the session names
// it: a side chat's session, in a worktree of its own, names the files its
// messages speak of by it, which open in the panes of the session beside it
// (useSessionHandlers' onOpenFile).
func (f *Files) OpenAs(key, names state.SessionKey, path string, line int) {
	if se := f.m.Session(names); se != nil {
		info := se.Info.Peek()
		f.openIn(scopeOf(key), key.Node, info.GetWorkspace(), info.GetWorktreePath(), path, line)
	}
}

// OpenFor opens a path in the panes p stands for, as Open does for a session:
// the IDE window's panel, which has no session of its own, is of the
// workspace it shows, and of the worktree of the session in its agent panel.
func (f *Files) OpenFor(p panes.Props, path string, line int) {
	worktree := ""
	if p.Session != nil {
		worktree = p.Session.Info.Peek().GetWorktreePath()
	}
	f.openIn(p.Scope, p.Key.Node, p.Workspace.Peek().GetName(), worktree, path, line)
}

// openIn opens a path of a workspace of node, in a worktree of it or not, in
// the panes of scope.
func (f *Files) openIn(scope, node, workspace, worktree, path string, line int) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	n := f.nodeOf(node)
	target := TargetOf(workspaceOf(n, workspace), worktree, path)
	wsKey := layout.WsKey(node, workspace)
	switch {
	case !target.External && target.Path == "":
		// The workspace itself is no file: it opens as the tree, without a tab.
		f.ps.Open(scope, layout.Files)
		return
	case !target.External, icon.IsPdf(target.Path):
		// A PDF shows through /media, which has no size limit; ReadExternalFile stops at 1 MiB.
		f.ps.OpenFile(scope, wsKey, target.Path, line)
		return
	}
	f.OpenExternal(scope, wsKey, target.Path, line)
}

// OpenQuote resolves the source independently of the receiving session.
func (f *Files) OpenQuote(scope, wsKey string, a *annotations.Annotation) {
	l := a.Location
	node, workspace, _ := strings.Cut(wsKey, "/")
	if l.Node != "" && l.Node != node {
		toast.Show(f.c, toast.Toast{Title: "引用来自其他节点", Description: l.Node, Tone: toast.Warning})
		return
	}
	path := l.Path
	if !IsExternal(path) {
		// A Git worktree can share the project's workspace name.
		other := l.Workspace != "" && l.Workspace != workspace
		if !other && (l.Root == "" || l.Root == workspaceOf(f.nodeOf(node), workspace).GetPath()) {
			f.ps.OpenQuote(scope, wsKey, path, a)
			return
		}
		if l.Root == "" {
			toast.Show(f.c, toast.Toast{Title: "找不到引用的工作目录", Description: l.Workspace, Tone: toast.Warning})
			return
		}
		path = joinPath(slashPath(l.Root), path)
	}
	f.readExternal(wsKey, path, l.StartLine, func() { f.ps.OpenQuote(scope, wsKey, path, a) })
}

// OpenExternal reads an absolute path on the editor's node before opening a read-only tab.
func (f *Files) OpenExternal(scope, wsKey, path string, line int) {
	f.readExternal(wsKey, path, line, func() { f.ps.OpenFile(scope, wsKey, path, line) })
}

func (f *Files) readExternal(wsKey, path string, line int, open func()) {
	node, _, _ := strings.Cut(wsKey, "/")
	var res *nodev1.ReadExternalFileResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(node).Files.ReadExternalFile(ctx, &nodev1.ReadExternalFileRequest{Path: path})
		return err
	}, func(err error) {
		if err == nil {
			f.hold(node, path, res)
			if f.ps.Files(wsKey).Active == path {
				f.refresh(wsKey)
			}
			open()
			return
		}
		full := absolute(f.nodeOf(node).Info.Peek(), path)
		why := toast.Message(err)
		toast.Show(f.c, toast.Toast{Title: "无法预览这个文件", Description: full + "\n" + why, Tone: toast.Warning, Duration: 10 * time.Second,
			Action: "复制路径", OnAction: func() { f.copyPath(full, "已复制路径") }})
		// A toast offers one button: the editor's has a toast of its own.
		if f.hooks.CanOpenIn() {
			title, _ := f.hooks.Editor()
			toast.Show(f.c, toast.Toast{Title: "无法预览这个文件", Tone: toast.Warning, Duration: 10 * time.Second,
				Action: "在 " + title + " 中打开", OnAction: func() { f.hooks.OpenIn(node, full, line, false) }})
		}
	})
}

// copyPath copies text to the clipboard, and says so.
func (f *Files) copyPath(text, done string) {
	f.c.WriteClipboardThen(text, func(err error) {
		if err != nil {
			toast.Show(f.c, toast.Toast{Title: "复制失败", Description: err.Error(), Tone: toast.Error})
			return
		}
		toast.Show(f.c, toast.Toast{Title: done, Duration: 2 * time.Second})
	})
}

// Media is the address an image the text of a session names loads from
// (useSessionHandlers' resolveMediaUrl): images a session in a worktree names
// relative to it are the worktree's.
func (f *Files) Media(key state.SessionKey, path string, download bool) string {
	se := f.m.Session(key)
	n := f.nodeOf(key.Node)
	if se == nil || n == nil {
		return ""
	}
	info := se.Info.Peek()
	ws, trimmed := workspaceOf(n, info.GetWorkspace()), strings.TrimSpace(path)
	if worktree := info.GetWorktreePath(); worktree != "" && !scheme.MatchString(trimmed) && !strings.HasPrefix(trimmed, "/nodes/") {
		if rel, ok := relativeTo(worktree, trimmed); ok && rel != "" {
			return mediaURL(key.Node, worktree+"/"+rel, download)
		}
	}
	return MediaURL(key.Node, ws, trimmed, download)
}

// OpenInEditor opens a file of a node's workspace in the editor the settings
// name, as the file picker's Mod+Enter does.
func (f *Files) OpenInEditor(node, workspace, path string) {
	f.hooks.OpenIn(node, absolutePath(workspaceOf(f.nodeOf(node), workspace), path), 0, false)
}
