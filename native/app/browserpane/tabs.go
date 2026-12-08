package browserpane

import (
	"net/url"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// Preset is a size the page is shown at (ForwardViewportPreset).
type Preset string

const (
	Auto    Preset = "auto"
	Mobile  Preset = "mobile"
	Tablet  Preset = "tablet"
	Desktop Preset = "desktop"
)

// Viewport is a preset's size, in the page's pixels, with the pixel ratio
// and whether it is a phone's (VIEWPORT_PRESETS); Auto has none.
type Viewport struct {
	ID            Preset
	Label         string
	Width, Height uint32
	DPR           float32
	Mobile        bool
}

// Viewports are the presets the toolbar offers, in its order.
var Viewports = []Viewport{
	{ID: Auto, Label: "自动"},
	{ID: Mobile, Label: "手机 390×844", Width: 390, Height: 844, DPR: 2, Mobile: true},
	{ID: Tablet, Label: "平板 820×1180", Width: 820, Height: 1180, DPR: 2, Mobile: true},
	{ID: Desktop, Label: "桌面 1280×800", Width: 1280, Height: 800, DPR: 1},
}

func viewportOf(id Preset) Viewport {
	for _, v := range Viewports {
		if v.ID == id {
			return v
		}
	}
	return Viewports[0]
}

// ForwardState is what a forwarded tab shows: the address asked for, the
// one the page reports, and the page's title and history.
type ForwardState struct {
	Src, URL, Title         string
	CanGoBack, CanGoForward bool
	// Nonce counts the navigations asked for, each loading the page anew.
	Nonce  int
	Preset Preset
}

// ForwardTab is a tab of a desktop's forward of a node's port, which only
// this window has (forwardTabs.ts): "forward:<node>:<port>", disjoint from
// the node's own "tabs/<id>".
type ForwardTab struct {
	ID, Node string
	Port     int
	Info     *ui.Signal[ForwardState]
}

var forwards = map[string]*ui.Signal[[]*ForwardTab]{}

// Forwards are the forwarded tabs of a node, in the order they were
// opened. Call it on the main thread.
func Forwards(node string) *ui.Signal[[]*ForwardTab] {
	sig, ok := forwards[node]
	if !ok {
		sig = ui.NewSignalFunc[[]*ForwardTab](nil, nil)
		forwards[node] = sig
	}
	return sig
}

func forwardID(node string, port int) string { return "forward:" + node + ":" + strconv.Itoa(port) }

func isForward(id string) bool { return len(id) > 8 && id[:8] == "forward:" }

// openForward adds the tab of a port, or with navigate takes the one there
// is to the address; it returns the tab's id.
func openForward(node string, port int, addr, title string, navigate bool) string {
	id := forwardID(node, port)
	sig := Forwards(node)
	for _, t := range sig.Peek() {
		if t.ID == id {
			if navigate {
				navigateForward(t, addr)
			}
			return id
		}
	}
	sig.Set(append(append([]*ForwardTab(nil), sig.Peek()...), &ForwardTab{ID: id, Node: node, Port: port,
		Info: ui.NewSignal(ForwardState{Src: addr, URL: addr, Title: title, Nonce: 1, Preset: Auto})}))
	return id
}

// navigateForward loads addr in the tab anew.
func navigateForward(t *ForwardTab, addr string) {
	st := t.Info.Peek()
	st.Src, st.URL, st.Nonce = addr, addr, st.Nonce+1
	t.Info.Set(st)
}

func removeForward(node, id string) {
	sig := Forwards(node)
	next := make([]*ForwardTab, 0, len(sig.Peek()))
	for _, t := range sig.Peek() {
		if t.ID != id {
			next = append(next, t)
		}
	}
	sig.Set(next)
}

// label is a tab's name (formatTabLabel): its title, else "新标签页" for a
// blank one, else its address without the scheme and the root path.
func label(title, addr string) string {
	switch {
	case title != "":
		return title
	case addr == "" || addr == "about:blank":
		return "新标签页"
	}
	u, err := url.Parse(addr)
	if err != nil || u.Scheme == "" {
		return addr
	}
	if p := u.EscapedPath(); p != "" && p != "/" {
		return u.Host + p
	}
	return u.Host
}
