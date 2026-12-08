package timeline

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The user's message is a card across the column: rounded-xl, 15 on 22.
	bubble   = s.Of(s.Width(s.Fill), s.Padding(10, 14), s.Radius(theme.RadiusXL), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.FontSize(15), s.FixedLineHeight(22))
	mine     = s.Of(s.Gap(6), s.Align(s.Start))
	note     = s.Of(theme.Text2XS, muted)
	todoHead = s.Of(s.Gap(6), s.Padding(8, 12), theme.TextXS, muted)
	todoList = s.Of(s.Gap(6), s.Padding(10, 12), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider.Alpha(0.6)))
	todoRow  = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), theme.TextSM)
	todoMark = s.Of(s.Margin(3, 0, 0, 0))
	todoDone = s.Of(muted, s.Strikethrough(true))
	// A notice of a warning or an error is a card in its color; an info one
	// a line of text between rules.
	noticeCard = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(8), s.Padding(12, 14), s.Radius(theme.RadiusCard), theme.TextSM)
	ruleRow    = s.Of(s.Gap(12), s.Padding(4, 0), theme.TextXS, muted)
	rule       = s.Of(s.Height(1), s.Grow(1), s.Background(theme.Divider))
	// A prompt waiting is the card the web attaches to its composer.
	promptCard = s.Of(theme.ComposerBox, s.Gap(8), s.Padding(10, 16, 6, 16))
	promptHead = s.Of(s.Gap(6), theme.TextXS)
	promptBody = s.Of(s.Padding(8, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(theme.Divider.Alpha(0.7)), s.Background(s.Palette.Background.Alpha(0.6)))
	buttons    = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(8))
	waiting    = s.Of(theme.TextXS, s.TextColor(theme.Statuses[theme.Approval].Text), s.Grow(1))
	answered   = s.Of(theme.TextSM, s.FixedLineHeight(24), s.Padding(2, 0), subtle)

	notices = map[nodev1.NoticeLevel]struct {
		icon       *ui.SVG
		text, face s.Color
	}{
		nodev1.NoticeLevel_NOTICE_LEVEL_WARNING: {icon.TriangleAlert, theme.WarningForeground, theme.WarningSurface},
		nodev1.NoticeLevel_NOTICE_LEVEL_ERROR:   {icon.CircleAlert, theme.DestructiveForeground, theme.ErrorSurface},
	}
	// outcomes are the turns that did not end well, with their words.
	outcomes = map[nodev1.TurnOutcome]struct {
		label string
		color s.Attr
	}{
		nodev1.TurnOutcome_TURN_OUTCOME_FAILED:      {"本轮失败", danger},
		nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED: {"本轮已中断", muted},
	}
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

// The items below are sent whole and seldom change: each is made anew when
// it does.

func user(it *state.Item) {
	ui.Dynamic(func() {
		u := it.Value.Get().GetUser()
		ui.Column().Style(mine).Children(func() {
			var notes []string
			if n := len(u.GetAttachments()); n > 0 {
				names := make([]string, n)
				for i, a := range u.GetAttachments() {
					names[i] = a.GetName()
				}
				notes = append(notes, "附件："+strings.Join(names, "、"))
			}
			if n := len(u.GetWatchCallbacks()); n > 0 {
				notes = append(notes, fmt.Sprintf("%d 条委派回调", n))
			}
			if len(notes) > 0 {
				ui.Text(strings.Join(notes, " · ")).Style(note)
			}
			if u.GetText() != "" {
				pans(ui.Text(u.GetText()).Selectable().Style(bubble))
			}
		})
	})
}

func todos(it *state.Item) {
	ui.Dynamic(func() {
		list := it.Value.Get().GetTodos().GetTodos()
		done := 0
		for _, td := range list {
			if td.GetState() == nodev1.TodoState_TODO_STATE_COMPLETED {
				done++
			}
		}
		ui.Column().Style(theme.CardBox).Children(func() {
			ui.Row().Style(todoHead).Children(func() {
				icon.Of(icon.ListTodo, 14)
				ui.Text("本轮步骤")
				ui.Text(fmt.Sprintf("%d/%d 已完成", done, len(list)))
			})
			ui.Column().Style(todoList).Children(func() {
				for _, td := range list {
					ui.Row().Style(todoRow).Children(func() {
						switch td.GetState() {
						case nodev1.TodoState_TODO_STATE_COMPLETED:
							icon.Of(icon.CircleCheck, 14).Style(todoMark, muted)
							ui.Text(td.GetText()).Style(todoDone)
						case nodev1.TodoState_TODO_STATE_IN_PROGRESS:
							icon.Spinner(14, "进行中").Style(todoMark)
							ui.Text(td.GetText())
						default:
							icon.Of(icon.Circle, 14).Style(todoMark, muted)
							ui.Text(td.GetText())
						}
					})
				}
			})
		})
	})
}

func notice(it *state.Item) {
	ui.Dynamic(func() {
		n := it.Value.Get().GetNotice()
		look, card := notices[n.GetLevel()]
		if !card {
			ui.Row().Style(ruleRow).Children(func() {
				ui.Box().Style(rule)
				pans(ui.Text(n.GetText()).Selectable().Style(s.MinWidth(0)))
				ui.Box().Style(rule)
			})
			return
		}
		ui.Row().Style(noticeCard, s.Background(look.face), s.TextColor(look.text)).Children(func() {
			icon.Of(look.icon, 16).Style(s.Margin(2, 0, 0, 0))
			pans(ui.Text(n.GetText()).Selectable().Style(s.MinWidth(0), s.Grow(1)))
		})
	})
}

func turnEnd(it *state.Item) {
	ui.Dynamic(func() {
		o, ok := outcomes[it.Value.Get().GetTurnEnd().GetOutcome()]
		ui.Row().Style(ruleRow).Children(func() {
			ui.Box().Style(rule)
			if ok {
				ui.Text(o.label).Style(o.color)
				ui.Box().Style(rule)
			}
		})
	})
}

// prompt is a card with a button for each answer while it waits, and a line
// once answered or canceled.
func (r *rows) prompt(it *state.Item) {
	ui.Dynamic(func() {
		p := it.Value.Get().GetPrompt()
		if p.GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
			ui.Text(settled(p)).Style(answered)
			return
		}
		answer := func(a state.Answer) func() { return func() { r.act.Answer(r.t.Key, it.ID, a) } }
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
				ui.Column().Style(promptBody).Children(func() { pans(markdown.View(p.GetBody(), theme.MarkdownXS).Element) })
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

// settled is the line of a prompt answered or canceled.
func settled(p *nodev1.Prompt) string {
	if p.GetState() == nodev1.PromptState_PROMPT_STATE_CANCELED {
		return "已取消：" + p.GetTitle()
	}
	parts := []string{"已回答：" + p.GetTitle()}
	for _, o := range p.GetOptions() {
		if o.GetId() == p.GetAnswerOption() {
			parts = append(parts, o.GetLabel())
		}
	}
	for _, q := range p.GetQuestions() {
		if len(q.GetAnswer()) > 0 {
			parts = append(parts, strings.Join(q.GetAnswer(), "、"))
		}
	}
	if p.GetAnswerText() != "" {
		parts = append(parts, p.GetAnswerText())
	}
	return strings.Join(parts, " · ")
}
