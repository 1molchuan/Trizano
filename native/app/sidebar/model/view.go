package model

import (
	"maps"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/state"
)

// ViewState is what the sidebar shows of its lists: its filters, tree
// expansion, and each machine, workspace or group folded or opened past its
// first sessions. It is the page's SidebarView, which lives in memory only:
// the page keeps none of it in localStorage, so neither does this client.
type ViewState struct {
	// Order holds ordering while a hover-capable pointer stays in the list.
	Order HeldOrder
	// Folded is by FolderKey, and by "time/<id>" or "status/<id>" for a group.
	Folded map[string]bool
	// More is by the same keys: every session listed, not only the first Shown.
	More map[string]bool
	// ExpandedParents is the explicit expand or collapse of child sessions by
	// the user.
	ExpandedParents map[state.SessionKey]bool
	// ExtraChildren counts ordinary children requested beyond the device setting.
	ExtraChildren map[state.SessionKey]int
	// HiddenStatuses are the status buckets the filter hides.
	HiddenStatuses []StatusCat
	// HiddenAgents are the agent ids the filter hides.
	HiddenAgents []string
	// HiddenNodes are the machines the filter hides, by node id.
	HiddenNodes []string
	// ShowArchived lists archived sessions too, dimmed, to take back.
	ShowArchived bool
	// ListShut folds the whole list under the header away.
	ListShut bool
	// NodeFolded is by node id: a machine's workspaces folded under its label.
	NodeFolded map[string]bool
}

// FolderKey is the key of a workspace folder in Folded and More.
func FolderKey(node, workspace string) string { return node + "/" + workspace }

// FiltersActive reports whether any filter narrows the list: the filter
// button shows a dot and its menu a reset.
func (v ViewState) FiltersActive() bool {
	return len(v.HiddenStatuses) > 0 || len(v.HiddenAgents) > 0 || len(v.HiddenNodes) > 0 || v.ShowArchived
}

// View is the view state as signals, which only the main thread changes.
// Each map or slice is replaced whole on a change, so what a reader got stays
// as it was.
type View struct {
	order                     *ui.Signal[HeldOrder]
	folded, more, nodeFolded  *ui.Signal[map[string]bool]
	extraChildren             *ui.Signal[map[state.SessionKey]int]
	expandedParents           *ui.Signal[map[state.SessionKey]bool]
	hiddenStatuses            *ui.Signal[[]StatusCat]
	hiddenAgents, hiddenNodes *ui.Signal[[]string]
	showArchived, listShut    *ui.Signal[bool]
}

// NewView makes the view state of a window that has shown nothing yet.
func NewView() *View {
	return &View{
		order:           ui.NewSignalFunc[HeldOrder](nil, nil),
		folded:          ui.NewSignalFunc[map[string]bool](nil, nil),
		more:            ui.NewSignalFunc[map[string]bool](nil, nil),
		nodeFolded:      ui.NewSignalFunc[map[string]bool](nil, nil),
		extraChildren:   ui.NewSignalFunc[map[state.SessionKey]int](nil, nil),
		expandedParents: ui.NewSignalFunc[map[state.SessionKey]bool](nil, nil),
		hiddenStatuses:  ui.NewSignalFunc[[]StatusCat](nil, nil),
		hiddenAgents:    ui.NewSignalFunc[[]string](nil, nil),
		hiddenNodes:     ui.NewSignalFunc[[]string](nil, nil),
		showArchived:    ui.NewSignal(false),
		listShut:        ui.NewSignal(false),
	}
}

var (
	viewsMu sync.Mutex
	views   = map[*ui.Context]*View{}
)

// UseView returns the view state of the window whose view is being made,
// dropped as the window closes.
func UseView() *View {
	viewsMu.Lock()
	defer viewsMu.Unlock()
	c := ui.Current()
	if _, ok := views[c]; !ok {
		views[c] = NewView()
		screen.OnClose(c, func() { viewsMu.Lock(); delete(views, c); viewsMu.Unlock() })
	}
	return views[c]
}

// State reads the view state with Get, for a memo to follow it.
func (v *View) State() ViewState {
	return ViewState{
		Order:  v.order.Get(),
		Folded: v.folded.Get(), More: v.more.Get(), ExpandedParents: v.expandedParents.Get(), ExtraChildren: v.extraChildren.Get(),
		HiddenStatuses: v.hiddenStatuses.Get(), HiddenAgents: v.hiddenAgents.Get(), HiddenNodes: v.hiddenNodes.Get(),
		ShowArchived: v.showArchived.Get(), ListShut: v.listShut.Get(), NodeFolded: v.nodeFolded.Get(),
	}
}

// Peek reads the view state as it is, for an event handler.
func (v *View) Peek() ViewState {
	return ViewState{
		Order:  v.order.Peek(),
		Folded: v.folded.Peek(), More: v.more.Peek(), ExpandedParents: v.expandedParents.Peek(), ExtraChildren: v.extraChildren.Peek(),
		HiddenStatuses: v.hiddenStatuses.Peek(), HiddenAgents: v.hiddenAgents.Peek(), HiddenNodes: v.hiddenNodes.Peek(),
		ShowArchived: v.showArchived.Peek(), ListShut: v.listShut.Peek(), NodeFolded: v.nodeFolded.Peek(),
	}
}

// with sets key in a copy of m.
func with[K comparable, V any](m map[K]V, key K, v V) map[K]V {
	out := make(map[K]V, len(m)+1)
	for k, x := range m {
		out[k] = x
	}
	out[key] = v
	return out
}

// SetAllFolded folds or opens every listed folder at once.
func (v *View) SetAllFolded(keys []string, folded bool) {
	m := maps.Clone(v.folded.Peek())
	if m == nil {
		m = map[string]bool{}
	}
	for _, k := range keys {
		m[k] = folded
	}
	v.folded.Set(m)
}

func (v *View) ToggleFolded(key string) {
	v.folded.Set(with(v.folded.Peek(), key, !v.folded.Peek()[key]))
}

func (v *View) SetMore(key string, more bool) { v.more.Set(with(v.more.Peek(), key, more)) }

func (v *View) SetParentExpanded(key state.SessionKey, open bool) {
	v.expandedParents.Set(with(v.expandedParents.Peek(), key, open))
}

// ShowChildren reveals another page, or returns to the initial count.
func (v *View) ShowChildren(key state.SessionKey, more bool) {
	extra := v.extraChildren.Peek()
	next := 0
	if more {
		// Each press reveals twenty more ordinary children at this level.
		next = extra[key] + 20
	}
	v.extraChildren.Set(with(extra, key, next))
}

func (v *View) ToggleNodeFolded(node string) {
	v.nodeFolded.Set(with(v.nodeFolded.Peek(), node, !v.nodeFolded.Peek()[node]))
}

func (v *View) SetShowArchived(show bool) { v.showArchived.Set(show) }

func (v *View) ToggleListShut() { v.listShut.Set(!v.listShut.Peek()) }

// toggled hides what is shown and shows what is hidden.
func toggled[T comparable](list []T, value T) []T {
	if slices.Contains(list, value) {
		return slices.DeleteFunc(slices.Clone(list), func(x T) bool { return x == value })
	}
	return append(slices.Clone(list), value)
}

func (v *View) ToggleHiddenStatus(c StatusCat) {
	v.hiddenStatuses.Set(toggled(v.hiddenStatuses.Peek(), c))
}

func (v *View) ToggleHiddenAgent(agent string) {
	v.hiddenAgents.Set(toggled(v.hiddenAgents.Peek(), agent))
}

func (v *View) ToggleHiddenNode(node string) { v.hiddenNodes.Set(toggled(v.hiddenNodes.Peek(), node)) }

// ResetFilters shows everything again.
func (v *View) ResetFilters() {
	v.hiddenStatuses.Set(nil)
	v.hiddenAgents.Set(nil)
	v.hiddenNodes.Set(nil)
	v.showArchived.Set(false)
}
