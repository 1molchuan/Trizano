package editor

import (
	"context"
	"errors"
	"regexp"

	"github.com/egoist/mygo/ui/editor"

	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// taskBox is the start of a task item's line, up to its box: the list
// marker, possibly within quotes, then "[ ]" or "[x]". The mark is group 1.
var taskBox = regexp.MustCompile(`^(?:\s*>)*\s*(?:[-*+]|\d{1,9}[.)])\s+\[([ xX])\]`)

// errTaskMoved says the line the preview named is no longer the task it
// showed: the file changed since.
var errTaskMoved = errors.New("文件刚被改动，这一项已不在原处，请刷新后再点")

// SetTask puts the check box of the task item on line of the file (from 1,
// of the text its preview showed) as checked says, as an edit of the file's
// buffer that can be undone, which makes the file unsaved. A file no view has
// opened is read into the pool first, and a clean one is read again, so that
// the line is of what the disk holds; done is told how it went.
func (p *Models) SetTask(node, workspace, wsKey, path string, line int, checked bool, done func(error)) {
	if e := p.get(wsKey, path); e != nil && e.dirty {
		done(p.setTask(e, line, checked))
		return
	}
	var res *nodev1.ReadFileResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(node).Files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: workspace, Path: path})
		return err
	}, func(err error) {
		if err != nil {
			done(err)
			return
		}
		e := p.get(wsKey, path)
		switch {
		case e == nil:
			e = &Entry{Node: node, Workspace: workspace, WsKey: wsKey, Path: path, Buffer: editor.NewBuffer(res.GetText()), Sha: res.GetSha256(), Disk: res.GetText(),
				Encoding: res.GetEncoding(), Lossy: res.GetLossy(), detected: editor.DetectIndent(res.GetText())}
			p.register(e)
		case !e.dirty && (res.GetText() != textOf(e.Buffer) || res.GetSha256() != e.Sha):
			p.sync(e, res.GetText(), res.GetSha256())
		}
		done(p.setTask(e, line, checked))
	})
}

// setTask edits the box of the task on line, which must be showing the other
// state.
func (p *Models) setTask(e *Entry, line int, checked bool) error {
	if line > e.Buffer.LineCount() {
		return errTaskMoved
	}
	text := e.Buffer.Line(line - 1)
	m := taskBox.FindStringSubmatchIndex(text)
	if m == nil || (text[m[2]] != ' ') == checked {
		return errTaskMoved
	}
	mark := " "
	if checked {
		mark = "x"
	}
	at := e.Buffer.Offset(editor.Pos{Line: line - 1, Col: m[2]})
	e.Buffer.Edit(editor.Edit{Start: at, End: at + 1, Text: mark})
	p.refresh(e)
	// The preview follows the pool: it must hear of an edit that left the file as unsaved as it was.
	p.emit()
	return nil
}
