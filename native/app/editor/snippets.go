package editor

// Code snippets (the snippets package) in the editor: they are completions of
// their prefixes, among the server's or the file's words, and the IDE's
// commands insert one, or wrap the selection in one. The variables a body has
// are read as one is put in, and MyGo's editor, which knows tab stops alone,
// is given the text they made.

import (
	"cmp"
	"crypto/rand"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/snippets"
)

// snippetSource offers the snippets of a file.
type snippetSource struct {
	v     *view
	e     *Entry
	st    *editor.State
	store *snippets.Store
	// focus gives the editor the keyboard, which the IDE's list of snippets
	// took.
	focus func()
}

// snippetsOf makes the plain editor's snippet source, which reads the
// workspace's snippet files once and again as one is saved; nil for a file
// with no language service, as a setting's document, which has no use for
// them.
func (v *view) snippetsOf(e *Entry, st *editor.State) *snippetSource {
	if v.lang == nil {
		return nil
	}
	store := snippets.Of(v.m, v.act)
	reload := func() { store.Reload(v.scope, e.WsKey, e.Node, e.Workspace) }
	if !store.Loaded(e.WsKey) {
		reload()
	}
	ui.OnCleanup(v.p.OnSaved(func(wsKey, saved string) {
		if wsKey == e.WsKey && snippets.Applies(saved) {
			reload()
		}
	}))
	return &snippetSource{v: v, e: e, st: st, store: store, focus: func() {}}
}

// available are the snippets for the file's language, as the user and the
// workspace have them.
func (sc *snippetSource) available() []snippets.Snippet {
	return sc.store.For(sc.e.WsKey, sc.e.languageOf())
}

// offered are the completions of the snippets whose prefix the request may be
// of: none with the setting off, or for the word the server's trigger
// character ends.
func (sc *snippetSource) offered(r editor.CompletionRequest) []editor.Completion {
	if !sc.v.set.EditorSnippets.For(canonical(sc.e.languageOf())) || r.Prefix == "" && !r.Explicit {
		return nil
	}
	var out []editor.Completion
	for _, sn := range sc.available() {
		src := sn.Source(sc.varsAt(r.Offset, sn, ""), sc.layoutAt(r.Offset))
		snip, err := editor.ParseSnippet(src)
		for _, prefix := range sn.Prefixes {
			c := editor.Completion{Label: prefix, Detail: cmp.Or(sn.Description, sn.Name), Kind: editor.CompletionSnippet, Snippet: snip, Documentation: src}
			if err == nil {
				c.Documentation = snip.Text()
			} else {
				c.Insert = src
			}
			out = append(out, c)
		}
	}
	return out
}

// withSnippets puts snippets among the completions another source gave, for
// the word typed: those of the exact prefix go first, the others after what
// the source gave, which the editor then ranks by how well each matches, the
// snippets winning ties of the first kind. A word of the file that a snippet's
// prefix repeats is left out.
func withSnippets(items, snips []editor.Completion, typed string) []editor.Completion {
	if len(snips) == 0 {
		return items
	}
	var exact, rest []editor.Completion
	for _, c := range snips {
		if strings.EqualFold(c.Label, typed) {
			exact = append(exact, c)
		} else {
			rest = append(rest, c)
		}
	}
	items = slices.DeleteFunc(slices.Clone(items), func(c editor.Completion) bool {
		return c.Kind == editor.CompletionText && slices.ContainsFunc(snips, func(s editor.Completion) bool { return s.Label == c.Label })
	})
	return slices.Concat(exact, items, rest)
}

// varsAt are the variables of a snippet put in at an offset, with the
// selected text the snippet wraps; the clipboard and the word are read only
// for a snippet that has them.
func (sc *snippetSource) varsAt(offset int, sn snippets.Snippet, selected string) snippets.Vars {
	buf := sc.e.Buffer
	pos := buf.Pos(offset)
	line := buf.Line(pos.Line)
	v := snippets.Vars{
		FilePath: sc.e.Path, WorkspaceRoot: sc.root(), CurrentLine: line,
		LineIndex: pos.Line, SelectedText: selected, Now: time.Now(), Rand: rand.Reader,
	}
	if root := v.WorkspaceRoot; root != "" {
		v.FilePath = root + "/" + sc.e.Path
	}
	if l := buf.Language(); l != nil {
		v.LineComment, v.BlockComment = l.LineComment, l.BlockComment
	}
	if sn.Uses("TM_CURRENT_WORD") {
		v.CurrentWord = wordAround(buf.String(), offset, "")
	}
	if sn.Uses("CLIPBOARD") {
		v.Clipboard = sc.v.c.Clipboard().Text()
	}
	return v
}

// root is the workspace's directory on its node, "" while the model has none.
func (sc *snippetSource) root() string {
	for _, n := range sc.v.m.Nodes.Peek() {
		if n.ID != sc.e.Node {
			continue
		}
		for _, w := range n.Workspaces.Peek() {
			if w.GetName() == sc.e.Workspace {
				return w.GetPath()
			}
		}
	}
	return ""
}

// layoutAt is how a snippet put in at an offset is indented: as the line is,
// and as the file does.
func (sc *snippetSource) layoutAt(offset int) snippets.Layout {
	line := sc.e.Buffer.Line(sc.e.Buffer.Pos(offset).Line)
	ind := sc.v.indentationOf(sc.e)
	return snippets.Layout{LineIndent: line[:len(line)-len(strings.TrimLeft(line, " \t"))], Tabs: !ind.spaces, TabSize: ind.tabSize}
}

// insert puts a snippet in place of the selection, which a snippet that wraps
// the selection has as its variable.
func (sc *snippetSource) insert(sn snippets.Snippet) {
	sc.focus()
	sel := sc.st.Selection()
	src := sn.Source(sc.varsAt(sel.Start(), sn, sc.st.SelectedText()), sc.layoutAt(sel.Start()))
	snip, err := editor.ParseSnippet(src)
	if err != nil {
		sc.st.Insert(src)
		return
	}
	sc.st.InsertSnippet(snip)
}
