// Package plugin is the contract between the hub and notification channel
// plugins: programs the hub starts, one process per configured channel,
// talking JSON-RPC 2.0 in lines over stdin and stdout (stderr is the
// plugin's log). A plugin's main calls Serve; the hub starts one with Start.
// The wire protocol is in docs/plans/notify-channels.md §10.
//
// The hub owns everything that is not the platform: when to notify, binding
// by "/bind <code>", who may answer, what a press or a reply does, and the
// fallback channel. A plugin only talks to its platform.
package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// Protocol is the version of the wire protocol; the hub refuses plugins of
// another.
const Protocol = 1

// Kinds of a notice.
const (
	KindInput     = "input"
	KindCompleted = "completed"
	KindFailed    = "failed"
)

// Info describes a plugin: its form and what it can do.
type Info struct {
	// Short and stable, like "telegram"; channels refer to their plugin by it.
	Name    string `json:"name"`
	Title   string `json:"title"`
	Version string `json:"version"`
	// Markdown shown above the channel form, like the steps to set the
	// platform up.
	Description string  `json:"description,omitempty"`
	Fields      []Field `json:"fields,omitempty"`
	Caps        Caps    `json:"caps"`
}

// Caps tells which of the optional interfaces the channel implements.
type Caps struct {
	// Receiver: takes messages, binds by "/bind <code>" unless BindQR.
	Receive bool `json:"receive,omitempty"`
	// Editor.
	Edit bool `json:"edit,omitempty"`
	// QRBinder: binds by scanning a QR code.
	BindQR bool `json:"bindQR,omitempty"`
	// Writes only within a reply window: reports it with Host.Window, and
	// Send fails with ErrWindowClosed outside it.
	Window bool `json:"window,omitempty"`
}

// FieldType is how a field is entered.
type FieldType string

const (
	FieldString FieldType = "string"
	// Write-only: the hub never shows it back.
	FieldSecret FieldType = "secret"
	FieldSelect FieldType = "select"
	// Several lines.
	FieldText FieldType = "text"
)

// Field is one input of the channel form.
type Field struct {
	Key         string    `json:"key"`
	Label       string    `json:"label"`
	Type        FieldType `json:"type"`
	Placeholder string    `json:"placeholder,omitempty"`
	Help        string    `json:"help,omitempty"`
	// FieldSelect only.
	Options  []Option `json:"options,omitempty"`
	Default  string   `json:"default,omitempty"`
	Required bool     `json:"required,omitempty"`
	// Folded under "高级".
	Advanced bool `json:"advanced,omitempty"`
	// Shown only while the field ShowIfKey has one of ShowIfValues.
	ShowIfKey    string   `json:"showIfKey,omitempty"`
	ShowIfValues []string `json:"showIfValues,omitempty"`
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// Notice is what one session's change tells the owner. Every field is plain
// text: the channel escapes and lays it out in its platform's format.
type Notice struct {
	Kind string `json:"kind"`
	// Headline, like "修复登录 已完成".
	Title string `json:"title"`
	// The end of the last reply, the prompt or the error, already cut short.
	Body string `json:"body,omitempty"`
	// Where the session runs: "node · workspace".
	Location string `json:"location"`
	// Link to the session in the web UI; empty when the hub has no origin.
	URL string `json:"url,omitempty"`
	// Labels of the buttons that answer the prompt, in order. A press comes
	// back as the label's index; channels without buttons number them and
	// the owner replies with the number.
	Buttons []string `json:"buttons,omitempty"`
	// Set when the notice is edited after its prompt was answered: a line
	// like "已处理" in place of the buttons.
	Handled string `json:"handled,omitempty"`
}

// Ref identifies a sent message in the platform's ids.
type Ref struct {
	Chat    string `json:"chat"`
	Message string `json:"message"`
}

// From is who sent a message, in the platform's ids.
type From struct {
	Chat string `json:"chat"`
	User string `json:"user"`
	Name string `json:"name,omitempty"`
}

// Binding is the chat a QR scan bound the channel to.
type Binding struct {
	Chat string `json:"chat"`
	User string `json:"user"`
	Name string `json:"name,omitempty"`
}

// State is the connection of a Receiver.
type State string

const (
	Connecting State = "connecting"
	Ready      State = "ready"
)

// Window is when a channel with Caps.Window may write.
type Window struct {
	// Zero until the owner first writes.
	Expire time.Time `json:"expire"`
	Sent   int       `json:"sent"`
	Limit  int       `json:"limit"`
	// Notices that could not be sent since the window closed.
	Missed int `json:"missed"`
}

// BindProgress is where a QR binding stands.
type BindProgress struct {
	// The QR code to scan, as PNG.
	QR []byte `json:"qr,omitempty"`
	// The link the QR code holds, for opening on the phone itself.
	URL string `json:"url,omitempty"`
	// The platform asks for the number it shows after the scan; it comes
	// with QRBinder.SubmitCode.
	NeedsCode bool `json:"needsCode,omitempty"`
}

// ErrWindowClosed is what Send of a channel with Caps.Window returns outside
// the window; the hub hands the notice to the fallback channel.
var ErrWindowClosed = errors.New("reply window closed")

// Channel delivers the notices of one configured channel. Its methods are
// connection-layer code: they wait out the platform's rate limits.
type Channel interface {
	// Check verifies the credentials without sending anything and returns
	// the bot as the platform shows it ("@trizano_bot"), or "".
	Check(ctx context.Context) (bot string, err error)
	// Send delivers n to the chat `to` (the binding's chat; "" for channels
	// without one). Buttons carry route, which a press hands back to
	// Host.Press. Channels that cannot refer to a sent message return a zero
	// Ref.
	Send(ctx context.Context, to string, n Notice, route int64) (Ref, error)
}

// Editor is a Channel that can rewrite a message it sent.
type Editor interface {
	Edit(ctx context.Context, ref Ref, n Notice) error
}

// Receiver is a Channel that takes messages from its platform, by long
// polling or a long connection, never a public URL.
type Receiver interface {
	// Receive hands what arrives to h until ctx ends, reconnecting with
	// backoff on its own. It returns early only on an error retrying cannot
	// fix, such as rejected credentials.
	Receive(ctx context.Context, h Host) error
}

// QRBinder is a Channel bound by scanning a QR code.
type QRBinder interface {
	// BindQR runs one binding: it reports the QR code and its progress with
	// h.BindProgress, and returns once h.Bound took the result, or with why
	// it failed. It gives up when ctx ends.
	BindQR(ctx context.Context, h Host) error
	// SubmitCode passes on the number the platform showed after the scan.
	SubmitCode(ctx context.Context, code string) error
}

// Host is the hub as a channel sees it. The hub checks the binding, so a
// Receiver hands over everything from everyone; a non-empty reply is to be
// sent back to from.Chat, quoting the message when the platform can.
type Host interface {
	// State reports the connection of a Receiver: Ready once receiving,
	// Connecting with the error that broke it while reconnecting.
	State(s State, err error)
	// Text takes a text message; quoted is the id of the message it quotes,
	// "" when none.
	Text(ctx context.Context, from From, quoted, text string) (reply string)
	// Press takes a press of button idx of the notice sent with route.
	Press(ctx context.Context, from From, route int64, idx int) (reply string)
	// SaveState stores the channel's own state, like a reply window or a
	// poll cursor; Open gets it back after a restart. Save on change only.
	SaveState(ctx context.Context, state json.RawMessage) error
	// Window reports the reply window of a channel with Caps.Window.
	Window(w Window)
	// BindProgress reports a QR binding.
	BindProgress(p BindProgress)
	// Bound ends a QR binding: the hub stores the secrets the scan yielded
	// with the channel's values and restarts the channel with them.
	Bound(ctx context.Context, secrets map[string]string, b Binding) error
}

// Open makes the channel of one configuration: the values of the fields by
// key, secrets included, and the state last saved, nil at first.
type Open func(values map[string]string, state json.RawMessage) (Channel, error)
