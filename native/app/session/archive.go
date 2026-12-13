package session

import (
	"context"
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/sidebar/model"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// SetArchived handles the row button, which confirms inline, and restores.
func SetArchived(c *ui.Context, key state.SessionKey, archived bool) {
	h := hosts[c]
	if archived {
		h.archive(key, model.ArchiveTree)
		return
	}
	h.update(key, "无法取回", &nodev1.UpdateSessionRequest{Archived: &archived}, nil)
}

func ArchiveOnly(c *ui.Context, key state.SessionKey) { hosts[c].askArchive(key, model.ArchiveOnly) }

func (h *host) askArchive(key state.SessionKey, mode model.ArchiveMode) {
	if !h.set.ConfirmArchive.Peek() {
		h.archive(key, mode)
		return
	}
	info := h.m.Session(key).Info.Peek()
	toast.Confirm(h.c, toast.Request{Title: "归档「" + info.GetTitle() + "」？", Action: "归档"}, func(yes bool) {
		if yes {
			h.archive(key, mode)
		}
	})
}

func (h *host) archive(key state.SessionKey, mode model.ArchiveMode) {
	nodes := model.Snapshot(h.m.Nodes.Peek())
	if root, exists := model.ByKey(nodes)[key]; exists {
		Archive(h.c, model.PlanArchive(nodes, []model.Placed{root}, mode))
	}
}

// Archive applies one confirmed plan and offers the successful part as one undo.
func Archive(c *ui.Context, plan model.ArchivePlan) {
	h := hosts[c]
	if skipped := plan.Skipped(); skipped != "" {
		toast.Show(c, toast.Toast{Title: skipped})
	}
	h.changeArchive(plan, true)
}

func (h *host) changeArchive(plan model.ArchivePlan, archive bool) {
	var done []model.Placed
	h.scope.Do(func(ctx context.Context) error {
		update := func(p model.Placed, value bool) error {
			node := p.S.Key.Node
			res, err := h.act.Node(node).Sessions.UpdateSession(ctx, &nodev1.UpdateSessionRequest{Name: p.Info.GetName(), Archived: &value})
			if err != nil {
				return fmt.Errorf("「%s」%w", p.Info.GetTitle(), err)
			}
			h.scope.Post(func() { h.act.PutSession(node, res.GetSession()) })
			return nil
		}
		restore := func(p model.Placed) {
			if err := update(p, false); err != nil {
				h.scope.Post(func() {
					toast.Show(h.c, toast.Toast{Title: "无法取回", Description: err.Error(), Tone: toast.Error})
				})
			}
		}
		for _, p := range plan.Targets {
			if !archive {
				restore(p)
				continue
			}
			if err := update(p, true); err != nil {
				return err
			}
			done = append(done, p)
			for _, child := range plan.Restore[p.S.Key] {
				restore(child)
			}
		}
		return nil
	}, func(err error) {
		if err != nil {
			toast.Show(h.c, toast.Toast{Title: "无法归档", Description: err.Error(), Tone: toast.Error})
		}
		if archive && len(done) > 0 && !h.undo.OfferBatch(done) {
			o := h.undo.Pending.Peek()
			// The toast quotes as the web's toast does, the footer as its footer.
			label := o.Label()
			if len(done) == 1 {
				label = "已归档「" + o.Session.GetTitle() + "」"
			}
			toast.Show(h.c, toast.Toast{Title: label, Tone: toast.Success, Duration: model.UndoDuration, Action: "撤销", OnAction: func() {
				if h.undo.Pending.Peek() == o {
					UndoArchive(h.c)
				}
			}})
		}
	})
}

// UndoArchive restores parents before their descendants.
func UndoArchive(c *ui.Context) {
	h := hosts[c]
	if o := h.undo.Take(); o != nil {
		slices.Reverse(o.Batch)
		h.changeArchive(model.ArchivePlan{Targets: o.Batch}, false)
	}
}
