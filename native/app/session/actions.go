package session

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Action is something to do to a session (SessionAction).
type Action struct {
	ID, Label             string
	Icon                  *ui.SVG
	Destructive, Disabled bool
	Run                   func()
}

// Opts are the actions only some places offer: renaming in place, and the
// handoff of the session's context.
type Opts struct{ Rename, Handoff func() }

// Actions is the one list of what can be done to a session now
// (useSessionActions), which the title menu, the sidebar row's menu and the
// command palette all show. Call it with the window's context, as a menu
// opens; it reads the model once.
func Actions(c *ui.Context, key state.SessionKey, o Opts) []Action {
	h := hosts[c]
	n := nodeOf(h.m, key.Node)
	info := h.m.Session(key).Info.Peek()
	root := info.GetWorktreePath()
	if w := workspaceOf(n, info.GetWorkspace()); root == "" && w != nil {
		root = w.GetPath()
	}
	r := h.nav.Current()
	inStage := r.Page == nav.Home || r.Page == nav.Session
	tree := h.split.Root.Peek()
	splitFull := layout.CountLeaves(tree) >= layout.MaxPanes && layout.FindSessionLeaf(tree, key.Node, info.GetName()) == nil

	var out []Action
	if o.Rename != nil {
		out = append(out, Action{ID: "rename", Label: "重命名", Icon: icon.Pencil, Run: o.Rename})
	}
	regenerate := Action{ID: "regenerate-title", Label: "AI 重新生成标题", Icon: icon.Sparkles, Disabled: info.GetTitleGenerating(), Run: func() { h.regenerate(key) }}
	if info.GetTitleGenerating() {
		regenerate.Label = "正在生成标题…"
	}
	out = append(out, regenerate)
	if o.Handoff != nil {
		out = append(out, Action{ID: "handoff", Label: "交接上下文…", Icon: icon.ArrowRightLeft, Run: o.Handoff})
	}
	out = append(out, Action{ID: "split-open", Label: "在右侧分屏打开", Icon: icon.Columns2, Disabled: splitFull, Run: func() {
		h.split.OpenBeside(key.Node, info.GetName())
		if !inStage {
			h.nav.Go(nav.SessionOf(key))
		}
	}})
	if info.GetPinned() {
		out = append(out, Action{ID: "unpin", Label: "取消置顶", Icon: icon.PinOff, Run: func() { h.update(key, "无法取消置顶", &nodev1.UpdateSessionRequest{Pinned: new(false)}, nil) }})
	} else {
		out = append(out, Action{ID: "pin", Label: "置顶", Icon: icon.Pin, Run: func() { h.update(key, "无法置顶", &nodev1.UpdateSessionRequest{Pinned: new(true)}, nil) }})
	}
	if info.GetArchiveTime() != nil {
		out = append(out, Action{ID: "unarchive", Label: "取回", Icon: icon.ArchiveRestore, Run: func() { SetArchived(c, key, false) }})
	} else {
		out = append(out, Action{ID: "archive", Label: "归档", Icon: icon.Archive, Run: func() { SetArchived(c, key, true) }})
	}
	out = append(out, Action{ID: "copy-id", Label: "复制会话 ID", Icon: icon.Copy, Run: func() { CopyText(c, key.Session, "已复制会话 ID") }})
	if root != "" {
		out = append(out, Action{ID: "copy-path", Label: "复制工作目录", Icon: icon.Folder, Run: func() { CopyText(c, root, "已复制工作目录") }})
		if canOpenIn(c) {
			ed := editorOf(h.set.Editor.Peek())
			out = append(out, Action{ID: "open-in", Label: "在 " + ed.title + " 中打开", Icon: icon.CodeXml, Run: func() { h.openIn(ed, n, root) }})
		}
	}
	if !isDiscussion(info) {
		a := agentOf(n, info.GetAgent())
		out = append(out, Action{ID: "native", Label: "在终端打开原版 CLI", Icon: icon.SquareTerminal, Disabled: a == nil || a.GetUnavailableReason() != "", Run: func() { h.openNative(key, info) }})
	}
	return append(out, Action{ID: "delete", Label: "删除会话", Icon: icon.Trash2, Destructive: true, Run: func() {
		Remove(c, key, func() { h.split.ForgetSession(key.Node, info.GetName()) })
	}})
}

// MenuItems adds the actions to a menu drawn in the window, the destructive
// ones set apart (SessionActionItems).
func MenuItems(m *ui.Menu, actions []Action) {
	for _, a := range actions {
		if a.Destructive {
			m.Separator()
		}
		it := panes.MenuItem(m, a.Icon, a.Label, "").Disabled(a.Disabled).OnClick(a.Run)
		if a.Destructive {
			it.Danger()
		}
	}
}

// update changes a session as req says (its name filled in here), takes the
// node's answer into the model, and calls then.
func (h *host) update(key state.SessionKey, title string, req *nodev1.UpdateSessionRequest, then func()) {
	req.Name = "sessions/" + key.Session
	var res *nodev1.UpdateSessionResponse
	h.scope.Do(func(ctx context.Context) (err error) {
		res, err = h.act.Node(key.Node).Sessions.UpdateSession(ctx, req)
		return err
	}, h.attempt(title, func() {
		h.act.PutSession(key.Node, res.GetSession())
		if then != nil {
			then()
		}
	}))
}

// Rename sets the session's title; an empty or unchanged one does nothing
// (renameSession).
func Rename(c *ui.Context, key state.SessionKey, title string) {
	h := hosts[c]
	if title == "" || title == h.m.Session(key).Info.Peek().GetTitle() {
		return
	}
	h.update(key, "无法重命名", &nodev1.UpdateSessionRequest{Title: &title}, nil)
}

func (h *host) regenerate(key state.SessionKey) {
	var res *nodev1.RegenerateSessionTitleResponse
	h.scope.Do(func(ctx context.Context) (err error) {
		res, err = h.act.Node(key.Node).Sessions.RegenerateSessionTitle(ctx, &nodev1.RegenerateSessionTitleRequest{Name: "sessions/" + key.Session})
		return err
	}, h.attempt("无法自动生成标题", func() {
		h.act.PutSession(key.Node, res.GetSession())
		toast.Show(h.c, toast.Toast{Title: "会话标题已更新", Description: res.GetSession().GetTitle(), Tone: toast.Success, Duration: briefly})
	}))
}

// briefly is how long a toast of something done shows: the web's 2500 ms,
// enough to read a line.
const briefly = 2500 * time.Millisecond

// SetArchived archives the session or brings it back. Archiving offers to
// undo: in the sidebar's footer when it is on screen, else in a toast.
func SetArchived(c *ui.Context, key state.SessionKey, archived bool) {
	h := hosts[c]
	info := h.m.Session(key).Info.Peek()
	title := "无法取回"
	if archived {
		title = "无法归档"
	}
	h.update(key, title, &nodev1.UpdateSessionRequest{Archived: &archived}, func() {
		if !archived || h.undo.Offer(key.Node, info) {
			return
		}
		toast.Show(c, toast.Toast{Title: "已归档「" + info.GetTitle() + "」", Tone: toast.Success, Action: "撤销", OnAction: func() { SetArchived(c, key, false) }})
	})
}

// UndoArchive brings back the session archived last, while its undo is on
// offer.
func UndoArchive(c *ui.Context) {
	if o := hosts[c].undo.Take(); o != nil {
		SetArchived(c, state.KeyOf(o.Node, o.Session.GetName()), false)
	}
}

// Remove deletes the session once the person confirmed, when the settings
// ask to or a worktree may go with it, and calls removed once it is gone
// (removeSession).
func Remove(c *ui.Context, key state.SessionKey, removed func()) {
	h := hosts[c]
	info := h.m.Session(key).Info.Peek()
	remove := func(worktree bool) {
		h.scope.Do(func(ctx context.Context) error {
			_, err := h.act.Node(key.Node).Sessions.DeleteSession(ctx, &nodev1.DeleteSessionRequest{Name: info.GetName(), RemoveWorktree: worktree})
			return err
		}, h.attempt("无法删除会话", removed))
	}
	hasWorktree := info.GetWorktreePath() != ""
	if !h.set.ConfirmDelete.Peek() && !hasWorktree {
		remove(false)
		return
	}
	r := toast.Request{Title: "删除会话「" + info.GetTitle() + "」？", Description: "对话记录会一起删除，无法恢复。", Action: "删除", Destructive: true}
	if isDiscussion(info) {
		r.Title, r.Description = "删除讨论室「"+info.GetTitle()+"」？", "讨论室记录会被删除，参与者的子会话将保留并自动归档。"
	}
	if hasWorktree {
		place := info.GetWorktreeBranch()
		if place == "" {
			place = info.GetWorktreePath()
		}
		r.Option = &toast.Option{Label: "同时清理 Git Worktree 目录", Description: "仅在无未提交改动时安全移除（" + place + "）"}
	}
	toast.ConfirmWithOption(c, r, func(confirmed, checked bool) {
		if confirmed {
			remove(checked)
		}
	})
}

// CopyText copies text, and says done with it in a toast.
func CopyText(c *ui.Context, text, done string) {
	c.WriteClipboardThen(text, func(err error) {
		if err != nil {
			toast.Show(c, toast.Toast{Title: "无法复制", Description: err.Error(), Tone: toast.Error})
			return
		}
		toast.Show(c, toast.Toast{Title: done, Description: text, Tone: toast.Success, Duration: briefly})
	})
}

// openNative opens the session's agent's own CLI in a terminal of the
// workspace, and goes to it.
func (h *host) openNative(key state.SessionKey, info *nodev1.Session) {
	var res *nodev1.CreateTerminalResponse
	h.scope.Do(func(ctx context.Context) (err error) {
		res, err = h.act.Node(key.Node).Terminals.CreateTerminal(ctx, &nodev1.CreateTerminalRequest{Workspace: info.GetWorkspace(), Agent: info.GetAgent()})
		return err
	}, h.attempt("无法打开终端", func() {
		h.nav.Go(nav.Route{Page: nav.Terminal, Node: key.Node, Terminal: idOf(res.GetTerminal().GetName())})
	}))
}

// Fork makes a session from this one's context up to cutoff turns (0 for
// all of it), and shows it (handleFork).
func Fork(c *ui.Context, key state.SessionKey, cutoff int32, show func(state.SessionKey)) {
	h := hosts[c]
	var res *nodev1.ForkSessionResponse
	h.scope.Do(func(ctx context.Context) (err error) {
		res, err = h.act.Node(key.Node).Sessions.ForkSession(ctx, &nodev1.ForkSessionRequest{Session: "sessions/" + key.Session, CutoffTurn: cutoff})
		return err
	}, h.attempt("分叉会话失败", func() {
		h.act.PutSession(key.Node, res.GetSession())
		about := "基于最新上下文分叉"
		if cutoff > 0 {
			about = fmt.Sprintf("基于第 %d 轮上下文分叉", cutoff)
		}
		toast.Show(c, toast.Toast{Title: "已创建分叉会话", Description: about, Tone: toast.Success, Duration: briefly})
		show(state.KeyOf(key.Node, res.GetSession().GetName()))
	}))
}
