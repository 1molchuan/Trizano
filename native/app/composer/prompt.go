package composer

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/palette"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The prompts the agent waits on, answered over the composer as the web's
// PendingPromptPanel does: the panel attached over the input, and what it
// does to the input's placeholder, to Enter and the send button. The
// composer's text is the free answer to the question shown, or the
// feedback that sends a plan back; beside a tool approval it is a draft of
// the next message. Once an answer is on its way the panel takes no other
// until the prompt goes, or the answer failed.

const (
	// advanceAfter is ADVANCE_MS: a single choice moves on to the next
	// question after this long, unless anything else happens first.
	advanceAfter = 200 * time.Millisecond
	// planPeek is PLAN_PEEK_PX: plans taller show their start, faded out,
	// until expanded; planFade is the fade's 40px.
	planPeek, planFade = 300, 40
	// flashFor is animate-quote-flash's 1.4s.
	flashFor = 1400 * time.Millisecond
	// approvalBodyMax is the approval's body's max-h-[160px].
	approvalBodyMax = 160
	// promptShare is max-h-[40dvh] of a question, planShare max-h-[50dvh]
	// of a plan expanded.
	promptShare, planShare = 0.4, 0.5
)

// panelKind is what the panel shows of the prompt waiting.
type panelKind uint8

const (
	noPrompt panelKind = iota
	// collapsedPrompt is the single bar while the timeline is away from its
	// end.
	collapsedPrompt
	approvalPrompt
	questionPrompt
	// freePrompt is a question that came with no questions: its text asks,
	// the composer's answers.
	freePrompt
	planPrompt
)

var (
	amber       = theme.Statuses[theme.Approval].Text
	approvalBox = s.Of(s.Gap(8), s.Padding(10, 16, 6, 16), s.Radius(theme.RadiusComposer, theme.RadiusComposer, 0, 0))
	// flashing is animate-quote-flash: a ring of --ring and the info
	// surface, gone in 1.4s.
	flashing = s.Of(s.Radius(12), ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: flashFor, Ease: ui.EaseOut}, Colors: true, Shadow: true}),
		s.Enter(s.Background(theme.InfoSurface.Alpha(0.7)), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus})))
	approvalHead = s.Of(s.Justify(s.SpaceBetween), s.Gap(8), s.Align(s.Center))
	approvalBody = s.Of(s.MaxHeight(approvalBodyMax), s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider.Alpha(0.7)),
		s.Background(s.Palette.Background.Alpha(0.6)))
	approvalFoot = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))
	actions      = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 0, s.AutoMargin))
	foldButton   = s.Of(s.Width(24), s.Height(24), s.Radius(theme.RadiusMD), s.Align(s.Center), s.Justify(s.Center), muted, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	collapsedBar = s.Of(s.Gap(8), s.Padding(8, 14), s.Margin(0, 0, -8, 0), s.Radius(theme.RadiusComposer, theme.RadiusComposer, 0, 0), s.Align(s.Center), theme.TextXS)
	switcher     = s.Of(s.Gap(2), s.Align(s.Center), theme.TextXS, muted, s.FontFeatures("tnum"))
	iconXS       = s.Of(theme.Ghost, theme.ButtonIconXS, muted, s.Hover(s.TextColor(s.Palette.Text)))
	questionHead = s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(6, 16), s.Align(s.Center), theme.TextSM, s.Cursor(s.CursorPointer))
	choiceRow    = s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(6, 0, 6, 8), s.Radius(theme.RadiusMD), s.Align(s.Start), s.Cursor(s.CursorPointer),
		s.TextColor(s.Palette.Text.Alpha(0.7)), s.Hover(s.Background(s.Palette.Text.Alpha(0.04))))
	choicePicked = s.Of(s.TextColor(s.Palette.Text), s.Hover(s.Background(s.Transparent)))
	// mark is a choice's radio or check box, size-4 in a line of h-5.
	mark       = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.BorderWidth(1), s.BorderColor(s.Palette.Text.Alpha(0.55)), s.Background(s.Palette.Background), s.Align(s.Center), s.Justify(s.Center))
	markOn     = s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	radioDot   = s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.AccentText))
	submitPill = s.Of(s.Height(28), s.Padding(0, 16), s.Radius(14), s.BorderWidth(0), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), theme.TextSM,
		s.FontWeight(s.Medium), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))), s.Disabled(s.Opacity(0.4), s.Cursor(s.CursorDefault)))
	skip    = s.Of(theme.Ghost, theme.ButtonXS, muted)
	planBox = s.Of(s.Gap(8), s.Padding(10, 16, 4, 16))
	fadeOut = ui.Mask{Image: ui.LinearGradient{Angle: 180, From: s.RGB(0, 0, 0), To: s.Transparent, Start: float32(planPeek-planFade) / planPeek, End: 1}}
	splitL  = s.Of(theme.Primary, theme.ButtonSM, s.Radius(theme.RadiusLG, 0, 0, theme.RadiusLG))
	splitR  = s.Of(theme.Primary, theme.ButtonSM, s.Padding(0, 6), s.Radius(0, theme.RadiusLG, theme.RadiusLG, 0))
	// splitLine is the right half's border-s-primary-foreground/20, over
	// its left border.
	splitLine = s.Of(s.Position(s.Absolute), s.Left(-1), s.Top(-1), s.Bottom(-1), s.Width(1), s.Background(s.Palette.AccentText.Alpha(0.2)))
	linkXS    = s.Of(theme.ButtonXS, s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), muted, s.Cursor(s.CursorPointer), s.Hover(s.Underline(true)))
	statusOf  = map[panelKind]theme.Status{approvalPrompt: theme.Approval, questionPrompt: theme.Question, freePrompt: theme.Question, planPrompt: theme.Plan}
)

// pick is the prompt the person went to and where it was among those
// waiting, which shows while it waits; none while id is "".
type pick struct {
	id string
	at int
}

// ask is the prompt a timeline row last led to, counted by n.
type ask struct {
	key  state.SessionKey
	item string
	n    int
}

// asks are each window's ask.
var asks = map[*ui.Context]*ui.Signal[ask]{}

func askOf() *ui.Signal[ask] {
	c := ui.Current()
	a, ok := asks[c]
	if !ok {
		a = ui.NewSignal(ask{})
		asks[c] = a
		screen.OnClose(c, func() { delete(asks, c) })
	}
	return a
}

// ShowPrompt shows the pending prompt item over the composer of the
// session waiting on it, which flashes and takes the keyboard, the
// conversation brought back to its end (a timeline row's "前往下方确认").
// Call it on the main thread.
func ShowPrompt(key state.SessionKey, item string) {
	a := askOf()
	a.Set(ask{key, item, a.Peek().n + 1})
}

// prompts is the panel of the prompts a composer's session waits on.
type prompts struct {
	k     *composer
	hooks Hooks
	md    *markdown.Options
	// pending are the prompts waiting, oldest first; item the one shown, nil
	// for none, at index among them.
	pending *ui.Memo[[]*state.Item]
	picked  *ui.Signal[pick]
	index   *ui.Memo[int]
	item    *ui.Memo[*state.Item]
	kind    *ui.Memo[panelKind]
	// flash counts the times a row led to the prompt shown.
	flash *ui.Signal[int]
	// answering is the prompt an answer went to; clears says the answer
	// takes the composer's text with it.
	answering *ui.Signal[string]
	clears    bool
	// advance cancels the move to the next question on its way.
	advance func()
}

func isPending(it *nodev1.Item) bool {
	p := it.GetPrompt()
	switch p.GetKind() {
	case nodev1.PromptKind_PROMPT_KIND_QUESTION, nodev1.PromptKind_PROMPT_KIND_PLAN, nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL:
		return p.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING
	}
	return false
}

// shownIndex is the prompt that shows: the one picked while it still
// waits, else the one now at its place, else the first.
func shownIndex(pending []*state.Item, p pick) int {
	if p.id == "" {
		return 0
	}
	if at := slices.IndexFunc(pending, func(it *state.Item) bool { return it.ID == p.id }); at >= 0 {
		return at
	}
	return max(0, min(p.at, len(pending)-1))
}

func newPrompts(k *composer, hooks Hooks) *prompts {
	md := hooks.Markdown
	md.App, md.Act = k.m, k.act
	t := k.m.Timeline(k.se.Key)
	p := &prompts{k: k, hooks: hooks, md: &md, picked: ui.NewSignal(pick{}), flash: ui.NewSignal(0), answering: ui.NewSignal("")}
	p.pending = ui.NewMemoFunc(func() []*state.Item {
		var out []*state.Item
		for _, it := range t.Items.Get() {
			if isPending(it.Value.Get()) {
				out = append(out, it)
			}
		}
		return out
	}, slices.Equal)
	p.index = ui.NewMemo(func() int { return shownIndex(p.pending.Get(), p.picked.Get()) })
	p.item = ui.NewMemo(func() *state.Item {
		if all := p.pending.Get(); len(all) > 0 && k.draft.Get().Edit == nil {
			return all[p.index.Get()]
		}
		return nil
	})
	p.kind = ui.NewMemo(func() panelKind {
		it := p.item.Get()
		switch {
		case it == nil:
			return noPrompt
		case hooks.Away():
			return collapsedPrompt
		}
		pr := it.Value.Get().GetPrompt()
		switch pr.GetKind() {
		case nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL:
			return approvalPrompt
		case nodev1.PromptKind_PROMPT_KIND_PLAN:
			return planPrompt
		}
		if len(pr.GetQuestions()) == 0 {
			return freePrompt
		}
		return questionPrompt
	})
	// An answer goes with its prompt, and the text it took; one that failed
	// lets the panel answer again.
	ui.Watch(func() bool {
		id := p.answering.Get()
		return id != "" && !slices.ContainsFunc(p.pending.Get(), func(it *state.Item) bool { return it.ID == id })
	}, func(gone, _ bool) {
		if !gone {
			return
		}
		if p.clears {
			p.setText("")
		}
		p.answering.Set("")
	})
	ui.Watch(k.m.Failure.Get, func(error, error) { p.answering.Set("") })
	ui.Watch(func() string { return k.raw.Get().text }, func(text, _ string) {
		if text != "" {
			p.cancelAdvance()
		}
	})
	ui.Watch(p.item.Get, func(*state.Item, *state.Item) { p.cancelAdvance() })
	// A row leading to a prompt this composer waits on shows it: the ask
	// alone starts this, read against what waits then.
	ui.Watch(askOf().Get, func(a, _ ask) {
		at := slices.IndexFunc(p.pending.Peek(), func(it *state.Item) bool { return it.ID == a.item })
		if a.key != k.se.Key || at < 0 {
			return
		}
		p.picked.Set(pick{a.item, at})
		p.flash.Set(p.flash.Peek() + 1)
		if hooks.Away() {
			hooks.ToEnd()
		}
	})
	ui.Show(k.focused, p.keys)
	return p
}

// keys are the panel's: 1 to 9 pick a choice while no field takes them;
// Esc denies an approval waiting, and Enter allows it once, while nothing
// with the keyboard takes them and nothing is open over it.
func (p *prompts) keys() {
	ui.Show(func() bool { return p.kind.Get() == questionPrompt }, func() {
		for i := range 9 {
			ui.Shortcut(0, ui.Key1+ui.Key(i), func() { p.choose(i) })
		}
	})
	ui.Show(func() bool {
		return p.kind.Get() == approvalPrompt && !p.busy() && p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY) != nil
	}, func() {
		overlay.Use(overlay.Approval, func() { p.answerOption(p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY)) }, func() bool { return !p.k.ed.Focused() })
		top := overlay.IsTop(overlay.Approval)
		ui.Shortcut(0, ui.KeyEnter, func() {
			if allow, _, _ := approvalOptions(p.prompt()); allow != nil && top() {
				p.answerOption(allow)
			}
		})
	})
}

func (p *prompts) prompt() *nodev1.Prompt { return p.item.Get().Value.Get().GetPrompt() }

func (p *prompts) busy() bool { return p.answering.Get() == p.item.Get().ID }

func (p *prompts) text() string { return p.k.raw.Get().text }

func (p *prompts) setText(t string) {
	p.k.drafts.Update(p.k.scopeKey, func(d Draft) Draft { d.Text = t; return d })
}

// option is the prompt's first option of a kind, nil for none.
func (p *prompts) option(kind nodev1.PromptOptionKind) *nodev1.PromptOption {
	return optionOf(p.prompt().GetOptions(), kind)
}

func optionOf(options []*nodev1.PromptOption, kind nodev1.PromptOptionKind) *nodev1.PromptOption {
	if i := slices.IndexFunc(options, func(o *nodev1.PromptOption) bool { return o.GetKind() == kind }); i >= 0 {
		return options[i]
	}
	return nil
}

// submitID is the option that submits answers; with none, "" has the node
// take its default.
func (p *prompts) submitID() string {
	return p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE).GetId()
}

// answer answers the prompt shown, unless an answer to it is on its way.
func (p *prompts) answer(a state.Answer) {
	it := p.item.Peek()
	if p.answering.Peek() == it.ID {
		return
	}
	p.cancelAdvance()
	p.answering.Set(it.ID)
	// The text answered a question or sent a plan back; beside an approval
	// it is a draft of the next message.
	p.clears = p.kind.Peek() != approvalPrompt
	p.k.act.Answer(p.k.se.Key, it.ID, a)
}

func (p *prompts) answerOption(o *nodev1.PromptOption) { p.answer(state.Answer{Option: o.GetId()}) }

func (p *prompts) later(move func()) {
	p.cancelAdvance()
	p.advance = p.k.c.After(advanceAfter, move)
}

func (p *prompts) cancelAdvance() {
	if p.advance != nil {
		p.advance()
		p.advance = nil
	}
}

// draft is the answers being written to the prompt shown: those the draft
// holds of it, or none yet.
func (p *prompts) draft() PromptDraft {
	it := p.item.Get()
	if held := p.k.draft.Get().Prompt; held != nil && held.Item == it.ID {
		return *held
	}
	n := len(p.prompt().GetQuestions())
	chosen := make([][]string, n)
	for i := range chosen {
		chosen[i] = []string{}
	}
	return PromptDraft{Item: it.ID, Chosen: chosen, Own: make([]string, n)}
}

func (p *prompts) update(f func(PromptDraft) PromptDraft) {
	next := f(p.draft())
	p.k.drafts.Update(p.k.scopeKey, func(d Draft) Draft { d.Prompt = &next; return d })
}

// placeholder is what the empty input says beside the prompt, "" for the
// composer's own.
func (p *prompts) placeholder() string {
	switch p.kind.Get() {
	case questionPrompt:
		q := p.question()
		switch {
		case len(q.GetChoices()) > 0:
			return "选一个，或者直接写你的回答"
		case q.GetOptional():
			return "选填，留空可直接继续"
		}
		return "写下你的回答"
	case freePrompt:
		return "写下你的回答"
	case planPrompt:
		if p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY) != nil {
			return "写下修改意见，或直接执行计划"
		}
	}
	return ""
}

// takesSubmit says Enter and the send button answer the prompt rather
// than send: a question's, or a plan's feedback.
func (p *prompts) takesSubmit() bool {
	switch p.kind.Get() {
	case questionPrompt, freePrompt:
		return true
	case planPrompt:
		return strings.TrimSpace(p.text()) != "" && p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY) != nil
	}
	return false
}

// submit is what Enter and the send button do while the prompt takes them.
func (p *prompts) submit() {
	switch p.kind.Peek() {
	case questionPrompt:
		p.next()
	case freePrompt:
		p.sendFree()
	case planPrompt:
		p.sendBack()
	}
}

// hasPrimary says the prompt puts its buttons in place of the send
// button's.
func (p *prompts) hasPrimary() bool {
	k := p.kind.Get()
	return k == questionPrompt || k == freePrompt
}

// question is the question shown.
func (p *prompts) question() *nodev1.PromptQuestion {
	return p.prompt().GetQuestions()[p.draft().Index]
}

// answerAt is the answer to question i: what was typed, with the choices
// picked of one of several.
func (p *prompts) answerAt(d PromptDraft, i int) []string {
	typed := d.Own[i]
	if i == d.Index {
		typed = p.text()
	}
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return d.Chosen[i]
	}
	if p.prompt().GetQuestions()[i].GetMultiSelect() {
		return append(slices.Clone(d.Chosen[i]), typed)
	}
	return []string{typed}
}

func (p *prompts) canAdvance() bool {
	d := p.draft()
	return p.question().GetOptional() || len(p.answerAt(d, d.Index)) > 0
}

func (p *prompts) last() bool { return p.draft().Index == len(p.prompt().GetQuestions())-1 }

// goTo shows question to, keeping what was typed for the one left.
func (p *prompts) goTo(to int, typed string) {
	p.cancelAdvance()
	d := p.draft()
	p.update(func(d PromptDraft) PromptDraft {
		d.Own = with(d.Own, d.Index, typed)
		d.Index = to
		return d
	})
	p.setText(d.Own[to])
}

// next moves on to the next question, or answers them all from the last.
func (p *prompts) next() {
	if !p.canAdvance() {
		return
	}
	d := p.draft()
	if !p.last() {
		p.goTo(d.Index+1, p.k.raw.Peek().text)
		return
	}
	var answers []*nodev1.QuestionAnswer
	for i := range d.Chosen {
		answers = append(answers, &nodev1.QuestionAnswer{Answer: p.answerAt(d, i)})
	}
	p.answer(state.Answer{Option: p.submitID(), Answers: answers})
}

// choose picks choice i of the question shown: one of a single choice
// answers instead of the text typed, and moves on after a moment.
func (p *prompts) choose(i int) {
	if p.kind.Peek() != questionPrompt {
		return
	}
	d, q := p.draft(), p.question()
	if i >= len(q.GetChoices()) || d.Collapsed || p.busy() {
		return
	}
	label := q.GetChoices()[i].GetLabel()
	next := []string{label}
	if labels := d.Chosen[d.Index]; q.GetMultiSelect() && slices.Contains(labels, label) {
		next = slices.DeleteFunc(slices.Clone(labels), func(l string) bool { return l == label })
	} else if q.GetMultiSelect() {
		next = append(slices.Clone(labels), label)
	}
	p.update(func(d PromptDraft) PromptDraft { d.Chosen = with(d.Chosen, d.Index, next); return d })
	if q.GetMultiSelect() {
		p.cancelAdvance()
		return
	}
	p.setText("")
	if !p.last() {
		p.later(func() { p.goTo(d.Index+1, "") })
	} else {
		p.cancelAdvance()
	}
}

// with is s with s[i] set to v, s left as it was.
func with[T any](s []T, i int, v T) []T {
	out := slices.Clone(s)
	out[i] = v
	return out
}

func (p *prompts) sendFree() {
	if answer := strings.TrimSpace(p.k.raw.Peek().text); answer != "" {
		p.answer(state.Answer{Option: p.submitID(), Text: answer})
	}
}

func (p *prompts) sendBack() {
	keep := p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY)
	p.answer(state.Answer{Option: keep.GetId(), Text: strings.TrimSpace(p.k.raw.Peek().text)})
}

// approvalOptions splits an approval's options into what its buttons
// answer: allow once, allow always and deny, and the others behind 更多.
func approvalOptions(pr *nodev1.Prompt) (allowOnce, allowAlways, deny *nodev1.PromptOption) {
	options := pr.GetOptions()
	deny = optionOf(options, nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY)
	allowOnce = optionOf(options, nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE)
	if allowOnce == nil {
		if i := slices.IndexFunc(options, func(o *nodev1.PromptOption) bool {
			return o != deny && o.GetKind() != nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS
		}); i >= 0 {
			allowOnce = options[i]
		}
	}
	if a := optionOf(options, nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS); a != allowOnce {
		allowAlways = a
	}
	return allowOnce, allowAlways, deny
}

// view is the panel over the input.
type view struct {
	it    *state.Item
	kind  panelKind
	flash int
}

// panel is what shows over the input of the prompt shown.
func (p *prompts) panel() {
	ui.DynamicOn(func() view { return view{p.item.Get(), p.kind.Get(), p.flash.Get()} }, func(v view) {
		pr := v.it.Value.Peek().GetPrompt()
		switch v.kind {
		case collapsedPrompt:
			p.collapsed(pr)
		case approvalPrompt:
			p.approval(v.flash)
		case questionPrompt, freePrompt, planPrompt:
			ui.Show(func() bool { return len(p.pending.Get()) > 1 }, func() {
				ui.Row().Style(s.Justify(s.End), s.Padding(6, 12, 0, 12)).Children(p.switcher)
			})
			switch v.kind {
			case questionPrompt:
				p.questionPanel()
			case freePrompt:
				p.freePanel()
			default:
				p.planPanel()
			}
		}
	})
}

// collapsed is the single line while the reader scrolled up the history:
// no answer from here, only the way back to the end.
func (p *prompts) collapsed(pr *nodev1.Prompt) {
	kind := questionPrompt
	switch pr.GetKind() {
	case nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL:
		kind = approvalPrompt
	case nodev1.PromptKind_PROMPT_KIND_PLAN:
		kind = planPrompt
	}
	st := theme.Statuses[statusOf[kind]]
	summary := pr.GetTitle()
	switch {
	case kind == planPrompt:
		summary = p.agentTitle() + " 提出了计划"
	case kind == questionPrompt && len(pr.GetQuestions()) > 0 && pr.GetQuestions()[0].GetQuestion() != "":
		summary = pr.GetQuestions()[0].GetQuestion()
	}
	bar := ui.Row().Style(collapsedBar).Role(ui.RoleRegion).Label(pr.GetTitle())
	if kind == approvalPrompt {
		bar.Style(s.Background(theme.WarningSurface.Alpha(0.6)))
	}
	bar.Children(func() {
		ui.Box().Style(theme.Dot, s.Background(st.Dot))
		ui.Text(st.Label).Style(s.NoShrink(true), s.FontWeight(s.Semibold), s.TextColor(st.Text))
		ui.Text(summary).Style(oneLine, s.Grow(1), s.TextColor(s.Palette.Text.Alpha(0.85)))
		ui.Show(func() bool { return len(p.pending.Get()) > 1 }, func() {
			ui.Text(p.position).Style(s.NoShrink(true), s.FontSize(11), muted, s.FontFeatures("tnum"))
		})
		ui.Button("回到底部并展开").Style(theme.Secondary, theme.ButtonXS, s.Height(24), s.Padding(0, 8), s.FontSize(11), s.NoShrink(true)).OnClick(p.hooks.ToEnd)
	})
}

func (p *prompts) position() string {
	return fmt.Sprintf("%d / %d", p.index.Get()+1, len(p.pending.Get()))
}

// switcher is ‹ 1 / N ›: the prompt shown among those waiting.
func (p *prompts) switcher() {
	step := func(by int) func() {
		return func() {
			all := p.pending.Peek()
			at := (p.index.Peek() + by + len(all)) % len(all)
			p.picked.Set(pick{all[at].ID, at})
		}
	}
	ui.Row().Style(switcher).Children(func() {
		ui.Button("").Label("上一项待处理").Style(iconXS).OnClick(step(-1)).Children(func() { icon.Of(icon.ChevronLeft, 14) })
		ui.Text(p.position).Role(ui.RoleStatus)
		ui.Button("").Label("下一项待处理").Style(iconXS).OnClick(step(1)).Children(func() { icon.Of(icon.ChevronRight, 14) })
	})
}

// approval is the one place a tool approval is answered, with the way to
// the other prompts waiting; led to from the timeline, it flashes and takes
// the keyboard.
func (p *prompts) approval(flash int) {
	pr := func() *nodev1.Prompt { return p.prompt() }
	card := ui.Column().Style(approvalBox).Role(ui.RoleRegion).Label(func() string { return pr().GetTitle() })
	if flash > 0 {
		card.Style(flashing).Focusable().FocusRing(false).AutoFocus(ui.FocusOptions{PreventScroll: true})
	}
	card.Children(func() {
		hasBody := func() bool { return strings.TrimSpace(pr().GetBody()) != "" }
		collapsed := func() bool { return p.draft().Collapsed }
		ui.Row().Style(approvalHead).Children(func() {
			ui.Row().Style(s.Gap(6), s.MinWidth(0), s.Align(s.Center), theme.TextXS).Children(func() {
				icon.Of(icon.ShieldQuestion, 14).Style(s.TextColor(amber))
				ui.RichText(func() {
					ui.Text("需要批准：").Style(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
					ui.Text(func() string { return pr().GetTitle() })
				}).Style(oneLine).Selectable()
			})
			ui.Row().Style(s.Gap(4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				ui.Show(func() bool { return len(p.pending.Get()) > 1 }, p.switcher)
				ui.Show(hasBody, func() {
					ui.Box().Role(ui.RoleButton).Label(func() string {
						if collapsed() {
							return "展开详情"
						}
						return "收起详情"
					}).Style(foldButton).OnClick(func() {
						p.update(func(d PromptDraft) PromptDraft { d.Collapsed = !d.Collapsed; return d })
					}).Children(func() {
						ui.DynamicOn(collapsed, func(c bool) {
							if c {
								icon.Of(icon.ChevronDown, 14)
							} else {
								icon.Of(icon.ChevronUp, 14)
							}
						})
					})
				})
			})
		})
		ui.Show(func() bool { return hasBody() && !collapsed() }, func() {
			md := *p.md
			md.Size, md.LineHeight = 12, 16
			ui.ScrollView().Style(approvalBody).Children(func() {
				markdown.View(func() string { return pr().GetBody() }, &md).DragAxis(s.Horizontal)
			})
		})
		ui.Row().Style(approvalFoot).Children(func() {
			ui.Text("等待你的批准").Style(theme.TextXS, s.TextColor(amber))
			ui.DynamicOn(func() [3]*nodev1.PromptOption {
				once, always, deny := approvalOptions(pr())
				return [3]*nodev1.PromptOption{once, always, deny}
			}, func(o [3]*nodev1.PromptOption) { p.approvalButtons(o[0], o[1], o[2]) })
		})
	})
}

func (p *prompts) approvalButtons(once, always, deny *nodev1.PromptOption) {
	busy := p.busy
	if once != nil || deny != nil {
		ui.Row().Style(s.Gap(4), s.Align(s.Center), theme.Text2XS, muted).Hidden(p.k.touch.Get).PassThrough(true).Children(func() {
			if once != nil {
				palette.Kbd("enter")
				ui.Text(once.GetLabel())
			}
			if once != nil && deny != nil {
				ui.Text("·")
			}
			if deny != nil {
				palette.Kbd("esc")
				ui.Text(deny.GetLabel())
			}
		})
	}
	ui.Row().Style(actions).Children(func() {
		if deny != nil {
			ui.Button(deny.GetLabel()).Style(theme.Secondary, theme.ButtonXS).Disabled(busy).OnClick(func() { p.answerOption(deny) })
		}
		if always != nil {
			ui.Button(always.GetLabel()).Tooltip(always.GetLabel()).Style(theme.Outline, theme.ButtonXS, s.MaxWidth(256), s.SingleLine(true)).Disabled(busy).
				OnClick(func() { p.answerOption(always) })
		}
		if once != nil {
			ui.Button(once.GetLabel()).Style(theme.Primary, theme.ButtonXS).Disabled(busy).OnClick(func() { p.answerOption(once) })
		}
		var more []*nodev1.PromptOption
		for _, o := range ui.Untrack(p.prompt).GetOptions() {
			if o != once && o != always && o != deny {
				more = append(more, o)
			}
		}
		if len(more) > 0 {
			ui.Button("").Label("更多").Style(theme.Ghost, theme.ButtonXS).Disabled(busy).PopoverMenuButton(func(m *ui.Menu) {
				for _, o := range more {
					it := m.Item(o.GetLabel()).OnClick(func() { p.answerOption(o) })
					if o.GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY {
						it.Danger()
					}
				}
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Align: s.End}}).Children(func() {
				ui.Text("更多")
				icon.Of(icon.ChevronDown, 14)
			})
		}
	})
}

// buttons are a question's in place of the send button: skip, back, and
// next or submit.
func (p *prompts) buttons(free bool) {
	busy := p.busy
	ui.Row().Style(s.Gap(4), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool { return p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY) != nil }, func() {
			ui.Button("跳过").Style(skip).Disabled(busy).OnClick(func() {
				p.answerOption(p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY))
			})
		})
		if free {
			ui.Button("提交").Style(submitPill).Disabled(func() bool { return busy() || strings.TrimSpace(p.text()) == "" }).OnClick(p.sendFree)
			return
		}
		ui.Show(func() bool { return p.draft().Index > 0 }, func() {
			ui.Button("上一题").Style(theme.Ghost, theme.ButtonXS).Disabled(busy).OnClick(func() {
				p.goTo(p.draft().Index-1, p.k.raw.Peek().text)
			})
		})
		ui.Button(func() string {
			if p.last() {
				return "提交"
			}
			return "下一题"
		}).Style(submitPill).Disabled(func() bool { return busy() || !p.canAdvance() }).OnClick(p.next)
	})
}

// primary is the prompt's buttons in place of the send button.
func (p *prompts) primary() {
	ui.DynamicOn(p.kind.Get, func(k panelKind) { p.buttons(k == freePrompt) })
}

// questionPanel is the question shown: its header folds it, its choices
// pick, 1 to 9 too.
func (p *prompts) questionPanel() {
	q := p.question
	collapsed := func() bool { return p.draft().Collapsed }
	ui.Column().Style(s.Gap(0)).Children(func() {
		ui.Row().Role(ui.RoleButton).Label(func() string { return p.headOf(q()) }).Expanded(func() bool { return !collapsed() }).Style(questionHead).
			OnClick(func() { p.update(func(d PromptDraft) PromptDraft { d.Collapsed = !d.Collapsed; return d }) }).
			Children(func() {
				ui.Text(func() string { return p.headOf(q()) }).Style(muted, s.NoShrink(true))
				ui.Show(collapsed, func() {
					ui.Text(func() string { return q().GetQuestion() }).Style(oneLine, s.Grow(1), s.TextColor(s.Palette.Text.Alpha(0.8)))
				})
				ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(4), s.NoShrink(true), s.Align(s.Center), theme.TextXS, muted, s.FontFeatures("tnum")).Children(func() {
					ui.Show(func() bool { return len(p.prompt().GetQuestions()) > 1 }, func() {
						ui.Text(func() string { return fmt.Sprintf("%d/%d", p.draft().Index+1, len(p.prompt().GetQuestions())) })
					})
					ui.DynamicOn(collapsed, func(c bool) {
						if c {
							icon.Of(icon.ChevronUp, 14)
						} else {
							icon.Of(icon.ChevronDown, 14)
						}
					})
				})
			})
		ui.Show(func() bool { return !collapsed() }, func() {
			ui.ScrollView().Style(p.capped(promptShare), s.Padding(0, 12, 4, 16)).Children(func() {
				ui.DynamicOn(func() *nodev1.PromptQuestion { return q() }, func(qu *nodev1.PromptQuestion) { p.questionBody(qu) })
			})
		})
	})
}

func (p *prompts) headOf(q *nodev1.PromptQuestion) string {
	if q.GetHeader() != "" {
		return q.GetHeader()
	}
	return p.prompt().GetTitle()
}

// capped is a max height of share of the window's.
func (p *prompts) capped(share float32) s.Attr {
	size := p.k.c.Size()
	return s.MaxHeight(func() s.Length { return s.Px(share * size.Get().Height) })
}

func (p *prompts) questionBody(q *nodev1.PromptQuestion) {
	md := *p.md
	md.Color = s.Palette.Text.Alpha(0.85)
	markdown.View(q.GetQuestion(), &md).DragAxis(s.Horizontal)
	if q.GetMultiSelect() {
		ui.Text("可多选").Style(s.Margin(2, 0, 0, 0), theme.TextXS, muted)
	}
	if len(q.GetChoices()) == 0 {
		return
	}
	ui.Column().Style(s.Margin(6, 0, 0, -8), s.Gap(0)).Children(func() {
		for i, c := range q.GetChoices() {
			picked := func() bool {
				d := p.draft()
				return (q.GetMultiSelect() || strings.TrimSpace(p.text()) == "") && slices.Contains(d.Chosen[d.Index], c.GetLabel())
			}
			ui.Row().Role(ui.RoleButton).Label(c.GetLabel()).Checked(picked).Style(choiceRow, s.When(picked, choicePicked)).
				OnClick(func() { p.choose(i) }).Children(func() {
				ui.Row().Style(s.Height(20), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					box := ui.Box().Style(mark, s.When(picked, markOn))
					if q.GetMultiSelect() {
						box.Style(s.Radius(4)).Children(func() { ui.Show(picked, func() { icon.Of(icon.CheckMark, 12) }) })
					} else {
						box.Style(s.Radius(8)).Children(func() { ui.Show(picked, func() { ui.Box().Style(radioDot) }) })
					}
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
					ui.Text(c.GetLabel()).Style(theme.TextSM, s.FontWeight(s.Medium))
					if d := c.GetDescription(); d != "" && d != c.GetLabel() {
						ui.Text(d).Style(theme.Text2XS, s.TextColor(theme.Subtle))
					}
				})
				if i < 9 {
					ui.Row().Style(s.Width(28), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						palette.Kbd(fmt.Sprint(i + 1))
					})
				}
			})
		}
	})
}

// freePanel is a question with no questions: its title and text.
func (p *prompts) freePanel() {
	md := *p.md
	md.Color = s.Palette.Text.Alpha(0.85)
	ui.ScrollView().Style(p.capped(promptShare), s.Padding(6, 16, 4, 16)).Children(func() {
		ui.Text(func() string { return p.prompt().GetTitle() }).Style(theme.TextSM, muted)
		ui.Show(func() bool { return p.prompt().GetBody() != "" }, func() {
			markdown.View(func() string { return p.prompt().GetBody() }, &md).DragAxis(s.Horizontal)
		})
	})
}

// agentTitle is the title of the session's agent, its id while the node
// does not offer it.
func (p *prompts) agentTitle() string {
	id := p.k.se.Info.Get().GetAgent()
	if a := agentOf(nodeOf(p.k.m, p.k.se.Key.Node).Agents.Get(), id); a != nil {
		return a.GetTitle()
	}
	return id
}

// planPanel is a plan to execute or send back: one taller than planPeek
// shows its start, faded out, until expanded.
func (p *prompts) planPanel() {
	expanded, tall := ui.NewSignal(false), ui.NewSignal(false)
	size := p.k.c.Size()
	ui.Column().Style(planBox).Children(func() {
		ui.Text(func() string { return p.agentTitle() + " 提出了计划" }).Style(theme.TextXS, muted)
		box := ui.Column().Style(s.Gap(0),
			s.Overflow(func() s.OverflowMode {
				if expanded.Get() {
					return s.Scroll
				}
				return s.Clip
			}),
			s.MaxHeight(func() s.Length {
				switch {
				case expanded.Get():
					return s.Px(planShare * size.Get().Height)
				case tall.Get():
					return s.Px(planPeek)
				}
				return s.Auto
			}))
		box.Children(func() {
			content := ui.Column().Style(s.NoShrink(true), s.Gap(0)).Children(func() {
				markdown.View(func() string { return p.prompt().GetBody() }, p.md).DragAxis(s.Horizontal)
			})
			height := content.Size()
			ui.Watch(func() bool { return height.Get().Height > planPeek }, func(t, _ bool) { tall.Set(t) })
		})
		ui.Watch(func() bool { return tall.Get() && !expanded.Get() }, func(fade, _ bool) {
			if fade {
				box.Mask(fadeOut)
			} else {
				box.Mask()
			}
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Show(tall.Get, func() {
				ui.Button(func() string {
					if expanded.Get() {
						return "收起计划"
					}
					return "查看完整计划"
				}).Style(linkXS).OnClick(func() { expanded.Set(!expanded.Peek()) })
			})
			ui.Row().Style(s.Margin(0, 0, 0, s.AutoMargin), s.Gap(8), s.Align(s.Center)).Children(p.planButtons)
		})
	})
}

func (p *prompts) planButtons() {
	busy := p.busy
	ui.DynamicOn(func() [3]*nodev1.PromptOption {
		return [3]*nodev1.PromptOption{
			p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE),
			p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS),
			p.option(nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY),
		}
	}, func(o [3]*nodev1.PromptOption) {
		execute, always, keep := o[0], o[1], o[2]
		if keep != nil {
			ui.Button(func() string {
				if strings.TrimSpace(p.text()) != "" {
					return "按意见修改"
				}
				return keep.GetLabel()
			}).Style(theme.Secondary, theme.ButtonSM).Disabled(busy).OnClick(p.sendBack)
		}
		ui.Row().Style(s.Gap(0)).Children(func() {
			words := "执行计划"
			if execute != nil {
				words = execute.GetLabel()
			}
			run := ui.Button(words).Style(theme.Primary, theme.ButtonSM).Disabled(busy).OnClick(func() { p.answer(state.Answer{Option: execute.GetId()}) })
			if always == nil {
				return
			}
			run.Style(splitL)
			ui.Button("").Label("更多执行方式").Style(splitR).Disabled(busy).PopoverMenuButton(func(m *ui.Menu) {
				m.Item(always.GetLabel()).OnClick(func() { p.answerOption(always) })
			}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Side: ui.SideTop, Align: s.End}}).Children(func() {
				ui.Box().Style(splitLine).PassThrough(true)
				icon.Of(icon.ChevronDown, 16)
			})
		})
	})
}
