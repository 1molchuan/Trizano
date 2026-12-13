package editor

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Parameter hints, as VS Code's: typing a character the file's server
// triggers them with, as "(" and ",", or the command 触发参数提示, shows above
// the caret's line the signature of the call it is in, the parameter it is
// at in bold, and below what the parameter, else the signature, is; with
// several signatures "1/3" at the right, Up and Down going through them.
// As the text or the caret changes the server is asked again, and an answer
// of no call closes them; so do Escape and typing ")". The completions show
// below the line meanwhile. With the setting off only the command shows
// them; with Vim's mode on, typing shows them only in Insert mode.

const (
	// hintWidth is the widest the hints get: a long signature wraps.
	hintWidth = 520
	// hintRoom is the room above the caret's line the hints need at least;
	// with less they show under it.
	hintRoom = 48
)

var (
	hintBox   = s.Of(s.Position(s.Absolute), s.MaxWidth(hintWidth), s.Padding(4, 8), s.Gap(2), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Divider), s.Background(theme.Popover), theme.ShadowPanel)
	hintLine  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(12))
	hintLabel = s.Of(theme.Mono, theme.TextXS, s.Grow(1), s.MinWidth(0))
	hintCount = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	hintDoc   = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted), s.MaxHeight(120))
	hintBold  = s.Of(s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
)

// hinting is the parameter hints of a plain editor's file.
type hinting struct {
	ls *session
	// help is what shows, nil for nothing, and active the signature shown.
	help   *ui.Signal[*nodev1.SignatureHelpResponse]
	active *ui.Signal[int]
	// y and below place the box: its bottom at y over the line, or its top
	// at y under it; x is its left.
	x, y  *ui.Signal[float32]
	below *ui.Signal[bool]
	// typed is the character typed last, which asks with the change it
	// makes; opening says one the server triggers hints with was typed.
	typed   string
	opening bool
	// wanted says the hints are to show, from a trigger typed or the
	// command until they close: each change asks again, as an answer about
	// a text the buffer moved on from is dropped.
	wanted bool
	// vim is the Vim mode's status of the window's editor, nil while off.
	vim  *ui.Signal[*VimStatus]
	stop func()
}

// signatures hooks the hints up to the plain editor being made, inside the
// box it fills.
func (ls *session) signatures() {
	h := &hinting{ls: ls, help: ui.NewSignalFunc[*nodev1.SignatureHelpResponse](nil, nil), active: ui.NewSignal(0),
		x: ui.NewSignal(float32(0)), y: ui.NewSignal(float32(0)), below: ui.NewSignal(false), vim: Active().Vim, stop: func() {}}
	ls.hints = h
	ui.OnCleanup(func() { h.stop() })
	// Leaving Insert mode closes them, as Escape does.
	ui.Watch(func() bool { return h.inserting() }, func(on, _ bool) {
		if !on {
			h.close()
		}
	})
	type key struct {
		version uint64
		caret   int
	}
	ui.Watch(func() key { return key{ls.st.Version(), ls.st.Cursor()} }, func(key, key) {
		typed, opening := h.typed, h.opening
		h.typed, h.opening = "", false
		h.wanted = h.wanted || opening
		if !h.wanted {
			return
		}
		st := ls.status()
		retrigger := h.help.Peek() != nil
		if !slices.Contains(st.GetSignatureTriggers(), typed) && !(retrigger && slices.Contains(st.GetSignatureRetriggers(), typed)) {
			typed = ""
		}
		h.ask(typed, retrigger, false)
	})
	type shown struct {
		help  *nodev1.SignatureHelpResponse
		below bool
	}
	ui.DynamicOn(func() shown { return shown{h.help.Get(), h.below.Get()} }, func(k shown) {
		if k.help == nil {
			return
		}
		sigs := k.help.GetSignatures()
		sig := func() *nodev1.SignatureInformation { return sigs[min(h.active.Get(), len(sigs)-1)] }
		at := s.Bottom(func() s.Length { return s.Px(float32(ls.st.ViewportHeight()) - h.y.Get()) })
		if k.below {
			at = s.Top(func() s.Length { return s.Px(h.y.Get()) })
		}
		ui.Column().Role(ui.RoleTooltip).Label("参数提示").Style(hintBox, s.Left(func() s.Length { return s.Px(h.x.Get()) }), at).Children(func() {
			ui.Row().Style(hintLine).Children(func() {
				ui.Spans(func() []ui.Span { return labelOf(sig()) }).Style(hintLabel)
				if len(sigs) > 1 {
					ui.Text(func() string { return strconv.Itoa(h.active.Get()+1) + "/" + strconv.Itoa(len(sigs)) }).Style(hintCount)
				}
			})
			ui.DynamicOn(func() hintDocs { return docOf(sig()) }, func(d hintDocs) {
				switch {
				case d.text == "":
				case d.markdown:
					markdown.View(d.text, &markdown.Options{Size: 12, LineHeight: 18, App: ls.v.m, Act: ls.v.act}).Style(hintDoc)
				default:
					ui.Text(d.text).Style(hintDoc)
				}
			})
		})
	})
}

// inserting says typing is text: no Vim mode, or Vim's Insert mode; a
// binding calling it follows the mode.
func (h *hinting) inserting() bool {
	st := h.vim.Get()
	return st == nil || st.Mode == "INSERT"
}

// observe sees the editor's input events (mount): a character typed that
// the server triggers hints with opens them once the text has it, ")"
// closes them, and the box follows its line as the editor scrolls.
func (h *hinting) observe(ev editor.InputEvent) {
	switch {
	case ev.Kind == editor.InputScroll && h.help.Peek() != nil:
		h.ls.v.c.Post(h.place)
	case ev.Kind != editor.InputText || !ui.Untrack(h.inserting):
	case strings.HasSuffix(ev.Text, ")") && h.help.Peek() != nil:
		h.close()
	default:
		// Several may be typed before the editor changes: one trigger among
		// them opens the hints.
		r, _ := utf8.DecodeLastRuneInString(ev.Text)
		h.typed = string(r)
		st := ui.Untrack(h.ls.status)
		h.opening = h.opening || h.ls.v.set.EditorParameterHints.For(canonical(h.ls.e.languageOf())) && !h.ls.sp.Lacks("SignatureHelp") && slices.Contains(st.GetSignatureTriggers(), h.typed)
	}
}

// ask asks the server for the signatures at the caret: as typing a trigger
// character, again as signatures show (retrigger), or as the user asked,
// whose failure is told.
func (h *hinting) ask(trigger string, retrigger, asked bool) {
	ls := h.ls
	off, version := ls.st.Cursor(), ls.e.Buffer.Version()
	var res *nodev1.SignatureHelpResponse
	h.stop()
	h.stop = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		res, err = ls.sp.Client().SignatureHelp(ctx, &nodev1.SignatureHelpRequest{Doc: doc, Version: node, Position: positionAt(snap, off), TriggerCharacter: trigger, Retrigger: retrigger})
		return err
	}, func(err error) {
		switch {
		case err == errStale:
		case err != nil && asked:
			h.close()
			ls.failed(err, true)
		case err != nil:
			h.close()
			ls.sp.Quietly("SignatureHelp", err)
		case len(res.GetSignatures()) == 0:
			h.close()
		default:
			// The one chosen stays as the call goes on.
			if was := h.help.Peek(); was == nil || len(was.GetSignatures()) != len(res.GetSignatures()) {
				h.active.Set(int(res.GetActiveSignature()))
			}
			h.place()
			h.help.Set(res)
		}
	})
}

// show asks for the signatures at the caret, as 触发参数提示 does.
func (h *hinting) show() {
	h.wanted = true
	h.ask("", h.help.Peek() != nil, true)
}

// close takes the hints away.
func (h *hinting) close() {
	h.wanted = false
	h.stop()
	h.help.Set(nil)
}

// key takes the keys of the hints while they show and no completions do:
// Escape closes them, Up and Down go through several signatures.
func (h *hinting) key(k ui.KeyEvent) bool {
	help := h.help.Peek()
	if help == nil || k.Mods != 0 || h.ls.menu != nil && len(h.ls.menu.Items()) > 0 {
		return false
	}
	n := len(help.GetSignatures())
	switch {
	case k.Key == ui.KeyEscape:
		h.close()
	case k.Key == ui.KeyDown && n > 1:
		h.active.Set((h.active.Peek() + 1) % n)
	case k.Key == ui.KeyUp && n > 1:
		h.active.Set((h.active.Peek() + n - 1) % n)
	default:
		return false
	}
	return true
}

// place puts the box over the caret's line, or under it when the line is
// too near the top.
func (h *hinting) place() {
	st := h.ls.st
	r, _ := st.Rect(st.Cursor())
	h.below.Set(r.Y < hintRoom)
	h.x.Set(max(0, r.X-8))
	if r.Y < hintRoom {
		h.y.Set(r.Y + r.H + 2)
	} else {
		h.y.Set(r.Y - 2)
	}
}

// labelOf is a signature, its active parameter in bold.
func labelOf(sig *nodev1.SignatureInformation) []ui.Span {
	text := sig.GetLabel()
	i := sig.GetActiveParameter()
	if i < 0 {
		return []ui.Span{{Text: text}}
	}
	p := sig.GetParameters()[i]
	start, end := min(int(p.GetStart()), len(text)), min(int(p.GetEnd()), len(text))
	return []ui.Span{{Text: text[:start]}, {Text: text[start:end], Style: hintBold}, {Text: text[end:]}}
}

// hintDocs is what the line under the signature says.
type hintDocs struct {
	text     string
	markdown bool
}

// docOf is what a signature's active parameter is, else what it is.
func docOf(sig *nodev1.SignatureInformation) hintDocs {
	if i := sig.GetActiveParameter(); i >= 0 {
		if p := sig.GetParameters()[i]; p.GetDocumentation() != "" {
			return hintDocs{p.GetDocumentation(), p.GetMarkdown()}
		}
	}
	return hintDocs{sig.GetDocumentation(), sig.GetMarkdown()}
}

// observe sees the editor's input events (mount), for renaming and the
// parameter hints.
func (ls *session) observe(ev editor.InputEvent) {
	ls.ren.input(ev)
	ls.hints.observe(ev)
	ls.inlays.observe(ev)
}
