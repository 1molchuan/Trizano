package filespane

import (
	"context"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/hosting"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

func itoa(n int) string { return strconv.Itoa(n) }

// menuTrigger is the "more" button's look: size-7 rounded-lg text-subtle,
// bg-accent hovered or open.
var (
	menuTrigger     = s.Of(theme.Ghost, theme.ButtonIconSM, s.Radius(theme.RadiusLG), s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	menuTriggerOpen = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
)

// filesMenu is the toolbar's menu: what can be done with the open file,
// wrapping, the tree's side, and a refresh (FilesMenu).
func (pn *pane) filesMenu() {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("更多文件操作").Tooltip("更多文件操作").Style(menuTrigger, s.When(open, menuTriggerOpen)).Children(func() { icon.Of(icon.Ellipsis, 16) })
	mb.Popup(func(p ui.Element) {
		panel(p, 224)
		if active := pn.active.Peek(); active != "" {
			if pn.external.Peek() {
				pn.externalItems(mb, active)
			} else {
				pn.fileItems(mb, active, false, nil)
			}
			separator(mb)
		}
		switchItem(mb, icon.WrapText, "自动换行", pn.set.CodeWrap.Get, func() { pn.set.CodeWrap.Set(!pn.set.CodeWrap.Peek()) })
		subMenu(mb, icon.PanelsLeftRight, "文件树位置", func(sub *ui.MenuParts) {
			for _, side := range []struct {
				id    layout.TreeSide
				label string
			}{{layout.TreeLeft, "左侧"}, {layout.TreeRight, "右侧"}} {
				radioItem(sub, side.label, func() bool { return pn.side.Get() == side.id }, func() {
					pn.ps.SetFiles(pn.wsKey, func(f *layout.FilesState) { f.TreeSide = side.id })
				})
			}
		})
		menuItem(mb, icon.RefreshCw, "刷新").OnClick(func() { pn.f.refresh(pn.wsKey) })
		menuItem(mb, icon.Trash2, "回收区…").OnClick(func() { pn.f.OpenTrash(pn.node, pn.wsKey, pn.target().workspace) })
	}, ui.Placement{Align: s.End})
}

// externalItems are what can be done with a file outside the workspace: open
// it in the editor or copy its path.
func (pn *pane) externalItems(m *ui.MenuParts, path string) {
	full := absolute(pn.f.nodeOf(pn.node).Info.Peek(), path)
	if pn.f.hooks.CanOpenIn() {
		title, mark := pn.f.hooks.Editor()
		markItem(m, mark, "在 "+title+" 中打开").OnClick(func() { pn.f.hooks.OpenIn(pn.node, full, pn.line(), false) })
	}
	menuItem(m, icon.Copy, "复制路径").OnClick(func() { pn.f.copyPath(full, "已复制路径") })
}

// line is the line the open file is asked to show, 0 for none.
func (pn *pane) line() int { return pn.reveal.Peek().Line }

// fileEntry is an item of a file's menu.
type fileEntry struct {
	icon *ui.SVG
	// mark, when set, is shown instead of icon (an editor's own).
	mark     func(float32) ui.Element
	label    string
	hint     string
	disabled bool
	do       func()
}

// draw makes the item in m.
func (e fileEntry) draw(m *ui.MenuParts) {
	var it ui.Element
	switch {
	case e.mark != nil:
		it = markItem(m, e.mark, e.label)
	case e.hint != "":
		it = menu.Web.ItemAfter(m, e.icon, e.label, func() { menu.Shortcut(keys.Label(e.hint)) })
	default:
		it = menuItem(m, e.icon, e.label)
	}
	it.Disabled(e.disabled).OnClick(e.do)
}

// layFiles puts the groups of a file's menu in m: the submenus are of
// two items or more, and a group with none shows no separator.
func layFiles(m *ui.MenuParts, groups ...[]menu.Node[fileEntry]) {
	menu.Lay(groups, func() { separator(m) }, func(e fileEntry) { e.draw(m) }, func(label string, ic *ui.SVG, entries []fileEntry) {
		subMenu(m, ic, label, func(sub *ui.MenuParts) {
			for _, e := range entries {
				e.draw(sub)
			}
		})
	})
}

// fileItems are what can be done with the open file from the toolbar's
// menus: opening it, copying its path, downloading it (FileMenuItems); the
// tree's menus have the operations before them (treeMenu).
func (pn *pane) fileItems(m *ui.MenuParts, path string, directory bool, upload func()) {
	layFiles(m, pn.pathGroup(path, directory), pn.transferGroup(path, directory, upload))
}

// openNodes is "打开方式": the editor, this machine's programs, a terminal
// and the hosting platform's page.
func (pn *pane) openNodes(path string, directory bool) []menu.Node[fileEntry] {
	abs := absolutePath(pn.p.Workspace.Peek(), path)
	var with []fileEntry
	if pn.f.hooks.CanOpenIn() {
		title, mark := pn.f.hooks.Editor()
		with = append(with, fileEntry{mark: mark, label: "在 " + title + " 中打开", do: func() { pn.f.hooks.OpenIn(pn.node, abs, pn.line(), directory) }})
	}
	if !directory && desktop {
		with = append(with,
			fileEntry{icon: icon.ExternalLink, label: "用本机默认程序打开", do: func() { pn.openLocally(path, "open") }},
			fileEntry{icon: icon.FolderOpen, label: "在本机文件夹中显示", do: func() { pn.openLocally(path, "reveal") }})
		if windows {
			with = append(with, fileEntry{icon: icon.AppWindow, label: "打开方式…", do: func() { pn.openLocally(path, "openWith") }})
		}
	}
	in := path
	if !directory {
		in = dirName(path)
	}
	with = append(with, fileEntry{icon: icon.SquareTerminal, label: "在终端中打开", do: func() { pn.openInTerminal(in) }})
	if link, ok := pn.gitTree.FileLink(path, 0, 0); ok && !directory {
		with = append(with, fileEntry{icon: icon.ExternalLink, label: hosting.OpenWords(link), do: func() { hosting.Open(pn.c, link) }})
	}
	return []menu.Node[fileEntry]{menu.Fold("打开方式", icon.ExternalLink, with...)}
}

// pathGroup is what opens a file and copies its path: "打开方式", then
// "复制路径" with the path, the one in the workspace and the hosting
// platform's link.
func (pn *pane) pathGroup(path string, directory bool) []menu.Node[fileEntry] {
	abs := absolutePath(pn.p.Workspace.Peek(), path)
	paths := []fileEntry{{icon: icon.Copy, label: "复制路径", do: func() { pn.f.copyPath(abs, "已复制路径") }}}
	if path != "" {
		paths = append(paths, fileEntry{icon: icon.ClipboardCopy, label: "复制相对路径", do: func() { pn.f.copyPath(path, "已复制相对路径") }})
	}
	if link, ok := pn.gitTree.FileLink(path, 0, 0); ok && !directory {
		paths = append(paths, fileEntry{icon: icon.Link2, label: hosting.CopyWords(link), do: func() { hosting.Copy(pn.c, link) }})
	}
	return append(pn.openNodes(path, directory), menu.Fold("复制路径", icon.Copy, paths...))
}

// transferGroup is what moves files between this device and the node:
// downloading a file, uploading to a folder.
func (pn *pane) transferGroup(path string, directory bool, upload func()) []menu.Node[fileEntry] {
	var nodes []menu.Node[fileEntry]
	if !directory {
		nodes = append(nodes, menu.Entry(fileEntry{icon: icon.Download, label: "下载", do: func() { pn.download(path) }}))
	}
	if directory && upload != nil {
		nodes = append(nodes, menu.Entry(fileEntry{icon: icon.Upload, label: "上传文件到此目录", do: upload}))
	}
	return nodes
}

// download saves the workspace file into the Downloads folder, as the
// browser does (the web's download link).
func (pn *pane) download(path string) {
	markdown.Download(pn.c, pn.p.Act, baseName(path), rawURL(pn.node, pn.p.Workspace.Peek().GetName(), path, true))
}

// pickUpload has the system's file chooser pick files for dir.
func (pn *pane) pickUpload(dir string) { pickFiles(pn, dir) }

// openLocally opens or reveals a workspace file on this machine directly
// when its node is this machine, or through a temporary copy otherwise.
func (pn *pane) openLocally(path, action string) {
	var node *hubv1.Node
	if n := pn.f.nodeOf(pn.node); n != nil {
		node = n.Info.Peek()
	}
	ws := pn.p.Workspace.Peek()
	openLocal(pn.f, node, pn.node, ws, path, action)
}

// openInTerminal opens a terminal of the workspace in dir, a folder of it
// ("" for its top), and shows it.
func (pn *pane) openInTerminal(dir string) {
	var res *nodev1.CreateTerminalResponse
	pn.scope.Do(func(ctx context.Context) (err error) {
		res, err = pn.p.Act.Node(pn.node).Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{
			Workspace: pn.p.Workspace.Peek().GetName(), Directory: dir, Shell: pn.ps.TerminalShell(pn.node), Docked: true})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(pn.c, toast.Toast{Title: "无法新建终端", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		if pn.ide {
			pn.showTerminal(res.GetTerminal().GetName())
			return
		}
		pn.ps.OpenTerminal(pn.at(), pn.wsKey, res.GetTerminal().GetName())
	})
}
