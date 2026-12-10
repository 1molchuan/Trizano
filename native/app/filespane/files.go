// Package filespane is the files pane beside a session's chat
// (web/src/components/panes/files): open files as tabs, a path row with the
// tree's controls, the file shown by its kind (in the editor with its
// review, or read only: code, Markdown, images, sound and video, PDF and
// Word documents, files too large to read whole), beside the workspace's
// tree, which loads its folders as they open.
//
// Host makes what the panes of a window share: the folders' listings, which
// stay as the pane is left and come back to, the tree's open folders and the
// row the keyboard is on, and the opening of files a session names
// (Open). The tabs and what they show are layout.Panes'; the editor is
// native/app/editor's.
package filespane

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Hooks are what the pane asks of parts of the window it does not hold.
type Hooks struct {
	// OpenIn opens a file or a folder of a node, a path of the node's, in the
	// editor the settings name, at a line unless 0 (openIn).
	OpenIn func(node, path string, line int, directory bool)
	// Editor is the title of that editor, as "VS Code", and its mark.
	Editor func() (title string, mark func(size float32) ui.Element)
	// CanOpenIn says, bound, whether this device has an editor to hand a file
	// to: any but a phone (useCanOpenIn).
	CanOpenIn func() bool
}

// maxListings caps the listings kept, 200 (about four or five workspaces
// of open folders), so that long sessions do not grow unbounded.
const maxListings = 200

// listing is what a folder held as listed, and the refresh it was listed at.
type listing struct {
	entries   []*nodev1.FileInfo
	truncated bool
	version   int
}

// workspaceView is what the panes show of one workspace: its listings, the
// folders open in the tree, the row the keyboard is on, and a counter that
// refreshes the tree and the preview.
type workspaceView struct {
	listings map[string]*ui.Signal[*listing]
	expanded *ui.Signal[[]string]
	cursor   *ui.Signal[string]
	version  *ui.Signal[int]
	// renaming is the path of the row being renamed in place, "" for none.
	renaming *ui.Signal[string]
}

// Files is a window's files panes.
type Files struct {
	m     *state.App
	act   state.Actions
	c     *ui.Context
	scope state.Scope
	ps    *layout.Panes
	hooks Hooks
	views map[string]*workspaceView
	// touched are the listings by use, the one used longest ago first.
	touched []string
	loading map[string]bool
	// held are files read before their tab opened, for the preview to show
	// instead of reading them again.
	held map[string]*nodev1.ReadExternalFileResponse
	// set is the device's settings; clip what copy or cut took of the tree;
	// onMoved are told of files renamed, moved or deleted.
	set  *settings.Settings
	clip *clipboard
	// trashing is the workspace whose trash is shown, nil for none.
	trashing *ui.Signal[*target]
	onMoved  []*func(wsKey string, moves []Move)
}

var (
	hostsMu sync.Mutex
	hosts   = map[*state.App]*Files{}
)

// For returns the files Host made for the window's model.
func For(m *state.App) *Files {
	hostsMu.Lock()
	defer hostsMu.Unlock()
	return hosts[m]
}

// Host makes the window's files panes and registers their view. Call it
// once, in the window's view, after editor.Host: the folders' listings load
// in its scope, which ends with it.
func Host(m *state.App, act state.Actions, hooks Hooks) *Files {
	f := &Files{m: m, act: act, c: ui.Current(), scope: act.Scope(), ps: panes.Use(), hooks: hooks, set: settings.Use(),
		views: map[string]*workspaceView{}, loading: map[string]bool{}, held: map[string]*nodev1.ReadExternalFileResponse{}}
	hostsMu.Lock()
	hosts[m] = f
	hostsMu.Unlock()
	panes.Register(layout.Files, f.view)
	f.hostClose()
	f.hostTrash()
	// What was listed of a hub is no more as the model resets; what a node
	// tells it took its whole state again leaves its folders to list again.
	ui.Watch(m.Epoch.Get, func(int, int) { f.reset() })
	stop := act.OnNodeReloaded(func(node string, _ bool) {
		for key, v := range f.views {
			if strings.HasPrefix(key, node+"/") {
				v.version.Set(v.version.Peek() + 1)
			}
		}
	})
	stopAgents := f.followAgents()
	ui.OnCleanup(func() {
		stop()
		stopAgents()
		hostsMu.Lock()
		delete(hosts, m)
		hostsMu.Unlock()
	})
	return f
}

func (f *Files) reset() {
	f.views, f.touched, f.loading, f.held = map[string]*workspaceView{}, nil, map[string]bool{}, map[string]*nodev1.ReadExternalFileResponse{}
}

// of is the view of a workspace, made as first asked.
func (f *Files) of(wsKey string) *workspaceView {
	v, ok := f.views[wsKey]
	if !ok {
		v = &workspaceView{
			listings: map[string]*ui.Signal[*listing]{},
			expanded: ui.NewSignalFunc[[]string](nil, slices.Equal),
			cursor:   ui.NewSignal(""),
			version:  ui.NewSignal(0),
			renaming: ui.NewSignal(""),
		}
		f.views[wsKey] = v
	}
	return v
}

func (v *workspaceView) listing(dir string) *ui.Signal[*listing] {
	l, ok := v.listings[dir]
	if !ok {
		l = ui.NewSignalFunc[*listing](nil, nil)
		v.listings[dir] = l
	}
	return l
}

// touch marks a listing used now, letting the one used longest ago go past
// the cap.
func (f *Files) touch(wsKey, dir string) {
	key := wsKey + "\x00" + dir
	f.touched = append(slices.DeleteFunc(f.touched, func(k string) bool { return k == key }), key)
	for len(f.touched) > maxListings {
		old := f.touched[0]
		f.touched = f.touched[1:]
		wk, d, _ := strings.Cut(old, "\x00")
		f.of(wk).listing(d).Set(nil)
	}
}

// load lists dir unless this refresh already did; a directory gone meanwhile
// just closes.
func (f *Files) load(node, wsKey, workspace, dir string) {
	v := f.of(wsKey)
	version, sig := v.version.Peek(), v.listing(dir)
	if l := sig.Peek(); l != nil && l.version == version {
		f.touch(wsKey, dir)
		return
	}
	flight := fmt.Sprintf("%s:%s@%d", wsKey, dir, version)
	if f.loading[flight] {
		return
	}
	f.loading[flight] = true
	var res *nodev1.ListDirectoryResponse
	f.scope.Do(func(ctx context.Context) (err error) {
		res, err = f.act.Node(node).Files.ListDirectory(ctx, &nodev1.ListDirectoryRequest{Workspace: workspace, Path: dir})
		return err
	}, func(err error) {
		delete(f.loading, flight)
		if err != nil {
			if connect.CodeOf(err) == connect.CodeNotFound {
				f.collapse(wsKey, dir)
			} else {
				toast.Show(f.c, toast.Toast{Title: "无法列出目录", Description: toast.Message(err), Tone: toast.Error})
			}
			return
		}
		// A listing of a later refresh that came back first stays.
		if cur := sig.Peek(); cur != nil && cur.version > version {
			return
		}
		sig.Set(&listing{entries: res.GetEntries(), truncated: res.GetTruncated(), version: version})
		f.touch(wsKey, dir)
	})
}

func (f *Files) toggle(wsKey, dir string) {
	if v := f.of(wsKey); slices.Contains(v.expanded.Peek(), dir) {
		f.collapse(wsKey, dir)
	} else {
		v.expanded.Set(append(slices.Clone(v.expanded.Peek()), dir))
	}
}

// collapse closes dir and everything under it.
func (f *Files) collapse(wsKey, dir string) {
	v := f.of(wsKey)
	v.expanded.Set(slices.DeleteFunc(slices.Clone(v.expanded.Peek()), func(d string) bool { return d == dir || strings.HasPrefix(d, dir+"/") }))
}

func (f *Files) collapseAll(wsKey string) { f.of(wsKey).expanded.Set(nil) }

func (f *Files) setCursor(wsKey, path string) { f.of(wsKey).cursor.Set(path) }

// reveal opens the directories above path, and with open path itself, and
// puts the cursor on it.
func (f *Files) reveal(wsKey, path string, open bool) {
	v := f.of(wsKey)
	next := slices.Clone(v.expanded.Peek())
	dirs := ancestors(path)
	if open {
		dirs = append(dirs, path)
	}
	for _, d := range dirs {
		if !slices.Contains(next, d) {
			next = append(next, d)
		}
	}
	v.expanded.Set(next)
	v.cursor.Set(path)
}

// expire marks the workspace's listings outdated: they stay on screen until
// listed again.
func (f *Files) expire(wsKey string) {
	for _, l := range f.of(wsKey).listings {
		if cur := l.Peek(); cur != nil && cur.version != -1 {
			l.Set(&listing{cur.entries, cur.truncated, -1})
		}
	}
}

// refresh lists the open directories and reads the open file again.
func (f *Files) refresh(wsKey string) {
	v := f.of(wsKey)
	v.version.Set(v.version.Peek() + 1)
}

// hold keeps a file read before its tab opened; take returns it, once.
func (f *Files) hold(node, path string, file *nodev1.ReadExternalFileResponse) {
	f.held[node+":"+path] = file
}

func (f *Files) take(node, path string) *nodev1.ReadExternalFileResponse {
	file := f.held[node+":"+path]
	delete(f.held, node+":"+path)
	return file
}

// local is a local file to upload: its bytes, or a path to read them from
// (a file dropped in a file manager, or the browser backend's copy of one).
type local struct {
	name, mimeType string
	data           []byte
	path           string
}

// upload uploads local files into dir of the workspace, then reveals and
// refreshes it (filesView.upload).
func (f *Files) upload(node, wsKey, workspace, dir string, files []local) {
	if len(files) == 0 {
		return
	}
	type outcome struct {
		name, path string
		err        error
	}
	var outcomes []outcome
	hub := f.act.Hub()
	f.scope.Do(func(ctx context.Context) error {
		for _, fl := range files {
			path, err := post(ctx, hub, node, workspace, dir, fl)
			outcomes = append(outcomes, outcome{fl.name, path, err})
		}
		return nil
	}, func(error) {
		uploaded, last := 0, ""
		for _, o := range outcomes {
			if o.err != nil {
				toast.Show(f.c, toast.Toast{Title: "上传 " + o.name + " 失败", Description: o.err.Error(), Tone: toast.Error})
				continue
			}
			uploaded++
			last = o.path
		}
		if uploaded == 0 {
			return
		}
		if dir != "" {
			f.reveal(wsKey, dir, true)
		}
		f.setCursor(wsKey, last)
		f.refresh(wsKey)
		title := "已上传 " + baseName(last)
		if uploaded > 1 {
			title = fmt.Sprintf("已上传 %d 个文件", uploaded)
		}
		t := toast.Toast{Title: title}
		if dir != "" {
			t.Description = "目录：" + dir
		}
		toast.Show(f.c, t)
	})
}

// post uploads one file, as uploadWorkspaceFile posts it to /nodes/{node}/raw.
func post(ctx context.Context, hub *state.HubClients, node, workspace, dir string, fl local) (string, error) {
	data := fl.data
	if fl.path != "" {
		var err error
		if data, err = os.ReadFile(fl.path); err != nil {
			return "", err
		}
	}
	q := url.Values{"workspace": {workspace}, "dir": {dir}, "name": {fl.name}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hub.URL+"/nodes/"+node+"/raw?"+q.Encode(), strings.NewReader(string(data)))
	if err != nil {
		return "", err
	}
	if fl.mimeType != "" {
		req.Header.Set("Content-Type", fl.mimeType)
	}
	res, err := hub.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return "", fmt.Errorf("%s", msg)
		}
		return "", fmt.Errorf("上传失败（%d）", res.StatusCode)
	}
	var up struct {
		Path string `json:"path"`
	}
	err = json.Unmarshal(body, &up)
	return up.Path, err
}
