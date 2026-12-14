package layout

import (
	"slices"

	"github.com/1molchuan/trizano/native/app/annotations"
)

// PanesStorageKey is the page's key for the panes.
const PanesStorageKey = "trizano:panes:v1"

// maxLayouts is how many sessions' layouts are kept, the ones touched last: a
// layout is a few dozen bytes, and 200 sessions is months of use.
const maxLayouts = 200

// treeWidthDefault is the width of the files tree, in DIPs.
const treeWidthDefault = 240

// TreeSide is the side of the files pane the file tree sits on.
type TreeSide string

const (
	TreeLeft  TreeSide = "left"
	TreeRight TreeSide = "right"
)

// FilesState is what a workspace's files pane shows. The tabs and their
// selection belong to the workspace, not to a session, so every session of it
// finds the files as left.
type FilesState struct {
	Tabs []string
	// Active is the tab shown, "" with none.
	Active string
	// Preview is the one tab opened in preview mode (italic), replaced by the
	// next preview until pinned; "" with none.
	Preview   string
	Tree      bool
	TreeSide  TreeSide
	TreeWidth float64
	// Line is the line of the active file to show, 0 for none (lines count
	// from 1).
	Line int
	// LineNonce changes when a line is asked for, to ask again for the same.
	LineNonce int
	// HunkNonce changes when a file is opened or followed without a line, so
	// review mode scrolls to its first hunk.
	HunkNonce int
	// Col and EndCol, when EndCol is not 0, are the byte columns of the text on
	// Line to select, as a search result asks for it.
	Col, EndCol int
	// Quote is the transient selection for a jump to an annotation.
	Quote *annotations.Annotation
	// Reviewing is an explicit request from the IDE's review list or a
	// review action. Restored tabs always open as source.
	Reviewing bool
}

// DefaultFiles is what a workspace never opened a file in shows.
var DefaultFiles = FilesState{Tree: true, TreeSide: TreeRight, TreeWidth: treeWidthDefault}

// DiffScope is what the diff pane compares: "all", "staged", "unstaged",
// "session", "branch" or "commit:<sha>".
type DiffScope string

const DiffAll DiffScope = "all"

// layoutEntry is the layout of a session and when it was touched, in ms.
type layoutEntry struct {
	PaneLayout
	Touched int64
}

// panesState is what the panes keep across runs, as stored.
type panesState struct {
	layouts        map[string]layoutEntry
	lastLayout     PaneLayout
	followAgent    map[string]bool
	files          map[string]FilesState
	terminals      map[string]string
	browserTabs    map[string]string
	terminalShells map[string]string
	diffScope      map[string]DiffScope
	diffBase       map[string]string
	tasksClearedAt map[string]int64
}

// The page's JSON, whose fields come in the order the page writes them.

type columnJSON struct {
	ID     int     `json:"id"`
	Panes  []Kind  `json:"panes"`
	Active Kind    `json:"active"`
	Width  float64 `json:"width"`
}

type layoutJSON struct {
	Columns    []columnJSON `json:"columns"`
	Maximized  *Kind        `json:"maximized"`
	LastColumn int          `json:"lastColumn"`
	Touched    *int64       `json:"touched,omitempty"`
}

type filesJSON struct {
	Tabs      []string `json:"tabs"`
	Active    *string  `json:"active"`
	Preview   string   `json:"preview,omitempty"`
	Tree      bool     `json:"tree"`
	TreeSide  TreeSide `json:"treeSide"`
	TreeWidth float64  `json:"treeWidth"`
	Line      int      `json:"line,omitempty"`
	LineNonce int      `json:"lineNonce,omitempty"`
	HunkNonce int      `json:"hunkNonce,omitempty"`
}

type panesJSON struct {
	Layouts        map[string]layoutJSON `json:"layouts"`
	LastLayout     layoutJSON            `json:"lastLayout"`
	FollowAgent    map[string]bool       `json:"followAgent"`
	Files          map[string]filesJSON  `json:"files"`
	Terminals      map[string]*string    `json:"terminals"`
	BrowserTabs    map[string]*string    `json:"browserTabs"`
	TerminalShells map[string]string     `json:"terminalShells"`
	DiffScope      map[string]DiffScope  `json:"diffScope"`
	DiffBase       map[string]string     `json:"diffBase"`
	TasksClearedAt map[string]int64      `json:"tasksClearedAt"`
}

// orNull is a pointer to s, nil for "", which the page stores as null.
func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func layoutOut(l PaneLayout, touched *int64) layoutJSON {
	out := layoutJSON{Columns: make([]columnJSON, len(l.Columns)), LastColumn: l.LastColumn, Touched: touched}
	for i, c := range l.Columns {
		out.Columns[i] = columnJSON{c.ID, c.Panes, c.Active, c.Width}
	}
	if l.Maximized != "" {
		out.Maximized = &l.Maximized
	}
	return out
}

// jsonOf is the text the panes are stored as.
func (s panesState) jsonOf() string {
	out := panesJSON{
		Layouts:        map[string]layoutJSON{},
		LastLayout:     layoutOut(s.lastLayout, nil),
		FollowAgent:    s.followAgent,
		Files:          map[string]filesJSON{},
		Terminals:      map[string]*string{},
		BrowserTabs:    map[string]*string{},
		TerminalShells: s.terminalShells,
		DiffScope:      s.diffScope,
		DiffBase:       s.diffBase,
		TasksClearedAt: s.tasksClearedAt,
	}
	for k, e := range s.layouts {
		out.Layouts[k] = layoutOut(e.PaneLayout, &e.Touched)
	}
	for k, f := range s.files {
		out.Files[k] = filesJSON{slices.Concat([]string{}, f.Tabs), orNull(f.Active), f.Preview, f.Tree, f.TreeSide, f.TreeWidth, f.Line, f.LineNonce, f.HunkNonce}
	}
	for k, v := range s.terminals {
		out.Terminals[k] = orNull(v)
	}
	for k, v := range s.browserTabs {
		out.BrowserTabs[k] = orNull(v)
	}
	return jsonText(out)
}

func isKind(v any) (Kind, bool) {
	s, _ := str(v)
	return Kind(s), slices.Contains(Kinds, Kind(s))
}

// columnFrom reads a stored column; one kept before columns had tabs (its
// panes stacked, with heights) shows its bottom pane.
func columnFrom(v any) (Column, bool) {
	m, ok := record(v)
	if !ok {
		return Column{}, false
	}
	id, okID := num(m["id"])
	width, okWidth := num(m["width"])
	names, okPanes := strs(m["panes"])
	if !okID || !okWidth || !okPanes {
		return Column{}, false
	}
	var panes []Kind
	for _, n := range names {
		if slices.Contains(Kinds, Kind(n)) {
			panes = append(panes, Kind(n))
		}
	}
	if len(panes) == 0 {
		return Column{}, false
	}
	active, ok := isKind(m["active"])
	if !ok || !slices.Contains(panes, active) {
		active = panes[len(panes)-1]
	}
	return Column{int(id), panes, active, width}, true
}

// layoutFrom reads a stored layout, its maximized pane the one its column
// shows.
func layoutFrom(v any) (PaneLayout, bool) {
	m, ok := record(v)
	if !ok {
		return PaneLayout{}, false
	}
	list, okList := m["columns"].([]any)
	last, okLast := num(m["lastColumn"])
	if !okList || !okLast {
		return PaneLayout{}, false
	}
	var columns []Column
	for _, raw := range list {
		if c, ok := columnFrom(raw); ok {
			columns = append(columns, c)
		}
	}
	columns = columns[:min(len(columns), MaxColumns)]
	maximized, ok := isKind(m["maximized"])
	if !ok || !slices.ContainsFunc(columns, func(c Column) bool { return slices.Contains(c.Panes, maximized) }) {
		maximized = ""
	}
	for i, c := range columns {
		if maximized != "" && slices.Contains(c.Panes, maximized) {
			columns[i].Active = maximized
		}
	}
	return PaneLayout{columns, maximized, max(0, min(int(last), len(columns)-1))}, true
}

func filesFrom(v any) (FilesState, bool) {
	m, ok := record(v)
	if !ok {
		return FilesState{}, false
	}
	tabs, okTabs := strs(m["tabs"])
	active, isString := str(m["active"])
	preview, okPreview := str(m["preview"])
	tree, okTree := m["tree"].(bool)
	width, okWidth := num(m["treeWidth"])
	if !okTabs || (m["active"] != nil && !isString) || (m["preview"] != nil && !okPreview) || !okTree || !okWidth {
		return FilesState{}, false
	}
	// A file state kept before the tree had a side has none; the tree is then on
	// the right, where it started.
	side := TreeRight
	if s, _ := str(m["treeSide"]); s == string(TreeLeft) {
		side = TreeLeft
	}
	line, _ := num(m["line"])
	lineNonce, _ := num(m["lineNonce"])
	hunkNonce, _ := num(m["hunkNonce"])
	return FilesState{Tabs: tabs, Active: active, Preview: preview, Tree: tree, TreeSide: side, TreeWidth: width,
		Line: int(line), LineNonce: int(lineNonce), HunkNonce: int(hunkNonce)}, true
}

// entriesOf are the entries of a stored record that read accepts.
func entriesOf[T any](v any, read func(any) (T, bool)) map[string]T {
	out := map[string]T{}
	m, _ := record(v)
	for k, x := range m {
		if t, ok := read(x); ok {
			out[k] = t
		}
	}
	return out
}

// nullableStr reads a string or null, which is "".
func nullableStr(v any) (string, bool) {
	if v == nil {
		return "", true
	}
	return str(v)
}

// panesOf reads the stored panes, keeping what has the shape this version
// reads.
func panesOf(raw any) (panesState, bool) {
	m, ok := record(raw)
	if !ok {
		return panesState{}, false
	}
	s := panesState{
		layouts: entriesOf(m["layouts"], func(x any) (layoutEntry, bool) {
			l, ok := layoutFrom(x)
			rec, _ := record(x)
			touched, okTouched := num(rec["touched"])
			return layoutEntry{l, int64(touched)}, ok && okTouched
		}),
		followAgent:    entriesOf(m["followAgent"], func(x any) (bool, bool) { b, ok := x.(bool); return b, ok }),
		files:          entriesOf(m["files"], filesFrom),
		terminals:      entriesOf(m["terminals"], nullableStr),
		browserTabs:    entriesOf(m["browserTabs"], nullableStr),
		terminalShells: entriesOf(m["terminalShells"], str),
		diffScope:      entriesOf(m["diffScope"], func(x any) (DiffScope, bool) { s, ok := str(x); return DiffScope(s), ok }),
		diffBase:       entriesOf(m["diffBase"], str),
		tasksClearedAt: entriesOf(m["tasksClearedAt"], func(x any) (int64, bool) { f, ok := num(x); return int64(f), ok }),
	}
	s.lastLayout, _ = layoutFrom(m["lastLayout"])
	s.lastLayout.Maximized = ""
	return s, true
}
