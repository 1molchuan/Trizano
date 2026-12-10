package editor

import (
	"context"
	"slices"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Renaming a symbol (F2), as VS Code does: a small box over the name, its
// name in it selected; Enter renames it everywhere the file's server finds
// it, Escape or leaving the box lets it be. Where nothing can be renamed, the
// box says why instead, for a few seconds. The files the window holds take
// the server's edits each as one edit, which an undo takes back; the node
// writes the others, which a toast tells of, as a code action's.

const (
	// renameHeight is the box's height: a line of code and its border.
	renameHeight = 28
	// renameWidth is room for a long identifier.
	renameWidth = 240
	// refusalTime is how long the box says why nothing can be renamed: long
	// enough to read a sentence.
	refusalTime = 4 * time.Second
)

var (
	renameFrame = s.Of(s.Position(s.Absolute), s.Height(renameHeight), s.Padding(2), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(s.Palette.Accent), s.Background(theme.Popover), theme.ShadowPanel)
	renameInput   = s.Of(s.Width(renameWidth), s.Height(s.Fill), s.Padding(0, 6), s.Background(s.Transparent), s.BorderWidth(0), theme.Mono, theme.TextSM)
	renameRefusal = s.Of(s.Padding(0, 8), s.Height(s.Fill), s.Align(s.Center), s.Direction(s.Horizontal), theme.TextXS, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
)

// renaming is the rename of a plain editor's file: the box shown, nil for
// none, and where it shows.
type renaming struct {
	ls        *session
	box       *ui.Signal[*renameBox]
	top, left *ui.Signal[float32]
	// stop drops the answer awaited; shut the refusal's timer.
	stop, shut func()
}

// renameBox is what shows over a name: the name at off in the buffer's
// version, to rename, or why nothing can be renamed there.
type renameBox struct {
	off     int
	version uint64
	name    string
	refusal string
}

// renames hooks renaming up to the plain editor being made, inside the box
// it fills.
func (ls *session) renames() {
	r := &renaming{ls: ls, box: ui.NewSignalFunc[*renameBox](nil, nil), top: ui.NewSignal(float32(0)), left: ui.NewSignal(float32(0)), stop: func() {}, shut: func() {}}
	ls.ren = r
	ui.OnCleanup(func() {
		r.stop()
		r.shut()
	})
	// An edit, or a caret moved, lets it be.
	ui.Watch(func() editor.Selection { ls.st.Version(); return ls.st.Selection() }, func(editor.Selection, editor.Selection) {
		if b := r.box.Peek(); b != nil && (b.refusal != "" || b.version != ls.e.Buffer.Version()) {
			r.close(false)
		}
	})
	ui.DynamicOn(r.box.Get, func(b *renameBox) {
		if b == nil {
			return
		}
		box := ui.Box().Style(renameFrame, s.Top(func() s.Length { return s.Px(r.top.Get()) }), s.Left(func() s.Length { return s.Px(r.left.Get()) }))
		if b.refusal != "" {
			box.Role(ui.RoleStatus).Style(s.BorderColor(theme.Divider)).Children(func() { ui.Text("无法重命名：" + b.refusal).Style(renameRefusal) })
			return
		}
		value := ui.NewSignal(b.name)
		box.Children(func() {
			in := ui.TextInput(value).OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0:
					r.apply(b, k.Text())
				case k.Key == ui.KeyEscape:
					r.close(true)
				default:
					return false
				}
				return true
			})
			in.SetTextSelection(0, utf8.RuneCountInString(b.name))
			in.Label("重命名为").Style(renameInput).AutoFocus().OnFocus(func(on bool) {
				if !on && r.box.Peek() == b {
					r.close(false)
				}
			})
		})
	})
}

// rename asks the file's server what renaming at the caret would rename, and
// shows the box over it, or why nothing can be.
func (ls *session) rename() {
	r := ls.ren
	off, version := ls.st.Cursor(), ls.e.Buffer.Version()
	var res *nodev1.PrepareRenameResponse
	var at editor.Snapshot
	r.stop()
	r.stop = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		at = snap
		res, err = ls.sp.Client().PrepareRename(ctx, &nodev1.PrepareRenameRequest{Doc: doc, Version: node, Position: positionAt(snap, off)})
		return err
	}, func(err error) {
		switch {
		case err != nil:
			ls.failed(err, true)
		case res.GetRefusal() != "":
			r.show(&renameBox{off: off, version: version, refusal: res.GetRefusal()})
			r.shut()
			r.shut = ls.v.c.After(refusalTime, func() { r.close(false) })
		default:
			r.show(&renameBox{off: offsetOf(at, res.GetRange().GetStart()), version: version, name: res.GetPlaceholder()})
		}
	})
}

// show shows a box, over the line of its name when there is room above it,
// else under it.
func (r *renaming) show(b *renameBox) {
	r.box.Set(b)
	r.place()
}

// place puts the box by its name, as the editor shows it now.
func (r *renaming) place() {
	b := r.box.Peek()
	if b == nil {
		return
	}
	rc, _ := r.ls.st.Rect(b.off)
	top := rc.Y - renameHeight - 2
	if top < 0 {
		top = rc.Y + rc.H + 2
	}
	r.top.Set(top)
	r.left.Set(max(0, rc.X-8))
}

// input sees the editor's input events (mount): the box follows its name as
// the editor scrolls.
func (r *renaming) input(ev editor.InputEvent) {
	if ev.Kind == editor.InputScroll && r.box.Peek() != nil {
		r.ls.v.c.Post(r.place)
	}
}

// close takes the box away; focus gives the editor the keyboard back.
func (r *renaming) close(focus bool) {
	r.shut()
	r.box.Set(nil)
	if focus {
		r.ls.focus()
	}
}

// apply renames the name of a box to name, unless it stays as it is.
func (r *renaming) apply(b *renameBox, name string) {
	ls := r.ls
	r.close(true)
	if name == b.name || name == "" {
		return
	}
	var res *nodev1.RenameResponse
	r.stop = ls.ask(b.version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		res, err = ls.sp.Client().Rename(ctx, &nodev1.RenameRequest{Doc: doc, Version: node, Position: positionAt(snap, b.off), NewName: name})
		return err
	}, func(err error) {
		switch {
		case err == errStale:
			toast.Show(ls.v.c, toast.Toast{Title: "文件在此期间改动了，没有重命名", Tone: toast.Warning})
		case connect.CodeOf(err) == connect.CodeInvalidArgument || connect.CodeOf(err) == connect.CodeFailedPrecondition:
			toast.Show(ls.v.c, toast.Toast{Title: "无法重命名", Description: toast.Message(err), Tone: toast.Warning})
		case err != nil:
			ls.failed(err, true)
		default:
			ls.landAll(res.GetEdits(), res.GetWritten(), res.GetSkipped())
		}
	})
}

// landAll makes the edits the node gave back of the files the window holds,
// each file's as one edit, and tells what changed beyond the file: the files
// the node wrote, the others the window holds, and those left with why.
func (ls *session) landAll(edits []*nodev1.DocumentEdits, written []string, skipped []*nodev1.SkippedEdit) {
	left := append(ls.v.p.land(ls.e.WsKey, edits), skipped...)
	others := len(written)
	for _, e := range edits {
		if e.GetPath() != ls.e.Path && !slices.ContainsFunc(left, func(k *nodev1.SkippedEdit) bool { return k.GetPath() == e.GetPath() }) {
			others++
		}
	}
	tellLanded(ls.v.c, others, left)
	ls.focus()
}
