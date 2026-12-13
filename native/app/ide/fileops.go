package ide

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What the IDE does about files a person renames, moves, deletes and makes in
// the explorer (the tree does them: filespane's ops.go).

// followFileOps has the history and the caret's place follow files renamed or
// moved, and drop those deleted.
func (b *bench) followFileOps() {
	stop := b.files.OnMoved(func(wsKey string, moves []filespane.Move) {
		if wsKey != b.wsKey {
			return
		}
		rebase := filespane.Rebaser(moves)
		b.hist.Moved(wsKey, rebase)
		if to, ok := rebase(b.cursor.Peek().Path); ok {
			at := b.cursor.Peek()
			at.Path = to
			b.cursor.Set(at)
		}
	})
	ui.OnCleanup(stop)
}

// createFolder makes a folder, shows it in the tree, and refreshes the tree.
func (b *bench) createFolder(path string) {
	b.creating.Set(nil)
	if path == "" {
		return
	}
	parent := strings.TrimSuffix(b.ws.Peek().GetPath()+"/"+dirNameOf(path), "/")
	b.rpc.Do(func(ctx context.Context) error {
		_, err := b.act.Node(b.node).Workspaces.CreateDirectory(ctx, &nodev1.CreateDirectoryRequest{Parent: parent, Name: path[strings.LastIndex(path, "/")+1:]})
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(b.c, toast.Toast{Title: "无法新建文件夹", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		b.files.Refresh(b.wsKey)
		b.files.Reveal(b.wsKey, path, false)
	})
}

func dirNameOf(path string) string { return path[:max(0, strings.LastIndex(path, "/"))] }

// explorerMenu is the explorer's "…" menu: the trash.
func (b *bench) explorerMenu() {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label("更多").Tooltip("更多").Style(viewBtn, s.When(open, s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))).Children(func() { icon.Of(icon.Ellipsis, 16) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, 176)
		menu.Item(mb, icon.Trash2, "回收区…").OnClick(func() { b.files.OpenTrash(b.node, b.wsKey, b.wsName) })
	}, ui.Placement{Align: s.End})
}
