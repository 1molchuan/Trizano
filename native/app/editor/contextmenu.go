package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/hosting"
	"github.com/1molchuan/trizano/native/app/keys"
	menus "github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/settings"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// menuEntry is an item of the editor's context menu: its label, the command
// whose key shows at its end ("" for none) and what it does.
type menuEntry struct {
	label string
	cmd   keys.Command
	do    func()
}

func (e menuEntry) draw(m *ui.Menu) {
	it := m.Item(e.label).OnClick(e.do)
	if mods, key, ok := keys.Stroke(e.cmd); ok {
		it.Shortcut(mods, key)
	}
}

// contextMenu sets the order of the editor's context menu, which follows the
// items of the editor's own (cut, copy, paste, select all, comment, selection,
// transform, folding) and a separator: completion and the language service
// with formatting, then the file's path and its page on its hosting platform.
// The parts only say which items they have; a submenu of one item gives way
// to the item, and a group with no items has no separator.
func (v *view) contextMenu(e *Entry, st *editor.State) {
	ls := v.lang
	document := settings.IsDocument(e.Path)
	link := func() (hosting.Link, bool) { return hosting.Link{}, false }
	if !document {
		link = v.hostedLink(e, st)
	}
	st.ContextMenu = func(m *ui.Menu) {
		language := menus.Entries(menuEntry{"触发补全", "editor.showCompletions", func() { st.Run(editor.ShowCompletions) }})
		if ls != nil {
			language = append(language, menus.Entries(ls.answered([]answerable{{menuEntry{"显示悬停", "", func() { st.Run(editor.ShowHover) }}, (*nodev1.LanguageServerStatus).GetHover}})...)...)
			language = append(language, menus.Fold("转到", nil, ls.goEntries()...))
			language = append(language, menus.Entries(ls.answered([]answerable{{menuEntry{"重命名符号", keys.EditorRename, ls.rename}, (*nodev1.LanguageServerStatus).GetRename}})...)...)
		}
		language = append(language, menus.Fold("格式化", nil, v.formatEntries()...))
		var copies, reveal []menuEntry
		if !document {
			copies, reveal = v.pathEntries()
		}
		var open []menuEntry
		if l, ok := link(); ok {
			copies = append(copies, menuEntry{hosting.CopyWords(l), "", func() { hosting.Copy(v.c, l) }})
			open = []menuEntry{{hosting.OpenWords(l), "", func() { hosting.Open(v.c, l) }}}
		}
		paths := append([]menus.Node[menuEntry]{menus.Fold("复制路径", nil, copies...)}, menus.Entries(append(reveal, open...)...)...)
		menus.Lay([][]menus.Node[menuEntry]{language, paths}, m.Separator, func(e menuEntry) { e.draw(m) }, func(label string, _ *ui.SVG, items []menuEntry) {
			m.Submenu(label, func(sub *ui.Menu) {
				for _, e := range items {
					e.draw(sub)
				}
			})
		})
	}
}
