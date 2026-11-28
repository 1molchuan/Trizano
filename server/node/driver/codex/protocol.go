package codex

import "encoding/json"

// Wire types of `codex app-server`: JSON-RPC 2.0 without the "jsonrpc" member,
// one message per line. Declared from the JSON schema `codex app-server
// generate-json-schema` prints (codex-cli 0.172.0); only fields this driver
// uses are present.

type rpcMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

type outgoingRequest struct {
	ID     int64  `json:"id"`
	Method string `json:"method"`
	Params any    `json:"params,omitempty"`
}

type outgoingNotification struct {
	Method string `json:"method"`
}

type outgoingResult struct {
	ID     json.RawMessage `json:"id"`
	Result any             `json:"result"`
}

type outgoingError struct {
	ID    json.RawMessage `json:"id"`
	Error rpcError        `json:"error"`
}

type clientInfo struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

type initializeParams struct {
	ClientInfo clientInfo `json:"clientInfo"`
}

type threadStartParams struct {
	Cwd            string `json:"cwd"`
	Model          string `json:"model,omitempty"`
	ApprovalPolicy string `json:"approvalPolicy"`
	Sandbox        string `json:"sandbox"`
}

type threadResumeParams struct {
	ThreadID       string `json:"threadId"`
	Cwd            string `json:"cwd"`
	Model          string `json:"model,omitempty"`
	ApprovalPolicy string `json:"approvalPolicy"`
	Sandbox        string `json:"sandbox"`
}

type threadResponse struct {
	Thread struct {
		ID string `json:"id"`
	} `json:"thread"`
}

type userInput struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type turnStartParams struct {
	ThreadID       string         `json:"threadId"`
	Input          []userInput    `json:"input"`
	Model          string         `json:"model,omitempty"`
	ApprovalPolicy string         `json:"approvalPolicy"`
	SandboxPolicy  map[string]any `json:"sandboxPolicy"`
}

type turnInterruptParams struct {
	ThreadID string `json:"threadId"`
	TurnID   string `json:"turnId"`
}

type turn struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
}

type turnNotification struct {
	Turn turn `json:"turn"`
}

type itemNotification struct {
	Item   threadItem `json:"item"`
	TurnID string     `json:"turnId"`
}

type deltaNotification struct {
	ItemID string `json:"itemId"`
	Delta  string `json:"delta"`
}

type planNotification struct {
	TurnID string `json:"turnId"`
	Plan   []struct {
		Step   string `json:"step"`
		Status string `json:"status"`
	} `json:"plan"`
}

type errorNotification struct {
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
	WillRetry bool `json:"willRetry"`
}

type resolvedNotification struct {
	RequestID json.RawMessage `json:"requestId"`
}

// threadItem is the union of the ThreadItem variants this driver renders.
type threadItem struct {
	Type string `json:"type"`
	ID   string `json:"id"`

	// agentMessage, plan
	Text string `json:"text"`

	// reasoning
	Summary []string        `json:"summary"`
	Content json.RawMessage `json:"content"`

	// commandExecution
	Command          string  `json:"command"`
	Cwd              string  `json:"cwd"`
	AggregatedOutput *string `json:"aggregatedOutput"`
	ExitCode         *int32  `json:"exitCode"`

	// commandExecution, fileChange, mcpToolCall
	Status string `json:"status"`

	// fileChange
	Changes []struct {
		Path string `json:"path"`
		Diff string `json:"diff"`
		Kind struct {
			Type string `json:"type"`
		} `json:"kind"`
	} `json:"changes"`

	// mcpToolCall
	Server    string          `json:"server"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Message string `json:"message"`
	} `json:"error"`

	// webSearch
	Query string `json:"query"`
}

type commandApprovalParams struct {
	ItemID  string `json:"itemId"`
	Command string `json:"command"`
	Cwd     string `json:"cwd"`
	Reason  string `json:"reason"`
}

type fileChangeApprovalParams struct {
	ItemID string `json:"itemId"`
	Reason string `json:"reason"`
}

type approvalResult struct {
	Decision string `json:"decision"`
}
