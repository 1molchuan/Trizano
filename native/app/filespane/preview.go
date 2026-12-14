package filespane

import (
	"context"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/docx"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/pdf"
	"github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/app/xlsx"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The open file, drawn by kind (FilePreview): images and media from /raw,
// Markdown rendered, other text as numbered, highlighted lines; binary
// files offer a download. A file outside the workspace (its path absolute)
// is read through ReadExternalFile and its media through /media, read only.

// shown is what the preview draws of a file, read from the workspace or from
// outside it.
type shown struct {
	mime, text        string
	binary, truncated bool
	// sha is the SHA-256 of a workspace's text file read whole.
	sha string
}

// read is a file as read, or why it was not.
type read struct {
	path string
	file shown
	err  error
}

// form is what a file shows as: a kind, and for a failure what it says.
type form struct {
	kind     uint8
	msg      string
	notFound bool
	// rev is the refresh a large file's viewer is of, which reads it anew.
	rev int
}

const (
	skeletonForm uint8 = iota
	failedForm
	imageForm
	videoForm
	audioForm
	externalBinaryForm
	binaryForm
	largeForm
	textForm
)

var (
	// Rendered Markdown: centered, p-4; its widest is the setting's (mdWidth).
	mdBox = s.Of(s.AlignSelf(s.Center), s.Width(s.Fill), s.Padding(16))
	// An image fitted into the pane: p-3, centered.
	imageBox = s.Of(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(12), s.Cursor(s.CursorZoomIn))
)

// previewOf shows the file at path read only. version counts the refreshes,
// each of which reads the file again, as does a change found on disk; source
// shows Markdown as source; text is the unsaved buffer, shown instead of
// reading while there is one.
func (pn *pane) previewOf(path string, version func() int, source func() bool, dirtyText func() (string, bool), dirty func() bool, openLink func(from, ref string, line int)) {
	ext, isPDF := IsExternal(path), icon.IsPdf(path)
	isDocx := !ext && icon.IsDocx(path)
	ws := func() *nodev1.Workspace { return pn.p.Workspace.Peek() }
	got := ui.NewSignalFunc[*read](nil, nil)
	// A workspace's file is read again as it is found changed on disk too.
	if !ext {
		changed := pn.ed.Shown(pn.node, ws().GetName(), pn.wsKey, path, func() string {
			if r := got.Peek(); r != nil && r.err == nil {
				return r.file.sha
			}
			return ""
		})
		refreshes := version
		version = func() int { return refreshes() + changed() }
	}
	// What the page shows carries the refresh, so that a changed image loads
	// again; a download needs none.
	address := func(download bool) string {
		u := rawURL(pn.node, ws().GetName(), path, download)
		if ext {
			u = mediaURL(pn.node, path, download)
		}
		if download {
			return u
		}
		return versioned(u, version())
	}
	resolve := func(ref string, download bool) string {
		ref = strings.TrimSpace(ref)
		target := ref
		if isRelativeRef(ref) {
			target = joinPath(dirName(path), ref)
		}
		var w *nodev1.Workspace
		if !ext {
			w = ws()
		}
		src := MediaURL(pn.node, w, target, download)
		if download {
			return src
		}
		return versioned(src, ui.Untrack(version))
	}
	fallback := func() (string, func()) {
		switch {
		case ext:
			return "复制路径", func() { pn.f.copyPath(path, "已复制路径") }
		case desktop:
			return "用本机默认程序打开", func() { pn.openLocally(path, "open") }
		}
		return "下载", func() { pn.download(path) }
	}

	if isPDF {
		label, run := fallback()
		pdf.View(pn.p.Act, pdf.Options{
			Src:           func() string { return address(false) },
			Version:       version,
			Title:         baseName(path),
			FallbackLabel: label,
			Fallback:      run,
			BrowserEmbed:  func(src func() string, title string) { pn.embedPage(src, title, "", nil) },
		})
		return
	}
	if isDocx {
		label, run := fallback()
		// A Word page that cannot show the file offers the way out, as the web's.
		id := "docx:" + pn.wsKey + "/" + path
		docx.View(pn.p.Act, docx.Options{
			Src:           func() string { return address(false) },
			Version:       version,
			Title:         baseName(path),
			FallbackLabel: label,
			Fallback:      run,
			BrowserEmbed: func(src func() string, title string) {
				pn.embedPage(func() string {
					// The page's gray is the palette's muted one, which follows light and dark.
					// In the dark it is a veil of white, which lies on the background.
					a := theme.Current()
					vs, _ := theme.Derive(a.Variant.Get(), a.Custom.Get(), a.Dark.Get())
					m := vs.Color("--muted").Over(vs.Color("--background"))
					return embedURL(fmt.Sprintf("embed/docx.html?bg=%%23%02x%02x%02x&action=%s&id=%s&src=%s", m.R, m.G, m.B, encodeComponent(label), encodeComponent(id), encodeComponent(src())))
				}, title, id, func(string) { run() })
			},
		})
		return
	}

	if desktop && icon.IsXlsx(path) {
		label, run := fallback()
		xlsx.View(pn.p.Act, xlsx.Options{Src: func() string { return address(false) }, Version: version, Title: baseName(path), FallbackLabel: label, Fallback: run})
		return
	}

	cancel := func() {}
	ui.OnCleanup(func() { cancel() })
	ui.Watch(func() [2]int {
		n := 0
		if dirty() {
			n = 1
		}
		return [2]int{version(), n}
	}, func(v, _ [2]int) {
		if v[1] == 1 {
			return
		}
		cancel()
		var res shown
		cancel = pn.scope.Do(func(ctx context.Context) error { return pn.readShown(ctx, path, &res) }, func(err error) {
			if err != nil {
				got.Set(&read{path: path, err: err})
				return
			}
			got.Set(&read{path: path, file: res})
		})
	})
	text := func() string {
		if dirty() {
			t, _ := dirtyText()
			return t
		}
		return got.Get().file.text
	}
	pn.dispatch(func() form {
		r := got.Get()
		switch {
		case dirty():
			return form{kind: textForm}
		case r == nil || r.path != path:
			// The previous file stays up while a refresh reads this one again; another file starts from the skeleton.
			return form{kind: skeletonForm}
		case r.err != nil:
			return form{kind: failedForm, msg: errorWords(r.err), notFound: connect.CodeOf(r.err) == connect.CodeNotFound}
		}
		f := r.file
		switch {
		case strings.HasPrefix(f.mime, "image/"):
			return form{kind: imageForm}
		case f.binary && strings.HasPrefix(f.mime, "video/"):
			return form{kind: videoForm}
		case f.binary && strings.HasPrefix(f.mime, "audio/"):
			return form{kind: audioForm}
		case f.binary && ext:
			return form{kind: externalBinaryForm}
		case f.binary:
			return form{kind: binaryForm}
		case f.truncated:
			return form{kind: largeForm, rev: version()}
		}
		return form{kind: textForm}
	}, func(f form) {
		switch f.kind {
		case skeletonForm:
			ui.Column().Style(skeletonBox).Children(func() {
				for _, w := range []float32{60, 80, 40} {
					ui.Box().Style(bone, s.Width(s.Percent(w)))
				}
			})
		case failedForm:
			var action string
			var run func()
			if ext {
				action, run = "复制路径", func() { pn.f.copyPath(path, "已复制路径") }
			}
			msg := f.msg
			if f.notFound {
				msg = "文件不存在或已被删除。"
			}
			panes.Empty(icon.FileQuestionMark, msg, action, run)
		case imageForm:
			pn.imageView(func() string { return address(false) }, baseName(path), address(true))
		case videoForm, audioForm:
			pn.mediaView(func() string { return address(false) }, f.kind == videoForm)
		case externalBinaryForm:
			panes.Empty(nil, "无法预览此文件。", "复制路径", func() { pn.f.copyPath(path, "已复制路径") })
		case binaryForm:
			panes.Empty(nil, "无法预览此文件。", "下载", func() { pn.download(path) })
		case largeForm:
			pn.largeText(ui.Untrack(func() string { return address(false) }), address(true), "文件较大，只读查看", baseName(path))
		default:
			pn.textView(path, source, text, resolve, openLink)
		}
	})
}

// dispatch makes what a form of the file says it is, anew as the form
// changes.
func (pn *pane) dispatch(source func() form, fn func(form)) {
	memo := ui.NewMemo(source)
	ui.DynamicOn(memo.Get, fn)
}

// errorWords is what a failure says: the node's message.
func errorWords(err error) string { return toastMessage(err) }

// readShown reads the file from the workspace or, outside it, through
// ReadExternalFile (or the read the tab opened with kept).
func (pn *pane) readShown(ctx context.Context, path string, out *shown) error {
	files := pn.p.Act.Node(pn.node).Files
	if !IsExternal(path) {
		res, err := files.ReadFile(ctx, &nodev1.ReadFileRequest{Workspace: pn.p.Workspace.Peek().GetName(), Path: path})
		*out = shown{mime: res.GetMimeType(), text: res.GetText(), binary: res.GetBinary(), truncated: res.GetTruncated(), sha: res.GetSha256()}
		return err
	}
	res := pn.held(path)
	if res == nil {
		var err error
		if res, err = files.ReadExternalFile(ctx, &nodev1.ReadExternalFileRequest{Path: path}); err != nil {
			return err
		}
	}
	*out = shown{mime: res.GetMimeType(), text: res.GetText(), binary: res.GetBinary()}
	return nil
}

// held is the file the tab opened with, once.
func (pn *pane) held(path string) *nodev1.ReadExternalFileResponse { return pn.f.take(pn.node, path) }

// textView shows a text: Markdown rendered, or numbered lines.
func (pn *pane) textView(path string, source func() bool, text func() string, resolve func(ref string, download bool) string, openLink func(from, ref string, line int)) {
	// Its check boxes are the file's to change, which a file outside the
	// workspace or one under review is not.
	tasks := func() bool { return !IsExternal(path) && pn.reviewFiles.Get()[path] == nil }
	ui.DynamicOn(func() [2]bool { return [2]bool{icon.IsMarkdown(path) && !source(), tasks()} }, func(form [2]bool) {
		rendered, tasks := form[0], form[1]
		if !rendered {
			editor.Preview(path, text, func() editor.Reveal { return pn.reveal.Get() })
			return
		}
		shown := &Rendered{Path: path, Text: text}
		opts := &markdown.Options{
			OpenFile: func(ref string, line int) { openLink(path, ref, line) },
			Media:    resolve, App: pn.p.M, Act: pn.p.Act,
			Scroll: func(to func(string) bool) { shown.ScrollTo = to },
		}
		if tasks {
			opts.OnTask = func(line int, checked bool) { pn.setTask(path, line, checked) }
		}
		ui.Watch(func() int { return 0 }, func(int, int) { pn.rendered.Set(shown) })
		ui.OnCleanup(func() {
			if pn.rendered.Peek() == shown {
				pn.rendered.Set(nil)
			}
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(mdBox, s.Dynamic(pn.mdWidth)).Children(func() { markdown.View(text, opts) })
		})
	})
}

// imageView shows an image fitted into the pane, and full size in the
// lightbox on a click (ImagePreview).
func (pn *pane) imageView(src func() string, name, download string) {
	box := markdown.NewLightbox(pn.p.Act)
	// What is set as the file opens; a changed setting is for the next.
	side := int(pn.set.IDEPreviewImageSide.Peek())
	loaded := ui.NewAsync(src, func(ctx context.Context, u string) (*picture.Picture, error) {
		return loadImage(ctx, pn.c, pn.p.Act, u, side)
	})
	ui.Errored(func(err error, _ func()) {
		panes.Empty(icon.ImageOff, errorWords(err), "", nil)
	}, func() {
		ui.Loading(func() {
			ui.Column().Style(skeletonBox).Children(func() { ui.Box().Style(bone, s.Width(s.Percent(60))) })
		}, func() {
			ui.Row().Style(imageBox).Label("全尺寸预览").Role(ui.RoleButton).OnClick(func() {
				box.Show(&markdown.Preview{Src: src(), Image: loaded.Get(), Title: name, Download: download})
			}).Children(func() {
				// At its own size, as large as the pane lets it be.
				ui.Image(func() ui.ImageSource { return loaded.Get().Source }).Fit(ui.Contain).Style(s.MaxWidth(s.Percent(100)), s.MaxHeight(s.Percent(100))).Label(name)
			})
		})
	})
}

// mdWidth is the widest a Markdown preview is: the setting's, none for 0.
func (pn *pane) mdWidth() s.Attr {
	if w := pn.set.IDEMarkdownWidth.Get(); w > 0 {
		return s.MaxWidth(float32(w))
	}
	return s.Of()
}

// setTask puts a task of the open Markdown file, the box on line, as asked:
// an edit of the file's buffer, unsaved like one typed.
func (pn *pane) setTask(path string, line int, checked bool) {
	pn.ed.SetTask(pn.node, pn.p.Workspace.Peek().GetName(), pn.wsKey, path, line, checked, func(err error) {
		if err != nil {
			toast.Show(pn.c, toast.Toast{Title: "无法更新任务", Description: toast.Message(err), Tone: toast.Error})
		}
	})
}
