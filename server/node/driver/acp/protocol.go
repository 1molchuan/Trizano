package acp

import "encoding/json"

// Message types of the Agent Client Protocol (protocol version 1), as far as
// this client uses them. Field names follow the ACP schema.

const protocolVersion = 1

type implementation struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
}

type fsCapabilities struct {
	ReadTextFile  bool `json:"readTextFile"`
	WriteTextFile bool `json:"writeTextFile"`
}

type elicitationCapabilities struct {
	Form *struct{} `json:"form,omitempty"`
}

type configOptionsCapabilities struct {
	Boolean *struct{} `json:"boolean,omitempty"`
}

type sessionClientCapabilities struct {
	ConfigOptions *configOptionsCapabilities `json:"configOptions,omitempty"`
	Notices       *struct{}                  `json:"notices,omitempty"`
}

// The client offers no file system or terminal of its own: agents use their
// own tools, and ask permission through session/request_permission. Form
// elicitation is advertised on live sessions so agents ask questions as
// interactive cards instead of falling back to plain text.
type clientCapabilities struct {
	FS          fsCapabilities             `json:"fs"`
	Terminal    bool                       `json:"terminal"`
	Elicitation *elicitationCapabilities   `json:"elicitation,omitempty"`
	Session     *sessionClientCapabilities `json:"session,omitempty"`
}

type initializeParams struct {
	ProtocolVersion    int                `json:"protocolVersion"`
	ClientCapabilities clientCapabilities `json:"clientCapabilities"`
	ClientInfo         implementation     `json:"clientInfo"`
}

type promptCapabilities struct {
	Image           bool `json:"image"`
	Audio           bool `json:"audio"`
	EmbeddedContext bool `json:"embeddedContext"`
}

type authMethod struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
}

type initializeResult struct {
	ProtocolVersion   int          `json:"protocolVersion"`
	AuthMethods       []authMethod `json:"authMethods"`
	AgentCapabilities struct {
		LoadSession         bool               `json:"loadSession"`
		PromptCapabilities  promptCapabilities `json:"promptCapabilities"`
		SessionCapabilities struct {
			// Present when the agent takes session/delete, session/close, session/resume, session/fork, session/list or additionalDirectories.
			Delete                *struct{} `json:"delete"`
			List                  *struct{} `json:"list"`
			Close                 *struct{} `json:"close"`
			Resume                *struct{} `json:"resume"`
			Fork                  *struct{} `json:"fork"`
			AdditionalDirectories *struct{} `json:"additionalDirectories"`
		} `json:"sessionCapabilities"`
		Meta json.RawMessage `json:"_meta,omitempty"`
	} `json:"agentCapabilities"`
}

type newSessionParams struct {
	Cwd                   string         `json:"cwd"`
	McpServers            []any          `json:"mcpServers"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	Meta                  map[string]any `json:"_meta,omitempty"`
}

type loadSessionParams struct {
	SessionID             string         `json:"sessionId"`
	Cwd                   string         `json:"cwd"`
	McpServers            []any          `json:"mcpServers"`
	AdditionalDirectories []string       `json:"additionalDirectories,omitempty"`
	Meta                  map[string]any `json:"_meta,omitempty"`
}

type listSessionsParams struct {
	Cwd    string `json:"cwd,omitempty"`
	Cursor string `json:"cursor,omitempty"`
}

type listSessionsResult struct {
	Sessions []struct {
		SessionID string `json:"sessionId"`
		Cwd       string `json:"cwd"`
		Title     string `json:"title"`
		UpdatedAt string `json:"updatedAt"`
	} `json:"sessions"`
	NextCursor string `json:"nextCursor"`
}

// sessionSetup is what session/new and session/load answer.
type sessionSetup struct {
	SessionID     string         `json:"sessionId"`
	Modes         *modeState     `json:"modes"`
	ConfigOptions []configOption `json:"configOptions"`
	// Models is the older, unstable form of the model choice.
	Models *modelState `json:"models"`
}

type modeState struct {
	CurrentModeID  string `json:"currentModeId"`
	AvailableModes []struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"availableModes"`
}

type modelState struct {
	CurrentModelID  string `json:"currentModelId"`
	AvailableModels []struct {
		ModelID     string `json:"modelId"`
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"availableModels"`
}

type configOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Type        string `json:"type"`
	// CurrentValue is a string for a select, a bool for a boolean.
	CurrentValue json.RawMessage `json:"currentValue"`
	// Options is a list of selectOption, or of groups holding them.
	Options json.RawMessage `json:"options"`
}

type selectOption struct {
	Value       string         `json:"value"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Group       string         `json:"group"`
	GroupID     string         `json:"groupId"`
	Options     []selectOption `json:"options"`
}

type textBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type imageBlock struct {
	Type     string `json:"type"`
	Data     string `json:"data"`
	MimeType string `json:"mimeType"`
}

type resourceBlock struct {
	Type     string           `json:"type"`
	Resource embeddedResource `json:"resource"`
}

type embeddedResource struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text"`
}

type promptParams struct {
	SessionID string `json:"sessionId"`
	Prompt    []any  `json:"prompt"`
}

type promptUsage struct {
	InputTokens         int64 `json:"inputTokens"`
	OutputTokens        int64 `json:"outputTokens"`
	ThoughtTokens       int64 `json:"thoughtTokens"`
	ReasoningTokens     int64 `json:"reasoningTokens"`
	TotalTokens         int64 `json:"totalTokens"`
	CachedReadTokens    int64 `json:"cachedReadTokens"`
	CachedWriteTokens   int64 `json:"cachedWriteTokens"`
	CacheCreationTokens int64 `json:"cacheCreationTokens"`
}

type promptResult struct {
	StopReason string       `json:"stopReason"`
	Usage      *promptUsage `json:"usage"`
	// Grok Build reports cumulative turn usage under result._meta.usage
	// (see real/grok/01-text.jsonl L37, 02-tools-approval.jsonl L388).
	Meta *struct {
		Usage *promptUsage `json:"usage"`
	} `json:"_meta"`
}

type sessionParams struct {
	SessionID string `json:"sessionId"`
}

type setModeParams struct {
	SessionID string `json:"sessionId"`
	ModeID    string `json:"modeId"`
}

type setModelParams struct {
	SessionID string `json:"sessionId"`
	ModelID   string `json:"modelId"`
}

type setConfigOptionParams struct {
	SessionID string `json:"sessionId"`
	ConfigID  string `json:"configId"`
	// Type is "boolean" for a boolean option, whose Value is a bool.
	Type  string `json:"type,omitempty"`
	Value any    `json:"value"`
}

type sessionNotification struct {
	SessionID string          `json:"sessionId"`
	Update    json.RawMessage `json:"update"`
}

// session/update carries one of several variants, told apart by sessionUpdate.
type updateKind struct {
	SessionUpdate string `json:"sessionUpdate"`
}

// contentChunk is agent_message_chunk or agent_thought_chunk.
type contentChunk struct {
	Content   textBlock `json:"content"`
	MessageID string    `json:"messageId"`
}

type toolLocation struct {
	Path string `json:"path"`
	Line *int   `json:"line,omitempty"`
}

// toolCallUpdate is tool_call, tool_call_update, and the tool call of a
// permission request. In an update every field but the id is optional.
type toolCallUpdate struct {
	ToolCallID string  `json:"toolCallId"`
	Title      *string `json:"title"`
	Name       *string `json:"name"`
	Kind       *string `json:"kind"`
	Status     *string `json:"status"`
	// Content replaces the call's content when present.
	Content   *[]toolContent  `json:"content"`
	Locations []toolLocation  `json:"locations"`
	RawInput  json.RawMessage `json:"rawInput"`
	Args      json.RawMessage `json:"args,omitempty"`
	RawOutput json.RawMessage `json:"rawOutput"`
	Meta      json.RawMessage `json:"_meta,omitempty"`
}

type cancelRequestNotification struct {
	RequestID json.RawMessage `json:"requestId"`
}

type planUpdate struct {
	Entries []struct {
		Content string `json:"content"`
		Status  string `json:"status"`
	} `json:"entries"`
}

type modeUpdate struct {
	CurrentModeID string `json:"currentModeId"`
}

type usageUpdate struct {
	Used int64 `json:"used"`
	Size int64 `json:"size"`
	// Cost is what the session has cost so far.
	Cost *struct {
		Amount   float64 `json:"amount"`
		Currency string  `json:"currency"`
	} `json:"cost"`
}

// noticeUpdate is a session/update notice payload (e.g. Kimi retry banners,
// see real/kimi/08-notice.jsonl L12).
type noticeUpdate struct {
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type configOptionUpdate struct {
	ConfigOptions []configOption `json:"configOptions"`
}

type commandsUpdate struct {
	AvailableCommands []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Input       *struct {
			Hint string `json:"hint"`
		} `json:"input"`
	} `json:"availableCommands"`
}

type toolContent struct {
	Type string `json:"type"`
	// content
	Content *textBlock `json:"content"`
	// diff
	Path    string  `json:"path"`
	OldText *string `json:"oldText"`
	NewText string  `json:"newText"`
}

type permissionOption struct {
	OptionID string          `json:"optionId"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	Meta     json.RawMessage `json:"_meta,omitempty"`
}

type permissionParams struct {
	SessionID string             `json:"sessionId"`
	ToolCall  toolCallUpdate     `json:"toolCall"`
	Options   []permissionOption `json:"options"`
}

type permissionOutcome struct {
	Outcome string `json:"outcome"`
	// Set when Outcome is "selected".
	OptionID string `json:"optionId,omitempty"`
}

type permissionResult struct {
	Outcome permissionOutcome `json:"outcome"`
}

type legacyElicitationResult struct {
	Action any `json:"action"`
}
