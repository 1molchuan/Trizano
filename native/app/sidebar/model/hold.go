package model

import (
	"cmp"
	"slices"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/state"
)

// HeldOrder stores ranks before folding and truncation. Only ordering and
// group membership use the snapshot. The tree and rows always use live data.
type HeldOrder map[state.SessionKey]position

type position struct {
	root, child int
	activity    int64
	status      StatusCat
}

func HoldOrder(nodes []NodeData, sort settings.SessionSort, unread func(Placed) bool) HeldOrder {
	all := ByKey(nodes)
	order := make(HeldOrder, len(all))
	var list []Placed
	for _, n := range nodes {
		list = append(list, n.Sessions...)
	}
	for i, p := range SortPlaced(list, sort) {
		order[p.S.Key] = position{root: i, activity: ms(p.Info.GetUpdateTime()), status: StatusOf(p, all, unread)}
	}
	for _, children := range BuildDelegationIndex(nodes, sort).ChildrenByParent {
		for i, p := range children {
			pos := order[p.S.Key]
			pos.child = i
			order[p.S.Key] = pos
		}
	}
	return order
}

func (order HeldOrder) apply(list []Placed, nested bool) {
	if order == nil {
		return
	}
	slices.SortStableFunc(list, func(a, b Placed) int {
		x, oldA := order[a.S.Key]
		y, oldB := order[b.S.Key]
		switch {
		case !oldA && !oldB:
			return cmp.Compare(ms(b.Info.GetCreateTime()), ms(a.Info.GetCreateTime()))
		case !oldA:
			return -1
		case !oldB:
			return 1
		case nested:
			return cmp.Compare(x.child, y.child)
		default:
			return cmp.Compare(x.root, y.root)
		}
	})
}

func (v *View) SetOrder(order HeldOrder) { v.order.Set(order) }
