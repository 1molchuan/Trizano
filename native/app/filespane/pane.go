package filespane

import (
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/review"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// treeMin and treeMax bound the tree's width as it is dragged.
	treeMin, treeMax = 160, 640
	// sideBySideMin is the width under which, as on a phone, the preview and
	// the tree do not both fit: the tree floats over the preview while asked for.
	sideBySideMin = 440
)

var (
	// The toolbar: h-8 border-b ps-2 pe-1.5, gap-1.
	toolbar    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(32), s.NoShrink(true), s.Gap(4), s.Padding(0, 6, 0, 8), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	toolbarEnd = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.NoShrink(true), s.Margin(0, 0, 0, s.AutoMargin))
	// The tab row's actions: gap-1 beside the tabs.
	tabsRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Grow(1), s.MinWidth(0))
	// A pane button pressed (aria-pressed): bg-accent text-foreground.
	pressed = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	bodyBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Stretch), s.Grow(1), s.MinHeight(0), s.Position(s.Relative))
	// The preview's room: min-w-0 flex-1, relative.
	previewBox = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Position(s.Relative))
	// The tree's: min-w-0 shrink-0; over the preview, absolute and above it with
	// a ring and a shadow, border-r or border-l of the divider.
	treeBox   = s.Of(s.MinWidth(0), s.NoShrink(true), s.MinHeight(0))
	treeOver  = s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.ZIndex(10), s.Background(s.Palette.Background), s.BorderColor(theme.Divider), theme.ShadowPanel)
	treeAlone = s.Of(s.Grow(1))
	// The drop overlay: inset-2 z-20, rounded-xl, a dashed ring of the primary
	// at 60%, bg-background/85, text-sm medium.
	dropBox = s.Of(s.Position(s.Absolute), s.Top(8), s.Right(8), s.Bottom(8), s.Left(8), s.ZIndex(20), s.Align(s.Center), s.Justify(s.Center), s.Radius(theme.RadiusXL),
		s.BorderWidth(2), s.BorderColor(s.Palette.Accent.Alpha(0.6)), s.Background(s.Palette.Background.Alpha(0.85)), theme.TextSM, s.FontWeight(s.Medium))
)

// pane is one view of the files pane.
type pane struct {
	f     *Files
	p     panes.Props
	c     *ui.Context
	ps    *layout.Panes
	set   *settings.Settings
	scope state.Scope
	wsKey string
	// ws is the workspace's resource name and node the node's id.
	node string
	// The workspace's files state, in the parts the pane follows.
	tabs     *ui.Memo[[]string]
	active   *ui.Memo[string]
	preview  *ui.Memo[string]
	treeOn   *ui.Memo[bool]
	side     *ui.Memo[layout.TreeSide]
	treeW    *ui.Memo[float64]
	external *ui.Memo[bool]
	reveal   *ui.Memo[editor.Reveal]
	hunk     *ui.Memo[int]
	// reviewing is the files awaiting review, by path.
	review      *review.Entry
	reviewFiles *ui.Memo[map[string]*nodev1.ReviewFile]
	// tree is the work tree of the workspace, whose remotes the menus' links
	// to the platform that hosts them are of.
	gitTree *git.Tree
	// editing is the file the running agent changes now.
	editing *ui.Memo[string]
	ed      *editor.Models
	// narrow says the pane is too narrow for the tree beside the preview;
	// floating, that the tree shows over it then.
	narrow, floating, phone *ui.Memo[bool]
	floatingOn              *ui.Signal[bool]
	width                   *ui.Signal[float32]
	// dragged is the tree's width while it is dragged, 0 when it is not.
	dragged *ui.Signal[float32]
	// dropping says files are dragged over the pane, and dropDir the folder
	// of the row they are over.
	dropping *ui.Signal[bool]
	dropDir  *ui.Signal[string]
	// treeRoot is the tree, which takes the keyboard back as a rename ends.
	treeRoot ui.Element
	// rendered is the Markdown file the preview shows rendered, nil with
	// none.
	rendered *ui.Signal[*Rendered]
	// uploadDir is the folder the file chooser's files go to.
	uploadDir string
	// ide says the IDE window lays the pane out: files open in the editor
	// at once, and showIn shows a folder of a path in its explorer.
	ide       bool
	showIn    func(path string)
	showAgent func()
	// session is the session whose agent changes the files, nil with none:
	// the pane's, or in the IDE the one its agent panel shows now.
	session func() *state.Session
	// at is the scope of the session whose composer takes the quotes and
	// whose panes the files open in, followed in the IDE as its panel changes
	// sessions.
	at func() string
	// showTerminal shows a terminal the pane started, in the IDE's panel.
	showTerminal func(name string)
	// onCursor and onEdit tell the IDE where the caret of the file edited is,
	// and that it was typed in.
	onCursor func(path string, line, column int)
	onEdit   func()
}

// newPane makes the state of a pane: what it follows of the workspace's files
// and the review, and the refreshes it watches. A window that lays the pane out
// itself, as the IDE's, takes the parts of it (Part).
func (f *Files) newPane(p panes.Props) *pane {
	ps := panes.Use()
	pn := &pane{f: f, p: p, c: ui.Current(), ps: ps, set: settings.Use(), scope: p.Act.Scope(), wsKey: p.WsKey(), node: p.Key.Node, ed: editor.For(p.M),
		floatingOn: ui.NewSignal(false), width: ui.NewSignal(float32(0)), dragged: ui.NewSignal(float32(0)),
		dropping: ui.NewSignal(false), dropDir: ui.NewSignal(""), rendered: ui.NewSignal[*Rendered](nil)}
	pn.session = func() *state.Session { return p.Session }
	pn.at = func() string { return p.Scope }
	files := func() layout.FilesState { return ps.Files(pn.wsKey) }
	pn.tabs = ui.NewMemoFunc(func() []string { return files().Tabs }, slices.Equal)
	pn.active = ui.NewMemo(func() string { return files().Active })
	pn.preview = ui.NewMemo(func() string { return files().Preview })
	pn.treeOn = ui.NewMemo(func() bool { return files().Tree })
	pn.side = ui.NewMemo(func() layout.TreeSide { return files().TreeSide })
	pn.treeW = ui.NewMemo(func() float64 { return files().TreeWidth })
	pn.external = ui.NewMemo(func() bool { return IsExternal(pn.active.Get()) })
	pn.reveal = ui.NewMemoFunc(func() editor.Reveal {
		f := files()
		return editor.Reveal{Line: f.Line, Nonce: f.LineNonce, Col: f.Col, End: f.EndCol, Quote: f.Quote}
	}, func(a, b editor.Reveal) bool { return a == b })
	pn.hunk = ui.NewMemo(func() int { return files().HunkNonce })
	pn.phone = ui.NewMemo(func() bool { return pn.c.Size().Get().Width < panes.PhoneMax })
	pn.narrow = ui.NewMemo(func() bool { w := pn.width.Get(); return w > 0 && w < sideBySideMin })
	pn.floating = ui.NewMemo(func() bool { return pn.narrow.Get() && (pn.floatingOn.Get() || pn.active.Get() == "") })
	pn.watchReview()
	pn.gitTree = git.For(p.M, p.Act).Watch(git.Key{Node: pn.node, Workspace: p.Workspace.Peek().GetName()}, false)
	pn.watchRefreshes()
	// A tree and a width that change shape drop the floating tree.
	ui.Watch(pn.narrow.Get, func(bool, bool) { pn.floatingOn.Set(false) })
	// The pane and its tree's rows take files dropped on them.
	ui.OnCleanup(func() { dnd.Forget(pn.c) })
	return pn
}

// view makes the pane (FilesPane).
func (f *Files) view(p panes.Props) {
	pn := f.newPane(p)
	ui.DynamicOn(func() bool { return len(pn.tabs.Get()) > 0 }, func(any bool) {
		o := panes.FrameOptions{Toolbar: pn.toolbar}
		if any {
			o.Tabs = pn.tabStrip
		}
		panes.Frame(p, layout.Files, o, pn.body)
	})
	ui.Show(func() bool { return pn.inEditor(pn.active.Get()) && pn.paneActive() }, func() {
		keys.Handle(keys.FileSave, func() { pn.save(pn.active.Peek()) })
	})
}

// paneActive says the pane is the one its column shows, or a sheet.
func (pn *pane) paneActive() bool { return pn.p.Place.Sheet || pn.p.Place.Active() }

// treeShown says the tree shows: beside the preview as the pane's state has
// it, or, where it is too narrow for both, floating or alone.
func (pn *pane) treeShown() bool {
	if pn.narrow.Get() {
		return pn.floating.Get()
	}
	return pn.treeOn.Get()
}

// placed is where the tree shows.
type placed uint8

const (
	beside placed = iota
	over
	alone
)

func (pn *pane) place() placed {
	switch {
	case !pn.narrow.Get():
		return beside
	case pn.active.Get() != "":
		return over
	}
	return alone
}

func (pn *pane) showTree(on bool) {
	if pn.narrow.Peek() {
		pn.floatingOn.Set(on)
		return
	}
	pn.ps.SetFiles(pn.wsKey, func(f *layout.FilesState) { f.Tree = on })
}

// openFile opens path in the pane's tabs (open), and puts the floating
// tree away.
func (pn *pane) openFile(path string, line int) {
	pn.ps.OpenFile(pn.at(), pn.wsKey, path, line)
	pn.floatingOn.Set(false)
}

// treeWidthAt is the tree's width after a drag by offset: no wider than it
// is drawn, which is as much as its max-width lets it.
func (pn *pane) treeWidthAt(offset float32) float32 {
	share := 0.85
	if pn.active.Peek() != "" {
		share = 0.7
	}
	most := min(treeMax, float64(pn.width.Peek())*share)
	cur := min(pn.treeW.Peek(), most)
	if pn.side.Peek() == layout.TreeRight {
		offset = -offset
	}
	return float32(max(treeMin, min(most, cur+float64(offset))))
}

// toolbar is the row under the tabs: the file's path and the tree's controls.
func (pn *pane) toolbar() {
	ui.Row().Style(toolbar).Children(func() {
		ui.Show(pn.external.Get, pn.externalPath, pn.breadcrumb)
		ui.Row().Style(toolbarEnd).Children(func() {
			panes.Button(icon.Upload, "上传文件到工作区").OnClick(func() { pn.pickUpload(pn.defaultUploadDir()) })
			ui.Show(func() bool { return pn.active.Get() != "" && !pn.external.Get() }, func() {
				panes.Button(icon.Download, "下载").OnClick(func() {
					path := pn.active.Peek()
					pn.download(path)
				})
			})
			ui.Show(pn.treeShown, func() {
				panes.Button(icon.ChevronsDownUp, "全部折叠").OnClick(func() { pn.f.collapseAll(pn.wsKey) })
			})
			label := func() string {
				if pn.treeShown() {
					return "隐藏文件树"
				}
				return "显示文件树"
			}
			panes.Button(icon.ListTree, "").Label(label).Tooltip(label).Checked(pn.treeShown).
				Style(s.When(pn.treeShown, pressed)).
				Disabled(func() bool { return pn.narrow.Get() && pn.active.Get() == "" }).
				OnClick(func() { pn.showTree(!pn.treeShown()) })
			pn.filesMenu()
		})
	})
}

// body is the preview beside the tree (or over it, or alone), and the drop
// of files from outside.
func (pn *pane) body() {
	var box ui.Element
	box = ui.Row().Style(bodyBox, s.Reverse(func() bool { return pn.side.Get() == layout.TreeLeft })).Children(func() {
		ui.Show(func() bool { return pn.active.Get() != "" || !pn.narrow.Get() }, func() {
			ui.Column().Style(previewBox).OnPress(func(down bool) {
				if down {
					pn.floatingOn.Set(false)
				}
			}).Children(func() {
				ui.DynamicOn(pn.active.Get, func(path string) {
					if path != "" {
						pn.file(path)
						return
					}
					panes.Empty(icon.FolderTree, "在文件树里选择一个文件。", "", nil)
				})
			})
		})
		ui.Show(func() bool { return pn.treeShown() && pn.place() == beside }, func() {
			panes.Handle(true, "调整文件树宽度", func(offset float32) { pn.dragged.Set(pn.treeWidthAt(offset)) }, func(offset float32) {
				w := pn.treeWidthAt(offset)
				pn.dragged.Set(0)
				pn.ps.SetFiles(pn.wsKey, func(f *layout.FilesState) { f.TreeWidth = float64(w) })
			})
		})
		ui.Show(pn.treeShown, func() {
			ui.Column().Style(treeBox, s.Dynamic(pn.treeLook)).Children(pn.tree)
		})
		ui.Show(pn.dropping.Get, func() {
			ui.Box().PassThrough(true).Style(dropBox).Children(func() {
				ui.Text(func() string {
					dir := pn.defaultUploadDir()
					if dir == "" {
						dir = pn.p.Workspace.Get().GetTitle()
					}
					return "松开上传到 " + dir
				})
			})
		})
	})
	box.OnFileDragOver(func(in bool) { pn.dropping.Set(in) }).OnFileDrop(func(paths []string) {
		pn.dropping.Set(false)
		pn.uploadPaths(pn.defaultUploadDir(), paths)
	})
	ui.Watch(func() float32 { return box.Size().Get().Width }, func(w, _ float32) { pn.width.Set(w) })
}

// treeLook is how the tree's box is placed and as wide as it is.
func (pn *pane) treeLook() s.Attr {
	w := pn.dragged.Get()
	if w == 0 {
		w = float32(pn.treeW.Get())
	}
	body := pn.width.Get()
	switch pn.place() {
	case beside:
		share := float32(0.85)
		if pn.active.Get() != "" {
			share = 0.7
		}
		return s.Width(min(w, body*share))
	case over:
		edge := s.Right(0)
		border := s.BorderWidth(0, 0, 0, 1)
		if pn.side.Get() == layout.TreeLeft {
			edge, border = s.Left(0), s.BorderWidth(0, 1, 0, 0)
		}
		return s.Of(treeOver, edge, border, s.Width(min(w, body*0.85)))
	}
	return treeAlone
}

// defaultUploadDir is where uploaded files go unless a folder is named: the
// folder the cursor is on or in, else the open file's.
func (pn *pane) defaultUploadDir() string {
	v := pn.f.of(pn.wsKey)
	if cursor := v.cursor.Peek(); cursor != "" {
		parent := dirName(cursor)
		if l := v.listing(parent).Peek(); l != nil {
			for _, e := range l.entries {
				if e.GetPath() == cursor {
					if e.GetDirectory() {
						return e.GetPath()
					}
					return parent
				}
			}
		}
	}
	if active := pn.active.Peek(); active != "" && !IsExternal(active) {
		return dirName(active)
	}
	return ""
}

func (pn *pane) uploadPaths(dir string, paths []string) {
	var files []local
	for _, path := range paths {
		files = append(files, local{name: path[strings.LastIndexAny(path, `/\`)+1:], mimeType: mimeOf(path), path: path})
	}
	pn.f.upload(pn.node, pn.wsKey, pn.p.Workspace.Peek().GetName(), dir, files)
}

// watchReview keeps the workspace's files awaiting review loaded while the
// pane lasts, by path.
func (pn *pane) watchReview() {
	pn.review = review.For(pn.p.M, pn.p.Act).Watch(pn.node, pn.p.Workspace.Peek().GetName())
	pn.reviewFiles = ui.NewMemoFunc(func() map[string]*nodev1.ReviewFile {
		out := map[string]*nodev1.ReviewFile{}
		for _, f := range pn.review.Review.Get().GetFiles() {
			out[f.GetPath()] = f
		}
		return out
	}, func(a, b map[string]*nodev1.ReviewFile) bool {
		if len(a) != len(b) {
			return false
		}
		for k, v := range a {
			if w, ok := b[k]; !ok || v.GetAdded() != w.GetAdded() || v.GetRemoved() != w.GetRemoved() || v.GetBinary() != w.GetBinary() {
				return false
			}
		}
		return true
	})
}

// watchRefreshes lists the open folders and reads the open file again
// whenever a session of the workspace ends its turn: that is when agents
// have changed files (useRefreshes).
func (pn *pane) watchRefreshes() {
	pn.editing = ui.NewMemo(func() string {
		se := pn.session()
		// The IDE's agent panel may show no session.
		if se == nil || se.Info.Get().GetState() != nodev1.SessionState_SESSION_STATE_RUNNING {
			return ""
		}
		ws, tree := pn.p.Workspace.Get(), se.Info.Get().GetWorktreePath()
		if tree == ws.GetPath() {
			tree = ""
		}
		return latestChange(pn.p.M.Timeline(se.Key).Items.Get(), ws, tree)
	})
	running := ui.NewMemo(func() string {
		var names []string
		for _, n := range pn.p.M.Nodes.Get() {
			if n.ID != pn.node {
				continue
			}
			for _, se := range n.Sessions.Get() {
				i := se.Info.Get()
				if i.GetState() == nodev1.SessionState_SESSION_STATE_RUNNING && n.Directory(i.GetWorkspace(), i.GetWorktreePath()).GetName() == pn.p.Workspace.Get().GetName() {
					names = append(names, i.GetName())
				}
			}
		}
		slices.Sort(names)
		return strings.Join(names, " ")
	})
	ui.Watch(running.Get, func(now, before string) {
		if slices.ContainsFunc(strings.Fields(before), func(name string) bool { return !slices.Contains(strings.Fields(now), name) }) {
			pn.f.refresh(pn.wsKey)
		}
	})
}
