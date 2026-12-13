package settingsui

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/session"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The rename's button: ghost size-5, its pencil size-3, muted; the
	// field h-7, w-64 from sm.
	renameButton = s.Of(theme.Ghost, theme.ButtonIconXS, s.Width(20), s.Height(20), muted)
	renameWide   = s.Of(field, s.Height(28), s.Width(256))
	renameNarrow = s.Of(field, s.Height(28), s.FontSize(16))
)

// workspaces are each machine online's workspaces, oldest first, in a card
// of the machine (WorkspaceSettings).
func workspaces(p *page) {
	p.reveal = func(id string) string {
		if n := p.ownerOf(id, "workspace-"); n != nil {
			p.openCard(n.ID)
		}
		return id
	}
	p.cardsOf("workspaces", "", nil, func() { p.cardsOfNodes(p.onlineNodes().Get, p.nodeWorkspaces) })
}

func (p *page) nodeWorkspaces(n *state.Node, count func() int) {
	names := ui.NewMemoFunc(func() []string {
		list := slices.Clone(n.Workspaces.Get())
		slices.SortStableFunc(list, func(a, b *nodev1.Workspace) int {
			return a.GetCreateTime().AsTime().Compare(b.GetCreateTime().AsTime())
		})
		var out []string
		for _, ws := range list {
			out = append(out, ws.GetName())
		}
		return out
	}, slices.Equal)
	p.fold(foldCard{
		key: n.ID, name: ui.Untrack(n.Info.Get).GetTitle(), open: alone(count),
		title:   func() { ui.Text(func() string { return n.Info.Get().GetTitle() }) },
		summary: func() { ui.Text(func() string { return strconv.Itoa(len(names.Get())) + " 个工作区" }) },
		body: func() {
			ui.Show(func() bool { return len(names.Get()) == 0 }, func() { empty("还没有工作区") }, func() {
				ui.For(names, func(name string) string { return name }, func(name string) { p.workspaceRow(n, name) })
			})
		},
	})
}

// workspaceRow is a workspace: its title, renamed in place, its path, its
// scripts, opening it in the editor, and its removal (WorkspaceRow).
func (p *page) workspaceRow(n *state.Node, name string) {
	ws := func() *nodev1.Workspace {
		list := n.Workspaces.Get()
		return list[slices.IndexFunc(list, func(w *nodev1.Workspace) bool { return w.GetName() == name })]
	}
	renaming := ui.NewSignal(false)
	rename := func(title string) {
		renaming.Set(false)
		if title == "" || title == ws().GetTitle() {
			return
		}
		p.scope.Do(func(ctx context.Context) error {
			_, err := p.act.Node(n.ID).Workspaces.UpdateWorkspace(ctx, &nodev1.UpdateWorkspaceRequest{Name: name, Title: &title})
			return err
		}, p.orToast("无法重命名工作区", nil))
	}
	p.line(line{
		id: "workspace-" + n.ID + "-" + strings.TrimPrefix(name, "workspaces/"),
		title: func() {
			ui.Show(renaming.Get, func() { p.renameField(ui.Untrack(ws).GetTitle(), rename, func() { renaming.Set(false) }) }, func() {
				ui.Text(func() string { return ws().GetTitle() })
				ui.Button("").Label("重命名").Tooltip("重命名").Style(renameButton).OnClick(func() { renaming.Set(true) }).Children(func() { icon.Of(icon.Pencil, 12) })
			})
		},
		desc: func() {
			ui.Text(func() string { return tildePath(ws().GetPath(), n.Info.Get().GetInfo().GetHomeDir()) }).Style(mono)
		},
		control: func() {
			ui.Button(func() string { return "脚本（" + strconv.Itoa(len(ws().GetScripts())) + "）" }).Style(theme.Outline, p.xs()).
				OnClick(func() { session.EditScripts(p.c, n.ID, ws(), false) })
			ui.Show(func() bool { return p.set.CanOpenIn(p.c) }, func() {
				ui.Button("").Label(func() string { return "在 " + p.set.PreferredEditor().Title + " 中打开" }).Style(theme.Outline, p.xs()).
					OnClick(func() { session.OpenPath(p.c, n.ID, ws().GetPath()) }).Children(func() {
					ui.DynamicOn(p.set.PreferredEditor, func(e settings.ExternalEditor) { icon.Editor(string(e.ID), 14) })
					ui.Text(func() string { return "在 " + p.set.PreferredEditor().Title + " 中打开" })
				})
			})
			ui.Button("").Label("删除工作区").Tooltip("删除工作区").Style(mutedIcon, p.iconXS()).OnClick(func() { p.removeWorkspace(n, ws()) }).
				Children(func() { p.xsIcon(icon.Trash2) })
		},
	})
}

// renameField is a title typed in place: Enter or leaving keeps it, Escape
// drops it and leaves the settings open.
func (p *page) renameField(title string, keep func(string), drop func()) {
	draft := ui.NewSignal(title)
	ended := false
	end := func(f func()) {
		if !ended {
			ended = true
			f()
		}
	}
	field := ui.TextInput(draft).OnTextKey(func(k ui.TextKey) bool {
		switch k.Key {
		case ui.KeyEnter:
			end(func() { keep(strings.TrimSpace(draft.Peek())) })
		case ui.KeyEscape:
			end(drop)
		default:
			return false
		}
		return true
	})
	field.SetTextSelection(0, utf8.RuneCountInString(title))
	field.OnFocusLeave(func() { end(func() { keep(strings.TrimSpace(draft.Peek())) }) }).AutoFocus().Label("工作区名称").Style(pick(p.sm, renameWide, renameNarrow))
}

// removeWorkspace stops listing a workspace once confirmed as the settings
// ask; the node keeps one that has sessions or terminals.
func (p *page) removeWorkspace(n *state.Node, ws *nodev1.Workspace) {
	remove := func() {
		p.scope.Do(func(ctx context.Context) error {
			_, err := p.act.Node(n.ID).Workspaces.DeleteWorkspace(ctx, &nodev1.DeleteWorkspaceRequest{Name: ws.GetName()})
			return err
		}, p.orToast("无法删除工作区", nil))
	}
	if !p.set.ConfirmDelete.Peek() {
		remove()
		return
	}
	toast.Confirm(p.c, toast.Request{
		Title: "删除工作区「" + ws.GetTitle() + "」？", Description: "只是不再列出它，目录和其中的文件不会动。还有会话或终端的工作区不能删除。",
		Action: "删除", Destructive: true,
	}, func(yes bool) {
		if yes {
			remove()
		}
	})
}
