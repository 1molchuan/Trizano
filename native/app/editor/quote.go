package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/lsp"
	"github.com/1molchuan/trizano/native/app/toast"
)

// QuoteStale follows the source model while it is open. A diagnostic's version
// belongs to the language server, so only its target text identifies it.
func (p *Models) QuoteStale(a *annotations.Annotation) bool {
	l := a.Location
	if l == nil {
		return false
	}
	p.rev.Get()
	e := p.entries[modelKey(layout.WsKey(l.Node, l.Workspace), l.Path)]
	return e.quoteStale(a)
}

func (e *Entry) quoteStale(a *annotations.Annotation) bool {
	l := a.Location
	if strings.HasPrefix(a.ItemID, "diagnostic:stale:") {
		return true
	}
	if e == nil {
		return false
	}
	e.edits.Get()
	switch {
	case e.Conflict == DiskDeleted:
		return true
	case strings.HasPrefix(a.ItemID, "diagnostic:"):
		return lsp.Sha(textOf(e.Buffer)) != l.BaseSHA
	case l.BaseSHA == "" && l.Version == 0 && !l.Dirty && l.StartColumn == 0:
		return false
	case l.Side == "old":
		if e.Base != nil && l.BaseSHA == e.BaseSha {
			return e.Base.Version() != l.Version
		}
		return l.BaseSHA != "" && l.BaseSHA != e.DiskSha
	}
	return e.Sha != l.BaseSHA || e.Buffer.Version() != l.Version || e.dirty != l.Dirty
}

// A preview has no model version. Unsaved quotes carry the disk SHA,
// so compare their captured text with the selection instead.
func previewQuoteStale(a *annotations.Annotation, text string, st *editor.State) bool {
	l := a.Location
	if l.Dirty && !strings.HasPrefix(a.ItemID, "diagnostic:") {
		return st.SelectedText() != a.Quote
	}
	return strings.HasPrefix(a.ItemID, "diagnostic:stale:") || l.BaseSHA != "" && lsp.Sha(text) != l.BaseSHA
}

func staleNotice(c *ui.Context) {
	toast.Show(c, toast.Toast{Title: "引用已过期", Description: "文件内容已变化，已保留原引用。", Tone: toast.Warning})
}

// selectQuote reverses Entry.selection. The inclusive last line excludes
// the next line even when the selection contains the intervening newline.
func selectQuote(st *editor.State, a *annotations.Annotation) {
	l := a.Location
	b := st.Buffer
	if l.StartColumn == 0 || l.Side != "" || l.EndLine > b.LineCount() {
		return
	}
	offset := func(line, col int) int {
		return b.Offset(editor.Pos{Line: line - 1, Col: byteColumn(b.Line(line-1), col)})
	}
	start, end := offset(l.StartLine, l.StartColumn), offset(l.EndLine, l.EndColumn)
	if strings.HasSuffix(a.Quote, "\n") && l.EndLine < b.LineCount() {
		end = b.Offset(editor.Pos{Line: l.EndLine})
	}
	st.Select(start, end)
}
