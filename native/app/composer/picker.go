package composer

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/agentoptions"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The model picker (ModelPicker.tsx and the parts it is made of): one
// control for agent, model and the model's options, a chip that opens a
// three-pane popover above it. In a narrow footer the chip gives up its
// effort and then its model name, keeping the agent's icon.

const (
	// staleCatalog is STALE_CATALOG_MS: an agent's catalog older than this
	// is probed again as the picker opens.
	staleCatalog = 10 * time.Minute
	// pickerWidth is w-[min(35rem,calc(100vw-1rem))]; pickerHeight the
	// panes' h-86.5 beside each other, from sm (640) up.
	pickerWidth, pickerHeight, phoneMax = 560, 346, 640
	// The chip's words go below these widths of the footer: the effort at
	// 28rem, the model at 20rem; its widest is max-w-64, sm:max-w-80.
	effortWords, modelWords, chipMax, chipMaxSM = 448, 320, 256, 320
)

var (
	// chipButton is a ghost button of size chip: h-7 gap-1.5 px-2 text-sm
	// medium at 80% of the foreground.
	chipButton = s.Of(theme.Ghost, s.Height(28), theme.TextSM, s.Gap(6), s.Padding(0, 8), s.MinWidth(0), s.TextColor(s.Palette.Text.Alpha(0.8)), s.Pressed(s.Scale(1)))
	chipOpen   = s.Background(s.Palette.SurfaceHover)
	oneLine    = s.Of(s.SingleLine(true), s.MinWidth(0))
	faint      = s.Palette.Text.Alpha(0.03)
	// pickerPanel is the popover: rounded-menu, the popover's face, no
	// padding, shadow-panel.
	pickerPanel = s.Of(theme.PanelBox, s.Radius(theme.RadiusMenu), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
	// The rail of agents: w-11 p-1 gap-1 on a faint face; its buttons
	// size-9 rounded-md.
	rail        = s.Of(s.Width(44), s.NoShrink(true), s.Padding(4), s.Gap(4), s.Background(faint))
	railButton  = s.Of(s.Width(36), s.Height(36), s.NoShrink(true), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Text.Alpha(0.1))))
	railPressed = s.Background(s.Palette.Text.Alpha(0.1))
	railBlocked = s.Of(s.Opacity(0.4), s.Cursor(s.CursorNotAllowed), s.Hover(s.Background(s.Transparent)))
	// warnDot is the agent's warning: size-1.5 at top-1.5 right-1.5, ringed
	// in the popover's face; handoffBadge marks an agent to hand off to.
	warnDot      = s.Of(s.Position(s.Absolute), s.Top(4), s.Right(4), s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(theme.Popover), s.Background(s.Palette.Warning))
	handoffBadge = s.Of(s.Position(s.Absolute), s.Right(2), s.Bottom(2), s.Width(14), s.Height(14), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
		s.Background(theme.Popover), s.TextColor(theme.InfoForeground), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	// The list: its search h-9 px-3, its rows h-8 px-2 rounded-sm.
	listSide    = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border), s.Gap(0))
	searchRow   = s.Of(s.Height(36), s.NoShrink(true), s.Gap(8), s.Padding(0, 12), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), theme.TextSM)
	searchField = s.Of(s.Grow(1), s.MinWidth(0), theme.TextSM, s.PlaceholderColor(theme.Placeholder))
	listBox     = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4))
	listRowBox  = s.Of(s.Height(32), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusSM), s.Align(s.Center), theme.TextSM, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	listRowOn = s.Background(s.Palette.SurfaceHover)
	upgrade   = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true), s.Padding(0, 4), s.Radius(theme.RadiusSM), s.BorderWidth(1), s.BorderColor(theme.Info.Alpha(0.35)),
		s.Background(theme.Info.Alpha(0.15)), theme.Text3XS, s.FixedLineHeight(16), s.TextColor(theme.InfoForeground))
	emptyList = s.Of(s.Padding(6, 8), theme.TextSM, muted)
	// The effort column: w-48 on a faint face; its rows h-8 px-2 gap-2.
	effortCol   = s.Of(s.Width(192), s.NoShrink(true), s.MinHeight(0), s.Gap(0), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.Border), s.Background(faint))
	effortPhone = s.Of(s.Width(s.Fill), s.MaxHeight(240), s.MinHeight(0), s.Gap(0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(faint))
	columnHead  = s.Of(s.Height(33), s.Margin(0, 12), s.Gap(8), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border), theme.TextSM, s.NoShrink(true))
	columnBody  = s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 8, 6, 8), s.Gap(2))
	levelRow    = s.Of(s.Width(s.Fill), s.Height(32), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Start), theme.TextSM,
		s.TextColor(s.Palette.Text), s.Background(s.Transparent), s.BorderWidth(0), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.Text.Alpha(0.09))), s.Focused(s.Background(s.Palette.Text.Alpha(0.09))))
	menuRow  = s.Of(levelRow, s.Height(s.Auto), s.Padding(4, 8))
	menuOpen = s.Background(s.Palette.Text.Alpha(0.09))
	menus    = s.Of(s.Gap(2), s.Margin(4, 0, 0, 0), s.Padding(4, 0, 0, 0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border))
	// The footer: speed, toggles, thinking and the warning, px-3 py-2 gap-2.
	pickerFoot = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Padding(8, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border), s.Background(faint))
	// segGroup and segItem are Segmented and SegmentedItem.
	segGroup = s.Of(s.Direction(s.Horizontal), s.Gap(2), s.Padding(2), s.Radius(theme.RadiusLG), s.Background(s.Palette.Text.Alpha(0.06)), s.Align(s.Center))
	segItem  = s.Of(s.Height(24), s.Gap(4), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), theme.TextXS, s.FontWeight(s.Medium),
		s.NoWrap(true), muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)),
		s.Checked(s.Background(theme.Card), s.TextColor(s.Palette.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS})))
	// A switch, sm: a track 32 by 20 and a thumb of 16.
	switchRow   = s.Of(s.Height(28), s.Gap(8), s.Padding(0, 4), s.Align(s.Center), theme.TextXS, muted, s.Cursor(s.CursorPointer))
	switchTrack = s.Of(s.Width(32), s.Height(20), s.Padding(2), s.Radius(10), s.Direction(s.Horizontal), s.Align(s.Center))
	switchThumb = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	// thumbOff is the thumb of a switch off: the background's, the muted
	// foreground's in the dark.
	thumbOff = s.LightDark(s.Palette.Background, s.Palette.TextMuted)
	warning  = s.Of(s.Margin(0, 0, 0, s.AutoMargin), s.MinWidth(0), s.Gap(4), s.Align(s.Start), theme.TextXS, s.TextColor(theme.WarningForeground))
)

// PickerOptions are what a model picker needs besides its value.
type PickerOptions struct {
	// Locked is the agent a session keeps; it hands its context to others
	// through Handoff, or switches to none when Handoff is nil.
	Locked  string
	Handoff func(agent string)
	// NativeCLI starts the agent's own CLI in a terminal, as a button of the
	// footer; nil, no button.
	NativeCLI func(agent *nodev1.Agent)
	// Busy says a choice is on its way.
	Busy func() bool
	// Footer is the footer it is in.
	Footer Footer
}

// Footer is what the composer's footer tells the controls in its slots:
// its width, which they give up words below (@container/composer-footer),
// and whether a finger was used last, as a coarse pointer.
type Footer struct {
	Focused func() bool
	Width   func() float32
	Touch   func() bool
}

// ModelPicker is the chip of the node's agents, models and options, of
// which value is the one chosen: change hears the one picked.
func ModelPicker(act state.Actions, node *state.Node, value func() Choice, change func(Choice), o PickerOptions) {
	c := ui.Current()
	win := c.Size()
	scope := act.Scope()
	open := ui.NewSignal(false)
	agent := ui.NewMemo(func() *nodev1.Agent { return agentOf(node.Agents.Get(), value().Agent) })
	title := func() string {
		v, a := value(), agent.Get()
		name, model := v.Agent, v.Model
		if model == "" {
			model = "默认模型"
		}
		if a != nil {
			name = a.GetTitle()
			if m := agentoptions.ModelOf(a, v.Model); m != nil {
				model = agentoptions.ShortModelTitle(m)
			}
		}
		return name + " · " + model
	}
	toggle := func() {
		open.Set(!open.Peek())
		if open.Peek() && stale(node.Agents.Peek()) {
			var got []*nodev1.Agent
			scope.Do(func(ctx context.Context) error {
				res, err := act.Node(node.ID).Agents.ListAgents(ctx, &nodev1.ListAgentsRequest{Refresh: true})
				got = res.GetAgents()
				return err
			}, func(err error) {
				if err != nil {
					toast.Show(c, toast.Toast{Title: "无法刷新智能体目录", Description: toast.Message(err), Tone: toast.Error})
					return
				}
				node.Agents.Set(got)
			})
		}
	}
	ui.Show(func() bool { return o.Footer.Focused == nil || o.Footer.Focused() }, func() { keys.Handle(keys.ComposerModel, toggle) })
	anchor := ui.Button("").Label(func() string { return "模型：" + title() }).Tooltip(title).
		Style(chipButton, s.When(open.Get, chipOpen), s.MaxWidth(func() s.Length {
			if win.Get().Width >= phoneMax {
				return s.Px(chipMaxSM)
			}
			return s.Px(chipMax)
		})).
		OnClick(toggle)
	anchor.Children(func() {
		ui.DynamicOn(func() string { return value().Agent }, func(id string) { icon.Agent(id, 16) })
		ui.DynamicOn(func() chipWords { return wordsOf(agent.Get(), value()) }, func(w chipWords) {
			ui.Text(w.model).Style(oneLine).Hidden(func() bool { return o.Footer.Width() < modelWords })
			if w.effort != "" {
				ui.Text(w.effort).Style(muted, s.NoShrink(true), s.Margin(0, 0, 0, -2)).Hidden(func() bool { return o.Footer.Width() < effortWords })
			}
			if w.fast {
				icon.Of(icon.ZapFill, 12).Label("Fast")
			}
			if w.toggled {
				icon.Of(icon.Workflow, 12)
			}
		})
		ui.Show(o.Busy, func() { icon.Spinner(12, "加载中") })
	})
	ui.Popover(anchor, open, func(panel ui.Element) {
		panel.Style(pickerPanel)
		(&body{act: act, node: node, value: value, change: change, o: o, close: func() { open.Set(false) }, win: win}).view()
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8, EdgeMargin: 8})
}

// chipWords are what the chip says besides the agent's icon.
type chipWords struct {
	model, effort string
	fast, toggled bool
}

func wordsOf(a *nodev1.Agent, v Choice) chipWords {
	w := chipWords{model: v.Model}
	if w.model == "" {
		w.model = "默认模型"
	}
	if a == nil {
		return w
	}
	if m := agentoptions.ModelOf(a, v.Model); m != nil {
		w.model = agentoptions.ShortModelTitle(m)
	}
	l := agentoptions.LayoutOf(agentoptions.OptionsOf(a, v.Model))
	if l.Reasoning != nil && !agentoptions.IsBoolean(l.Reasoning) {
		w.effort = agentoptions.ChoiceTitle(l.Reasoning, agentoptions.ValueOf(l.Reasoning, v.Options))
	}
	w.fast = l.Speed != nil && agentoptions.IsFast(l.Speed, agentoptions.ValueOf(l.Speed, v.Options))
	w.toggled = slices.ContainsFunc(l.Toggles, func(o *nodev1.AgentOption) bool {
		return agentoptions.ValueOf(o, v.Options) == "true" && o.GetDefaultValue() != "true"
	})
	return w
}

func agentOf(agents []*nodev1.Agent, id string) *nodev1.Agent {
	if i := slices.IndexFunc(agents, func(a *nodev1.Agent) bool { return a.GetId() == id }); i >= 0 {
		return agents[i]
	}
	return nil
}

// stale says the node should probe its agents again before the picker can
// be trusted.
func stale(agents []*nodev1.Agent) bool {
	return slices.ContainsFunc(agents, func(a *nodev1.Agent) bool {
		return a.GetUnavailableReason() == "" && (a.GetCatalogTime() == nil || time.Since(a.GetCatalogTime().AsTime()) > staleCatalog)
	})
}

// blockedReason is why an agent of the rail cannot be picked, "" when it
// can.
func blockedReason(a *nodev1.Agent, locked string, canHandoff bool) string {
	switch {
	case a.GetUnavailableReason() != "":
		return a.GetTitle() + " 不可用：" + a.GetUnavailableReason()
	case locked != "" && a.GetId() != locked && !canHandoff:
		return "会话创建后不能更换智能体"
	}
	return ""
}

// rowKind is what a row of the list is: a model, the id typed of an agent
// that takes any, or the row that shows the hidden models.
type rowKind uint8

const (
	modelRow rowKind = iota
	customRow
	moreRow
)

type row struct {
	key   string
	kind  rowKind
	agent *nodev1.Agent
	model *nodev1.AgentModel
	// id is a custom row's; count and open the more row's.
	id    string
	count int
	open  bool
}

func rowKey(agent, model string) string { return agent + "\n" + model }

func modelRowOf(a *nodev1.Agent, m *nodev1.AgentModel) row {
	return row{key: rowKey(a.GetId(), m.GetId()), kind: modelRow, agent: a, model: m}
}

// listRows are the list's rows: the agent's models with the hidden ones
// behind "show more"; while searching, the matches across the agents
// offered, or the id typed itself where the agent takes any model.
func listRows(a *nodev1.Agent, searchable []*nodev1.Agent, query string, showHidden bool) []row {
	var out []row
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		for _, sa := range searchable {
			for _, m := range sa.GetModels() {
				if strings.Contains(strings.ToLower(m.GetTitle()+" "+m.GetId()), q) {
					out = append(out, modelRowOf(sa, m))
				}
			}
		}
		if len(out) > 0 || !a.GetCustomModels() {
			return out
		}
		id := strings.TrimSpace(query)
		return []row{{key: rowKey(a.GetId(), id), kind: customRow, agent: a, id: id}}
	}
	var hidden []row
	for _, m := range a.GetModels() {
		if m.GetHidden() {
			hidden = append(hidden, modelRowOf(a, m))
		} else {
			out = append(out, modelRowOf(a, m))
		}
	}
	if len(hidden) == 0 {
		return out
	}
	out = append(out, row{key: "more", kind: moreRow, count: len(hidden), open: showHidden})
	if showHidden {
		out = append(out, hidden...)
	}
	return out
}

// body is the picker's popover: the rail of agents, the list of models
// with its search, the column of efforts, and the footer.
type body struct {
	act    state.Actions
	node   *state.Node
	value  func() Choice
	change func(Choice)
	o      PickerOptions
	close  func()
	win    ui.Reader[ui.Size]

	query, highlight *ui.Signal[string]
	showHidden       *ui.Signal[bool]
	usable           *ui.Memo[[]*nodev1.Agent]
	agent            *ui.Memo[*nodev1.Agent]
	rows             *ui.Memo[[]row]
	// hi is the row highlighted, -1 for none.
	hi          *ui.Memo[int]
	target      *ui.Memo[Choice]
	targetAgent *ui.Memo[*nodev1.Agent]
	search      *ui.TextInputElement
	// levels are the column's rows, which the arrows move among.
	levels      []ui.Element
	selectedKey func() string
	phone       func() bool
}

func (b *body) view() {
	opened := ui.Untrack(b.value)
	b.query, b.highlight = ui.NewSignal(""), ui.NewSignal(rowKey(opened.Agent, opened.Model))
	b.phone = func() bool { return b.win.Get().Width < phoneMax }
	b.selectedKey = func() string { return rowKey(b.value().Agent, b.value().Model) }
	// The agents this session can switch to in place; a handoff goes only
	// through its own button in the rail.
	b.usable = ui.NewMemoFunc(func() []*nodev1.Agent {
		var out []*nodev1.Agent
		for _, a := range b.node.Agents.Get() {
			if blockedReason(a, b.o.Locked, false) == "" {
				out = append(out, a)
			}
		}
		return out
	}, slices.Equal)
	b.agent = ui.NewMemo(func() *nodev1.Agent {
		if a := agentOf(b.node.Agents.Get(), b.value().Agent); a != nil {
			return a
		}
		if u := b.usable.Get(); len(u) > 0 {
			return u[0]
		}
		return nil
	})
	start := b.agent.Peek()
	b.showHidden = ui.NewSignal(start != nil && agentoptions.ModelOf(start, opened.Model).GetHidden())
	b.rows = ui.NewMemoFunc(func() []row {
		return listRows(b.agent.Get(), b.usable.Get(), b.query.Get(), b.showHidden.Get())
	}, slices.Equal)
	// While searching, Enter takes the first match unless the arrows moved
	// on.
	b.hi = ui.NewMemo(func() int {
		rows := b.rows.Get()
		if i := slices.IndexFunc(rows, func(r row) bool { return r.key == b.highlight.Get() }); i >= 0 {
			return i
		}
		if strings.TrimSpace(b.query.Get()) != "" && len(rows) > 0 {
			return 0
		}
		return -1
	})
	// The column and the footer describe the model highlighted; changing an
	// option there picks it.
	focus := func() *row {
		if i := b.hi.Get(); i >= 0 && b.rows.Get()[i].kind == modelRow {
			return &b.rows.Get()[i]
		}
		return nil
	}
	b.target = ui.NewMemoFunc(func() Choice {
		if f := focus(); f != nil {
			return choose(b.value(), f.agent, f.model.GetId())
		}
		return b.value()
	}, Choice.equal)
	b.targetAgent = ui.NewMemo(func() *nodev1.Agent {
		if f := focus(); f != nil {
			return f.agent
		}
		return b.agent.Get()
	})
	ui.DynamicOn(func() bool { return b.agent.Get() == nil }, func(none bool) {
		if none {
			ui.Text("这台机器上没有可用的智能体").Style(s.Width(288), s.Padding(16), theme.TextSM, muted)
			return
		}
		ui.Column().Style(s.Gap(0), s.Width(func() s.Length { return s.Px(min(pickerWidth, b.win.Get().Width-16)) })).Children(func() {
			ui.Box().Style(s.Dynamic(func() s.Attr {
				if b.phone() {
					return s.Of(s.Direction(s.Vertical), s.Gap(0))
				}
				return s.Of(s.Direction(s.Horizontal), s.Height(pickerHeight), s.Gap(0))
			})).Children(func() {
				// On a phone the rail keeps room for six agents
				// (flex-[0_1_18rem] min-h-[15.5rem]); the levels below give
				// way first. Beside them, min-h-24.
				ui.Row().Style(s.Align(s.Stretch), s.Gap(0), s.MinWidth(0), s.Grow(1), s.Dynamic(func() s.Attr {
					if b.phone() {
						return s.Of(s.Height(288), s.MinHeight(248), s.Shrink(1))
					}
					return s.MinHeight(96)
				})).Children(func() {
					b.rail()
					b.list()
				})
				ui.Column().Style(s.Dynamic(func() s.Attr {
					if b.phone() {
						return effortPhone
					}
					return effortCol
				})).OnKey(b.columnKey).Children(b.column)
			})
			b.footer()
		})
	})
}

func (b *body) setOption(id, v string) { b.change(b.target.Peek().with(id, v)) }

func (b *body) selectAgent(a *nodev1.Agent) {
	v := b.value()
	if a.GetId() == v.Agent {
		return
	}
	if b.o.Locked != "" && a.GetId() != b.o.Locked && b.o.Handoff != nil {
		b.close()
		b.o.Handoff(a.GetId())
		return
	}
	b.change(Choice{Agent: a.GetId(), Model: a.GetDefaultModel(), Options: map[string]string{}})
	b.highlight.Set(rowKey(a.GetId(), a.GetDefaultModel()))
	b.showHidden.Set(false)
	if !b.o.Footer.Touch() {
		b.search.Focus()
	}
}

// pick is a row clicked or entered: a model picked closes the picker, the
// row of hidden models toggles them.
func (b *body) pick(r row) {
	b.highlight.Set(r.key)
	if r.kind == moreRow {
		b.showHidden.Set(!r.open)
		return
	}
	if r.key != b.selectedKey() {
		id := r.id
		if r.kind == modelRow {
			id = r.model.GetId()
		}
		b.change(choose(b.value(), r.agent, id))
	}
	b.close()
}

// rail is a button for each agent of the node, the ones that cannot run
// greyed out; in a session, the agents it can hand its context to wear a
// handoff badge.
func (b *body) rail() {
	ui.ScrollView().Style(rail).Role(ui.RoleToolbar).Label("智能体").Children(func() {
		ui.For(b.node.Agents, func(a *nodev1.Agent) string { return a.GetId() }, func(a *nodev1.Agent) {
			blocked := blockedReason(a, b.o.Locked, b.o.Handoff != nil)
			handoff := b.o.Handoff != nil && b.o.Locked != "" && a.GetId() != b.o.Locked && blocked == ""
			name, detail := a.GetTitle(), blocked
			switch {
			case a.GetUnavailableReason() != "":
				name, detail = a.GetTitle()+" 不可用", a.GetUnavailableReason()
			case handoff:
				name, detail = "交接给 "+a.GetTitle(), "带上当前上下文，在新会话里换它继续"
			case detail == "":
				detail = a.GetWarning()
			}
			tip := name
			if detail != "" {
				tip += "\n" + detail
			}
			label := a.GetTitle()
			if handoff {
				label = "交接给 " + a.GetTitle()
			}
			btn := ui.Box().Role(ui.RoleButton).Label(label).Tooltip(tip).
				Style(railButton, s.When(func() bool { return b.agent.Get() == a }, railPressed)).
				Checked(func() bool { return b.agent.Get() == a }).
				OnClick(func() {
					if blocked == "" {
						b.selectAgent(a)
					}
				})
			if blocked != "" {
				btn.Style(railBlocked).AccessDisabled(true)
			}
			btn.Children(func() {
				mark := icon.Agent(a.GetId(), 20)
				if handoff {
					mark.Style(s.Opacity(0.75))
				}
				if a.GetWarning() != "" && blocked == "" {
					ui.Box().Style(warnDot)
				}
				if handoff {
					ui.Box().Style(handoffBadge).Children(func() { icon.Of(icon.ArrowRightLeft, 10) })
				}
			})
		})
	})
}

// list is the search and the rows of models.
func (b *body) list() {
	ui.Column().Style(listSide).Children(func() {
		ui.Row().Style(searchRow).Children(func() {
			icon.Of(icon.Search, 16).Style(muted)
			b.search = ui.TextInputBase(b.query).Placeholder("搜索模型…").OnTextKey(b.searchKey).OnChange(func() { b.highlight.Set("") })
			search := b.search.Label("搜索模型").Style(searchField)
			// A finger opening the picker would bring up the keyboard over
			// it: the search waits to be tapped.
			if !ui.Untrack(b.o.Footer.Touch) {
				search.AutoFocus()
			}
		})
		ui.Show(func() bool { return len(b.rows.Get()) == 0 }, func() {
			ui.Text(func() string {
				a := b.agent.Get()
				switch {
				case len(a.GetModels()) > 0:
					return "没有匹配的模型"
				case a.GetWarning() != "":
					return "没能读到模型列表，原因见下方"
				}
				return "这个智能体还没报告模型（正在探测…）"
			}).Style(emptyList)
		})
		list := ui.List(b.rows, func(r row) string { return r.key }, func(r row, _ ui.ListRow) { b.listRow(r) }).
			RowStyle(s.Padding(0, 0, 1, 0)).Role(ui.RoleListBox).Label("模型").Style(listBox)
		ui.Watch(b.hi.Get, func(i, _ int) {
			if i >= 0 {
				list.ScrollTo(i, 0)
			}
		})
	})
}

func (b *body) listRow(r row) {
	on := func() bool {
		i := b.hi.Get()
		return i >= 0 && b.rows.Get()[i].key == r.key
	}
	el := ui.Row().Style(listRowBox, s.When(on, listRowOn)).OnClick(func() { b.pick(r) })
	switch r.kind {
	case moreRow:
		words := fmt.Sprintf("显示更多（%d）", r.count)
		if r.open {
			words = "收起"
		}
		el.Role(ui.RoleButton).Label(words).Expanded(r.open).Style(muted, s.Hover(s.TextColor(s.Palette.Text))).Children(func() { ui.Text(words) })
	case customRow:
		words := "使用模型 id “" + r.id + "”"
		el.Role(ui.RoleOption).Label(words).Children(func() {
			icon.Agent(r.agent.GetId(), 16)
			ui.Text(words).Style(oneLine)
		})
	default:
		title := agentoptions.ShortModelTitle(r.model)
		selected := func() bool { return r.key == b.selectedKey() }
		el.Role(ui.RoleOption).Label(title).Checked(selected).Tooltip(r.model.GetDescription()).Children(func() {
			icon.Agent(r.agent.GetId(), 16)
			ui.Text(title).Style(oneLine)
			ui.Show(selected, func() { icon.Of(icon.Check, 14) })
			if r.model.GetUpgrade() != "" {
				ui.Text("有新版").Style(upgrade)
			}
		})
	}
}

// searchKey is the keys of the search: the arrows move among the rows,
// Enter picks, Right goes to the column, and mod+shift with Up or Down
// steps through the agents.
func (b *body) searchKey(k ui.TextKey) bool {
	rows, i := b.rows.Peek(), b.hi.Peek()
	switch {
	case k.Mods == ui.Cmd|ui.Shift && (k.Key == ui.KeyUp || k.Key == ui.KeyDown):
		u := b.usable.Peek()
		if len(u) == 0 {
			return true
		}
		at := slices.Index(u, b.agent.Peek())
		step := len(u) - 1
		if k.Key == ui.KeyDown {
			step = 1
		}
		b.selectAgent(u[(at+step+len(u))%len(u)])
	case k.Mods == 0 && (k.Key == ui.KeyUp || k.Key == ui.KeyDown):
		if len(rows) == 0 {
			return true
		}
		next := i + 1
		if k.Key == ui.KeyUp {
			next = i - 1
		}
		b.highlight.Set(rows[max(0, min(len(rows)-1, next))].key)
	case k.Mods == 0 && k.Key == ui.KeyEnter && i >= 0:
		b.pick(rows[i])
	case k.Mods == 0 && k.Key == ui.KeyRight:
		start, end := b.search.TextSelection()
		if start != end || end != len([]rune(b.query.Peek())) {
			return false
		}
		if i >= 0 && rows[i].kind == modelRow && rows[i].key != b.selectedKey() {
			b.change(b.target.Peek())
		}
		// The column shows the picked model's rows once the change lands.
		ui.Current().Post(b.focusColumn)
	default:
		return false
	}
	return true
}

// focusColumn focuses the column's level checked, or its first row.
func (b *body) focusColumn() {
	v := b.target.Peek()
	l := agentoptions.LayoutOf(agentoptions.OptionsOf(b.targetAgent.Peek(), v.Model))
	for i, el := range b.levels {
		if l.Reasoning != nil && i < len(levelsOf(l.Reasoning)) && levelsOf(l.Reasoning)[i].GetId() == agentoptions.ValueOf(l.Reasoning, v.Options) {
			el.Focus()
			return
		}
	}
	if len(b.levels) > 0 {
		b.levels[0].Focus()
	}
}

// columnKey moves between the column's rows, and goes back to the search
// on Left.
func (b *body) columnKey(k ui.KeyEvent) bool {
	if k.Mods != 0 {
		return false
	}
	at := slices.IndexFunc(b.levels, ui.Element.Focused)
	switch {
	case k.Key == ui.KeyLeft:
		b.search.Focus()
	case at >= 0 && k.Key == ui.KeyDown:
		b.levels[min(len(b.levels)-1, at+1)].Focus()
	case at >= 0 && k.Key == ui.KeyUp:
		b.levels[max(0, at-1)].Focus()
	default:
		return false
	}
	return true
}

// levelsOf is the choices of an option, on and off of a switch.
func levelsOf(o *nodev1.AgentOption) []*nodev1.OptionChoice {
	if agentoptions.IsBoolean(o) {
		return []*nodev1.OptionChoice{{Id: "true", Title: "开启"}, {Id: "false", Title: "关闭"}}
	}
	return o.GetChoices()
}

// shown is what the column and the footer describe: the model and its
// options' layout.
type shown struct {
	agent *nodev1.Agent
	model string
}

func (b *body) shown() shown { return shown{b.targetAgent.Get(), b.target.Get().Model} }

// column is the model's reasoning levels, then its other select options as
// a row each that opens the choices beside the column.
func (b *body) column() {
	ui.DynamicOn(b.shown, func(sh shown) {
		l := agentoptions.LayoutOf(agentoptions.OptionsOf(sh.agent, sh.model))
		values := func() map[string]string { return b.target.Get().Options }
		b.levels = nil
		ui.Row().Style(columnHead).Children(func() {
			head := "思考力度"
			switch {
			case l.Reasoning != nil:
				head = l.Reasoning.GetTitle()
			case len(l.Menus) > 0:
				head = "选项"
			}
			ui.Text(head).Style(muted, s.NoWrap(true), s.NoShrink(true))
			if m := agentoptions.ModelOf(sh.agent, sh.model); m != nil {
				ui.Text(agentoptions.ShortModelTitle(m)).Style(s.Margin(0, 0, 0, s.AutoMargin), oneLine, theme.TextXS, muted)
			}
		})
		ui.ScrollView().Style(columnBody).Children(func() {
			if o := l.Reasoning; o != nil {
				ui.Column().Style(s.Gap(2)).Role(ui.RoleRadioGroup).Label(o.GetTitle()).Children(func() {
					for _, ch := range levelsOf(o) {
						on := func() bool { return agentoptions.ValueOf(o, values()) == ch.GetId() }
						label := agentoptions.ChoiceLabel(ch)
						lvl := ui.Button("").Role(ui.RoleRadio).Label(label).Checked(on).Tooltip(ch.GetDescription()).Style(levelRow).
							OnClick(func() { b.setOption(o.GetId(), ch.GetId()) })
						lvl.Children(func() {
							ui.Text(label).Style(oneLine, s.Grow(1))
							ui.Show(func() bool { return ch.GetId() == o.GetDefaultValue() && !on() }, func() {
								ui.Text("默认").Style(theme.TextXS, s.TextColor(s.Palette.TextMuted.Alpha(0.7)))
							})
							ui.Show(on, func() { icon.Of(icon.Check, 14) })
						})
						b.levels = append(b.levels, lvl)
					}
				})
			} else if len(l.Menus) == 0 {
				ui.Text("这个模型没有力度档位").Style(s.Height(32), s.Padding(6, 8), theme.TextSM, muted)
			}
			if len(l.Menus) > 0 {
				box := ui.Column().Style(s.Gap(2))
				if l.Reasoning != nil {
					box.Style(menus)
				}
				box.Children(func() {
					for _, o := range l.Menus {
						b.levels = append(b.levels, b.menuRow(o, values))
					}
				})
			}
		})
	})
}

// menuRow is a select option: its title and value, opening its choices
// beside the column on a click or Right.
func (b *body) menuRow(o *nodev1.AgentOption, values func() map[string]string) ui.Element {
	open := ui.NewSignal(false)
	el := ui.Button("").Label(o.GetTitle()).Style(menuRow, s.When(open.Get, menuOpen))
	el.OnKey(func(k ui.KeyEvent) bool {
		if k.Key != ui.KeyRight || k.Mods != 0 {
			return false
		}
		open.Set(true)
		return true
	}).PopoverMenuButton(func(m *ui.Menu) {
		m.MaxWidth(288)
		v := agentoptions.ValueOf(o, values())
		for _, ch := range o.GetChoices() {
			it := m.Item(agentoptions.ChoiceLabel(ch)).Radio(ch.GetId() == v).Subtitle(ch.GetDescription()).OnClick(func() { b.setOption(o.GetId(), ch.GetId()) })
			if ch.GetId() == o.GetDefaultValue() {
				it.Trailing("默认")
			}
		}
	}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideRight, Align: s.Start, Offset: 6}, Open: open}).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(0)).Children(func() {
			ui.Text(o.GetTitle()).Style(oneLine, theme.TextXS, muted)
			ui.Text(func() string { return agentoptions.ChoiceTitle(o, agentoptions.ValueOf(o, values())) }).Style(oneLine)
		})
		icon.Of(icon.ChevronRight, 14).Style(muted, s.Margin(0, -4, 0, 0))
	})
	return el
}

// footer is speed, the other switches, thinking and the agent's warning,
// each one click away; with none, nothing.
func (b *body) footer() {
	ui.DynamicOn(b.shown, func(sh shown) {
		l := agentoptions.LayoutOf(agentoptions.OptionsOf(sh.agent, sh.model))
		warn := sh.agent.GetWarning()
		// The action is the chosen agent's, not the model highlighted.
		chosen := b.agent.Peek()
		action := b.o.NativeCLI != nil && chosen.GetUnavailableReason() == ""
		if l.Speed == nil && len(l.Toggles) == 0 && len(l.Switches) == 0 && warn == "" && !action {
			return
		}
		values := func() map[string]string { return b.target.Get().Options }
		ui.Box().Style(pickerFoot).Children(func() {
			if o := l.Speed; o != nil {
				choices := o.GetChoices()
				if agentoptions.IsBoolean(o) {
					choices = []*nodev1.OptionChoice{{Id: "false", Title: "Standard"}, {Id: "true", Title: "Fast", Description: o.GetDescription()}}
				}
				segmented(o.GetTitle(), choices, func() string { return agentoptions.ValueOf(o, values()) }, func(v string) { b.setOption(o.GetId(), v) }, func(ch *nodev1.OptionChoice) {
					if agentoptions.IsFast(o, ch.GetId()) {
						icon.Of(icon.ZapFill, 12)
					}
					ui.Text(agentoptions.ChoiceLabel(ch))
				})
			}
			for _, o := range l.Toggles {
				on := ui.NewSignal(false)
				ui.Watch(func() bool { return agentoptions.ValueOf(o, values()) == "true" }, func(v, _ bool) { on.Set(v) })
				ui.Box().Style(segGroup).Children(func() {
					ui.ToggleBase(on).Label(o.GetTitle()).Tooltip(o.GetDescription()).Style(segItem).
						OnChange(func() { b.setOption(o.GetId(), strconv.FormatBool(on.Peek())) }).
						Children(func() {
							icon.Of(icon.Workflow, 12)
							ui.Text(o.GetTitle())
						})
				})
			}
			for _, o := range l.Switches {
				tip := o.GetDescription()
				if o.GetRestarts() {
					tip = "切换后下次发送会重启智能体"
				}
				toggleSwitch(o.GetTitle(), tip, func() bool { return agentoptions.ValueOf(o, values()) == "true" }, func(on bool) { b.setOption(o.GetId(), strconv.FormatBool(on)) })
			}
			if warn != "" {
				ui.Row().Style(warning).Children(func() {
					icon.Of(icon.TriangleAlert, 14).Style(s.Margin(1, 0, 0, 0))
					ui.Text(warn).Style(s.MaxLines(3), s.MinWidth(0)).Selectable()
				})
			}
			if action {
				title := "在独立终端启动 " + chosen.GetTitle() + " 原版 CLI"
				ui.Button("").Label("原版 CLI").Tooltip(title).Style(theme.Ghost, theme.ButtonXS, s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
					s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Margin(0, 0, 0, marginOf(warn == ""))).
					OnClick(func() {
						b.close()
						b.o.NativeCLI(chosen)
					}).Children(func() {
					icon.Of(icon.SquareTerminal, 14)
					ui.Text("原版 CLI")
				})
			}
		})
	})
}

// segmented is Segmented: one of choices, value the one chosen, pick
// hearing another the user chose, each made by item. The arrows move among
// them, as a toggle group's do; a click or Enter chooses.
func segmented(label string, choices []*nodev1.OptionChoice, value func() string, pick func(string), item func(*nodev1.OptionChoice)) {
	ui.Row().Style(segGroup).Role(ui.RoleRadioGroup).Label(label).FocusGroup(ui.Horizontal).Children(func() {
		for _, ch := range choices {
			ui.ButtonBase().Role(ui.RoleRadio).Label(agentoptions.ChoiceLabel(ch)).Tooltip(ch.GetDescription()).Style(segItem).
				Checked(func() bool { return value() == ch.GetId() }).
				OnClick(func() {
					// Pressing the one chosen keeps it.
					if value() != ch.GetId() {
						pick(ch.GetId())
					}
				}).
				Children(func() { item(ch) })
		}
	})
}

// toggleSwitch is a label and its Switch, which flips on hears.
func toggleSwitch(title, tip string, value func() bool, flip func(bool)) {
	on := ui.NewSignal(false)
	ui.Watch(value, func(v, _ bool) { on.Set(v) })
	ui.SwitchBase(on).Label(title).Tooltip(tip).Style(switchRow).OnChange(func() { flip(on.Peek()) }).Children(func() {
		ui.Text(title)
		ui.Row().Style(switchTrack, s.Dynamic(func() s.Attr {
			if on.Get() {
				return s.Of(s.Background(s.Palette.Accent), s.Justify(s.End))
			}
			return s.Of(s.Background(theme.Input), s.Justify(s.Start))
		})).Children(func() {
			ui.Box().Style(switchThumb, s.Background(func() s.Color {
				if on.Get() {
					return s.Palette.Background
				}
				return thumbOff
			}))
		})
	})
}

// marginOf is auto while on, the margin that pushes a button to the end of
// its row; else none.
func marginOf(on bool) float32 {
	if on {
		return s.AutoMargin
	}
	return 0
}
