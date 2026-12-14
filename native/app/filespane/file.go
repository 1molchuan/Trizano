package filespane

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The open file, as the files pane shows it (OpenFile): in the editor with
// its review, or read only in the preview.

// editDecision is what decides whether a file opens in the editor
// (FileEditDecision).
type editDecision struct {
	path  string
	phone bool
	// previewFirst: the session's files pane opens files read only first.
	previewFirst bool
	editing      bool
	reviewing    bool
	dirty        bool
}

// shouldEdit says whether path opens in the editor rather than the
// lightweight preview (shouldEditFile).
func shouldEdit(d editDecision) bool {
	if d.phone || d.path == "" || IsExternal(d.path) || icon.IsPdf(d.path) || icon.IsDocx(d.path) {
		return false
	}
	if !d.previewFirst {
		return true
	}
	return d.editing || d.reviewing || d.dirty
}

// inEditor says the file shows in the editor now, as the pane tells it.
func (pn *pane) inEditor(path string) bool {
	if path == "" {
		return false
	}
	return shouldEdit(editDecision{path: path, phone: pn.phone.Get(), previewFirst: !pn.ide, editing: pn.ps.FileEditMode(pn.wsKey, path),
		reviewing: pn.reviewFiles.Get()[path] != nil, dirty: pn.ed.Dirty(pn.wsKey, path)})
}

// file shows the open file at path.
func (pn *pane) file(path string) {
	ext, md := IsExternal(path), icon.IsMarkdown(path)
	// The IDE opens a separate read-only review on request. Ordinary tabs
	// stay in their editor or preview as the pending list changes.
	reviewing := ui.NewMemo(func() bool { return !pn.ide && !ext && pn.reviewFiles.Get()[path] != nil })
	mode := func() (layout.MarkdownMode, bool) { return pn.ps.MarkdownMode(pn.wsKey, path) }
	source := func() bool {
		m, ok := mode()
		return m == layout.MarkdownSource || !ok && reviewing.Get()
	}
	// A Markdown file awaiting review shows as source until said otherwise.
	ui.Watch(func() bool { _, ok := mode(); return md && reviewing.Get() && !ok }, func(set, _ bool) {
		if set {
			pn.ps.SetMarkdownMode(pn.wsKey, path, layout.MarkdownSource)
		}
	})
	dirty := func() bool { return pn.ed.Dirty(pn.wsKey, path) }
	edits := ui.NewMemo(func() bool {
		return shouldEdit(editDecision{path: path, phone: pn.phone.Get(), previewFirst: !pn.ide, editing: pn.ps.FileEditMode(pn.wsKey, path), reviewing: reviewing.Get(), dirty: dirty()})
	})
	version := pn.f.of(pn.wsKey).version
	ws := func() *nodev1.Workspace { return pn.p.Workspace.Peek() }
	// A link of the Markdown file from leads from where that file is: a
	// workspace path opens in the tree, any other read only.
	openLink := func(from, ref string, line int) {
		base := from
		if !IsExternal(from) {
			base = absolutePath(ws(), from)
		}
		to := ref
		if isRelativeRef(ref) {
			to = joinPath(dirName(base), ref)
		}
		if t := TargetOf(ws(), "", to); t.Path != "" {
			pn.openFile(t.Path, line)
		}
	}
	showPreview := func() {
		pn.previewOf(path, version.Get, source, func() (string, bool) { return pn.ed.DirtyText(pn.wsKey, path) }, dirty, openLink)
	}
	ui.DynamicOn(func() bool { return edits.Get() && !(md && !source()) }, func(edit bool) {
		if !edit {
			showPreview()
			return
		}
		pn.editorTab(path, reviewing, showPreview)
	})
}

// editorTab is the file in the editor, whose quotes and "拒绝并说明原因" go to
// the composer of the session.
func (pn *pane) editorTab(path string, reviewing *ui.Memo[bool], preview func()) {
	list := ui.NewMemoFunc(func() []string {
		var out []string
		for _, f := range pn.review.Review.Get().GetFiles() {
			out = append(out, f.GetPath())
		}
		return out
	}, nil)
	next := func() string { return nextReviewFile(list.Get(), path) }
	editor.View(pn.p.M, pn.p.Act, editor.Tab{
		Node: pn.node, Workspace: pn.p.Workspace.Peek().GetName(), WsKey: pn.wsKey, Path: path,
		Line:              func() editor.Reveal { return pn.reveal.Get() },
		RevealHunk:        pn.hunk.Get,
		Reviewing:         reviewing.Get,
		ReviewRev:         func() uint64 { return pn.review.Review.Get().GetRev() },
		HasNextReviewFile: func() bool { return next() != "" },
		Fallback:          func(bool) { preview() },
		OnQuote: func(q editor.Quote) {
			ws := pn.p.Workspace.Peek()
			q.Node, q.Workspace, q.Root = pn.node, ws.GetName(), ws.GetPath()
			annotations.Add(pn.at(), fmt.Sprintf("file:%s:%d-%d", q.Path, q.StartLine, q.EndLine), q.Text, q.Note, &q.Location)
			if pn.ide {
				pn.showAgent()
			}
		},
		OnNextReviewFile: func() {
			if n := next(); n != "" {
				pn.openFile(n, 0)
			}
		},
		OnRejectWithReason: func(h editor.RejectedHunk) {
			annotations.Add(pn.at(), fmt.Sprintf("reject:%s:%d-%d", h.Path, h.StartLine, h.EndLine), quoteOf(h), "已拒绝此处改动",
				&annotations.Location{Node: pn.node, Workspace: pn.p.Workspace.Peek().GetName(), Root: pn.p.Workspace.Peek().GetPath(), Path: h.Path, StartLine: h.StartLine, EndLine: h.EndLine})
			// The reason is written in the session's composer, which takes the keyboard.
			pn.c.Post(func() { composer.FocusInput(pn.at()) })
		},
		OnClose: func() { pn.closeTabs([]string{path}) },
		OnCopyPath: func(relative bool) {
			if relative {
				pn.f.copyPath(path, "已复制相对路径")
			} else {
				pn.f.copyPath(absolutePath(pn.p.Workspace.Peek(), path), "已复制路径")
			}
		},
		OnReveal: func() { pn.showInTree(path) },
		OnUserEdit: func() {
			pn.ps.SetFileEditMode(pn.wsKey, path, true)
			if pn.onEdit != nil {
				pn.onEdit()
			}
		},
		OnCursor: func(line, column int) {
			if pn.onCursor != nil {
				pn.onCursor(path, line, column)
			}
		},
	})
}

// quoteOf is a rejected change as a diff to quote: the lines put back marked
// "-", the agent's marked "+".
func quoteOf(h editor.RejectedHunk) string {
	var lines []string
	if h.Original != "" {
		for _, l := range strings.Split(h.Original, "\n") {
			lines = append(lines, "- "+l)
		}
	}
	if h.Modified != "" {
		for _, l := range strings.Split(h.Modified, "\n") {
			lines = append(lines, "+ "+l)
		}
	}
	return strings.Join(lines, "\n")
}

// markdownButton switches a Markdown tab between its rendered preview and
// its source (MarkdownModeButton).
func (pn *pane) markdownButton() {
	ui.DynamicOn(func() bool { return icon.IsMarkdown(pn.active.Get()) }, func(md bool) {
		if !md {
			return
		}
		src := func() bool { m, _ := pn.ps.MarkdownMode(pn.wsKey, pn.active.Get()); return m == layout.MarkdownSource }
		label := func() string {
			if src() {
				return "切换到渲染预览"
			}
			return "切换到源码"
		}
		ui.Button("").Label(label).Tooltip(label).Style(tabAction).OnClick(func() {
			mode := layout.MarkdownSource
			if src() {
				mode = layout.MarkdownRender
			}
			pn.ps.SetMarkdownMode(pn.wsKey, pn.active.Peek(), mode)
		}).Children(func() {
			ui.Show(src, func() { icon.Of(icon.Eye, 14) }, func() { icon.Of(icon.Code, 14) })
			ui.Text(func() string {
				if src() {
					return "预览"
				}
				return "源码"
			})
		})
	})
}

// editButton switches a previewed workspace file into the editor
// (EditFileButton).
func (pn *pane) editButton() {
	ui.Show(func() bool {
		path := pn.active.Get()
		return path != "" && !pn.phone.Get() && !pn.external.Get() && !icon.IsPdf(path) && !pn.inEditor(path)
	}, func() {
		ui.Button("").Label("在编辑器中编辑").Tooltip("在编辑器中编辑").Style(tabAction).OnClick(func() {
			pn.ps.SetFileEditMode(pn.wsKey, pn.active.Peek(), true)
		}).Children(func() {
			icon.Of(icon.Pencil, 14)
			ui.Text("编辑")
		})
	})
}
