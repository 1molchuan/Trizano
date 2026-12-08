package timeline

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The user's messages keep to the right, leaving room on the left to
	// tell them apart on a phone, and no wider than reads well. (A percent
	// MaxWidth would be the way, but a list measures such a row as if its
	// text wrapped narrower, and leaves a gap below it.)
	mine       = s.Of(s.AlignSelf(s.End), s.MaxWidth(600), s.MarginLeft(48), s.Gap(4), s.Align(s.End))
	bubble     = s.Of(s.Padding(8, 12), s.Radius(14), s.Background(s.Palette.Surface))
	promptCard = s.Of(s.Gap(8), s.Padding(12), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Accent))
	buttons    = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Gap(8))
	todoList   = s.Of(s.Gap(4), s.Padding(8, 12), s.Radius(8), s.Background(s.Palette.Surface))
	todoRow    = s.Of(s.Gap(8), s.Align(s.Baseline))
	todoDone   = s.Of(muted, s.Strikethrough(true))
	noticeLine = s.Of(s.Padding(6, 12), s.Radius(6), s.Background(s.Palette.Surface))
	rule       = s.Of(s.Height(1), s.Grow(1), s.Background(s.Palette.Border))
	ruleRow    = s.Of(s.Gap(8), s.Padding(4, 0))

	noticeColors = map[nodev1.NoticeLevel]s.Attr{
		nodev1.NoticeLevel_NOTICE_LEVEL_INFO:    muted,
		nodev1.NoticeLevel_NOTICE_LEVEL_WARNING: s.TextColor(s.Palette.Warning),
		nodev1.NoticeLevel_NOTICE_LEVEL_ERROR:   danger,
	}
	// outcomes are the turns that did not end well, with their words.
	outcomes = map[nodev1.TurnOutcome]struct {
		label string
		color s.Attr
	}{
		nodev1.TurnOutcome_TURN_OUTCOME_FAILED:      {"本轮失败", danger},
		nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED: {"本轮已中断", muted},
	}
)

// The items below are sent whole and seldom change: each is made anew when
// it does.

func user(it *state.Item) {
	ui.Dynamic(func() {
		u := it.Value.Get().GetUser()
		ui.Column().Style(mine).Children(func() {
			if u.GetText() != "" {
				pans(ui.Text(u.GetText()).Selectable().Style(bubble))
			}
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
				ui.Text(strings.Join(notes, " · ")).Style(muted)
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
		ui.Column().Style(todoList).Children(func() {
			ui.Text(fmt.Sprintf("待办 %d/%d", done, len(list))).Style(muted)
			for _, td := range list {
				ui.Row().Style(todoRow).Children(func() {
					switch td.GetState() {
					case nodev1.TodoState_TODO_STATE_COMPLETED:
						ui.Text("✓").Style(success)
						ui.Text(td.GetText()).Style(todoDone)
					case nodev1.TodoState_TODO_STATE_IN_PROGRESS:
						ui.Text("●").Style(s.TextColor(s.Palette.Accent))
						ui.Text(td.GetText()).Style(strong)
					default:
						ui.Text("○").Style(muted)
						ui.Text(td.GetText())
					}
				})
			}
		})
	})
}

func notice(it *state.Item) {
	ui.Dynamic(func() {
		n := it.Value.Get().GetNotice()
		pans(ui.Text(n.GetText()).Selectable().Style(noticeLine, noticeColors[n.GetLevel()]))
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
			ui.Text(settled(p)).Style(muted)
			return
		}
		answer := func(a state.Answer) func() { return func() { r.act.Answer(r.t.Key, it.ID, a) } }
		ui.Column().Style(promptCard).Children(func() {
			ui.Text(p.GetTitle()).Style(strong)
			if p.GetBody() != "" {
				pans(markdown.View(p.GetBody(), &md).Element)
			}
			qs := p.GetQuestions()
			switch {
			case len(qs) == 0:
				ui.Row().Style(buttons).Children(func() {
					for _, o := range p.GetOptions() {
						b := ui.Button[string]
						if o.GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE || o.GetKind() == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS {
							b = ui.PrimaryButton[string]
						}
						b(o.GetLabel()).OnClick(answer(state.Answer{Option: o.GetId()}))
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
						ui.Button(ch.GetLabel()).OnClick(answer(state.Answer{
							Option: submit, Answers: []*nodev1.QuestionAnswer{{Answer: []string{ch.GetLabel()}}},
						}))
					}
				})
			default:
				for _, q := range qs {
					ui.Text(q.GetQuestion())
				}
				ui.Text("请在其他客户端回答").Style(muted)
			}
		})
	})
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
