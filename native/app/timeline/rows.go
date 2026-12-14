package timeline

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/1molchuan/trizano/native/app/format"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/nav"
	"github.com/1molchuan/trizano/native/app/picture"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

const (
	// A message longer than 240 characters or 4 lines is clamped to 4 lines
	// until opened (UserRow's LONG_CHARS and LONG_LINES).
	longChars, longLines = 240, 4
	// planChars is the length past which a plan folds (PlanCard's
	// COLLAPSE_CHARS).
	planChars = 900
)

var (
	// The person's message (UserRow): a column of its pins, images and
	// files above a card of its words, 15 on 22.
	mine     = s.Of(s.Gap(6), s.Align(s.Start), s.Width(s.Fill))
	chips    = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Width(s.Fill))
	strip    = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Width(s.Fill), s.Overflow(s.ScrollX))
	pinChip  = s.Of(s.Gap(4), s.Padding(2, 8), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.FontSize(11), muted, s.MinWidth(0))
	pinOff   = s.Of(pinChip, s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Muted.Alpha(0.5)))
	thumb    = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.7)), s.Background(theme.Card), s.Overflow(s.Clip), pointer, s.NoShrink(true), s.Hover(s.Opacity(0.9)))
	thumbBig = s.Of(thumb, s.Radius(theme.RadiusXL))
	fileChip = s.Of(s.Height(32), s.MaxWidth(240), s.Gap(6), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.Text), s.NoShrink(true), pointer, s.Hover(s.Background(s.Palette.SurfaceHover)))
	bubble = s.Of(s.Width(s.Fill), s.Padding(10, 14), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card),
		s.FontSize(15), s.FixedLineHeight(22), s.TextColor(s.Palette.Text))
	// reveal is what shows over a row while it is hovered: its time and its
	// buttons.
	reveal    = s.Of(s.Position(s.Absolute), s.Top(6), s.Right(8), s.Gap(4), s.Padding(0, 4), s.Radius(theme.RadiusMD), s.Background(theme.Card.Alpha(0.9)), hidden)
	clockText = s.Of(theme.TextXS, muted, s.NoShrink(true), s.FontFeatures("tnum"))
	badge     = s.Of(s.Gap(2), s.FontSize(13.5), s.FontWeight(s.Medium), s.MaxWidth(288))
	expander  = s.Of(theme.Ghost, theme.ButtonXS)
	// A reply's foot: its copy and fork buttons and how long ago it came.
	foot = s.Of(s.Margin(6, 0, 0, -4), s.Gap(4), s.TextColor(s.Palette.TextMuted.Alpha(0.75)))
	ago  = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted.Alpha(0.8)), s.Margin(0, 0, 0, 2), s.FontFeatures("tnum"))
	// A plan is a card of p-4, its words cut at 416 (max-h-104) and faded
	// out under 96 while long.
	planBox  = s.Of(theme.CardBox, s.Padding(16))
	planHead = s.Of(s.Justify(s.SpaceBetween), s.Gap(12))
	planFade = s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(96),
		ui.GradientFill(&ui.LinearGradient{Angle: 0, Stops: []ui.GradientStop{{Color: theme.Card, At: 0}, {Color: theme.Card.Alpha(0.8), At: 0.5}, {Color: s.Transparent, At: 1}}}))
	// The steps of a turn: a card whose head opens and closes the list,
	// which scrolls past 256.
	todoHead = s.Of(s.Gap(6), s.Padding(8, 12), theme.TextXS, muted, pointer, s.Hover(s.TextColor(s.Palette.Text)))
	todoBox  = s.Of(s.MaxHeight(256), s.Gap(6), s.Padding(10, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	todoRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), theme.TextSM)
	todoMark = s.Of(s.Margin(3, 0, 0, 0))
	todoDone = s.Of(muted, s.Strikethrough(true))
	// A notice of a warning or an error is a card in its color; an info one
	// a line of text between rules.
	noticeCard = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(12, 14), s.Radius(theme.RadiusCard), theme.TextSM)
	ruleRow    = s.Of(s.Gap(12), s.Padding(4, 0), theme.TextXS, muted)
	rule       = s.Of(s.Height(1), s.Grow(1), s.Background(theme.Divider))
	// The line of an approval waiting, which leads to the composer.
	approvalLine = s.Of(line, s.Align(s.Start), s.Width(s.Fill), pointer, s.Hover(s.Background(s.Palette.Text.Alpha(0.03))))
	waitWords    = s.Of(theme.TextXS, s.TextColor(theme.WarningForeground), s.NoShrink(true), s.Margin(0, 0, 0, s.AutoMargin))
	plain        = s.Of(theme.TextSM, s.FixedLineHeight(24), s.Padding(2, 0))
	// The handoff a session came of: a card, max-w-2xl, mb-5.
	handoffBox = s.Of(s.Width(s.Fill), s.MaxWidth(672), s.AlignSelf(s.Center), s.Margin(0, 0, 20, 0), s.Padding(10, 16), s.Radius(theme.RadiusCard), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(theme.Card), theme.ShadowCard, theme.TextXS)
	handoffLink = s.Of(s.Gap(4), s.Padding(2, 6), s.Radius(theme.RadiusSM), pointer, s.Hover(s.Background(s.Palette.SurfaceHover)))
	preview     = s.Of(s.Margin(10, 0, 0, 0), s.MaxHeight(256), s.Padding(10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider),
		s.Background(s.Palette.Background.Alpha(0.8)), s.FontSize(11), s.LineHeight(1.625), codeFont, muted)
)

// tokens are the delegation and session links of a message's text
// (lib/delegationTokens.ts).
var tokens = regexp.MustCompile(`\[#([^\]]+)\]\(trizano-delegate://([^/\s)]+)/([^?\s)]+)(?:\?ws=([^\s)]+))?\)|\[@([^\]]+)\]\(trizano-session://([^/\s)]+)/(sessions/[^\s)]+)\)`)

// words are the text of a message, its links shown as their names: "#name"
// for a delegation, "@name" for a session, as the message is copied.
func words(text string) string {
	return tokens.ReplaceAllStringFunc(text, func(m string) string {
		g := tokens.FindStringSubmatch(m)
		if g[1] != "" {
			return "#" + g[1]
		}
		return "@" + g[5]
	})
}

// long says a message is clamped until opened.
func long(text string) bool {
	return utf8.RuneCountInString(text) > longChars || strings.Count(text, "\n")+1 > longLines
}

// user is a person's message: its pins, images and files, and its words,
// clamped while long, with its time and a copy button over them on hover.
func (v *view) user(sl *slot) {
	it := v.byID(sl.row.Peek().Item.GetId())
	expanded := v.fold("user:"+sl.key, false)
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		u := val.GetUser()
		var images, files []*nodev1.Attachment
		for _, a := range u.GetAttachments() {
			if strings.HasPrefix(strings.ToLower(a.GetMimeType()), "image/") {
				images = append(images, a)
			} else {
				files = append(files, a)
			}
		}
		plainText := words(u.GetText())
		isLong := long(plainText)
		editable := func() bool { return v.ctx.Get().editable[it.ID] }
		edit := func() {
			ui.Button("").Style(theme.Ghost, theme.ButtonIconXS).Label("编辑").Tooltip("编辑").Hidden(func() bool { return !editable() }).
				OnClick(func() { v.h.Edit(v.key, it.ID, v.ctx.Peek().indices[turnOf(val)], u) }).
				Children(func() { icon.Of(icon.Pencil, 12) })
		}
		ui.Column().Group().Style(mine).Children(func() {
			v.pins(u.GetPinned())
			if len(images) > 0 {
				ui.Row().Style(s.When(expanded, chips, s.Gap(8)), s.When(func() bool { return !expanded.Get() }, strip)).Children(func() {
					for _, a := range images {
						v.thumb(a, expanded)
					}
					if !isLong {
						v.expand(expanded, "展开图片")
					}
				})
			}
			if len(files) > 0 {
				ui.Row().Style(s.When(expanded, chips), s.When(func() bool { return !expanded.Get() }, strip)).Children(func() {
					for _, a := range files {
						ui.Row().Style(fileChip).Label(a.GetName()).Tooltip(a.GetName()).OnClick(func() { markdown.Download(v.c, v.act, a.GetName(), v.attachment(a)+"?download=1") }).Children(func() {
							icon.Seti(a.GetName(), 14, 12)
							ui.Text(a.GetName()).Style(oneLine)
							ui.Text(format.Bytes(a.GetSize())).Style(muted, s.NoShrink(true))
							icon.Of(icon.Download, 12).Style(muted)
						})
					}
					if len(files) > 3 && !isLong && len(images) == 0 {
						v.expand(expanded, "展开附件")
					}
				})
			}
			if u.GetText() != "" {
				ui.Box().Style(bubble).Children(func() {
					v.messageText(u.GetText()).Style(s.MaxLines(func() int {
						if isLong && !expanded.Get() {
							return longLines
						}
						return 0
					}))
					ui.Row().Style(reveal, s.When(func() bool { return !v.hover() }, s.Opacity(1))).Children(func() {
						v.rowTime(val.GetCreateTime(), true)
						edit()
						v.copyButton("复制", func() string { return plainText })
					})
				})
			} else {
				// A message of attachments alone has its time and its edit
				// button at the row's corner.
				ui.Row().Style(reveal, s.Top(0), s.Right(0), s.Background(s.Palette.Background.Alpha(0.9)), s.When(func() bool { return !v.hover() }, s.Opacity(1))).Children(func() {
					v.rowTime(val.GetCreateTime(), true)
					edit()
				})
			}
			if isLong {
				ui.Button(func() string {
					if expanded.Get() {
						return "收起"
					}
					return "展开"
				}).Style(expander).OnClick(func() { expanded.Set(!expanded.Peek()); v.toggled() })
			}
		})
	})
}

// expand is the button that opens a message's strip of images or files.
func (v *view) expand(expanded *ui.Signal[bool], label string) {
	ui.Button("").Style(expander, s.NoShrink(true)).Label(label).Tooltip(label).Hidden(expanded).OnClick(func() { expanded.Set(true); v.toggled() }).Children(func() {
		icon.Of(icon.ChevronDown, 14)
		ui.Text("展开")
	})
}

// messageText is a message's words, its delegation and session links drawn
// as their marks and names.
func (v *view) messageText(text string) ui.Element {
	return pans(ui.RichText(func() {
		at := 0
		for _, m := range tokens.FindAllStringSubmatchIndex(text, -1) {
			if m[0] > at {
				ui.Text(text[at:m[0]])
			}
			at = m[1]
			g := func(i int) string { return text[max(m[2*i], 0):max(m[2*i+1], 0)] }
			if m[2] >= 0 {
				ui.Row().Style(badge, s.TextColor(theme.Delegation)).Children(func() {
					icon.Agent(g(3), 14)
					ui.Text(g(1)).Style(oneLine)
				})
				continue
			}
			node, session := g(6), g(7)
			ui.Row().Style(badge, s.TextColor(theme.SessionLink), pointer, s.Hover(s.Underline(true))).OnClick(func() {
				nav.Use().Go(nav.SessionOf(state.KeyOf(node, session)))
			}).Children(func() {
				icon.Of(icon.MessageSquare, 14)
				ui.Text(g(5)).Style(oneLine)
			})
		}
		if at < len(text) {
			ui.Text(text[at:])
		}
	}).Selectable())
}

// pins are the notes and plans a message attached, and those it let go.
func (v *view) pins(pinned []*nodev1.PinnedKnowledge) {
	if len(pinned) == 0 {
		return
	}
	var on, off []string
	for _, p := range pinned {
		label := "笔记 " + p.GetTitle()
		if strings.Contains(p.GetName(), "/plans/") {
			label = "计划 " + p.GetTitle()
		}
		if p.GetAttached() {
			on = append(on, label)
		} else {
			off = append(off, label)
		}
	}
	ui.Row().Style(chips).Children(func() {
		if len(on) > 0 {
			ui.Row().Style(pinChip).Children(func() {
				icon.Of(icon.Pin, 12)
				ui.Text("附上了 " + strings.Join(on, "、")).Style(oneLine)
			})
		}
		if len(off) > 0 {
			ui.Row().Style(pinOff).Children(func() {
				icon.Of(icon.PinOff, 12)
				ui.RichText(func() {
					ui.Text("已取消挂接 ")
					ui.Text(strings.Join(off, "、")).Style(s.Strikethrough(true))
				}).Style(oneLine)
			})
		}
	})
}

// thumb is an attached image: a square of 48 (56 from sm) while the strip
// is closed, at most 256 by 208 open.
func (v *view) thumb(a *nodev1.Attachment, expanded *ui.Signal[bool]) {
	img := v.image(a)
	wide := func() bool { return v.c.Size().Get().Width >= theme.LaneBreak }
	ui.Box().Style(s.When(func() bool { return !expanded.Get() }, thumb), s.When(expanded, thumbBig)).Label(a.GetName()).Tooltip(a.GetName()).
		OnClick(func() {
			v.box.Show(&markdown.Preview{Src: v.attachment(a), Title: a.GetName(), Subtitle: format.Bytes(a.GetSize()), Download: v.attachment(a) + "?download=1"})
		}).Children(func() {
		ui.Image(img).Fit(ui.Cover).Style(s.Width(func() s.Length {
			switch {
			case expanded.Get():
				return s.Auto
			case wide():
				return 56
			}
			return 48
		}), s.Height(func() s.Length {
			switch {
			case expanded.Get():
				return s.Auto
			case wide():
				return 56
			}
			return 48
		}), s.When(expanded, s.MaxHeight(thumbMaxH), s.MaxWidth(thumbMaxW)))
	})
}

// thumbMaxW and thumbMaxH bound an attached image opened in its strip
// (max-w-64 max-h-52), the largest it shows in the timeline.
const thumbMaxW, thumbMaxH = 256, 208

// image loads an attachment's image once for the timeline.
// attachment is where the hub serves an attachment of the session's node
// (attachmentUrl), from the hub's own address.
func (v *view) attachment(a *nodev1.Attachment) string {
	return "/nodes/" + v.key.Node + "/attachments/" + url.PathEscape(a.GetId())
}

func (v *view) image(a *nodev1.Attachment) *ui.Signal[ui.ImageSource] {
	u := v.act.Node(v.key.Node).URL + "/attachments/" + url.PathEscape(a.GetId())
	if sig, ok := v.images[u]; ok {
		return sig
	}
	sig := ui.NewSignalFunc[ui.ImageSource](nil, nil)
	v.images[u] = sig
	var bm ui.ImageSource
	v.scope.Do(func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		res, err := v.act.Hub().HTTP.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("无法加载图片 %s：%s", a.GetName(), res.Status)
		}
		data, err := io.ReadAll(res.Body)
		if err != nil {
			return err
		}
		bm, err = picture.Thumbnail(v.c, data, thumbMaxW, thumbMaxH)
		return err
	}, func(err error) {
		if err != nil {
			v.m.Report(err)
			return
		}
		sig.Set(bm)
	})
	return sig
}

// rowTime is the time of a row, as the setting writes it; it shows while
// the row is hovered, or always.
func (v *view) rowTime(ts *timestamppb.Timestamp, always bool) {
	if ts == nil {
		return
	}
	el := ui.Text(func() string { return format.Clock(ts.AsTime(), v.now.Get(), v.set.TimeFormat.Get()) }).Style(clockText)
	if !always {
		el.Style(hidden, s.When(func() bool { return !v.hover() }, s.Opacity(1)))
	}
}

// assistant is a reply, streaming in; the turn's closing one, once done,
// has its copy and fork buttons and how long ago it came below it.
func (v *view) assistant(sl *slot) {
	it := v.byID(sl.row.Peek().Item.GetId())
	streaming := func() bool { return it.Value.Get().GetText().GetStreaming() }
	ui.Column().Style(s.Padding(0, 2), s.MinWidth(0), s.When(func() bool { return v.hovered.Get() == it.ID }, lit)).Children(func() {
		v.quotable(it.ID, it.Text, streaming)
		ui.Show(func() bool { return sl.row.Get().Final && !streaming() }, func() {
			ui.Row().Style(foot).Children(func() {
				v.copyButton("复制", it.Text.Peek)
				if !v.o.inner && v.h.QuoteToMain != nil {
					ui.ButtonBase().Style(copyLook).Label("引用到主会话").Tooltip("引用到主会话").
						OnClick(func() { v.h.QuoteToMain(it.ID, it.Text.Peek()) }).Children(func() { icon.Of(icon.Quote, 12) })
				}
				turn := func() int { return v.ctx.Get().indices[turnOf(it.Value.Get())] }
				// The overlay forks nothing, nor does a discussion room.
				if !v.o.inner && v.info.Peek().GetAgent() != discussionAgent {
					forkTip := func() string { return fmt.Sprintf("从第 %d 轮分叉出新会话", turn()) }
					ui.ButtonBase().Style(copyLook).Label(forkTip).Tooltip(forkTip).
						OnClick(func() { v.h.Fork(turn()) }).Children(func() { icon.Of(icon.GitFork, 12) })
				}
				if ts := it.Value.Peek().GetCreateTime(); ts != nil {
					ui.Text(func() string { return format.RelativeTime(ts.AsTime(), v.now.Get()) }).Style(ago)
				}
			})
		})
	})
}

// turnOf is the turn an item's row numbers by: its turn, or the item.
func turnOf(it *nodev1.Item) string {
	if it.GetTurn() != "" {
		return it.GetTurn()
	}
	return it.GetId()
}

// planRow is a plan the agent proposed, which the session's latest plan at
// rest in plan mode offers to carry out.
func (v *view) planRow(sl *slot) {
	it := v.byID(sl.row.Peek().Item.GetId())
	ui.DynamicOn(func() bool { return v.ctx.Get().runnable == it.ID }, func(runnable bool) {
		var run func(done func())
		if runnable {
			run = v.runPlan
		}
		v.planCard(it.Text.Get, run)
	})
}

// runPlan leaves plan mode, then asks the agent to carry the plan out.
func (v *view) runPlan(done func()) {
	var res *nodev1.UpdateSessionResponse
	plan := false
	v.scope.Do(func(ctx context.Context) error {
		var err error
		res, err = v.act.Node(v.key.Node).Sessions.UpdateSession(ctx, &nodev1.UpdateSessionRequest{Name: "sessions/" + v.key.Session, Plan: &plan})
		return err
	}, func(err error) {
		done()
		if err != nil {
			toast.Show(v.c, toast.Toast{Title: "无法按计划执行", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		v.act.PutSession(v.key.Node, res.GetSession())
		v.act.Send(v.key, "按这个计划执行")
	})
}

// planCard is a proposed plan (PlanCard): copied whole, folded while long,
// and carried out by run when given.
func (v *view) planCard(text func() string, run func(done func())) {
	expanded, starting := ui.NewSignal(false), ui.NewSignal(false)
	isLong := func() bool { return utf8.RuneCountInString(text()) > planChars }
	collapsed := func() bool { return isLong() && !expanded.Get() }
	ui.Column().Style(planBox).Children(func() {
		ui.Row().Style(planHead).Children(func() {
			ui.Text("计划").Style(theme.TextSM, strong)
			v.copyButton("复制计划", text)
		})
		ui.Box().Style(s.Margin(12, 0, 0, 0), s.When(collapsed, s.MaxHeight(416), s.Overflow(s.Clip))).Children(func() {
			v.markdown(text, nil, lookReply)
			ui.Box().Style(planFade).Hidden(func() bool { return !collapsed() })
		})
		ui.Row().Style(s.Margin(12, 0, 0, 0), s.Justify(s.SpaceBetween), s.Gap(8)).Hidden(func() bool { return !isLong() && run == nil }).Children(func() {
			ui.Button(func() string {
				if expanded.Get() {
					return "收起计划"
				}
				return "展开计划"
			}).Style(expander, s.Invisible(func() bool { return !isLong() })).OnClick(func() { expanded.Set(!expanded.Peek()); v.toggled() })
			if run != nil {
				ui.Button("").Style(theme.Primary, theme.ButtonXS).Label("按计划执行").Disabled(starting).OnClick(func() {
					starting.Set(true)
					run(func() { starting.Set(false) })
				}).Children(func() {
					ui.Show(starting, func() { icon.Spinner(14, "加载中") }, func() { icon.Of(icon.Play, 14) })
					ui.Text("按计划执行")
				})
			}
		})
	})
}

// todosCard is the turn's steps, its fold kept with the others.
func (v *view) todosCard(it *state.Item) {
	TodosCard(it, TodosOptions{Open: v.fold("todos:"+it.ID, true), OnChange: v.toggled})
}

// TodosOptions says how a TodosCard folds.
type TodosOptions struct {
	// Open is whether the list shows.
	Open *ui.Signal[bool]
	// OnChange, unless nil, is called as the head opens or closes the list.
	OnChange func()
	// Label, unless "", names the head for assistive tools, which else read
	// the words in it.
	Label string
}

// TodosCard is the turn's steps (TodosCard): a card whose head opens and
// closes the list.
func TodosCard(it *state.Item, o TodosOptions) {
	open := o.Open
	list := func() []*nodev1.Todo { return it.Value.Get().GetTodos().GetTodos() }
	ui.Column().Style(theme.CardBox).Children(func() {
		co := ui.CollapsibleBase(open)
		co.Trigger.Style(todoHead)
		if o.OnChange != nil {
			co.Trigger.OnChange(o.OnChange)
		}
		if o.Label != "" {
			co.Trigger.Label(o.Label)
		}
		co.Trigger.Children(func() {
			icon.Of(icon.ListTodo, 14)
			ui.Text("本轮步骤")
			ui.Text(func() string {
				done := 0
				for _, t := range list() {
					if t.GetState() == nodev1.TodoState_TODO_STATE_COMPLETED {
						done++
					}
				}
				return fmt.Sprintf("%d/%d 已完成", done, len(list()))
			}).Style(s.FontFeatures("tnum"))
			icon.Of(icon.ChevronRight, 14).Style(s.When(open.Get, turned), s.Margin(0, 0, 0, s.AutoMargin))
		})
		co.Panel(func(ui.Element) {
			ui.ScrollView().Style(todoBox).Children(func() { todoList(list) })
		})
	})
}

// todoList is a list of steps, each marked done, going or to do.
func todoList(list func() []*nodev1.Todo) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			for _, td := range list() {
				ui.Row().Style(todoRow).Children(func() {
					switch td.GetState() {
					case nodev1.TodoState_TODO_STATE_COMPLETED:
						icon.Of(icon.CircleCheck, 14).Style(todoMark, muted)
						ui.Text(td.GetText()).Style(todoDone)
					case nodev1.TodoState_TODO_STATE_IN_PROGRESS:
						icon.Spinner(14, "进行中").Style(todoMark, s.TextColor(s.Palette.Text))
						ui.Text(td.GetText())
					default:
						icon.Of(icon.Circle, 14).Style(todoMark, muted)
						ui.Text(td.GetText())
					}
				})
			}
		})
	})
}

var notices = map[nodev1.NoticeLevel]struct {
	icon       *ui.SVG
	text, face s.Color
	role       ui.AccessRole
}{
	nodev1.NoticeLevel_NOTICE_LEVEL_WARNING: {icon.TriangleAlert, theme.WarningForeground, theme.WarningSurface, ui.RoleStatus},
	nodev1.NoticeLevel_NOTICE_LEVEL_ERROR:   {icon.CircleAlert, theme.DestructiveForeground, theme.ErrorSurface, ui.RoleAlert},
}

// notice is a notice (NoticeRow): an info one, which is the compaction, a
// line between rules; a warning or an error a card in its color.
func (v *view) notice(it *state.Item) {
	ui.DynamicOn(it.Value.Get, func(val *nodev1.Item) {
		n := val.GetNotice()
		look, card := notices[n.GetLevel()]
		if !card {
			ui.Row().Style(ruleRow).Children(func() {
				ui.Box().Style(rule)
				ui.Text(n.GetText()).Style(s.NoShrink(true))
				ui.Box().Style(rule)
			})
			return
		}
		ui.Row().Style(noticeCard, s.Background(look.face), s.TextColor(look.text)).Role(look.role).Children(func() {
			icon.Of(look.icon, 16).Style(s.Margin(2, 0, 0, 0))
			pans(ui.Text(n.GetText()).Selectable().Style(s.MinWidth(0), s.Grow(1)))
		})
	})
}

// workingWords are what the line of a running turn says the agent does.
var workingWords = map[worklog.Phase]string{
	worklog.PhaseThinking:        "正在思考",
	worklog.PhasePlanning:        "正在规划下一步",
	worklog.PhaseWaitingSubagent: "等待子代理",
}

// working is the shimmering line at the bottom of a running turn.
func working(sl *slot) {
	ui.Text(func() string { return workingWords[sl.row.Get().Phase] }).Style(plain, muted, Shimmer()).Role(ui.RoleStatus)
}

// stopped is the line of a turn the person stopped.
func stopped(end *nodev1.TurnEnd) {
	ui.Text("你在 "+worklog.FormatDuration(worklog.Seconds(end.GetDuration()))+"后停止了").Style(theme.TextSM, muted)
}

// approval is the line of a tool approval the agent waits on: it is
// answered over the composer, which a click leads to.
func (v *view) approval(it *state.Item) {
	ui.Row().Style(approvalLine).Label("需要批准").OnClick(func() { v.h.ShowPrompt(it.ID) }).Children(func() {
		ui.Text(func() string { return "需要批准：" + it.Value.Get().GetPrompt().GetTitle() }).Style(s.TextColor(s.Palette.Text), s.MinWidth(0))
		ui.Text("等待批准 · 前往下方确认").Style(waitWords)
	})
}

// handoff is the card a session made by a context handoff heads with: the
// agents, the turns it took, its source and the context's preview.
func (v *view) handoff() {
	hf := func() *nodev1.SessionHandoff { return v.info.Get().GetHandoff() }
	open := v.fold("handoff", false)
	ui.Column().Style(handoffBox).Children(func() {
		ui.Row().Style(s.Wrap(true), s.Gap(8)).Children(func() {
			ui.Dynamic(func() {
				h := hf()
				ui.Row().Style(s.Gap(6), strong, s.TextColor(s.Palette.Text)).Children(func() {
					icon.Agent(h.GetSourceAgent(), 14)
					ui.Text(h.GetSourceAgent())
					icon.Of(icon.ArrowRight, 12).Style(muted)
					icon.Agent(h.GetTargetAgent(), 14)
					ui.Text(h.GetTargetAgent())
				})
				omitted := ""
				if h.GetOmittedTurns() > 0 {
					omitted = fmt.Sprintf("，索引省略 %d 轮", h.GetOmittedTurns())
				}
				ui.Text(fmt.Sprintf("已交接第 %d/%d 轮上下文（携带 %d 轮%s）", h.GetCutoffTurn(), h.GetSourceTotalTurns(), h.GetIncludedTurns(), omitted)).Style(muted)
				ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(8)).Children(func() {
					if src := strings.TrimPrefix(h.GetSourceSession(), "sessions/"); src != "" {
						node := h.GetSourceNodeId()
						if node == "" {
							node = v.key.Node
						}
						ui.Row().Style(handoffLink, s.TextColor(s.Palette.Accent)).Label("源会话").OnClick(func() {
							nav.Use().Go(nav.SessionOf(state.SessionKey{Node: node, Session: src}))
						}).Children(func() {
							icon.Of(icon.ExternalLink, 12)
							ui.Text("源会话")
						})
					}
					if h.GetPreview() != "" {
						ui.Row().Style(handoffLink, s.Gap(2), muted, s.Hover(s.TextColor(s.Palette.Text))).Label("预览上下文").OnClick(func() { open.Set(!open.Peek()); v.toggled() }).Children(func() {
							ui.Text("预览上下文")
							icon.Of(icon.ChevronDown, 12).Style(s.When(func() bool { return !open.Get() }, s.Rotate(-90)))
						})
					}
				})
			})
		})
		ui.Show(func() bool { return open.Get() && hf().GetPreview() != "" }, func() {
			ui.ScrollView().Style(preview).Children(func() { pans(ui.Text(func() string { return hf().GetPreview() }).Selectable()) })
		})
	})
}
