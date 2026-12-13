package filespane

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What a person does to the files of the tree: rename, move, copy, paste,
// delete into the node's trash and get back. The node does them
// (FileService); this keeps what shows the files in step: the tree, the tabs,
// the buffers of the files open, and what the IDE keeps by path.

// oldNode is said of a node that has none of these calls.
const oldNode = "这台机器的节点版本过旧，升级节点后可用"

// Move is a file or folder that is at a new path, "" for one that is gone.
type Move struct{ From, To string }

// target is the workspace an operation works in.
type target struct{ node, wsKey, workspace string }

func (pn *pane) target() target {
	return target{pn.node, pn.wsKey, pn.p.Workspace.Peek().GetName()}
}

// clipboard is what copy and cut took, for paste.
type clipboard struct {
	wsKey string
	path  string
	cut   bool
}

// failed tells that an operation failed; a node that has not the call is too
// old, which is said so.
func (f *Files) failed(title string, err error) {
	why := toast.Message(err)
	if connect.CodeOf(err) == connect.CodeUnimplemented {
		why = oldNode
	}
	toast.Show(f.c, toast.Toast{Title: title, Description: why, Tone: toast.Error})
}

// OnMoved calls fn when files of a workspace were renamed or moved, or
// deleted (To is "" then), after the panes and the tree followed.
func (f *Files) OnMoved(fn func(wsKey string, moves []Move)) (stop func()) {
	f.onMoved = append(f.onMoved, &fn)
	return func() {
		f.onMoved = slices.DeleteFunc(f.onMoved, func(p *func(string, []Move)) bool { return p == &fn })
	}
}

// Rebaser says where files are after moves: a file moved, or one in a folder
// moved, is at its new path, "" when it is gone.
func Rebaser(moves []Move) func(string) (string, bool) {
	return func(p string) (string, bool) {
		for _, m := range moves {
			if p == m.From || strings.HasPrefix(p, m.From+"/") {
				if m.To == "" {
					return "", true
				}
				return m.To + strings.TrimPrefix(p, m.From), true
			}
		}
		return p, false
	}
}

// device names this device for the trash's list.
func (f *Files) device() string { return f.m.Me.Peek().GetTitle() }

func (f *Files) rename(t target, path, name string) {
	var res *nodev1.RenameFileResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.RenameFile(ctx, &nodev1.RenameFileRequest{Workspace: t.workspace, Path: path, NewName: name})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法重命名", err)
			return
		}
		f.moved(t.wsKey, []Move{{path, res.GetPath()}})
	})
}

// moveTo moves a file or folder into a folder, "" the workspace's top.
func (f *Files) moveTo(t target, path, dest string) {
	var res *nodev1.MoveFilesResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.MoveFiles(ctx, &nodev1.MoveFilesRequest{Workspace: t.workspace, Paths: []string{path}, DestDir: dest})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法移动", err)
			return
		}
		f.moved(t.wsKey, []Move{{path, res.GetPaths()[0]}})
		f.reveal(t.wsKey, res.GetPaths()[0], false)
	})
}

// copyTo copies a file or folder into a folder, as "name copy.ext" when the
// name is taken there, and puts the tree's cursor on the copy.
func (f *Files) copyTo(t target, path, dest string) {
	var res *nodev1.CopyFilesResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.CopyFiles(ctx, &nodev1.CopyFilesRequest{Workspace: t.workspace, Paths: []string{path}, DestDir: dest})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法复制", err)
			return
		}
		f.reveal(t.wsKey, res.GetPaths()[0], false)
		f.refresh(t.wsKey)
	})
}

// clipCopy and clipCut take a file or folder for paste.
func (f *Files) clipCopy(wsKey, path string) { f.clip = &clipboard{wsKey, path, false} }
func (f *Files) clipCut(wsKey, path string)  { f.clip = &clipboard{wsKey, path, true} }

// canPaste says there is something to paste in the workspace.
func (f *Files) canPaste(wsKey string) bool { return f.clip != nil && f.clip.wsKey == wsKey }

// paste puts what copy or cut took into a folder; a cut goes once.
func (f *Files) paste(t target, dest string) {
	c := f.clip
	if !f.canPaste(t.wsKey) {
		return
	}
	if c.cut {
		f.clip = nil
		f.moveTo(t, c.path, dest)
		return
	}
	f.copyTo(t, c.path, dest)
}

// moved follows files that are at new paths: the buffers of those open, the
// tabs and what they remember, the tree, and what the IDE keeps by path.
func (f *Files) moved(wsKey string, moves []Move) {
	rebase := Rebaser(moves)
	editor.Moved(wsKey, rebase)
	f.ps.MovedFiles(wsKey, rebase)
	f.of(wsKey).follow(rebase)
	for _, fn := range slices.Clone(f.onMoved) {
		(*fn)(wsKey, moves)
	}
	f.refresh(wsKey)
}

// remove moves a file or folder into the trash, after asking unless the
// setting says not to.
func (f *Files) remove(t target, path string) {
	if !f.set.IDEConfirmFileDelete.Peek() {
		f.trash(t, path)
		return
	}
	var res *nodev1.CountFilesResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.CountFiles(ctx, &nodev1.CountFilesRequest{Workspace: t.workspace, Paths: []string{path}})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法删除", err)
			return
		}
		why := fmt.Sprintf("%d 天内可恢复。", res.GetRetentionDays())
		if n := res.GetItems(); n > 0 {
			why = fmt.Sprintf("包含 %d 项，", n) + why
		}
		toast.Confirm(f.c, toast.Request{Title: "把「" + baseName(path) + "」移到回收区？", Description: why, Action: "移到回收区"}, func(yes bool) {
			if yes {
				f.trash(t, path)
			}
		})
	})
}

// trash moves a file or folder into the trash, closes its tabs (asking about
// edits not saved) and offers to undo.
func (f *Files) trash(t target, path string) {
	var res *nodev1.DeleteFilesResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.DeleteFiles(ctx, &nodev1.DeleteFilesRequest{Workspace: t.workspace, Paths: []string{path}, Device: f.device()})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法删除", err)
			return
		}
		gone := func(p string) bool { return p == path || strings.HasPrefix(p, path+"/") }
		editor.Gone(t.wsKey, gone)
		f.of(t.wsKey).follow(Rebaser([]Move{{From: path}}))
		for _, fn := range slices.Clone(f.onMoved) {
			(*fn)(t.wsKey, []Move{{From: path}})
		}
		CloseTabs(f.c, editor.For(f.m), f.ps, t.wsKey, slices.DeleteFunc(slices.Clone(f.ps.Files(t.wsKey).Tabs), func(p string) bool { return !gone(p) }))
		f.refresh(t.wsKey)
		toast.Show(f.c, toast.Toast{Title: "已移到回收区", Description: baseName(path), Action: "撤销", OnAction: func() { f.restore(t, res.GetIds()) }})
	})
}

// restore puts trashed entries back, and says which could not be.
func (f *Files) restore(t target, ids []string) {
	var res *nodev1.RestoreFilesResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(t.node).Files.RestoreFiles(ctx, &nodev1.RestoreFilesRequest{Ids: ids})
		return err
	}, func(err error) {
		if err != nil {
			f.failed("无法恢复", err)
			return
		}
		f.restored(t, res)
	})
}

// restored shows what a restore put back, and tells of what it skipped.
func (f *Files) restored(t target, res *nodev1.RestoreFilesResponse) {
	for _, sk := range res.GetSkipped() {
		toast.Show(f.c, toast.Toast{Title: "没有恢复「" + baseName(sk.GetPath()) + "」", Description: sk.GetReason(), Tone: toast.Error})
	}
	if len(res.GetRestored()) > 0 {
		f.reveal(t.wsKey, res.GetRestored()[0].GetPath(), false)
		f.refresh(t.wsKey)
	}
}

// follow makes the tree show files that moved or are gone (rebase): the
// folders open and the row the cursor is on, and the listings by the new
// names. The entries are left to the listings read again next, which also
// show where each went.
func (v *workspaceView) follow(rebase func(string) (string, bool)) {
	var open []string
	for _, d := range v.expanded.Peek() {
		if to, ok := rebase(d); !ok {
			open = append(open, d)
		} else if to != "" {
			open = append(open, to)
		}
	}
	v.expanded.Set(open)
	if to, ok := rebase(v.cursor.Peek()); ok {
		v.cursor.Set(cmp.Or(to, dirName(v.cursor.Peek())))
	}
	for dir, sig := range v.listings {
		l := sig.Peek()
		if l == nil {
			continue
		}
		to, ok := rebase(dir)
		if !ok {
			continue
		}
		sig.Set(nil)
		if to == "" {
			continue
		}
		entries := make([]*nodev1.FileInfo, len(l.entries))
		for i, e := range l.entries {
			entries[i] = proto.Clone(e).(*nodev1.FileInfo)
			entries[i].Path, _ = rebase(e.GetPath())
		}
		v.listing(to).Set(&listing{entries, l.truncated, l.version})
	}
}
