package composer

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/theme"
)

// previewSide is the longest side an attached image is decoded to: enough
// for the lightbox, not the memory of a photo's every pixel.
const previewSide = 2048

// draftSeq numbers the attachments added in this program.
var draftSeq int

var (
	chips = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8), s.Padding(12, 16, 0, 16))
	// thumb is an image's chip, size-14; fileChip another file's, h-9
	// max-w-56; both rounded-lg on bg-accent/40.
	thumb    = s.Of(s.Width(56), s.Height(56), s.NoShrink(true), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.SurfaceHover.Alpha(0.4)), s.Overflow(s.Clip))
	fileChip = s.Of(s.Height(36), s.MaxWidth(224), s.Gap(6), s.Padding(0, 4, 0, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(s.Palette.SurfaceHover.Alpha(0.4)), theme.TextXS, s.Align(s.Center))
	// unchip is a chip's remove button: on an image round at its corner,
	// beside a file's name rounded-md.
	unchip     = s.Of(s.Width(20), s.Height(20), s.Padding(0), s.BorderWidth(0), s.NoShrink(true), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center))
	unchipFile = s.Of(unchip, s.Radius(theme.RadiusMD), s.Background(s.Transparent), muted, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	unchipImg  = s.Of(unchip, s.Position(s.Absolute), s.Top(2), s.Right(2), s.Radius(10), s.Background(s.Palette.Background.Alpha(0.85)), s.TextColor(s.Palette.Text),
		s.Hover(s.Background(s.Palette.Background)))
	veil = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(s.Palette.Background.Alpha(0.4)))
)

// attachments are the chips of the files attached, over the input.
func (k *composer) attachments() {
	list := func() []*Attachment { return k.draft.Get().Attachments }
	ui.Show(func() bool { return len(list()) > 0 }, func() {
		ui.ScrollView().Style(s.MaxHeight(144), s.Width(s.Fill)).Children(func() {
			ui.Box().Style(chips).Children(func() {
				ui.For(list, func(a *Attachment) *Attachment { return a }, k.chip)
			})
		})
	})
}

// chip is an attachment's: an image's picture, or a file's icon, name and
// size; a spinner while it uploads.
func (k *composer) chip(a *Attachment) {
	remove := func() {
		k.drafts.Update(k.scopeKey, func(d Draft) Draft {
			d.Attachments = slices.DeleteFunc(slices.Clone(d.Attachments), func(o *Attachment) bool { return o.Key == a.Key })
			return d
		})
	}
	if isImage(a.MimeType) && (a.Image != nil || a.Uploaded != nil) {
		faded := float32(1)
		if a.Uploaded == nil {
			faded = 0.5
		}
		img := ui.NewSignalFunc[ui.ImageSource](nil, nil)
		if a.Image != nil {
			img.Set(a.Image)
		} else {
			// Restored: the node has it.
			var bm ui.ImageSource
			k.scope.Do(func(ctx context.Context) error {
				data, err := fetch(ctx, k.act.Hub().HTTP, attachmentURL(k.act.Node(k.se.Key.Node).URL, a.Uploaded.ID))
				if err == nil {
					bm, err = ui.DecodeBitmapScaled(data, previewSide)
				}
				return err
			}, func(err error) {
				if err != nil {
					k.m.Report(err)
					return
				}
				img.Set(bm)
			})
		}
		ui.Box().Style(thumb).Tooltip(a.Name).Children(func() {
			ui.Button("").Label("预览 "+a.Name).Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.Cursor(s.CursorZoomIn)).
				OnClick(func() {
					// The image at hand, or the node's; one the node has
					// downloads from it.
					p := &markdown.Preview{Title: a.Name, Subtitle: format.Bytes(a.Size)}
					if a.Uploaded != nil {
						p.Src = "/nodes/" + k.se.Key.Node + "/attachments/" + url.PathEscape(a.Uploaded.ID)
						p.Download = p.Src + "?download=1"
					}
					if a.Image != nil {
						p.Image = picture.Whole(a.Image)
					}
					k.box.Show(p)
				}).
				Children(func() {
					ui.Image(img).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill), s.Opacity(faded))
					if a.Uploaded == nil {
						ui.Box().Style(veil).Children(func() { icon.Spinner(16, "上传中") })
					}
				})
			ui.Button("").Label("移除 " + a.Name).Style(unchipImg).OnClick(remove).Children(func() { icon.Of(icon.X, 12) })
		})
		return
	}
	ui.Row().Style(fileChip).Tooltip(a.Name).Children(func() {
		if a.Uploaded == nil {
			icon.Spinner(14, "上传中")
		} else {
			icon.Seti(a.Name, 14, 12)
		}
		ui.Text(a.Name).Style(s.MinWidth(0), s.SingleLine(true), s.TextColor(s.Palette.Text))
		ui.Text(format.Bytes(a.Size)).Style(muted, s.NoShrink(true), s.FontFeatures("tnum"))
		ui.Button("").Label("移除 " + a.Name).Style(unchipFile).OnClick(remove).Children(func() { icon.Of(icon.X, 12) })
	})
}

// addPaths attaches the files at paths: dropped in, or copied in a file
// manager.
func (k *composer) addPaths(paths []string) {
	var files []file
	for _, p := range paths {
		files = append(files, file{name: filepath.Base(p), mimeType: mimeOf(p), path: p})
	}
	k.addFiles(files)
}

// addFiles attaches files and uploads them to the session's node, an
// image showing as soon as it is read. A file that fails to upload goes,
// with a toast.
func (k *composer) addFiles(files []file) {
	for _, f := range files {
		f = named(f, time.Now())
		draftSeq++
		a := &Attachment{Key: fmt.Sprintf("draft-%d", draftSeq), Name: f.name, MimeType: f.mimeType, Size: int64(len(f.data))}
		if f.path != "" {
			info, err := os.Stat(f.path)
			if err != nil {
				k.fail("上传失败", err)
				continue
			}
			a.Size = info.Size()
		}
		k.addAttachment(a)
		var up *Uploaded
		k.scope.Do(func(ctx context.Context) error {
			if f.path != "" {
				var err error
				if f.data, err = os.ReadFile(f.path); err != nil {
					return err
				}
				f.path = ""
			}
			if isImage(f.mimeType) {
				if bm, err := ui.DecodeBitmapScaled(f.data, previewSide); err == nil {
					k.scope.Post(func() {
						k.editAttachment(a.Key, func(o Attachment) *Attachment { o.Image = bm; return &o })
					})
				}
			}
			var err error
			up, err = upload(ctx, k.act.Hub().HTTP, k.act.Node(k.se.Key.Node).URL, f)
			return err
		}, func(err error) {
			if err != nil {
				k.editAttachment(a.Key, func(Attachment) *Attachment { return nil })
				k.fail("上传失败", err)
				return
			}
			k.editAttachment(a.Key, func(o Attachment) *Attachment {
				return &Attachment{Key: o.Key, Name: up.Name, MimeType: up.MimeType, Size: up.Size, Image: o.Image, Uploaded: up}
			})
		})
	}
}

// addAttachment adds an attachment to the draft.
func (k *composer) addAttachment(a *Attachment) {
	k.drafts.Update(k.scopeKey, func(d Draft) Draft {
		d.Attachments = append(slices.Clip(d.Attachments), a)
		return d
	})
}

// editAttachment puts what f makes of the draft's attachment of key in its
// place, or takes it out when f returns nil; one the user removed
// meanwhile stays out.
func (k *composer) editAttachment(key string, f func(Attachment) *Attachment) {
	k.drafts.Update(k.scopeKey, func(d Draft) Draft {
		i := slices.IndexFunc(d.Attachments, func(a *Attachment) bool { return a.Key == key })
		if i < 0 {
			return d
		}
		list := slices.Clone(d.Attachments)
		if next := f(*list[i]); next == nil {
			list = slices.Delete(list, i, i+1)
		} else {
			list[i] = next
		}
		d.Attachments = list
		return d
	})
}
