package discussion

import (
	"context"
	"strings"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// What a workspace's modes can be done to: copied to be edited, put back to
// the built-in one, deleted. Each asks the node, and accepts for review the
// files it touched that were not waiting for review before (so that a mode
// made here does not show as a change to review).

// edit makes the call, and accepts the paths it touched that were not
// awaiting review; done then hears them. A failure at any step goes to
// failed.
func (r *Room) edit(failed func(error), call func(ctx context.Context) (touched []string, err error), done func(touched []string)) {
	node, ws := r.target()
	r.rv.Pending(r.scope, node, ws, func(before map[string]bool, err error) {
		if err != nil {
			failed(err)
			return
		}
		var touched []string
		r.scope.Do(func(ctx context.Context) (err error) {
			touched, err = call(ctx)
			return err
		}, func(err error) {
			if err != nil {
				failed(err)
				return
			}
			r.rv.AcceptUnreviewed(r.scope, node, ws, before, touched, func(err error) {
				if err != nil {
					failed(err)
					return
				}
				done(touched)
			})
		})
	})
}

// failing says a failure with the title of what was tried.
func (r *Room) failing(title string) func(error) { return func(err error) { r.fail(title, err) } }

func nameOf(m *nodev1.DiscussionMode) string {
	if m.GetTitle() != "" {
		return m.GetTitle()
	}
	return m.GetId()
}

// Override copies a built-in mode, or a user's, into the workspace to be
// edited there, and opens its script in the IDE.
func (r *Room) override(m *nodev1.DiscussionMode, fromUser bool) {
	req := toast.Request{
		Title:       "自定义此模式",
		Description: "将在当前仓库 .trizano/ 创建「" + nameOf(m) + "」的覆盖副本。后续内置模式更新不会自动合并，随时可「恢复默认」；已有讨论室不受影响。",
		Action:      "创建并编辑",
	}
	if fromUser {
		req.Title = "复制到当前仓库以编辑"
		req.Description = "将在当前仓库 .trizano/ 创建用户级模式「" + nameOf(m) + "」的副本，在这个仓库里替代用户级版本。之后对用户级版本的修改不会同步到这个副本，删除副本即可恢复使用用户级版本；已有讨论室不受影响。"
	}
	toast.Confirm(r.c, req, func(yes bool) {
		if !yes {
			return
		}
		node, ws := r.target()
		var res *nodev1.CreateDiscussionModeResponse
		r.edit(r.failing("无法创建覆盖副本"), func(ctx context.Context) ([]string, error) {
			var err error
			res, err = r.act.Node(node).Sessions.CreateDiscussionMode(ctx, &nodev1.CreateDiscussionModeRequest{Workspace: ws, From: m.GetId(), Override: true})
			return []string{res.GetManifestPath(), res.GetScriptPath()}, err
		}, func([]string) {
			r.Reload()
			r.hooks.EditMode(node, ws, res.GetScriptPath(), 0, res.GetId())
		})
	})
}

// removeMode deletes a workspace's mode, or its copy of a built-in one, once
// the person confirmed, and closes the tabs of what went with it.
func (r *Room) removeMode(m *nodev1.DiscussionMode, req toast.Request, fail string) {
	toast.Confirm(r.c, req, func(yes bool) {
		if !yes {
			return
		}
		node, ws := r.target()
		last := 0
		for _, info := range r.modes.Peek() {
			if info.GetSource() == "workspace" {
				last++
			}
		}
		r.edit(r.failing(fail), func(ctx context.Context) ([]string, error) {
			res, err := r.act.Node(node).Sessions.DeleteDiscussionMode(ctx, &nodev1.DeleteDiscussionModeRequest{Workspace: ws, Id: m.GetId()})
			return res.GetPaths(), err
		}, func(paths []string) {
			// The node removes the script, and the manifest too once the
			// workspace has no mode left: their tabs close.
			var closed []string
			for _, p := range paths {
				if strings.HasSuffix(p, ".star") || last == 1 {
					closed = append(closed, p)
				}
			}
			filespane.CloseTabs(r.c, editor.For(r.m), r.panes, layout.WsKey(node, ws), closed)
			r.Reload()
		})
	})
}

// restoreDefault takes a built-in mode's copy out of the workspace.
func (r *Room) restoreDefault(m *nodev1.DiscussionMode) {
	r.removeMode(m, toast.Request{
		Title: "恢复默认", Description: "将从 .trizano/discussion-modes.json 移除「" + nameOf(m) + "」的覆盖并恢复内置版本；已有讨论室不受影响。",
		Action: "恢复默认", Destructive: true,
	}, "无法恢复默认")
}

// deleteCustom deletes a mode the workspace made.
func (r *Room) deleteCustom(m *nodev1.DiscussionMode) {
	r.removeMode(m, toast.Request{
		Title: "删除模式", Description: "将从 .trizano/discussion-modes.json 删除「" + nameOf(m) + "」及其未被引用的脚本文件；已有讨论室不受影响。",
		Action: "删除", Destructive: true,
	}, "无法删除模式")
}

// editor opens a workspace mode's script in the IDE.
func (r *Room) editor(m *nodev1.DiscussionMode) {
	node, ws := r.target()
	r.hooks.EditMode(node, ws, ScriptPath(m.GetScript()), 0, m.GetId())
}

// repair opens what a broken mode fails on in the IDE.
func (r *Room) repair(info *nodev1.DiscussionModeInfo) {
	file, line := BrokenTarget(info.GetError())
	node, ws := r.target()
	r.hooks.EditMode(node, ws, file, line, info.GetMode().GetId())
}
