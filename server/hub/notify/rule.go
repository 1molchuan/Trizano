package notify

import (
	"cmp"
	"strings"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

// PromptAnswer is the AnswerPrompt payload corresponding to one button on an
// INPUT notice.
type PromptAnswer struct {
	Option  string     `json:"option"`
	Answers [][]string `json:"answers,omitempty"`
}

// SessionTransition describes what changed for one session between two
// snapshots.
type SessionTransition struct {
	Session          *nodev1.Session
	Kind             hubv1.NoticeKind
	AttentionCleared bool
}

// NoticeOf returns the notice worth sending when a session moves from prev to
// next, or NOTICE_KIND_UNSPECIFIED when the change says nothing.
func NoticeOf(prev, next *nodev1.Session) hubv1.NoticeKind {
	if prev == nil || next.ArchiveTime != nil || next.GetParent().GetSession() != "" {
		return hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED
	}
	if next.Attention && !prev.Attention {
		return hubv1.NoticeKind_NOTICE_KIND_INPUT
	}
	if next.State == nodev1.SessionState_SESSION_STATE_FAILED && prev.State != nodev1.SessionState_SESSION_STATE_FAILED {
		return hubv1.NoticeKind_NOTICE_KIND_FAILED
	}
	if prev.State == nodev1.SessionState_SESSION_STATE_RUNNING &&
		next.State == nodev1.SessionState_SESSION_STATE_IDLE &&
		next.LastTurnOutcome != nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED {
		return hubv1.NoticeKind_NOTICE_KIND_COMPLETED
	}
	return hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED
}

// NeedsBaselineInput reports whether a session discovered in the initial
// baseline has an unanswered prompt that may still need an INPUT notice.
func NeedsBaselineInput(s *nodev1.Session) bool {
	return s.Attention && s.ArchiveTime == nil && s.GetParent().GetSession() == ""
}

// DiffSnapshots compares a node's refreshed session list against the hub's
// previous snapshot after a non-resumed reconnect.
func DiffSnapshots(prev map[string]*nodev1.Session, current []*nodev1.Session) []SessionTransition {
	var out []SessionTransition
	for _, next := range current {
		old := prev[next.Name]
		kind := NoticeOf(old, next)
		cleared := old != nil && old.Attention && !next.Attention
		if kind != hubv1.NoticeKind_NOTICE_KIND_UNSPECIFIED || cleared {
			out = append(out, SessionTransition{
				Session:          next,
				Kind:             kind,
				AttentionCleared: cleared,
			})
		}
	}
	return out
}

// PendingPrompt returns the latest pending prompt item in items, or nil.
func PendingPrompt(items []*nodev1.Item) *nodev1.Item {
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
			return items[i]
		}
	}
	return nil
}

// AllowOptionID returns the id of the prompt's ALLOW_ONCE option, or "".
func AllowOptionID(p *nodev1.Prompt) string {
	for _, o := range p.Options {
		if o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE {
			return o.Id
		}
	}
	return ""
}

// BuildNotice constructs a plugin.Notice and (for INPUT notices) the prompt
// item id and button answers from a session and its recent timeline items.
func BuildNotice(kind hubv1.NoticeKind, sess *nodev1.Session, items []*nodev1.Item, nodeID, nodeTitle, wsTitle, origin string) (plugin.Notice, string, []PromptAnswer) {
	loc := cmp.Or(nodeTitle, nodeID)
	if wsTitle != "" {
		loc += " · " + wsTitle
	}
	var link string
	if origin != "" {
		link = strings.TrimRight(origin, "/") + "/s/" + nodeID + "/" + strings.TrimPrefix(sess.Name, "sessions/")
	}
	n := plugin.Notice{
		Kind:     pluginKind(kind),
		Location: loc,
		URL:      link,
	}
	var itemID string
	var answers []PromptAnswer
	switch kind {
	case hubv1.NoticeKind_NOTICE_KIND_COMPLETED:
		n.Title = sess.Title + " 已完成"
		n.Body = lastAssistantText(items)
	case hubv1.NoticeKind_NOTICE_KIND_FAILED:
		n.Title = sess.Title + " 失败了"
		n.Body = sess.Error
	case hubv1.NoticeKind_NOTICE_KIND_INPUT:
		it := PendingPrompt(items)
		p := it.GetPrompt()
		if it != nil {
			itemID = it.Id
		}
		switch p.GetKind() {
		case nodev1.PromptKind_PROMPT_KIND_QUESTION:
			n.Title = sess.Title + " 有问题要问你"
			n.Body = questionBody(p)
			if len(p.Questions) == 1 && !p.Questions[0].MultiSelect && len(p.Questions[0].Choices) > 0 {
				opt := AllowOptionID(p)
				for _, c := range p.Questions[0].Choices {
					n.Buttons = append(n.Buttons, c.Label)
					answers = append(answers, PromptAnswer{
						Option:  opt,
						Answers: [][]string{{c.Label}},
					})
				}
			}
		case nodev1.PromptKind_PROMPT_KIND_PLAN:
			n.Title = sess.Title + " 提出了计划，等你确认"
			n.Body = cmp.Or(p.Body, p.Title)
		default:
			n.Title = sess.Title + " 需要权限确认"
			if p != nil {
				n.Body = unfence(cmp.Or(p.Body, p.Title))
				if p.Kind == nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL {
					for _, o := range p.Options {
						if o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE ||
							o.Kind == nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY {
							n.Buttons = append(n.Buttons, o.Label)
							answers = append(answers, PromptAnswer{Option: o.Id})
						}
					}
				}
			}
		}
	}
	n.Body = TruncateBody(n.Body, MaxBody)
	return n, itemID, answers
}

// unfence drops the Markdown code fence an approval's command comes in,
// which IM bots would show as is.
func unfence(s string) string {
	if !strings.HasPrefix(s, "```") {
		return s
	}
	_, body, _ := strings.Cut(s, "\n")
	return strings.TrimSuffix(body, "\n```")
}

func lastAssistantText(items []*nodev1.Item) string {
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].ParentToolId != "" {
			continue
		}
		if t := items[i].GetText().GetText(); t != "" {
			return t
		}
	}
	return ""
}

func questionBody(p *nodev1.Prompt) string {
	var qs []string
	for _, q := range p.Questions {
		if q.Question != "" {
			qs = append(qs, q.Question)
		}
	}
	if len(qs) > 0 {
		return strings.Join(qs, "\n")
	}
	return cmp.Or(p.Body, p.Title)
}

// TruncateBody shortens s to at most max runes, keeping its head and tail with
// an ellipsis between them.
func TruncateBody(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	head := (max - 1) / 2
	tail := max - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}
