package fixture

import (
	"context"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What FileService does to the files of a workspace as a person asks: rename,
// move, copy, delete into the trash and restore. The files are the disk's
// texts; a directory is the files whose paths lie under it.

// fileOps is the state of these: the trash, and whether the node is one that
// has not the calls.
type fileOps struct {
	old   bool
	days  int32
	seq   int
	trash []*trashed
}

// trashed is a deleted file or directory: its entry and the files it held, by
// the path they had.
type trashed struct {
	entry *nodev1.TrashEntry
	node  string
	files map[string]string
}

// OldFileOps makes the nodes of the fixture ones that have none of these
// calls, as nodes of an earlier version.
func OldFileOps(act state.Actions) { act.(*actions).disk.ops.old = true }

// Trashed gives the paths in the trash of a node's workspace, oldest first.
func Trashed(act state.Actions, node, workspace string) []string {
	var out []string
	for _, t := range act.(*actions).disk.ops.trash {
		if t.node == node && t.entry.GetWorkspace() == workspace {
			out = append(out, t.entry.GetPath())
		}
	}
	return out
}

// under lists the files of a workspace that are path or lie in it.
func (d disk) under(node, workspace, p string) []fileKey {
	var keys []fileKey
	for k := range d.texts {
		if k.node == node && k.workspace == workspace && (k.path == p || strings.HasPrefix(k.path, p+"/")) {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b fileKey) int { return strings.Compare(a.path, b.path) })
	return keys
}

// taken says something is at path: a file, or a directory with files.
func (d disk) taken(node, workspace, p string) bool { return len(d.under(node, workspace, p)) > 0 }

func (f files) oldCheck() error {
	if f.a.disk.ops.old {
		return connect.NewError(connect.CodeUnimplemented, "unknown method")
	}
	return nil
}

// relocate moves, or copies, what is under from to to.
func (f files) relocate(workspace, from, to string, remove bool) {
	d := f.a.disk
	for _, k := range d.under(f.n.ID, workspace, from) {
		nk := fileKey{k.node, k.workspace, to + strings.TrimPrefix(k.path, from)}
		d.texts[nk] = d.texts[k]
		if b, ok := d.bases[k]; ok {
			d.bases[nk] = b
		}
		if e, ok := d.encodings[k]; ok {
			d.encodings[nk] = e
		}
		if remove {
			delete(d.texts, k)
			delete(d.bases, k)
			delete(d.encodings, k)
		}
		d.changed(k)
	}
}

func (f files) RenameFile(_ context.Context, req *nodev1.RenameFileRequest) (*nodev1.RenameFileResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	to := path.Join(path.Dir(req.GetPath()), req.GetNewName())
	if to == req.GetPath() || !f.a.disk.taken(f.n.ID, req.GetWorkspace(), req.GetPath()) {
		return nil, connect.NewError(connect.CodeNotFound, "没有这个文件："+req.GetPath())
	}
	if f.a.disk.taken(f.n.ID, req.GetWorkspace(), to) {
		return nil, connect.NewError(connect.CodeAlreadyExists, to+" 已存在")
	}
	f.relocate(req.GetWorkspace(), req.GetPath(), to, true)
	return &nodev1.RenameFileResponse{Path: to}, nil
}

func (f files) MoveFiles(_ context.Context, req *nodev1.MoveFilesRequest) (*nodev1.MoveFilesResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	var moved []string
	for _, p := range req.GetPaths() {
		to := path.Join(req.GetDestDir(), path.Base(p))
		switch {
		case req.GetDestDir() == p || strings.HasPrefix(req.GetDestDir(), p+"/"):
			return nil, connect.NewError(connect.CodeInvalidArgument, "不能把目录 "+p+" 放进它自己里面")
		case f.a.disk.taken(f.n.ID, req.GetWorkspace(), to):
			return nil, connect.NewError(connect.CodeAlreadyExists, to+" 已存在")
		}
		moved = append(moved, to)
	}
	for i, p := range req.GetPaths() {
		f.relocate(req.GetWorkspace(), p, moved[i], true)
	}
	return &nodev1.MoveFilesResponse{Paths: moved}, nil
}

func (f files) CopyFiles(_ context.Context, req *nodev1.CopyFilesRequest) (*nodev1.CopyFilesResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	var made []string
	for _, p := range req.GetPaths() {
		stem, ext := p, ""
		if base := path.Base(p); !f.a.disk.isDir(f.n.ID, req.GetWorkspace(), p) && path.Ext(base) != "" && path.Ext(base) != base {
			ext = path.Ext(base)
			stem = path.Join(req.GetDestDir(), strings.TrimSuffix(base, ext))
		} else {
			stem = path.Join(req.GetDestDir(), base)
		}
		to := path.Join(req.GetDestDir(), path.Base(p))
		for n := 1; f.a.disk.taken(f.n.ID, req.GetWorkspace(), to); n++ {
			to = stem + " copy" + ext
			if n > 1 {
				to = stem + " copy " + strconv.Itoa(n) + ext
			}
		}
		f.relocate(req.GetWorkspace(), p, to, false)
		made = append(made, to)
	}
	return &nodev1.CopyFilesResponse{Paths: made}, nil
}

// isDir says p is a directory: files lie under it.
func (d disk) isDir(node, workspace, p string) bool {
	for _, k := range d.under(node, workspace, p) {
		if k.path != p {
			return true
		}
	}
	return false
}

func (f files) CountFiles(_ context.Context, req *nodev1.CountFilesRequest) (*nodev1.CountFilesResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	res := &nodev1.CountFilesResponse{RetentionDays: f.a.disk.ops.retention()}
	for _, p := range req.GetPaths() {
		res.Items += f.a.disk.items(f.n.ID, req.GetWorkspace(), p)
	}
	return res, nil
}

// items is how many files and directories lie inside the directory at p.
func (d disk) items(node, workspace, p string) int32 {
	dirs, n := map[string]bool{}, int32(0)
	for _, k := range d.under(node, workspace, p) {
		if k.path == p {
			continue
		}
		n++
		for dir := path.Dir(k.path); dir != p && strings.HasPrefix(dir, p+"/"); dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	return n + int32(len(dirs))
}

func (o *fileOps) retention() int32 {
	if o.days == 0 {
		return 7
	}
	return o.days
}

func (f files) DeleteFiles(_ context.Context, req *nodev1.DeleteFilesRequest) (*nodev1.DeleteFilesResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	d, res := f.a.disk, &nodev1.DeleteFilesResponse{}
	for _, p := range req.GetPaths() {
		keys := d.under(f.n.ID, req.GetWorkspace(), p)
		if len(keys) == 0 {
			return res, connect.NewError(connect.CodeNotFound, "没有这个文件："+p)
		}
		d.ops.seq++
		t := &trashed{node: f.n.ID, files: map[string]string{}, entry: &nodev1.TrashEntry{
			Id: "trash-" + strconv.Itoa(d.ops.seq), Workspace: req.GetWorkspace(), Path: p, DeleteTime: timestamppb.New(time.Now()),
			Device: req.GetDevice(), Directory: d.isDir(f.n.ID, req.GetWorkspace(), p), Items: d.items(f.n.ID, req.GetWorkspace(), p),
		}}
		for _, k := range keys {
			t.files[k.path] = d.texts[k]
			t.entry.Size += int64(len(d.texts[k]))
			delete(d.texts, k)
			delete(d.bases, k)
			d.changed(k)
		}
		d.ops.trash = append(d.ops.trash, t)
		res.Ids = append(res.Ids, t.entry.Id)
	}
	return res, nil
}

func (f files) ListTrash(_ context.Context, req *nodev1.ListTrashRequest) (*nodev1.ListTrashResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	res := &nodev1.ListTrashResponse{RetentionDays: f.a.disk.ops.retention()}
	for _, t := range slices.Backward(f.a.disk.ops.trash) {
		if t.node == f.n.ID && t.entry.GetWorkspace() == req.GetWorkspace() {
			res.Entries = append(res.Entries, t.entry)
			res.TotalSize += t.entry.GetSize()
		}
	}
	return res, nil
}

func (f files) RestoreFiles(_ context.Context, req *nodev1.RestoreFilesRequest) (*nodev1.RestoreFilesResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	d, res := f.a.disk, &nodev1.RestoreFilesResponse{}
	for _, id := range req.GetIds() {
		i := slices.IndexFunc(d.ops.trash, func(t *trashed) bool { return t.entry.GetId() == id })
		if i == -1 {
			continue
		}
		t := d.ops.trash[i]
		if d.taken(t.node, t.entry.GetWorkspace(), t.entry.GetPath()) {
			res.Skipped = append(res.Skipped, &nodev1.SkippedFile{Id: id, Workspace: t.entry.GetWorkspace(), Path: t.entry.GetPath(), Reason: "原位置已有同名文件或目录"})
			continue
		}
		for p, text := range t.files {
			k := fileKey{t.node, t.entry.GetWorkspace(), p}
			d.texts[k] = text
			d.changed(k)
		}
		d.ops.trash = slices.Delete(d.ops.trash, i, i+1)
		res.Restored = append(res.Restored, &nodev1.RestoredFile{Id: id, Workspace: t.entry.GetWorkspace(), Path: t.entry.GetPath()})
	}
	return res, nil
}

func (f files) EmptyTrash(_ context.Context, req *nodev1.EmptyTrashRequest) (*nodev1.EmptyTrashResponse, error) {
	if err := f.oldCheck(); err != nil {
		return nil, err
	}
	d, res := f.a.disk, &nodev1.EmptyTrashResponse{}
	d.ops.trash = slices.DeleteFunc(d.ops.trash, func(t *trashed) bool {
		gone := t.node == f.n.ID && t.entry.GetWorkspace() == req.GetWorkspace() && (len(req.GetIds()) == 0 || slices.Contains(req.GetIds(), t.entry.GetId()))
		if gone {
			res.Removed++
		}
		return gone
	})
	return res, nil
}
