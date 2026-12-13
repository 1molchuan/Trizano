package ide

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The workspace's name over the tree: h-6 px-4 text-[11px] font-semibold
	// uppercase.
	rootName = s.Of(s.Height(24), s.NoShrink(true), s.Padding(0, 16), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Semibold), row)
	// The new file's path: mx-2 mb-1 h-6 rounded border border-ring
	// bg-background px-1.5 text-[13px].
	newPath = s.Of(s.Height(24), s.Margin(0, 8, 4, 8), s.NoShrink(true), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(s.Palette.Focus),
		s.Background(s.Palette.Background), s.FontSize(13), s.FixedLineHeight(20))
)

// newFile asks for the path of a file to make, in the folder the tree's cursor
// is on, in the explorer (requestNewFile).
func (b *bench) newFile() {
	b.lay.Open(layout.IDEFiles)
	dir := b.files.PickedFolder(b.wsKey)
	if dir != "" {
		dir += "/"
	}
	b.creating.Set(&dir)
}

// explorer is the workspace's files: its tree under a row of its name, and
// the path of a new file where one is asked for (ExplorerView).
func (b *bench) explorer() {
	// folder says the path asked for is of a folder.
	folder := ui.NewSignal(false)
	ui.Watch(b.creating.Get, func(now, _ *string) {
		if now == nil {
			folder.Set(false)
		}
	})
	viewHeader("资源管理器", func() {
		viewButton(icon.FilePlus, "新建文件", func() { folder.Set(false); b.newFile() })
		viewButton(icon.FolderPlus, "新建文件夹", func() { folder.Set(true); b.newFile() })
		viewButton(icon.RefreshCw, "刷新", func() { b.files.Refresh(b.wsKey) })
		viewButton(icon.ChevronsDownUp, "全部折叠", func() { b.files.CollapseAll(b.wsKey) })
		b.explorerMenu()
	})
	ui.Row().Style(rootName).Tooltip(b.ws.Peek().GetPath()).Children(func() {
		ui.Text(func() string { return strings.ToUpper(b.ws.Get().GetTitle()) }).Style(oneLine)
	})
	ui.DynamicOn(b.creating.Get, func(dir *string) {
		if dir == nil {
			return
		}
		path := ui.NewSignal(*dir)
		ui.TextInputBase(path).Placeholder(func() string {
			if folder.Peek() {
				return "新文件夹的路径，如 src/utils"
			}
			return "新文件的路径，如 src/main.ts"
		}()).OnSubmit(func() {
			if p := strings.TrimLeft(strings.TrimSpace(path.Peek()), "/"); folder.Peek() {
				b.createFolder(p)
			} else {
				b.createFile(p)
			}
		}).Label("新文件的路径").OnKey(func(k ui.KeyEvent) bool {
			if k.Key == ui.KeyEscape {
				b.creating.Set(nil)
				return true
			}
			return false
		}).OnFocus(func(in bool) {
			if !in {
				b.creating.Set(nil)
			}
		}).Style(newPath).Focus()
	})
	// The tree takes what the block leaves, at least treeMin: a window too low
	// for both takes the room from the block.
	tree := ui.Column().Style(s.Grow(1), s.Basis(s.Px(0)), s.MinHeight(treeMin))
	tree.Children(b.part.Tree)
	b.outline.block(tree)
}

// createFile writes an empty file, then shows it: Markdown as source.
func (b *bench) createFile(path string) {
	b.creating.Set(nil)
	if path == "" {
		return
	}
	b.rpc.Do(func(ctx context.Context) error {
		_, err := b.act.Node(b.node).Files.WriteFile(ctx, &nodev1.WriteFileRequest{Workspace: b.wsName, Path: path})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(b.c, toast.Toast{Title: "无法新建文件", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		b.files.Refresh(b.wsKey)
		if icon.IsMarkdown(path) {
			b.ps.SetMarkdownMode(b.wsKey, path, layout.MarkdownSource)
		}
		b.ps.ShowFile(b.wsKey, path, 0)
	})
}
