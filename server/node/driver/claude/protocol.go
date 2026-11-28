package claude

import "encoding/json"

// Wire types of the stream-json protocol the claude CLI speaks with
// --input-format stream-json --output-format stream-json. Only the fields
// this driver reads are declared.

type message struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`

	SessionID string `json:"session_id"`
	// Set on messages of a subagent, to the Task tool call that runs it.
	ParentToolUseID *string `json:"parent_tool_use_id"`

	// type "assistant" and "user"
	Message *apiMessage `json:"message"`

	// type "stream_event"
	Event *streamEvent `json:"event"`

	// type "result"
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`

	// type "control_request" and "control_cancel_request"
	RequestID string          `json:"request_id"`
	Request   *controlRequest `json:"request"`

	// type "control_response"
	Response *controlResponse `json:"response"`
}

type apiMessage struct {
	ID      string          `json:"id"`
	Content json.RawMessage `json:"content"`
}

// blocks decodes content, which user messages may also send as a plain string.
func (m *apiMessage) blocks() []contentBlock {
	var blocks []contentBlock
	if json.Unmarshal(m.Content, &blocks) != nil {
		return nil
	}
	return blocks
}

type contentBlock struct {
	Type string `json:"type"`

	// "text"
	Text string `json:"text"`
	// "thinking"
	Thinking string `json:"thinking"`

	// "tool_use"
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`

	// "tool_result"
	ToolUseID string          `json:"tool_use_id"`
	Content   json.RawMessage `json:"content"`
	IsError   bool            `json:"is_error"`
}

// resultText flattens a tool_result's content, a string or text blocks.
func (b *contentBlock) resultText() string {
	var s string
	if json.Unmarshal(b.Content, &s) == nil {
		return s
	}
	var parts []contentBlock
	if json.Unmarshal(b.Content, &parts) != nil {
		return string(b.Content)
	}
	var out string
	for _, p := range parts {
		if p.Type == "text" {
			out += p.Text
		}
	}
	return out
}

type streamEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message *struct {
		ID string `json:"id"`
	} `json:"message"`
	ContentBlock *contentBlock `json:"content_block"`
	Delta        *struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Thinking string `json:"thinking"`
	} `json:"delta"`
}

type controlRequest struct {
	Subtype string `json:"subtype"`

	// "can_use_tool"
	ToolName    string          `json:"tool_name"`
	Input       json.RawMessage `json:"input"`
	Suggestions json.RawMessage `json:"permission_suggestions"`
	ToolUseID   string          `json:"tool_use_id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
}

type controlResponse struct {
	Subtype   string `json:"subtype"`
	RequestID string `json:"request_id"`
	Error     string `json:"error"`
}

// Messages this driver writes.

type userInput struct {
	Type            string      `json:"type"`
	Message         userMessage `json:"message"`
	ParentToolUseID *string     `json:"parent_tool_use_id"`
	SessionID       string      `json:"session_id"`
}

type userMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type outgoingControlRequest struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	Request   any    `json:"request"`
}

type outgoingControlResponse struct {
	Type     string `json:"type"`
	Response any    `json:"response"`
}

type controlSuccess struct {
	Subtype   string `json:"subtype"`
	RequestID string `json:"request_id"`
	Response  any    `json:"response"`
}

type controlError struct {
	Subtype   string `json:"subtype"`
	RequestID string `json:"request_id"`
	Error     string `json:"error"`
}

type permissionAllow struct {
	Behavior           string          `json:"behavior"`
	UpdatedInput       json.RawMessage `json:"updatedInput"`
	UpdatedPermissions json.RawMessage `json:"updatedPermissions,omitempty"`
}

type permissionDeny struct {
	Behavior string `json:"behavior"`
	Message  string `json:"message"`
}
