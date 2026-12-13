package layout

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/store"
)

// IDEView is a view of the IDE window's primary sidebar.
type IDEView string

const (
	IDEFiles      IDEView = "files"
	IDESearch     IDEView = "search"
	IDEReview     IDEView = "review"
	IDEGit        IDEView = "git"
	IDEExtensions IDEView = "extensions"
)

// ideViews are the views, in the activity bar's order.
var ideViews = []IDEView{IDEFiles, IDESearch, IDEReview, IDEGit, IDEExtensions}

// ideLayoutKey is where the web keeps the IDE window's geometry (layout.ts):
// the view, whether the sidebar shows, and the sizes dragged, as one object.
const ideLayoutKey = "trizano:ide-layout:v1"

// The sizes the IDE window starts with, as the web's DEFAULT_GEOMETRY.
const (
	ideSidebarWidth = 260
	ideAuxWidth     = 420
	idePanelHeight  = 260
)

// IDE is the IDE window's layout: which view the primary sidebar shows,
// whether the sidebars and the bottom panel are open, and their sizes. The
// geometry is stored; whether the secondary sidebar and the panel are open
// starts from the settings each run (useIdeLayout).
type IDE struct {
	st                                  *store.Store
	View                                *ui.Signal[IDEView]
	Sidebar, Aux, Panel                 *ui.Signal[bool]
	SidebarWidth, AuxWidth, PanelHeight *ui.Signal[float64]
}

type ideGeometry struct {
	View         IDEView `json:"view"`
	Sidebar      bool    `json:"sidebar"`
	SidebarWidth float64 `json:"sidebarWidth"`
	AuxWidth     float64 `json:"auxWidth"`
	PanelHeight  float64 `json:"panelHeight"`
}

var (
	ideMu sync.Mutex
	ides  = map[*ui.Context]*IDE{}
)

// UseIDE returns the window's IDE layout, made on the first call: aux and
// panel are the settings' defaults for the secondary sidebar and the panel.
func UseIDE(st *store.Store, aux, panel bool) *IDE {
	ideMu.Lock()
	defer ideMu.Unlock()
	c := ui.Current()
	if l, ok := ides[c]; ok {
		return l
	}
	g := ideGeometry{IDEFiles, true, ideSidebarWidth, ideAuxWidth, idePanelHeight}
	// What is stored counts only when every member is of the type it has.
	if raw, ok := st.Local.Get(ideLayoutKey); ok {
		var read ideGeometry
		var shape map[string]json.RawMessage
		if json.Unmarshal([]byte(raw), &read) == nil && json.Unmarshal([]byte(raw), &shape) == nil && len(shape) >= 5 && slices.Contains(ideViews, read.View) {
			g = read
		}
	}
	l := &IDE{st: st,
		View: ui.NewSignal(g.View), Sidebar: ui.NewSignal(g.Sidebar), Aux: ui.NewSignal(aux), Panel: ui.NewSignal(panel),
		SidebarWidth: ui.NewSignal(g.SidebarWidth), AuxWidth: ui.NewSignal(g.AuxWidth), PanelHeight: ui.NewSignal(g.PanelHeight),
	}
	ides[c] = l
	ui.OnCleanup(func() {
		ideMu.Lock()
		defer ideMu.Unlock()
		delete(ides, c)
	})
	return l
}

// save stores the geometry.
func (l *IDE) save() {
	l.st.Local.Set(ideLayoutKey, jsonText(ideGeometry{l.View.Peek(), l.Sidebar.Peek(), l.SidebarWidth.Peek(), l.AuxWidth.Peek(), l.PanelHeight.Peek()}))
}

// Show shows a view in the primary sidebar; the view shown already folds the
// sidebar away.
func (l *IDE) Show(v IDEView) {
	if l.Sidebar.Peek() && l.View.Peek() == v {
		l.Sidebar.Set(false)
	} else {
		l.View.Set(v)
		l.Sidebar.Set(true)
	}
	l.save()
}

// Open shows a view in the primary sidebar, opening the sidebar if it is
// folded, but never folding it.
func (l *IDE) Open(v IDEView) {
	l.View.Set(v)
	l.Sidebar.Set(true)
	l.save()
}

// Toggle opens or folds the primary sidebar, the secondary sidebar or the
// bottom panel.
func (l *IDE) Toggle(part *ui.Signal[bool]) {
	part.Set(!part.Peek())
	l.save()
}

// Set changes a part, a dragged size or whether a bar is open, and stores.
func Set[T comparable](l *IDE, sig *ui.Signal[T], v T) {
	sig.Set(v)
	l.save()
}
