// Package orch defines the JSON wire messages shared by the node delegation
// CLI, the node's local orchestration endpoint, and the hub control bridge.
package orch

import (
	"time"

	nodev1 "github.com/1molchuan/1molchuan-code/server/gen/molchuan/node/v1"
)

const (
	MethodNodesList     = "nodes.list"
	MethodDelegateStart = "delegate.start"
	MethodThreadList    = "thread.list"
	MethodThreadRead    = "thread.read"
	MethodThreadSend    = "thread.send"
	MethodThreadAnswer  = "thread.answer"
	MethodThreadCancel  = "thread.cancel"
	MethodThreadWatch   = "thread.watch"
	MethodThreadUnwatch = "thread.unwatch"
	MethodThreadWatches = "thread.watches"
	MethodWatchDeliver  = "watch.deliver"
)

// MaxCrossNodeHops caps remote delegation depth to prevent loops.
const MaxCrossNodeHops = 1

type NodeSummary struct {
	ID         string             `json:"id"`
	Title      string             `json:"title"`
	Online     bool               `json:"online"`
	Workspaces []WorkspaceSummary `json:"workspaces,omitempty"`
	Agents     []AgentSummary     `json:"agents,omitempty"`
}

type WorkspaceSummary struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Path  string `json:"path"`
}

type AgentSummary struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	DefaultModel string `json:"defaultModel,omitempty"`
	DefaultMode  string `json:"defaultMode,omitempty"`
}

type NodesListResponse struct {
	LocalNodeID string        `json:"localNodeId"`
	Nodes       []NodeSummary `json:"nodes"`
}

type DelegateStartRequest struct {
	TargetNode      string `json:"targetNode,omitempty"`
	TargetWorkspace string `json:"targetWorkspace,omitempty"`
	Agent           string `json:"agent"`
	Model           string `json:"model,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Title           string `json:"title,omitempty"`
	Task            string `json:"task"`
	WorktreeBranch  string `json:"worktreeBranch,omitempty"`
	WorktreeBase    string `json:"worktreeBase,omitempty"`
	Watch           bool   `json:"watch,omitempty"`
	Note            string `json:"note,omitempty"`

	// Filled by the originating node before forwarding across the hub bridge.
	CallerNodeID  string `json:"callerNodeId,omitempty"`
	CallerSession string `json:"callerSession,omitempty"`
	CallerHop     int    `json:"callerHop,omitempty"`
	ParentAgent   string `json:"parentAgent,omitempty"`
	ParentMode    string `json:"parentMode,omitempty"`
}

type DelegateStartResponse struct {
	NodeID         string `json:"nodeId"`
	Session        string `json:"session"`
	Title          string `json:"title"`
	Agent          string `json:"agent"`
	Model          string `json:"model,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Workspace      string `json:"workspace"`
	WorktreePath   string `json:"worktreePath,omitempty"`
	WorktreeBranch string `json:"worktreeBranch,omitempty"`
	WatchID        string `json:"watchId,omitempty"`
	WatchState     string `json:"watchState,omitempty"`
}

type ThreadListRequest struct {
	TargetNode    string `json:"targetNode,omitempty"`
	ParentSession string `json:"parentSession,omitempty"`
}

type ThreadListItem struct {
	NodeID         string `json:"nodeId"`
	Session        string `json:"session"`
	Title          string `json:"title"`
	Agent          string `json:"agent"`
	Workspace      string `json:"workspace"`
	State          string `json:"state"`
	Attention      bool   `json:"attention,omitempty"`
	ParentNodeID   string `json:"parentNodeId,omitempty"`
	ParentSession  string `json:"parentSession,omitempty"`
	WorktreeBranch string `json:"worktreeBranch,omitempty"`
}

type ThreadListResponse struct {
	Threads []ThreadListItem `json:"threads"`
}

type ThreadReadRequest struct {
	TargetNode      string `json:"targetNode,omitempty"`
	Session         string `json:"session"`
	IncludeMessages bool   `json:"includeMessages,omitempty"`
	FromTurn        int32  `json:"fromTurn,omitempty"`
	ToTurn          int32  `json:"toTurn,omitempty"`
}

type TurnItem struct {
	Index         int32    `json:"index"`
	TurnID        string   `json:"turnId"`
	Outcome       string   `json:"outcome"`
	UserText      string   `json:"userText,omitempty"`
	AssistantText string   `json:"assistantText,omitempty"`
	Activities    []string `json:"activities,omitempty"`
}

type PendingQuestion struct {
	ItemID    string                 `json:"itemId"`
	Title     string                 `json:"title"`
	Body      string                 `json:"body,omitempty"`
	Questions []PendingQuestionField `json:"questions,omitempty"`
	Options   []PendingOption        `json:"options,omitempty"`
}

type PendingQuestionField struct {
	Header      string   `json:"header,omitempty"`
	Question    string   `json:"question"`
	Choices     []string `json:"choices,omitempty"`
	MultiSelect bool     `json:"multiSelect,omitempty"`
	Optional    bool     `json:"optional,omitempty"`
}

type PendingOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
}

type ThreadReadResponse struct {
	NodeID           string            `json:"nodeId"`
	Session          string            `json:"session"`
	Title            string            `json:"title"`
	Agent            string            `json:"agent"`
	State            string            `json:"state"`
	Error            string            `json:"error,omitempty"`
	TotalTurns       int32             `json:"totalTurns"`
	LatestResult     string            `json:"latestResult,omitempty"`
	Turns            []TurnItem        `json:"turns,omitempty"`
	PendingQuestions []PendingQuestion `json:"pendingQuestions,omitempty"`
}

type ThreadSendRequest struct {
	TargetNode string `json:"targetNode,omitempty"`
	Session    string `json:"session"`
	Text       string `json:"text"`
	Interrupt  bool   `json:"interrupt,omitempty"`
	Watch      bool   `json:"watch,omitempty"`
	Note       string `json:"note,omitempty"`

	CallerNodeID  string `json:"callerNodeId,omitempty"`
	CallerSession string `json:"callerSession,omitempty"`
}

type ThreadSendResponse struct {
	NodeID     string `json:"nodeId"`
	Session    string `json:"session"`
	WatchID    string `json:"watchId,omitempty"`
	WatchState string `json:"watchState,omitempty"`
}

type ThreadAnswerRequest struct {
	TargetNode string     `json:"targetNode,omitempty"`
	Session    string     `json:"session"`
	ItemID     string     `json:"itemId"`
	Option     string     `json:"option,omitempty"`
	Text       string     `json:"text,omitempty"`
	Answers    [][]string `json:"answers,omitempty"`
}

type ThreadAnswerResponse struct {
	OK bool `json:"ok"`
}

type ThreadCancelRequest struct {
	TargetNode string `json:"targetNode,omitempty"`
	Session    string `json:"session"`
}

type ThreadCancelResponse struct {
	OK bool `json:"ok"`
}

type ThreadWatchRequest struct {
	TargetNode    string `json:"targetNode,omitempty"`
	Session       string `json:"session"`
	Note          string `json:"note,omitempty"`
	CallerNodeID  string `json:"callerNodeId,omitempty"`
	CallerSession string `json:"callerSession,omitempty"`
}

type ThreadWatchResponse struct {
	WatchID          string            `json:"watchId,omitempty"`
	State            string            `json:"state"`
	Outcome          string            `json:"outcome,omitempty"`
	PendingQuestions []PendingQuestion `json:"pendingQuestions,omitempty"`
}

type ThreadUnwatchRequest struct {
	TargetNode    string `json:"targetNode,omitempty"`
	Session       string `json:"session,omitempty"`
	WatchID       string `json:"watchId,omitempty"`
	CallerNodeID  string `json:"callerNodeId,omitempty"`
	CallerSession string `json:"callerSession,omitempty"`
}

type ThreadUnwatchResponse struct {
	Removed bool `json:"removed"`
}

type WatchRecord struct {
	ID               string `json:"id"`
	NodeID           string `json:"nodeId"`
	Session          string `json:"session"`
	NotifyNodeID     string `json:"notifyNodeId,omitempty"`
	NotifySession    string `json:"notifySession"`
	Status           string `json:"status"`
	Outcome          string `json:"outcome,omitempty"`
	Note             string `json:"note,omitempty"`
	LastError        string `json:"lastError,omitempty"`
	ArmedTurn        int64  `json:"armedTurn,omitempty"`
	Delivered        string `json:"delivered,omitempty"`
	UndeliveredSince string `json:"undeliveredSince,omitempty"`
}

type ThreadWatchesRequest struct {
	CallerNodeID  string `json:"callerNodeId,omitempty"`
	CallerSession string `json:"callerSession,omitempty"`
}

type ThreadWatchesResponse struct {
	Watches []WatchRecord `json:"watches"`
}

type WatchDeliverRequest struct {
	TargetNode    string          `json:"targetNode"`
	TargetSession string          `json:"targetSession"`
	Callbacks     []WatchCallback `json:"callbacks"`
}

type WatchCallback struct {
	NodeID  string `json:"nodeId"`
	Session string `json:"session"`
	Title   string `json:"title"`
	Agent   string `json:"agent"`
	Outcome int32  `json:"outcome"`
	Note    string `json:"note,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

type WatchDeliverResponse struct {
	Busy bool `json:"busy"`
}

// ConvertSummary turns a node ReadSessionSummaryResponse into a JSON ThreadReadResponse.
func ConvertSummary(nodeID string, res *nodev1.ReadSessionSummaryResponse) ThreadReadResponse {
	out := ThreadReadResponse{
		NodeID:       nodeID,
		Session:      res.Session.Name,
		Title:        res.Session.Title,
		Agent:        res.Session.Agent,
		State:        SessionStateString(res.Session.State),
		Error:        res.Session.Error,
		TotalTurns:   res.TotalTurns,
		LatestResult: res.LatestResult,
	}
	for _, t := range res.Turns {
		out.Turns = append(out.Turns, TurnItem{
			Index:         t.Index,
			TurnID:        t.TurnId,
			Outcome:       TurnOutcomeString(t.Outcome),
			UserText:      t.UserText,
			AssistantText: t.AssistantText,
			Activities:    t.Activities,
		})
	}
	out.PendingQuestions = ConvertPendingQuestions(res.PendingQuestions)
	return out
}

func ConvertPendingQuestions(list []*nodev1.PendingQuestionSummary) []PendingQuestion {
	if len(list) == 0 {
		return nil
	}
	out := make([]PendingQuestion, 0, len(list))
	for _, pq := range list {
		item := PendingQuestion{
			ItemID: pq.ItemId,
			Title:  pq.Title,
			Body:   pq.Body,
		}
		for _, q := range pq.Questions {
			var choices []string
			for _, c := range q.Choices {
				choices = append(choices, c.Label)
			}
			item.Questions = append(item.Questions, PendingQuestionField{
				Header:      q.Header,
				Question:    q.Question,
				Choices:     choices,
				MultiSelect: q.MultiSelect,
				Optional:    q.Optional,
			})
		}
		for _, o := range pq.Options {
			item.Options = append(item.Options, PendingOption{
				ID:    o.Id,
				Label: o.Label,
				Kind:  o.Kind.String(),
			})
		}
		out = append(out, item)
	}
	return out
}

func SessionStateString(s nodev1.SessionState) string {
	switch s {
	case nodev1.SessionState_SESSION_STATE_IDLE:
		return "idle"
	case nodev1.SessionState_SESSION_STATE_RUNNING:
		return "running"
	case nodev1.SessionState_SESSION_STATE_FAILED:
		return "failed"
	default:
		return "unknown"
	}
}

func TurnOutcomeString(o nodev1.TurnOutcome) string {
	switch o {
	case nodev1.TurnOutcome_TURN_OUTCOME_COMPLETED:
		return "completed"
	case nodev1.TurnOutcome_TURN_OUTCOME_FAILED:
		return "failed"
	case nodev1.TurnOutcome_TURN_OUTCOME_INTERRUPTED:
		return "interrupted"
	default:
		return "running"
	}
}

func WatchStateString(s nodev1.WatchRegistrationState) string {
	switch s {
	case nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_WATCHING:
		return "watching"
	case nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_TERMINAL:
		return "already_terminal"
	case nodev1.WatchRegistrationState_WATCH_REGISTRATION_STATE_ALREADY_NEEDS_INPUT:
		return "already_needs_input"
	default:
		return "unknown"
	}
}

func WatchOutcomeString(o nodev1.WatchOutcome) string {
	switch o {
	case nodev1.WatchOutcome_WATCH_OUTCOME_COMPLETED:
		return "completed"
	case nodev1.WatchOutcome_WATCH_OUTCOME_FAILED:
		return "failed"
	case nodev1.WatchOutcome_WATCH_OUTCOME_INTERRUPTED:
		return "interrupted"
	case nodev1.WatchOutcome_WATCH_OUTCOME_NEEDS_INPUT:
		return "needs_input"
	case nodev1.WatchOutcome_WATCH_OUTCOME_TIMED_OUT:
		return "timed_out"
	case nodev1.WatchOutcome_WATCH_OUTCOME_STALLED:
		return "stalled"
	default:
		return ""
	}
}

func ConvertWatchRecord(nodeID string, w *nodev1.SessionWatch) WatchRecord {
	rec := WatchRecord{
		ID:            w.Id,
		NodeID:        nodeID,
		Session:       w.Session,
		NotifyNodeID:  w.NotifyNodeId,
		NotifySession: w.NotifySession,
		Status:        w.Status,
		Outcome:       WatchOutcomeString(w.Outcome),
		Note:          w.Note,
		LastError:     w.LastError,
		ArmedTurn:     w.ArmedTurn,
		Delivered:     w.Delivered,
	}
	if w.UndeliveredSince != nil {
		rec.UndeliveredSince = w.UndeliveredSince.AsTime().UTC().Format(time.RFC3339)
	}
	return rec
}
