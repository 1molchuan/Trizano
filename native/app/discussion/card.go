package discussion

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	muted    = s.TextColor(s.Palette.TextMuted)
	strong   = s.FontWeight(s.Medium)
	oneLine  = s.Of(s.SingleLine(true), s.MinWidth(0))
	pointer  = s.Cursor(s.CursorPointer)
	codeFont = s.Font(func() string { return theme.Current().CodeFont.Get() })
	text11   = s.Of(s.FontSize(11), s.FixedLineHeight(16))
	small    = s.Of(text11, muted)

	// The card: rounded-card border border-border/75 bg-card/55 px-3.5
	// py-2.5 text-xs.
	cardBox = s.Of(s.Padding(10, 14), s.Radius(theme.RadiusCard), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.75)), s.Background(theme.Card.Alpha(0.55)), theme.TextXS, s.MinWidth(0))
	// The button that opens the tree: an outline chip of the clay.
	clayChip = s.Of(theme.Outline, s.Height(24), s.Padding(0, 8), s.Gap(4), theme.TextXS, s.BorderColor(theme.Clay.Alpha(0.35)), s.TextColor(theme.Clay),
		s.Hover(s.Background(theme.Clay.Alpha(0.1))))
	// A stage: a pill, done ones solid, the one at work in the clay, the
	// ones not reached dashed.
	stagePill = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(2, 10), s.Radius(999), s.BorderWidth(1), s.FontSize(11), s.FixedLineHeight(16), s.NoShrink(true), s.NoWrap(true))
	stageDone = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), s.TextColor(s.Palette.Text))
	stageOn   = s.Of(s.BorderColor(theme.Clay.Alpha(0.5)), s.Background(theme.Clay.Alpha(0.12)), strong, s.TextColor(theme.Clay))
	stageNext = s.Of(s.BorderColor(s.Palette.Border.Alpha(0.6)), s.BorderStyle(s.Dashed), s.Background(s.Palette.Background.Alpha(0.3)), s.TextColor(s.Palette.TextMuted.Alpha(0.8)))
	clayDot   = s.Of(theme.Dot, s.Background(theme.Clay))
	// An artifact: a mono pill of the file's name.
	artifact = s.Of(stagePill, codeFont, s.Padding(2, 8), s.Gap(4), s.MaxWidth(s.Percent(100)), s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(s.Palette.Background.Alpha(0.7)), s.TextColor(s.Palette.Text))
	openable = s.Of(pointer, s.Hover(s.BorderColor(theme.Clay.Alpha(0.45)), s.Background(theme.Clay.Alpha(0.1)), s.TextColor(theme.Clay)))
)

// phoneChip is a chip's size under sm: h-7 text-sm.
var phoneChip = s.Of(s.Height(28), s.Padding(0, 10), theme.TextSM)

// underSM is phoneChip while the window is narrower than sm.
func underSM() s.Attr {
	size := ui.Current().Size()
	return s.Dynamic(func() s.Attr {
		if size.Get().Width < windowSM {
			return phoneChip
		}
		return s.Of()
	})
}

// pulse is status-pulse, on what is mounted only while it shows.
var pulse = []ui.Keyframe{{Value: 1}, {At: 1000 * time.Millisecond, Value: 0.5}, {At: 2000 * time.Millisecond, Value: 1}}

func livePulse() s.Attr {
	return ui.LiveOpacity(ui.Keyframes(pulse, ui.KeyframeOptions{Repeat: ui.RepeatForever, NonMotion: true}))
}

// Card is a discussion's tree folded to its stages and what it produced
// (DiscussionGraphCard), which the timeline shows for a run and the setup
// for the room to be: with no graph and no error it holds its title alone,
// while Loading says it is being made.
type Card struct {
	Graph *nodev1.DiscussionGraph
	Error string
	// Loading says the graph is being made.
	Loading bool
	// Title and Note head the card; Button is the label of the button that
	// calls Open with the graph.
	Title, Note, Button string
	Open                func(*nodev1.DiscussionGraph)
	// OpenFile opens a file the run wrote; nil, the artifacts only name them.
	OpenFile func(path string)
	// Style is added to the card's own.
	Style s.Attr
}

// Show draws the card.
func (k Card) Show() {
	g := k.Graph
	hasGraph := k.Error == "" && g != nil
	active := hasGraph && g.GetActiveStage() >= 0 && int(g.GetActiveStage()) < len(g.GetStages())
	ui.Column().Style(cardBox, k.Style).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(6), strong, s.TextColor(s.Palette.Text)).Children(func() {
				icon.Of(icon.GitFork, 14).Style(s.TextColor(theme.Clay))
				ui.Text(k.Title)
			})
			if k.Note != "" {
				ui.Text(k.Note).Style(small)
			}
			if hasGraph {
				ui.Text(summary(g)).Style(small, s.FontFeatures("tnum"))
				ui.Button(k.Button).Style(clayChip, underSM(), s.Margin(0, 0, 0, s.AutoMargin)).OnClick(func() { k.Open(g) })
			}
		})
		switch {
		case k.Error != "":
			ui.Text(k.Error).Style(small, s.Margin(8, 0, 0, 0), s.TextColor(s.Palette.Danger), s.BreakAll(true))
		case hasGraph && len(g.GetStages()) > 0:
			ui.Row().Style(s.Gap(4), s.Margin(8, 0, 0, 0), s.Overflow(s.ScrollX)).Children(func() {
				for i, st := range g.GetStages() {
					if i > 0 {
						icon.Of(icon.ArrowRight, 12).Style(s.TextColor(s.Palette.TextMuted.Alpha(0.5)))
					}
					on := active && i == int(g.GetActiveStage())
					look := stageNext
					switch {
					case on:
						look = stageOn
					case !active || i < int(g.GetActiveStage()):
						look = stageDone
					}
					ui.Row().Style(stagePill, look).Children(func() {
						if on {
							ui.Box().Style(clayDot, livePulse())
						}
						ui.Text(st)
					})
				}
			})
		case k.Loading:
			ui.Text("正在生成流程预览…").Style(small, s.Margin(8, 0, 0, 0))
		}
		if hasGraph && len(g.GetArtifacts()) > 0 {
			ui.Row().Style(s.Wrap(true), s.Gap(6), s.Margin(8, 0, 0, 0), s.Align(s.Center)).Children(func() {
				ui.Text("产出：").Style(small, s.NoShrink(true))
				for _, path := range g.GetArtifacts() {
					name := path
					if i := strings.LastIndexAny(path, `/\`); i >= 0 && i+1 < len(path) {
						name = path[i+1:]
					}
					pill := ui.Row().Style(artifact).Tooltip(path).Children(func() {
						mark := icon.Of(icon.FileText, 12)
						if k.OpenFile != nil {
							mark.Style(s.TextColor(theme.Clay))
						} else {
							mark.Style(muted)
						}
						ui.Text(name).Style(oneLine)
					})
					if k.OpenFile != nil {
						pill.Style(openable).Label(path).OnClick(func() { k.OpenFile(path) })
					}
				}
			})
		}
	})
}
