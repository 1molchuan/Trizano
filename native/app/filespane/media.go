package filespane

import (
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
)

// Sound and video play in the program (the web's <audio> and <video>
// elements): the system's media framework decodes what the node serves,
// with controls of the program's own under the picture.

var (
	// A video: size-full, bg-background, object-contain, p-3.
	videoBox = s.Of(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(12), s.Background(s.Palette.Background))
	// A sound: centered, p-6, its controls at most max-w-md.
	soundBox = s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(24))
	controls = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.NoShrink(true), s.Padding(6, 12), s.Width(s.Fill))
	soundBar = s.Of(controls, s.MaxWidth(448), s.Radius(theme.RadiusXL), s.Background(theme.Muted), s.Padding(8, 12))
	clock    = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted), s.FontFeatures("tnum"), s.NoShrink(true))
)

// clockOf writes a time as 3:07.
func clockOf(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

// mediaView plays what the node serves at src, a path of the hub; src
// changing plays the next file in its place.
func (pn *pane) mediaView(src func() string, isVideo bool) {
	player := ui.NewSignalFunc[*ui.VideoPlayer](nil, nil)
	failure := ui.NewSignal("")
	var closing func()
	stop := func() {
		if closing != nil {
			closing()
			closing = nil
		}
		player.Set(nil)
	}
	ui.OnCleanup(stop)
	ui.Watch(src, func(u, _ string) {
		stop()
		failure.Set("")
		openMedia(pn, u, func(p *ui.VideoPlayer, closer func(), err error) {
			if err != nil {
				failure.Set("无法播放此文件：" + err.Error())
				return
			}
			closing = func() { p.Close(); closer() }
			player.Set(p)
		})
	})
	ui.Show(func() bool { return failure.Get() != "" }, func() {
		panes.Empty(icon.FileQuestionMark, failure.Peek(), "", nil)
	}, func() {
		ui.DynamicOn(player.Get, func(p *ui.VideoPlayer) {
			if p == nil {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon.Spinner(16, "加载中") })
				return
			}
			if isVideo {
				ui.Column().Style(videoBox).Children(func() {
					ui.Video(p).Fit(ui.Contain).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
					pn.controlsOf(p, controls)
				})
				return
			}
			ui.Column().Style(soundBox).Children(func() { pn.controlsOf(p, soundBar) })
		})
	})
}

// controlsOf are the player's play button, its position and its time.
func (pn *pane) controlsOf(p *ui.VideoPlayer, look s.Attr) {
	pos := ui.NewSignal(0.0)
	ui.Watch(func() float64 { return p.Position().Seconds() }, func(sec, _ float64) { pos.Set(sec) })
	ui.Watch(pos.Get, func(sec, _ float64) {
		if d := sec - p.Position().Seconds(); d > 0.3 || d < -0.3 {
			p.Seek(time.Duration(sec * float64(time.Second)))
		}
	})
	ui.Row().Style(look).Children(func() {
		label := func() string {
			if p.IsPlaying() {
				return "暂停"
			}
			return "播放"
		}
		ui.Button("").Label(label).Tooltip(label).Style(theme.Ghost, theme.ButtonIconSM).OnClick(func() {
			if p.Playing() {
				p.Pause()
			} else {
				p.Play()
			}
		}).Children(func() { ui.Show(p.IsPlaying, func() { icon.Of(icon.Pause, 16) }, func() { icon.Of(icon.Play, 16) }) })
		ui.DynamicOn(func() float64 { return max(p.Duration().Seconds(), 0.001) }, func(hi float64) {
			ui.Slider(pos, 0, hi).Label("播放位置").Style(s.Grow(1))
		})
		ui.Text(func() string { return clockOf(p.Position()) + " / " + clockOf(p.Duration()) }).Style(clock)
	})
}
