package filespane

import (
	"runtime"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dnd"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The tree's controls for renaming, copying, cutting, pasting, deleting and
// moving (ops.go does what they ask).

// renameInput is the name of a row being renamed: ringed, h-6 rounded text-[14px].
var renameInput = s.Of(s.Height(24), s.Grow(1), s.MinWidth(0), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.Background(s.Palette.Background), s.FontSize(14), s.FixedLineHeight(20),
	s.BorderWidth(1), s.BorderColor(s.Palette.Focus.Alpha(0.5)), s.Focused(s.BorderColor(s.Palette.Focus)))

// enterRenames says Enter on a row renames it, as in Finder; elsewhere it
// opens the file, as in VS Code, and F2 renames.
var enterRenames = runtime.GOOS == "darwin"

// startRename puts the row of path in editing.
func (pn *pane) startRename(path string) { pn.f.of(pn.wsKey).renaming.Set(path) }

// renameField is the name of a row being renamed, in place: Enter, or the
// focus leaving it, renames to what was typed, Escape keeps the name. The
// name, but for the extension of a file, is selected.
func (pn *pane) renameField(path string, dir bool) {
	v := pn.f.of(pn.wsKey)
	name := baseName(path)
	draft := ui.NewSignal(name)
	ended := false
	end := func(commit, refocus bool) {
		if ended {
			return
		}
		ended = true
		v.renaming.Set("")
		if to := strings.TrimSpace(draft.Peek()); commit && to != "" && to != name {
			pn.f.rename(pn.target(), path, to)
		}
		if refocus {
			pn.treeRoot.Focus()
		}
	}
	field := ui.TextInput(draft).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			end(true, true)
		case ui.KeyEscape:
			end(false, true)
		default:
			return false
		}
		return true
	})
	stem := name
	if !dir {
		if dot := strings.LastIndex(name, "."); dot > 0 {
			stem = name[:dot]
		}
	}
	field.SetTextSelection(0, utf8.RuneCountInString(stem))
	field.OnFocusLeave(func() { end(true, false) }).AutoFocus().Style(renameInput).Label("重命名")
}

// opsItems are what can be done with a row from its menu: rename, copy, cut,
// paste into the folder it is or is in, duplicate and delete; path is "" for
// the tree's empty room, which only takes a paste.
func (pn *pane) opsItems(m *ui.MenuParts, path string, directory bool) {
	t := pn.target()
	hint := func(k string) func() { return func() { menu.Shortcut(keys.Label(k)) } }
	into := path
	if !directory {
		into = dirName(path)
	}
	if path != "" {
		menu.Web.ItemAfter(m, icon.Pencil, "重命名", hint("f2")).OnClick(func() { pn.startRename(path) })
		menu.Web.ItemAfter(m, icon.Files, "复制", hint("mod+c")).OnClick(func() { pn.f.clipCopy(pn.wsKey, path) })
		menu.Web.ItemAfter(m, icon.Scissors, "剪切", hint("mod+x")).OnClick(func() { pn.f.clipCut(pn.wsKey, path) })
	}
	menu.Web.ItemAfter(m, icon.ClipboardPaste, "粘贴", hint("mod+v")).Disabled(!pn.f.canPaste(pn.wsKey)).OnClick(func() { pn.f.paste(t, into) })
	if path != "" {
		menu.Web.Item(m, icon.Copy, "创建副本").OnClick(func() { pn.f.copyTo(t, path, dirName(path)) })
		menu.Web.ItemAfter(m, icon.Trash2, "删除", hint("delete")).OnClick(func() { pn.f.remove(t, path) })
	}
	separator(m)
}

// treeKey handles the keys that act on the row the cursor is on; it says
// whether it took the key.
func (pn *pane) treeKey(k ui.KeyEvent, cur row) bool {
	t := pn.target()
	into := cur.path
	if !cur.dir {
		into = dirName(cur.path)
	}
	switch {
	case k.Key == ui.KeyF2 && k.Mods == 0, enterRenames && k.Key == ui.KeyEnter && k.Mods == 0:
		pn.startRename(cur.path)
	case k.Key == ui.KeyDelete && k.Mods == 0, k.Key == ui.KeyBackspace && k.Mods&^(ui.Cmd|ui.Ctrl) == 0 && k.Mods != 0:
		pn.f.remove(t, cur.path)
	case keys.Match(k, "mod+c"):
		pn.f.clipCopy(pn.wsKey, cur.path)
	case keys.Match(k, "mod+x"):
		pn.f.clipCut(pn.wsKey, cur.path)
	case keys.Match(k, "mod+v"):
		pn.f.paste(t, into)
	default:
		return false
	}
	return true
}

// movable says a file or folder dragged from the tree may go into a folder:
// it is of this workspace, is not already there, and the folder is not in it.
func (pn *pane) movable(d dnd.File, into string) bool {
	return d.Node == pn.node && d.Workspace == pn.target().workspace && d.Path != into && dirName(d.Path) != into && !strings.HasPrefix(into, d.Path+"/")
}

// takeDrops makes a row, or the tree's room, take files and folders of the
// tree dragged onto it, which go into the folder into (the one it is or is
// in); the folder shows while one is over.
func (pn *pane) takeDrops(el ui.Element, into string) {
	el.OnDragOver(func(d dnd.File, in bool) {
		switch {
		case in && pn.movable(d, into):
			pn.dropDir.Set(into)
		case !in && pn.dropDir.Peek() == into:
			pn.dropDir.Set("")
		}
	}).OnDrop(func(d dnd.File, _ ui.Point) {
		pn.dropDir.Set("")
		if pn.movable(d, into) {
			pn.f.moveTo(pn.target(), d.Path, into)
		}
	})
}
