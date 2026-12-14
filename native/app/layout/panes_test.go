package layout

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/1molchuan/trizano/native/app/store"
)

// harness is panes over a memory store with a clock, and the editor buffers
// they let go of.
type harness struct {
	*Panes
	st     *store.Store
	clock  *clock
	closed []string
}

func newPanesOn(st *store.Store) *harness {
	h := &harness{st: st, clock: &clock{}}
	h.Panes = NewPanes(st, h.clock.after, func(wsKey, path string) { h.closed = append(h.closed, wsKey+" "+path) })
	return h
}

func newPanes() *harness { return newPanesOn(store.NewMemory()) }

// panesOf lists the panes of each column.
func columnPanes(l PaneLayout) [][]Kind {
	var out [][]Kind
	for _, c := range l.Columns {
		out = append(out, c.Panes)
	}
	return out
}

func columnIDs(l PaneLayout) []int {
	var out []int
	for _, c := range l.Columns {
		out = append(out, c.ID)
	}
	return out
}

func TestPanes(t *testing.T) {
	t.Run("opens panes as tabs of the last used column, each shown in turn with the whole height", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Tasks)
		p.Open("a", Files)
		eq(t, p.Layout("a").Columns, []Column{{0, []Kind{Tasks, Files}, Files, 0}})
		p.Open("a", Terminal)
		p.Open("a", Diff)
		p.Open("a", Sidechat)
		eq(t, len(p.Layout("a").Columns), 1)
		eq(t, p.Layout("a").Columns[0].Panes, []Kind{Tasks, Files, Terminal, Diff, Sidechat})
		eq(t, p.Layout("a").Columns[0].Active, Sidechat)
		eq(t, p.IsShown("a", Sidechat), true)
		eq(t, p.IsShown("a", Files), false)
		p.Open("a", Files)
		eq(t, p.Layout("a").Columns[0].Active, Files)
		eq(t, len(p.Layout("a").Columns[0].Panes), 5)
	})

	t.Run("splits a tab into a column of its own and moves tabs between the two", func(t *testing.T) {
		one := Placed(Placed(EmptyLayout, Diff), Terminal)
		eq(t, CanMoveToOtherColumn(Placed(EmptyLayout, Diff), Diff), false)
		two := Moved(one, Terminal)
		eq(t, two.Columns, []Column{{0, []Kind{Diff}, Diff, 0}, {1, []Kind{Terminal}, Terminal, 0}})
		eq(t, two.LastColumn, 1)
		// A new pane joins the column last used.
		col := Placed(two, Files).Columns[1]
		eq(t, col.Panes, []Kind{Terminal, Files})
		eq(t, col.Active, Files)
		// Moving a column's last tab away merges the columns.
		merged := Moved(two, Diff)
		eq(t, merged.Columns, []Column{{1, []Kind{Terminal, Diff}, Diff, 0}})
		eq(t, merged.LastColumn, 0)
	})

	t.Run("shows the next tab when the shown one closes, the one before at the end", func(t *testing.T) {
		p := newPanes()
		column := func() Column { return p.Layout("a").Columns[0] }
		p.Open("a", Tasks)
		p.Open("a", Files)
		p.Open("a", Diff)
		p.Open("a", Files)
		p.Close("a", Files)
		eq(t, column().Panes, []Kind{Tasks, Diff})
		eq(t, column().Active, Diff)
		p.Close("a", Diff)
		eq(t, column().Panes, []Kind{Tasks})
		eq(t, column().Active, Tasks)
	})

	t.Run("reads layouts kept before columns had tabs, showing each column's bottom pane", func(t *testing.T) {
		st := store.NewMemory()
		st.Local.Set(PanesStorageKey, `{
			"layouts": {
				"a": {"columns": [
					{"id": 0, "panes": ["tasks", "files"], "heights": [0.5, 0.5], "width": 0},
					{"id": 1, "panes": ["diff", "terminal"], "heights": [0.3, 0.7], "width": 420}
				], "maximized": "diff", "lastColumn": 1, "touched": 5},
				"broken": {"columns": "no", "touched": 1}
			},
			"lastLayout": {"columns": [{"id": 0, "panes": ["terminal", "nonsense"], "heights": [1, 0], "width": 0}], "maximized": "terminal", "lastColumn": 3}
		}`)
		p := newPanesOn(st)
		a := p.Layout("a")
		eq(t, a.Columns, []Column{{0, []Kind{Tasks, Files}, Files, 0}, {1, []Kind{Diff, Terminal}, Diff, 420}})
		eq(t, a.Maximized, Diff)
		_, ok := p.layouts.peek("broken")
		eq(t, ok, false)
		eq(t, p.lastLayout.Peek(), PaneLayout{[]Column{{0, []Kind{Terminal}, Terminal, 0}}, "", 0})
	})

	t.Run("keeps one pane of a kind and remembers its column as the last used", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Terminal)
		p.MoveToOtherColumn("a", Terminal)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Terminal}})
		p.Open("a", Files)
		p.MoveToOtherColumn("a", Files)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Terminal}, {Files}})
		p.Open("a", Terminal)
		eq(t, p.Layout("a").LastColumn, 0)
		p.Open("a", Diff)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Terminal, Diff}, {Files}})
	})

	t.Run("removes a column left empty and keeps the last used one pointing at the same column", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Tasks)
		p.Open("a", Files)
		p.MoveToOtherColumn("a", Files)
		p.Toggle("a", Tasks)
		l := p.Layout("a")
		eq(t, columnPanes(l), [][]Kind{{Files}})
		eq(t, l.LastColumn, 0)
		p.Close("a", Files)
		l = p.Layout("a")
		eq(t, len(l.Columns), 0)
		eq(t, l.Maximized, Kind(""))
		eq(t, l.LastColumn, 0)
	})

	t.Run("keeps a column's id when the column before it goes, so its panes stay mounted", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Files)
		p.Open("a", Terminal)
		p.MoveToOtherColumn("a", Terminal)
		eq(t, columnIDs(p.Layout("a")), []int{0, 1})
		p.Close("a", Files)
		eq(t, columnIDs(p.Layout("a")), []int{1})
		p.Open("a", Diff)
		p.MoveToOtherColumn("a", Diff)
		eq(t, columnIDs(p.Layout("a")), []int{1, 0})
	})

	t.Run("keeps a maximized column maximized with the tab opened in it, and restores it for another column", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Terminal)
		p.Maximize("a", Terminal)
		p.Open("a", Terminal)
		eq(t, p.Layout("a").Maximized, Terminal)
		p.OpenFile("a", "local/w", "README.md", 0)
		eq(t, p.Layout("a").Maximized, Files)
		eq(t, p.Layout("a").Columns[0].Active, Files)
		p.MoveToOtherColumn("a", Files)
		p.Maximize("a", Terminal)
		p.Open("a", Files)
		eq(t, p.Layout("a").Maximized, Kind(""))
	})

	t.Run("toggles a pane that is open but off screen into view instead of closing it", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Files)
		p.Open("a", Terminal)
		p.MoveToOtherColumn("a", Terminal)
		p.SetMode("a", ModeOverlay)
		p.Toggle("a", Files)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Files}, {Terminal}})
		eq(t, p.Layout("a").LastColumn, 0)
		p.Maximize("a", Files)
		p.Toggle("a", Terminal)
		eq(t, p.Layout("a").Maximized, Kind(""))
		eq(t, p.Layout("a").LastColumn, 1)
		p.Toggle("a", Terminal)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Files}})
	})

	t.Run("opens the transient launcher when empty, collapses open panes, and restores them on toggleArea", func(t *testing.T) {
		p := newPanes()
		p.ToggleArea("a")
		eq(t, len(p.Layout("a").Columns), 0)
		eq(t, p.View("a").Launcher, true)
		eq(t, p.View("a").Away, false)
		// Toggling again collapses the launcher cleanly.
		p.ToggleArea("a")
		eq(t, p.View("a").Launcher, false)
		eq(t, p.View("a").Away, true)

		// Opening a pane clears the launcher and persists the layout.
		p.Open("a", Files)
		p.Open("a", Terminal)
		p.Maximize("a", Terminal)
		p.ToggleArea("a")
		eq(t, p.View("a").Away, true)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Files, Terminal}})
		eq(t, p.Layout("a").Maximized, Kind(""))
		eq(t, p.IsShown("a", Terminal), false)
		// A pane's own toggle brings them back too, rather than closing it.
		p.Toggle("a", Files)
		eq(t, p.View("a").Away, false)
		eq(t, p.IsShown("a", Files), true)
		// Opening the launcher while tabs exist hides the active tab in lastColumn so toggling switches back to it.
		p.OpenLauncher("a")
		eq(t, p.IsShown("a", Files), false)
		p.Toggle("a", Files)
		eq(t, p.View("a").Launcher, false)
		eq(t, p.IsShown("a", Files), true)
		p.ToggleArea("a")
		p.ToggleArea("a")
		eq(t, p.View("a").Away, false)
		eq(t, p.View("a").Latest, Files)
		eq(t, columnPanes(p.Layout("a")), [][]Kind{{Files, Terminal}})
	})

	t.Run("maximizes the pane opened last, bringing the panes back, and restores it", func(t *testing.T) {
		p := newPanes()
		p.ToggleMaximized("a")
		eq(t, p.Layout("a").Maximized, Kind(""))
		p.Open("a", Diff)
		p.Open("a", Tasks)
		p.SetAway("a", true)
		p.ToggleMaximized("a")
		eq(t, p.Layout("a").Maximized, Tasks)
		eq(t, p.View("a").Away, false)
		p.ToggleMaximized("a")
		eq(t, p.Layout("a").Maximized, Kind(""))
	})

	t.Run("maximizes and forgets it when the pane closes", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Terminal)
		p.Maximize("a", Terminal)
		eq(t, p.Layout("a").Maximized, Terminal)
		p.Close("a", Terminal)
		eq(t, p.Layout("a").Maximized, Kind(""))
	})

	t.Run("keeps the columns' widths a drag ends with", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Tasks)
		p.Open("a", Files)
		p.MoveToOtherColumn("a", Files)
		p.ResizeColumns("a", []float64{380, 420})
		l := p.Layout("a")
		eq(t, []float64{l.Columns[0].Width, l.Columns[1].Width}, []float64{380, 420})
	})

	t.Run("opens a file once and switches to it; closing picks a neighbor", func(t *testing.T) {
		p := newPanes()
		p.OpenFile("a", "local/w", "README.md", 0)
		p.OpenFile("a", "local/w", "src/main.go", 3)
		p.OpenFile("a", "local/w", "README.md", 0)
		files := func() FilesState { f, _ := p.files.peek("local/w"); return f }
		eq(t, files().Tabs, []string{"README.md", "src/main.go"})
		eq(t, files().Active, "README.md")
		eq(t, files().Line, 0)
		eq(t, p.Layout("a").Columns[0].Panes, []Kind{Files})
		p.OpenFile("a", "local/w", "src/main.go", 3)
		eq(t, files().Line, 3)
		p.CloseFile("local/w", "src/main.go")
		eq(t, files().Tabs, []string{"README.md"})
		eq(t, files().Active, "README.md")
		p.CloseFile("local/w", "README.md")
		eq(t, len(files().Tabs), 0)
		eq(t, files().Active, "")
	})

	t.Run("opens a new conversation with the last layout", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Terminal)
		p.Open("a", Diff)
		eq(t, p.Layout("b").Columns[0].Panes, []Kind{Terminal, Diff})
		p.Close("b", Diff)
		eq(t, p.Layout("a").Columns[0].Panes, []Kind{Terminal, Diff})
		eq(t, p.lastLayout.Peek().Columns[0].Panes, []Kind{Terminal})
		p.Maximize("b", Terminal)
		c := p.Layout("c")
		eq(t, columnPanes(c), [][]Kind{{Terminal}})
		eq(t, c.Maximized, Kind(""))
	})

	t.Run("keeps the 200 conversations touched last", func(t *testing.T) {
		p := newPanes()
		for i := range 205 {
			p.now = func() int64 { return int64(1000 + i) }
			p.Open(fmt.Sprintf("s%d", i), Tasks)
		}
		scopes := p.layouts.keys()
		eq(t, len(scopes), 200)
		eq(t, slices.Contains(scopes, "s4"), false)
		eq(t, slices.Contains(scopes, "s5"), true)
	})

	t.Run("saves once, 300ms after the changes, and loads it back", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Terminal)
		p.SetDiffScope("local/w", "staged")
		_, stored := p.st.Local.Get(PanesStorageKey)
		eq(t, stored, false)
		p.clock.advance(300 * time.Millisecond)
		again := newPanesOn(p.st)
		eq(t, again.Layout("a").Columns[0].Panes, []Kind{Terminal})
		eq(t, again.DiffScope("local/w"), DiffScope("staged"))
	})

	t.Run("saves at once when the page goes away within the 300ms", func(t *testing.T) {
		p := newPanes()
		p.Open("a", Files)
		p.Flush()
		eq(t, newPanesOn(p.st).Layout("a").Columns[0].Panes, []Kind{Files})
	})

	t.Run("tracks followAgent across followFile, manual tab switches in the IDE window, and re-enabling", func(t *testing.T) {
		p := newPanes()
		key := "local/w"
		files := func() FilesState { f, _ := p.files.peek(key); return f }
		leave := p.ShowIDE(key, "a")

		// Agent changes cannot take focus until the user opts in.
		eq(t, p.FollowAgent("a"), false)
		p.FollowFile("a", key, "a.ts")
		eq(t, files().Active, "")
		p.SetFollowAgent("a", true)
		eq(t, p.FollowAgent("a"), true)
		p.FollowFile("a", key, "a.ts")
		eq(t, files().Tabs, []string{"a.ts"})
		eq(t, files().Active, "a.ts")
		eq(t, files().HunkNonce, 1)
		eq(t, p.FollowAgent("a"), true)

		// Manually opening another file or switching tabs pauses follow.
		p.OpenFile("a", key, "b.ts", 0)
		eq(t, files().Tabs, []string{"a.ts", "b.ts"})
		eq(t, files().Active, "b.ts")
		eq(t, p.FollowAgent("a"), false)
		p.FollowFile("a", key, "c.ts")
		eq(t, files().Active, "b.ts")

		// Re-enabling follow lets followFile switch tabs again; selectFile pauses it again.
		p.SetFollowAgent("a", true)
		p.FollowFile("a", key, "c.ts")
		eq(t, files().Tabs, []string{"a.ts", "b.ts", "c.ts"})
		eq(t, files().Active, "c.ts")
		p.SelectFile(key, "a.ts")
		eq(t, files().Active, "a.ts")
		eq(t, p.FollowAgent("a"), false)
		leave()
	})

	t.Run("reuses the preview tab until pinned by pinFile or showFile, and clears it when closed", func(t *testing.T) {
		p := newPanes()
		key := "local/w"
		files := func() FilesState { f, _ := p.files.peek(key); return f }
		check := func(tabs []string, active, preview string) {
			t.Helper()
			eq(t, files().Tabs, tabs)
			eq(t, files().Active, active)
			eq(t, files().Preview, preview)
		}

		p.ShowFile(key, "pinned.ts", 0)
		p.PreviewFile(key, "a.ts")
		check([]string{"pinned.ts", "a.ts"}, "a.ts", "a.ts")

		// Next preview replaces the unpinned preview tab in place.
		p.PreviewFile(key, "b.ts")
		check([]string{"pinned.ts", "b.ts"}, "b.ts", "b.ts")

		// Previewing an already-pinned tab selects it without turning it into a preview or dropping the preview slot.
		p.PreviewFile(key, "pinned.ts")
		check([]string{"pinned.ts", "b.ts"}, "pinned.ts", "b.ts")

		// Pinning via pinFile keeps the tab and frees the preview slot for the next preview.
		p.PinFile(key, "b.ts")
		check([]string{"pinned.ts", "b.ts"}, "pinned.ts", "")
		p.PreviewFile(key, "c.ts")
		check([]string{"pinned.ts", "b.ts", "c.ts"}, "c.ts", "c.ts")

		// Opening the preview tab explicitly via showFile pins it.
		p.ShowFile(key, "c.ts", 0)
		check([]string{"pinned.ts", "b.ts", "c.ts"}, "c.ts", "")

		// Closing the preview tab clears preview.
		p.PreviewFile(key, "d.ts")
		p.CloseFile(key, "d.ts")
		check([]string{"pinned.ts", "b.ts", "c.ts"}, "c.ts", "")
	})

	t.Run("closes replaced preview models so the pool keeps only the current preview and pinned tabs", func(t *testing.T) {
		p := newPanes()
		key := "local/w"
		p.ShowFile(key, "pinned.ts", 0)
		p.PreviewFile(key, "a.ts")
		p.PreviewFile(key, "b.ts")
		p.PreviewFile(key, "c.ts")
		p.PinFile(key, "c.ts")
		p.PreviewFile(key, "d.ts")
		p.PreviewFile(key, "e.ts")
		eq(t, p.closed, []string{key + " a.ts", key + " b.ts", key + " d.ts"})
	})
}
