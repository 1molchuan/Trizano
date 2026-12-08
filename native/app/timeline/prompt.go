package timeline

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The prompts waiting are answered over the composer, in a panel of the
// composer's that is still to come: until then the card that stood in the
// timeline before stands under it, as the panel will over the composer.

var (
	// A prompt waiting is the card the web attaches to its composer.
	promptCards = s.Of(s.Gap(8), s.Padding(0, 0, 8, 0))
	promptCard  = s.Of(theme.ComposerBox, s.Gap(8), s.Padding(10, 16, 6, 16))
	promptHead  = s.Of(s.Gap(6), theme.TextXS)
	promptBody  = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider.Alpha(0.7)), s.Background(s.Palette.Background.Alpha(0.6)))
	buttons     = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))
	waiting     = s.Of(theme.TextXS, s.TextColor(theme.Statuses[theme.Approval].Text), s.Grow(1))

	// The order of the answers of an approval, as the web lays them out:
	// deny, allow always, allow once; the button each takes.
	answerOrder = map[nodev1.PromptOptionKind]int{
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY:         0,
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS: 1,
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE:   2,
	}
	answerLook = map[nodev1.PromptOptionKind]s.Attr{
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY:         theme.Secondary,
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS: theme.Outline,
		nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE:   theme.Primary,
	}
)

// pending is the card of each prompt waiting, in the chat's column below
// the timeline.
func (v *view) pending() {
	waiting := ui.NewMemoFunc(func() []*state.Item {
		var out []*state.Item
		for _, it := range v.t.Items.Get() {
			if p := it.Value.Get().GetPrompt(); p.GetState() == nodev1.PromptState_PROMPT_STATE_PENDING && it.Value.Get().GetParentToolId() == "" {
				out = append(out, it)
			}
		}
		return out
	}, slices.Equal)
	ui.Column().Style(rowBox, s.Padding(func() s.Edges { return s.Pad(0, v.lane.Get()) })).Hidden(func() bool { return len(waiting.Get()) == 0 }).Children(func() {
		ui.Column().Style(column, promptCards).Children(func() {
			ui.For(waiting, func(it *state.Item) *state.Item { return it }, v.prompt)
		})
	})
}

// prompt is the card of a prompt waiting, with a button for each answer.
func (v *view) prompt(it *state.Item) {
	ui.Dynamic(func() {
		p := it.Value.Get().GetPrompt()
		answer := func(a state.Answer) func() { return func() { v.act.Answer(v.key, it.ID, a) } }
		approval := p.GetKind() == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL
		ui.Column().Style(promptCard).Children(func() {
			ui.Row().Style(promptHead).Children(func() {
				if approval {
					icon.Of(icon.ShieldQuestion, 14).Style(s.TextColor(theme.Statuses[theme.Approval].Text))
					ui.RichText(func() {
						ui.Text("需要批准：").Style(strong)
						ui.Text(p.GetTitle())
					}).Style(s.SingleLine(true), s.MinWidth(0))
					return
				}
				ui.Text(p.GetTitle()).Style(theme.TextSM, muted)
			})
			if p.GetBody() != "" {
				ui.Column().Style(promptBody).Children(func() { v.markdown(p.GetBody(), nil, theme.MarkdownXS) })
			}
			qs := p.GetQuestions()
			switch {
			case len(qs) == 0:
				options := slices.Clone(p.GetOptions())
				slices.SortStableFunc(options, func(a, b *nodev1.PromptOption) int {
					return cmp.Compare(order(a.GetKind()), order(b.GetKind()))
				})
				ui.Row().Style(buttons).Children(func() {
					ui.Text("等待你的批准").Style(waiting)
					for _, o := range options {
						look, ok := answerLook[o.GetKind()]
						if !ok {
							look = theme.Ghost
						}
						ui.Button(o.GetLabel()).Style(look, theme.ButtonXS).OnClick(answer(state.Answer{Option: o.GetId()}))
					}
				})
			case len(qs) == 1 && !qs[0].GetMultiSelect() && len(qs[0].GetChoices()) > 0:
				// The choices answer with the option that submits answers;
				// with none, the node takes its default.
				submit := ""
				for _, o := range p.GetOptions() {
					if o.GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE {
						submit = o.GetId()
					}
				}
				ui.Text(qs[0].GetQuestion())
				ui.Row().Style(buttons).Children(func() {
					for _, ch := range qs[0].GetChoices() {
						ui.Button(ch.GetLabel()).Style(theme.Outline, theme.ButtonXS).OnClick(answer(state.Answer{
							Option: submit, Answers: []*nodev1.QuestionAnswer{{Answer: []string{ch.GetLabel()}}},
						}))
					}
				})
			default:
				for _, q := range qs {
					ui.Text(q.GetQuestion())
				}
				ui.Text("请在其他客户端回答").Style(theme.TextXS, muted)
			}
		})
	})
}

// order is where an answer of a kind goes among the buttons: those of other
// kinds last.
func order(k nodev1.PromptOptionKind) int {
	if i, ok := answerOrder[k]; ok {
		return i
	}
	return len(answerOrder)
}
