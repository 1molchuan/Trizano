package codex

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
	"github.com/1molchuan/1molchuan-code/server/node/driver/elicitation"
	"github.com/1molchuan/1molchuan-code/server/node/driver/rpc"
)

// Request handles Codex asking the client: approvals, questions and MCP
// form elicitations become prompts.
func (c *conn) Request(id json.RawMessage, method string, params json.RawMessage) error {
	var prompt *nodev1.Prompt
	reply := decide
	switch method {
	case "item/commandExecution/requestApproval":
		var p commandApprovalParams
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		prompt = approvalPrompt("允许执行这条命令？", p.ItemID, joinParagraphs(p.Reason, fmt.Sprintf("```sh\n%s\n```", p.Command)), p.AvailableDecisions)
	case "item/fileChange/requestApproval":
		var p fileChangeApprovalParams
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		prompt = approvalPrompt("允许这些文件改动？", p.ItemID, joinParagraphs(p.Reason, c.changedPaths(p.ItemID)), nil)
	case "item/tool/requestUserInput":
		var p userInputParams
		if err := json.Unmarshal(params, &p); err != nil {
			return err
		}
		var questionIDs []string
		prompt, questionIDs = questionPrompt(&p)
		reply = answerWith(questionIDs)
	case "mcpServer/elicitation/request":
		form, err := elicitation.Parse(params, "Codex 想问你")
		if err != nil {
			return c.peer.Reply(id, elicitation.Result{Action: "decline"})
		}
		prompt = form.Prompt
		reply = func(p *nodev1.Prompt, option string) (any, error) {
			return form.Reply(p, option)
		}
	default:
		return c.peer.ReplyError(id, rpc.MethodNotFound, "1molchuan-code does not handle "+method)
	}
	it := &nodev1.Item{Id: promptID(id), Body: &nodev1.Item_Prompt{Prompt: prompt}}
	c.items[it.Id] = it
	c.mu.Lock()
	c.pending[it.Id] = pending{request: id, reply: reply}
	c.mu.Unlock()
	c.emitItem(it)
	return nil
}

func promptID(requestID json.RawMessage) string { return "approval-" + rpc.Key(requestID) }

// resolved cancels a prompt Codex settled without us, e.g. at turn end.
func (c *conn) resolved(requestID json.RawMessage) {
	id := promptID(requestID)
	c.mu.Lock()
	_, waiting := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if !waiting {
		return
	}
	it := c.items[id]
	it.GetPrompt().State = nodev1.PromptState_PROMPT_STATE_CANCELED
	c.emitItem(it)
}

func (c *conn) changedPaths(itemID string) string {
	it, ok := c.items[itemID]
	if !ok {
		return ""
	}
	var paths []string
	for _, ch := range it.GetTool().GetFileChanges().GetChanges() {
		paths = append(paths, "- `"+ch.Path+"`")
	}
	return strings.Join(paths, "\n")
}

// decisionOptions are the plain decisions of an approval. Codex offers
// accept, acceptForSession and decline when it does not list its own.
var decisionOptions = map[string]*nodev1.PromptOption{
	"accept":           {Id: "accept", Label: "允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
	"acceptForSession": {Id: "acceptForSession", Label: "本会话内总是允许", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS},
	"decline":          {Id: "decline", Label: "拒绝", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
	"cancel":           {Id: "cancel", Label: "拒绝并停止", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
}

var defaultDecisions = []json.RawMessage{
	json.RawMessage(`"accept"`), json.RawMessage(`"acceptForSession"`), json.RawMessage(`"decline"`),
}

func approvalPrompt(title, toolItem, body string, decisions []json.RawMessage) *nodev1.Prompt {
	if decisions == nil {
		decisions = defaultDecisions
	}
	prompt := &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_TOOL_APPROVAL,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    title,
		Body:     body,
		ToolItem: toolItem,
	}
	for _, d := range decisions {
		prompt.Options = append(prompt.Options, decisionOption(d))
	}
	return prompt
}

// decisionOption renders one of availableDecisions. An amendment, which is
// an object, keeps its JSON as the option id.
func decisionOption(raw json.RawMessage) *nodev1.PromptOption {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		if o, ok := decisionOptions[name]; ok {
			return proto.Clone(o).(*nodev1.PromptOption)
		}
		return &nodev1.PromptOption{Id: name, Label: name, Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_CHOICE}
	}
	var compact bytes.Buffer
	json.Compact(&compact, raw)
	o := &nodev1.PromptOption{Id: compact.String(), Label: "总是允许这类命令", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ALWAYS}
	var network struct {
		Amendment *struct {
			Rule struct {
				Host   string `json:"host"`
				Action string `json:"action"`
			} `json:"network_policy_amendment"`
		} `json:"applyNetworkPolicyAmendment"`
	}
	json.Unmarshal(raw, &network)
	switch {
	case network.Amendment == nil:
	case network.Amendment.Rule.Action == "deny":
		o.Label, o.Kind = "总是拒绝访问 "+network.Amendment.Rule.Host, nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY
	default:
		o.Label = "总是允许访问 " + network.Amendment.Rule.Host
	}
	return o
}

// decide answers an approval with the decision the option stands for.
func decide(_ *nodev1.Prompt, option string) (any, error) {
	if strings.HasPrefix(option, "{") {
		return approvalResult{Decision: json.RawMessage(option)}, nil
	}
	return approvalResult{Decision: option}, nil
}

const (
	optionAnswer  = "answer"
	optionDecline = "decline"
)

// questionPrompt renders request_user_input, which Codex asks in Plan mode,
// and returns the ids of its questions in order.
func questionPrompt(p *userInputParams) (*nodev1.Prompt, []string) {
	prompt := &nodev1.Prompt{
		Kind:     nodev1.PromptKind_PROMPT_KIND_QUESTION,
		State:    nodev1.PromptState_PROMPT_STATE_PENDING,
		Title:    "Codex 想问你",
		ToolItem: p.ItemID,
		Options: []*nodev1.PromptOption{
			{Id: optionAnswer, Label: "提交回答", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_ALLOW_ONCE},
			{Id: optionDecline, Label: "不回答", Kind: nodev1.PromptOptionKind_PROMPT_OPTION_KIND_DENY},
		},
	}
	var ids []string
	for _, q := range p.Questions {
		question := &nodev1.PromptQuestion{Header: q.Header, Question: q.Question}
		for _, o := range q.Options {
			question.Choices = append(question.Choices, &nodev1.PromptChoice{Label: o.Label, Description: o.Description})
		}
		prompt.Questions = append(prompt.Questions, question)
		ids = append(ids, q.ID)
	}
	return prompt, ids
}

// answerWith answers request_user_input: every question when the person
// answered, none when they declined.
func answerWith(questionIDs []string) func(*nodev1.Prompt, string) (any, error) {
	return func(prompt *nodev1.Prompt, option string) (any, error) {
		res := userInputResult{Answers: map[string]userInputAnswer{}}
		if option != optionAnswer {
			return res, nil
		}
		for i, q := range prompt.Questions {
			res.Answers[questionIDs[i]] = userInputAnswer{Answers: append([]string{}, q.Answer...)}
		}
		return res, nil
	}
}
