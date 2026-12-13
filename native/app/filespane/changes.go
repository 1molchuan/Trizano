package filespane

import (
	"slices"
	"strings"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/layout"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// maxTaken caps the tool calls remembered as taken, past which they are
// forgotten at once: an item told again after is only read again, and 4096
// is far more than one turn's.
const maxTaken = 4096

// followAgents follows the files agents change, sooner than as their turn
// ends (watchRefreshes): as a tool call that changed files of a workspace
// ends, the window's views of those files read them again, and the open
// folders that gained or lost one are listed again, the rest of the tree
// and of the files left as they are. Files a check finds changed on disk
// have the workspace's folders listed again.
func (f *Files) followAgents() func() {
	ed := editor.For(f.m)
	taken := map[string]bool{}
	stopEvents := f.act.OnNodeEvent(func(node string, ev *nodev1.Event) {
		items := ev.GetItems()
		if items == nil {
			return
		}
		for _, it := range items.GetUpsert() {
			tool := it.GetTool()
			id := node + "\x00" + items.GetSession() + "\x00" + it.GetId()
			if tool.GetStatus() != nodev1.ToolStatus_TOOL_STATUS_COMPLETED || len(tool.GetFileChanges().GetChanges()) == 0 || taken[id] {
				continue
			}
			if len(taken) >= maxTaken {
				clear(taken)
			}
			taken[id] = true
			f.agentChanged(ed, node, items.GetSession(), tool.GetFileChanges().GetChanges())
		}
	})
	stopDisk := ed.OnDiskChanged(f.refresh)
	return func() {
		stopEvents()
		stopDisk()
	}
}

// agentChanged takes the changes of a session's tool call, those to files of
// its workspace: not those of a session in a worktree, outside it.
func (f *Files) agentChanged(ed *editor.Models, node, session string, changes []*nodev1.FileChange) {
	var info *nodev1.Session
	var ws *nodev1.Workspace
	for _, n := range f.m.Nodes.Peek() {
		if n.ID != node {
			continue
		}
		for _, se := range n.Sessions.Peek() {
			if i := se.Info.Peek(); i.GetName() == session {
				info = i
			}
		}
		for _, w := range n.Workspaces.Peek() {
			if w.GetName() == info.GetWorkspace() {
				ws = w
			}
		}
	}
	if ws == nil {
		return
	}
	wsKey := layout.WsKey(node, ws.GetName())
	var paths []string
	for _, c := range changes {
		t := TargetOf(ws, info.GetWorktreePath(), c.GetPath())
		if t.External || t.Path == "" {
			continue
		}
		paths = append(paths, t.Path)
		if c.GetKind() != nodev1.FileChangeKind_FILE_CHANGE_KIND_UPDATE {
			f.relist(node, wsKey, ws.GetName(), t.Path)
		}
	}
	ed.Changed(wsKey, paths)
}

// relist lists again the open folder a file added or deleted shows in: its
// own, or above it the first open one that does not list the folder it lies
// in, one the change made. A folder not listed, or under one closed, shows
// nothing of it.
func (f *Files) relist(node, wsKey, workspace, path string) {
	v := f.of(wsKey)
	open := v.expanded.Peek()
	dir := ""
	for {
		l, ok := v.listings[dir]
		if !ok || l.Peek() == nil || dir != "" && !slices.Contains(open, dir) {
			return
		}
		rest := strings.TrimPrefix(path, dir+"/")
		if dir == "" {
			rest = path
		}
		name, _, deeper := strings.Cut(rest, "/")
		child := joinPath(dir, name)
		if !deeper || !slices.ContainsFunc(l.Peek().entries, func(e *nodev1.FileInfo) bool { return e.GetPath() == child }) {
			cur := l.Peek()
			l.Set(&listing{cur.entries, cur.truncated, -1})
			f.load(node, wsKey, workspace, dir)
			return
		}
		dir = child
	}
}
