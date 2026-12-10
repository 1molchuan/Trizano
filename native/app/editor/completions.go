package editor

import (
	"cmp"
	"context"
	"errors"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/keys"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"google.golang.org/protobuf/proto"
)

// The server's completions: asked as a word is typed, after one of the
// characters its server names (completion_triggers) and on Ctrl+Space;
// shown in place of the words of the file, which show when the server has
// none. Enter and Tab insert the one chosen in place of what its server says
// it replaces up to the caret, Shift with them up to the end of the word;
// a snippet's fields are visited with Tab. What resolving fills in (its
// documentation, the imports it adds) is asked for as one is chosen, and the
// imports go in with it.

// shownList is a list of the server's completions the editor shows.
type shownList struct {
	res *nodev1.CompleteResponse
	// at is the text the server completed; items are the res's items as the
	// editor shows them, in their order.
	at    editor.Snapshot
	items []editor.Completion
	// resolved are the items resolving filled in, with the text it was
	// about, and waiting what runs once one is.
	resolved map[int]resolution
	waiting  map[int][]func(resolution)
	rev      *ui.Signal[int]
}

type resolution struct {
	item *nodev1.CompletionItem
	at   editor.Snapshot
}

// kinds are the editor's kinds of the server's (LSP's CompletionItemKind),
// whose icons the menu does not use.
var kinds = map[int32]editor.CompletionKind{
	2: editor.CompletionMethod, 3: editor.CompletionFunction, 4: editor.CompletionFunction, 5: editor.CompletionField, 6: editor.CompletionVariable,
	7: editor.CompletionType, 8: editor.CompletionType, 9: editor.CompletionModule, 10: editor.CompletionField, 14: editor.CompletionKeyword,
	15: editor.CompletionSnippet, 21: editor.CompletionConstant, 22: editor.CompletionType, 25: editor.CompletionType,
}

// placeholder is a field of a snippet as its text, for a snippet MyGo cannot
// read, as one with choices.
var placeholder = regexp.MustCompile(`\$\{\d+(?::([^}]*)|\|([^|,}]*)[^}]*)?\}|\$\d+`)

// complete asks the file's server for completions, and reports whether it
// did; words shows the file's words when it has none.
func (ls *session) complete(r editor.CompletionRequest, words func()) bool {
	st := ui.Untrack(ls.status)
	if st == nil || !st.GetCompletion() {
		return false
	}
	trigger := ""
	if !r.Explicit && r.Prefix == "" {
		ch, _ := utf8.DecodeLastRuneInString(ls.e.Buffer.Slice(max(0, r.Offset-utf8.UTFMax), r.Offset))
		if !slices.Contains(st.GetCompletionTriggers(), string(ch)) {
			return false
		}
		trigger = string(ch)
	}
	ls.stopComplete()
	var res *nodev1.CompleteResponse
	var at editor.Snapshot
	ls.stopComplete = ls.ask(r.Version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		at = snap
		res, err = ls.sp.Client().Complete(ctx, &nodev1.CompleteRequest{Doc: doc, Version: node, Position: positionAt(snap, r.Offset), TriggerCharacter: trigger})
		return err
	}, func(err error) {
		switch {
		case errors.Is(err, errStale):
			return
		case err != nil:
			ls.failed(err, r.Explicit)
		}
		if err != nil || len(res.GetItems()) == 0 {
			if ls.e.Buffer.Version() == r.Version {
				words()
			}
			return
		}
		ls.show(r, at, res)
	})
	return true
}

// show shows the server's completions, from where the first replaces.
func (ls *session) show(r editor.CompletionRequest, at editor.Snapshot, res *nodev1.CompleteResponse) {
	l := &shownList{res: res, at: at, items: make([]editor.Completion, len(res.GetItems())), resolved: map[int]resolution{}, waiting: map[int][]func(resolution){}, rev: ui.NewSignal(0)}
	for i, it := range res.GetItems() {
		c := editor.Completion{Label: it.GetLabel(), Detail: it.GetDetail(), Kind: kinds[it.GetKind()], Insert: cmp.Or(it.GetInsertText(), it.GetLabel()), FilterText: it.GetFilterText()}
		if it.GetSnippet() {
			if sn, err := editor.ParseSnippet(it.GetInsertText()); err == nil {
				c.Snippet = sn
			} else {
				c.Insert = placeholder.ReplaceAllString(it.GetInsertText(), "$1$2")
			}
		}
		l.items[i] = c
	}
	start := r.Offset - len(r.Prefix)
	if rg := res.GetItems()[0].GetInsert(); rg != nil {
		start = offsetOf(at, rg.GetStart())
	}
	ls.list = l
	items := l.items
	if sn := ls.v.snips; sn != nil {
		items = withSnippets(items, sn.offered(r), r.Prefix)
	}
	ls.st.ShowCompletions(start, items)
}

// resolve has the server fill in item i of the list, once, and then runs
// then with it; an item that needs none, or that resolving failed for, is as
// it came.
func (ls *session) resolve(l *shownList, i int, then func(resolution)) {
	if r, ok := l.resolved[i]; ok || !l.res.GetResolvable() {
		if !ok {
			r = resolution{l.res.GetItems()[i], l.at}
		}
		then(r)
		return
	}
	l.waiting[i] = append(l.waiting[i], then)
	if len(l.waiting[i]) > 1 {
		return
	}
	var res *nodev1.ResolveCompletionResponse
	var at editor.Snapshot
	ls.doc.Ask(ls.v.scope, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		at = snap
		res, err = ls.sp.Client().ResolveCompletion(ctx, &nodev1.ResolveCompletionRequest{Doc: doc, Version: node, List: l.res.GetList(), Index: int32(i)})
		return err
	}, func(err error) {
		it := l.res.GetItems()[i]
		if err != nil {
			ls.failed(err, false)
		} else {
			it = proto.CloneOf(it)
			it.Documentation, it.Markdown, it.AdditionalEdits = res.GetItem().GetDocumentation(), res.GetItem().GetMarkdown(), res.GetItem().GetAdditionalEdits()
		}
		r := resolution{it, at}
		l.resolved[i] = r
		l.rev.Set(l.rev.Peek() + 1)
		waiting := l.waiting[i]
		delete(l.waiting, i)
		for _, fn := range waiting {
			fn(r)
		}
	})
}

// menuKey takes the keys of the parameter hints (signature.go), then those
// of the list of the server's completions: the keys
// of 触发补全 (Ctrl+Space) show the documentation of the one chosen, or hide
// it, as VS Code's; Enter and Tab insert it (accept), with Shift up to the
// end of the word.
func (ls *session) menuKey(k ui.KeyEvent) bool {
	switch {
	case ls.hints.key(k):
	case ls.menu == nil || len(ls.menu.Items()) == 0:
		return false
	case keys.Matches(k, "editor.showCompletions"):
		ls.docs.Set(!ls.docs.Peek())
	case ls.accepting(k):
		ls.accept(ls.menu.Selected().Peek(), k.Mods == ui.Shift)
	default:
		return false
	}
	return true
}

// accepting says Enter or Tab inserts one of the server's completions now.
func (ls *session) accepting(k ui.KeyEvent) bool {
	return ls.list != nil && (k.Key == ui.KeyEnter || k.Key == ui.KeyTab) && (k.Mods == 0 || k.Mods == ui.Shift)
}

// accept inserts the completion the menu shows at index shown, in place of
// what it replaces up to the caret, or up to the end of the word with
// replace; the imports resolving adds go in with it, or once resolved.
func (ls *session) accept(shown int, replace bool) {
	l, m := ls.list, ls.menu
	i := slices.Index(l.items, m.Items()[shown])
	if i < 0 {
		// A snippet: the editor puts it in.
		m.Choose(shown)
		return
	}
	typed := m.Prefix()
	m.Close()
	it, st, buf := l.res.GetItems()[i], ls.st, ls.e.Buffer
	caret := st.Cursor()
	start, end := caret-len(typed), caret
	if rg := it.GetInsert(); rg != nil {
		start = offsetOf(l.at, rg.GetStart())
	}
	if rg := it.GetReplace(); replace && rg != nil {
		// What was typed since the list came went in at the caret.
		end = max(caret, offsetOf(l.at, rg.GetEnd())+buf.Len()-l.at.Len())
	}
	insert := func(adds []editor.Edit) {
		// The imports lie before the completion, and move it.
		shift := 0
		for _, a := range adds {
			if a.End <= start {
				shift += len(a.Text) - (a.End - a.Start)
			}
		}
		if len(adds) > 0 {
			buf.Edit(adds...)
		}
		st.Select(start+shift, end+shift)
		if c := l.items[i]; c.Snippet != nil {
			st.InsertSnippet(c.Snippet)
		} else {
			st.Insert(c.Insert)
		}
	}
	if !l.res.GetResolvable() {
		insert(editsOf(resolution{it, l.at}))
		return
	}
	if r, ok := l.resolved[i]; ok {
		insert(editsOf(r))
		return
	}
	insert(nil)
	ls.resolve(l, i, func(r resolution) {
		if adds := editsOf(r); len(adds) > 0 {
			buf.Edit(adds...)
		}
	})
}

// editsOf are the edits elsewhere a resolved completion makes, in the text
// it was resolved on.
func editsOf(r resolution) []editor.Edit {
	var out []editor.Edit
	for _, e := range r.item.GetAdditionalEdits() {
		out = append(out, editor.Edit{Start: offsetOf(r.at, e.GetRange().GetStart()), End: offsetOf(r.at, e.GetRange().GetEnd()), Text: e.GetText()})
	}
	return out
}
