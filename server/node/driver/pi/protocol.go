package pi

import "encoding/json"

// rpcEnvelope is a single JSONL record written by `pi --mode rpc` on stdout.
// Trust boundary: every incoming line is unmarshaled once here; event-specific
// payloads are decoded into typed structs according to Type.
type rpcEnvelope struct {
	Type string `json:"type"`

	// Command response fields (type == "response")
	ID      string          `json:"id"`
	Command string          `json:"command"`
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   string          `json:"error"`

	// Message events (message_start, message_end, turn_end)
	Message *agentMessage `json:"message"`

	// Streaming message_update
	AssistantMessageEvent *assistantMessageEvent `json:"assistantMessageEvent"`

	// Tool execution events
	ToolCallID       string            `json:"toolCallId"`
	ParentToolCallID string            `json:"parentToolCallId"`
	ToolName         string            `json:"toolName"`
	Args             json.RawMessage   `json:"args"`
	PartialResult    *toolResultBody   `json:"partialResult"`
	Result           *toolResultBody   `json:"result"`
	IsError          bool              `json:"isError"`
	DurationMs       int64             `json:"durationMs"`

	// State change / settle events
	Level   string `json:"level"`
	Aborted bool   `json:"aborted"`
}

// extensionUIRequest decodes type == "extension_ui_request", where "message"
// is a string (whereas on message_start/message_end/turn_end "message" is an object).
type extensionUIRequest struct {
	ID          string   `json:"id"`
	Method      string   `json:"method"`
	Title       string   `json:"title"`
	Message     string   `json:"message"`
	Options     []string `json:"options"`
	Placeholder string   `json:"placeholder"`
	Prefill     string   `json:"prefill"`
	NotifyType  string   `json:"notifyType"`
}

// rpcRecord peeks just the record type so records whose "message" field has
// different JSON shapes (object vs string) decode cleanly in one pass.
type rpcRecord struct {
	Type string `json:"type"`
}

type modelInfo struct {
	ID               string              `json:"id"`
	Name             string              `json:"name"`
	Provider         string              `json:"provider"`
	Reasoning        bool                `json:"reasoning"`
	ThinkingLevelMap map[string]*string  `json:"thinkingLevelMap"`
	ContextWindow    int64               `json:"contextWindow"`
}

type stateData struct {
	Model         *modelInfo `json:"model"`
	ThinkingLevel string     `json:"thinkingLevel"`
	IsStreaming   bool       `json:"isStreaming"`
	SessionID     string     `json:"sessionId"`
	SessionFile   string     `json:"sessionFile"`
	SessionName   string     `json:"sessionName"`
	MessageCount  int        `json:"messageCount"`
}

type availableModelsData struct {
	Models []modelInfo `json:"models"`
}

type commandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
}

type commandsData struct {
	Commands []commandInfo `json:"commands"`
}

type promptData struct {
	Disposition string `json:"disposition"`
}

type assistantMessageEvent struct {
	Type         string `json:"type"`
	ContentIndex int    `json:"contentIndex"`
	Delta        string `json:"delta"`
	Content      string `json:"content"`
}

type agentMessage struct {
	Role         string          `json:"role"`
	Content      json.RawMessage `json:"content"`
	ToolCallID   string          `json:"toolCallId"`
	ToolName     string          `json:"toolName"`
	IsError      bool            `json:"isError"`
	Usage        *messageUsage   `json:"usage"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
	DurationMs   int64           `json:"durationMs"`
	Timestamp    int64           `json:"timestamp"`
}

type messageUsage struct {
	Input       int64       `json:"input"`
	Output      int64       `json:"output"`
	CacheRead   int64       `json:"cacheRead"`
	CacheWrite  int64       `json:"cacheWrite"`
	TotalTokens int64       `json:"totalTokens"`
	Cost        usageCost   `json:"cost"`
}

type usageCost struct {
	Total float64 `json:"total"`
}

type contentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type toolResultBody struct {
	Content           []contentBlock     `json:"content"`
	Details           *toolResultDetails `json:"details"`
	StructuredContent json.RawMessage    `json:"structuredContent"`
}

type toolResultDetails struct {
	Patch string `json:"patch"`
}

type imageContent struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

type guardPayload struct {
	ToolCallID string          `json:"toolCallId"`
	ToolName   string          `json:"toolName"`
	Input      json.RawMessage `json:"input"`
}
