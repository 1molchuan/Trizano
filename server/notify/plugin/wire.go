package plugin

import (
	"encoding/json"
	"io"
	"sync"
)

// Methods the hub calls on a plugin: requests unless noted.
const (
	methodInitialize = "initialize"
	methodOpen       = "open"
	methodCheck      = "check"
	methodSend       = "send"
	methodEdit       = "edit"
	// Runs Receiver.Receive until it returns or a cancel notification.
	methodReceive = "receive"
	// Runs QRBinder.BindQR until it returns or a cancel notification.
	methodBindQR     = "bindQR"
	methodSubmitCode = "submitCode"
	// Notification: ends the running receive or bindQR.
	methodCancel = "cancel"
)

// Methods a plugin calls on the hub: requests, then notifications.
const (
	methodText      = "text"
	methodPress     = "press"
	methodSaveState = "saveState"
	methodBound     = "bound"
	methodState     = "state"
	methodWindow    = "window"
	methodProgress  = "bindProgress"
)

// Error codes besides JSON-RPC's own.
const (
	codeFailed       = -32000
	codeWindowClosed = -32010
	codeNoMethod     = -32601
)

type initializeParams struct {
	Protocol int `json:"protocol"`
}

type initializeResult struct {
	Protocol int  `json:"protocol"`
	Info     Info `json:"info"`
}

type openParams struct {
	Values map[string]string `json:"values"`
	State  json.RawMessage   `json:"state,omitempty"`
}

type checkResult struct {
	Bot string `json:"bot"`
}

type sendParams struct {
	To     string `json:"to"`
	Notice Notice `json:"notice"`
	Route  int64  `json:"route"`
}

type editParams struct {
	Ref    Ref    `json:"ref"`
	Notice Notice `json:"notice"`
}

type submitCodeParams struct {
	Code string `json:"code"`
}

type cancelParams struct {
	Method string `json:"method"`
}

type textParams struct {
	From   From   `json:"from"`
	Quoted string `json:"quoted,omitempty"`
	Text   string `json:"text"`
}

type pressParams struct {
	From  From  `json:"from"`
	Route int64 `json:"route"`
	Index int   `json:"index"`
}

type replyResult struct {
	Reply string `json:"reply,omitempty"`
}

type saveStateParams struct {
	State json.RawMessage `json:"state"`
}

type boundParams struct {
	Secrets map[string]string `json:"secrets"`
	Binding Binding           `json:"binding"`
}

type stateParams struct {
	State State  `json:"state"`
	Error string `json:"error,omitempty"`
}

// lineWriter sends JSON-RPC messages as lines; writes may come from any
// goroutine.
type lineWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lineWriter) WriteJSON(v any) error {
	line, err := json.Marshal(v)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.w.Write(append(line, '\n'))
	return err
}

// errText is err's message, "" for nil.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
