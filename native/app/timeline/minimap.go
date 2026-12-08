package timeline

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// minimapTurn is a turn on the rail (MinimapTurn): its number, the item a
// click goes to, and the first lines of its message and its answer.
type minimapTurn struct {
	index                         int
	turn, anchor, user, assistant string
	failed                        bool
}

const (
	// minimapRoom is the room the rail needs left of the conversation
	// (MINIMAP_ROOM_PX): left-2 and px-1.5 around a tick of w-5.
	minimapRoom = 48
	// A tick is h-2, the ticks gap-1.5 apart, the rail py-2.5 (TICK_PX,
	// GAP_PX, PAD_PX).
	tickH, tickGap, railPad = 8, 6, 10
	// railTop is where the rail marks the turn shown: the turn whose anchor
	// is the last at or above this far under the conversation's top.
	railTop = 120
)

var (
	fenceLine = regexp.MustCompile("^(`{3,}|~{3,})")
	ruleLine  = regexp.MustCompile(`^([-*_]\s*){3,}$`)
	snipMarks = []struct {
		re   *regexp.Regexp
		with string
	}{
		{regexp.MustCompile(`^(>\s?)+`), ""},
		{regexp.MustCompile(`^#{1,6}\s+`), ""},
		{regexp.MustCompile(`^([-*+]|\d+[.)])\s+(\[[ xX]\]\s+)?`), ""},
		{regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`), "$1"},
		{regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`), "$1"},
		// (\*\*|__)(…)\1, which RE2 has no back reference for.
		{regexp.MustCompile(`\*\*(\S(?:.*?\S)?)\*\*`), "$1"},
		{regexp.MustCompile(`__(\S(?:.*?\S)?)__`), "$1"},
		{regexp.MustCompile(`~~(\S(?:.*?\S)?)~~`), "$1"},
		{regexp.MustCompile(`\*(\S(?:.*?\S)?)\*`), "$1"},
	}
	inlineCode = regexp.MustCompile("`+([^`]+)`+")
)

// plainSnippet is a message's first line of text, its Markdown marks left
// out, cut to max characters.
func plainSnippet(text string, max int) string {
	for _, raw := range strings.Split(text, "\n") {
		l := strings.TrimSpace(raw)
		if fenceLine.MatchString(l) || ruleLine.MatchString(l) {
			continue
		}
		for _, m := range snipMarks {
			l = m.re.ReplaceAllString(l, m.with)
		}
		l = strings.TrimSpace(inlineCode.ReplaceAllString(underscores(l), "$1"))
		if l == "" {
			continue
		}
		if r := []rune(l); len(r) > max {
			return string(r[:max-1]) + "…"
		}
		return l
	}
	return ""
}

// word is JavaScript's \w.
func word(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// underscores takes the underscores off _emphasis_, as JavaScript's
// /(^|\W)_(\S(?:.*?\S)?)_(?=\W|$)/g does with "$1$2", which RE2 cannot
// say: the closing one is looked for after the opening one, the shortest
// emphasis of two characters or more first, then of one.
func underscores(l string) string {
	r := []rune(l)
	space := func(i int) bool { return strings.TrimSpace(string(r[i])) == "" }
	closes := func(c int) bool { return r[c] == '_' && !space(c-1) && (c+1 == len(r) || !word(r[c+1])) }
	var out []rune
	for p := 0; p < len(r); {
		open := -1
		if p == 0 && r[0] == '_' {
			open = 0
		} else if !word(r[p]) && p+1 < len(r) && r[p+1] == '_' {
			open = p + 1
		}
		c := -1
		if open >= 0 && open+1 < len(r) && !space(open+1) {
			for i := open + 3; i < len(r) && c < 0; i++ {
				if closes(i) {
					c = i
				}
			}
			if c < 0 && open+2 < len(r) && closes(open+2) {
				c = open + 2
			}
		}
		if c < 0 {
			out = append(out, r[p])
			p++
			continue
		}
		out = append(append(out, r[p:open]...), r[open+1:c]...)
		p = c + 1
	}
	return string(out)
}

// minimapTurns are the turns of the items for the rail, numbered on from
// the turns not loaded (extractMinimapTurns).
func minimapTurns(items []*nodev1.Item, earlier int) []minimapTurn {
	var order []*minimapTurn
	byTurn := map[string]*minimapTurn{}
	hasUser := map[string]bool{}
	for _, it := range items {
		if it.GetParentToolId() != "" || it.GetTurn() == "" && it.GetNotice() != nil {
			continue
		}
		tid := turnOf(it)
		e, ok := byTurn[tid]
		if !ok {
			e = &minimapTurn{index: earlier + len(order) + 1, turn: tid, anchor: it.GetId()}
			byTurn[tid] = e
			order = append(order, e)
		}
		switch b := it.GetBody().(type) {
		case *nodev1.Item_User:
			hasUser[tid] = true
			e.anchor = it.GetId()
			if cbs := b.User.GetWatchCallbacks(); len(cbs) > 0 {
				names := make([]string, len(cbs))
				for i, cb := range cbs {
					names[i] = cb.GetTitle()
					if names[i] == "" {
						names[i] = cb.GetSession()
					}
				}
				e.user = "回调：" + strings.Join(names, "、")
			} else if e.user == "" {
				e.user = plainSnippet(b.User.GetText(), 72)
			}
		case *nodev1.Item_Text:
			// A turn with no message folds its work: it is found by its last
			// reply but a plan, which shows.
			if !hasUser[tid] && !b.Text.GetPlan() {
				e.anchor = it.GetId()
			}
			if b.Text.GetText() != "" {
				e.assistant = plainSnippet(b.Text.GetText(), 96)
			}
		case *nodev1.Item_TurnEnd:
			if b.TurnEnd.GetOutcome() == nodev1.TurnOutcome_TURN_OUTCOME_FAILED {
				e.failed = true
			}
		}
	}
	out := make([]minimapTurn, len(order))
	for i, e := range order {
		out[i] = *e
	}
	return out
}

// tickAt is the tick under a point of the rail, offsetY from its top, the
// rail scrolled by scrollTop.
func tickAt(offsetY, scrollTop float32, count int) int {
	return min(count-1, max(0, int((offsetY+scrollTop-railPad+tickGap/2)/(tickH+tickGap))))
}

var (
	// The rail (TurnMinimap): left-2 at mid height, a column of ticks that
	// scrolls past 55% of the view.
	railBox = s.Of(s.Position(s.Absolute), s.Left(8), s.Top(0), s.Bottom(0), s.ZIndex(20), s.Direction(s.Horizontal), s.Align(s.Center))
	rail    = s.Of(s.Gap(tickGap), s.Padding(railPad, 6), s.Radius(999), pointer, s.NoShrink(true))
	tickBox = s.Of(s.Width(20), s.Height(tickH), s.Padding(2, 0), s.Justify(s.Center), s.NoShrink(true))
	tickBar = s.Of(s.Height(2), s.Radius(1), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond}, Colors: true, Size: true}))
	// turnPreview is the turn hovered (ms-2 w-64), in glass.
	turnPreview = s.Of(s.Margin(0, 0, 0, 8), s.Width(256), s.Gap(4), s.Padding(8, 12), s.Radius(theme.RadiusXL), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Glass), theme.ShadowPanel, theme.TextXS)
)

// minimap is the rail of turns beside a conversation of two turns or more
// with room for it: hovering a tick previews its turn, a click or a drag
// along it goes to the turn, and the turn in view is marked.
func (v *view) minimap() {
	turns := ui.NewMemoFunc(func() []minimapTurn {
		items := v.t.Items.Get()
		values := make([]*nodev1.Item, len(items))
		for i, it := range items {
			values[i] = it.Value.Get()
		}
		return minimapTurns(values, v.t.Earlier.Get())
	}, slices.Equal)
	listSize := v.list.Size()
	room := func() bool {
		w := listSize.Get().Width
		chat, _ := theme.ChatMax().Resolve(w)
		return (w-min(w-2*v.lane.Get(), chat))/2 >= minimapRoom
	}
	active, hovered := ui.NewSignal(0), ui.NewSignal(-1)
	// The turn marked follows the conversation as it scrolls and changes.
	ui.WatchFunc(func() any { return [3]any{v.scroll.Y(), v.rows.Get(), len(turns.Get())} }, func(any, any) {
		active.Set(v.turnInView(turns.Peek()))
	}, nil)
	ui.Show(func() bool { return room() && len(turns.Get()) >= 2 }, func() {
		state := ui.NewScrollState()
		dragging, last := false, -1
		at := func(y float32) int { return tickAt(y, state.Y(), len(turns.Peek())) }
		jump := func(i int) {
			last = i
			active.Set(i)
			v.jump(turns.Peek()[i].anchor, true)
		}
		// The tick marked stays in sight on a rail that scrolls, unless the
		// pointer drags along it.
		show := func(i int, view float32) {
			top := float32(i * (tickH + tickGap))
			if top < state.Y() {
				state.ScrollTo(0, top)
			} else if top+tickH+2*railPad > state.Y()+view {
				state.ScrollTo(0, top+tickH+2*railPad-view)
			}
		}
		ui.Row().Style(railBox).PassThrough(true).Label("对话轮次导航").Children(func() {
			var r ui.Element
			r = ui.ScrollView().TrackScroll(state).Scrollbars(false).Style(rail, s.MaxHeight(func() s.Length { return s.Px(0.55 * v.c.Size().Get().Height) })).
				Role(ui.RoleSlider).Label("跳转对话轮次").Focusable().
				Value(func() string { return fmt.Sprintf("%d/%d", active.Get()+1, len(turns.Get())) }).
				OnPointer(func(ev ui.PointerEvent) {
					switch ev.Kind {
					case ui.PointerPress:
						dragging = true
						i := at(ev.Y)
						hovered.Set(i)
						jump(i)
					case ui.PointerMove:
						i := at(ev.Y)
						hovered.Set(i)
						if dragging && i != last {
							show(i, r.Bounds().H)
							jump(i)
						}
					case ui.PointerRelease, ui.PointerCancel:
						dragging, last = false, -1
						b := r.Bounds()
						if ev.Kind == ui.PointerCancel || ev.Pointer != ui.PointerMouse || ev.X < 0 || ev.Y < 0 || ev.X > b.W || ev.Y > b.H {
							hovered.Set(-1)
						}
					}
				}).
				OnPointerMove(func(_, y float32) { hovered.Set(at(y)) }).
				OnHover(func(in bool) {
					if !in && !dragging {
						hovered.Set(-1)
					}
				}).
				OnKey(func(k ui.KeyEvent) bool {
					switch n := len(turns.Peek()); {
					case k.Key == ui.KeyDown && k.Mods == 0 && active.Peek() < n-1:
						jump(active.Peek() + 1)
					case k.Key == ui.KeyUp && k.Mods == 0 && active.Peek() > 0:
						jump(active.Peek() - 1)
					default:
						return false
					}
					return true
				})
			r.Children(func() {
				ui.For(turns, func(t minimapTurn) string { return t.turn }, func(t minimapTurn) {
					i := func() int { return slices.IndexFunc(turns.Get(), func(x minimapTurn) bool { return x.turn == t.turn }) }
					ui.Column().Style(tickBox).Children(func() {
						ui.Box().Style(tickBar, s.Width(func() s.Length {
							switch i() {
							case hovered.Get():
								return 20
							case active.Get():
								return 16
							}
							return 10
						}), s.Background(func() s.Color {
							switch {
							case t.failed:
								return s.Palette.Danger.Alpha(0.8)
							case i() == active.Get() || i() == hovered.Get():
								return theme.Clay
							}
							return s.Palette.TextMuted.Alpha(0.35)
						}))
					})
				})
			})
			ui.Watch(func() int { return active.Get() }, func(i, _ int) {
				if !dragging {
					show(i, r.Bounds().H)
				}
			})
			ui.DynamicOn(func() int { return hovered.Get() }, func(i int) {
				if i < 0 || i >= len(turns.Peek()) {
					return
				}
				t := turns.Peek()[i]
				ui.Column().Style(turnPreview).PassThrough(true).Children(func() {
					ui.Row().Style(s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Text(fmt.Sprintf("第 %d 轮", t.index)).Style(strong, s.TextColor(s.Palette.Text), s.FontFeatures("tnum"))
						if t.failed {
							ui.Text("失败").Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
						}
					})
					if t.user != "" {
						ui.Text(t.user).Style(s.MaxLines(2), strong, s.TextColor(s.Palette.Text.Alpha(0.9)))
					}
					if t.assistant != "" {
						ui.Text(t.assistant).Style(s.MaxLines(2), muted)
					}
				})
			})
		})
	})
}

// turnInView is the turn whose anchor is the last at or above railTop
// under the conversation's top (Timeline's measure).
func (v *view) turnInView(turns []minimapTurn) int {
	first, last := v.list.Visible()
	rows := v.rows.Peek()
	top := v.list.Bounds().Y + railTop
	for i := len(turns) - 1; i >= 0; i-- {
		at, ok := v.ctx.Peek().top[turns[i].anchor]
		if !ok {
			continue
		}
		if at < first {
			return i
		}
		if el, made := v.els[rows[at]]; at < last && made && el.Bounds().Y <= top {
			return i
		}
	}
	return 0
}
