// Package notify tells the owner through IM bots and webhooks when a session
// on any node finishes, fails or waits for an answer, and takes button
// presses and quoted replies from a bot's bound chat back to the sessions
// (docs/plans/notify-channels.md).
package notify

import (
	"context"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// MaxBody is how many runes of detail a notice carries at most; the manager
// cuts longer text, keeping its head and tail, so channels never split.
const MaxBody = 1000

// Notice is what one session's change tells the owner. Every field is plain
// text: each channel escapes and lays it out in its own format.
type Notice struct {
	Kind hubv1.NoticeKind
	// Headline, like "修复登录 已完成" or "修复登录 需要权限确认".
	Title string
	// Detail: the end of the last reply, the prompt or the error.
	Body string
	// Where the session runs: "node · workspace".
	Location string
	// Link to the session in the web UI; empty when the entry has no origin.
	URL string
	// Labels of the buttons that answer the prompt, in order; empty unless
	// the prompt fits buttons. A press comes back as the label's index.
	Buttons []string
	// Set when the notice is edited after its prompt was answered, wherever
	// that was: a line like "已处理" shown in place of the buttons.
	Handled string
}

// Ref identifies a message a bot sent, for edits and quoted replies, in the
// platform's own ids.
type Ref struct {
	Chat    string
	Message string
}

// Channel delivers the notices of one configured channel. It is made from
// the stored hubv1.NotifyChannel with its write-only secrets filled in, and
// made again whenever the settings or the binding change. Its methods are
// connection-layer code: they wait out the platform's rate limits
// (Retry-After, retry_after) themselves.
type Channel interface {
	// Check verifies the credentials without sending anything and returns
	// the bot as the platform shows it ("@trizano_bot"); "" for webhooks.
	Check(ctx context.Context) (bot string, err error)
	// Send delivers n to the bound chat, or to the webhook. Buttons carry
	// route, which a press hands back to Inbox.Press. Webhooks return a zero
	// Ref.
	Send(ctx context.Context, n Notice, route int64) (Ref, error)
}

// Editor is a Channel that can rewrite a message it sent.
type Editor interface {
	Edit(ctx context.Context, ref Ref, n Notice) error
}

// Receiver is a Channel that takes messages from its platform: by long
// polling or a long connection, never a public URL.
type Receiver interface {
	// Receive hands what arrives to in until ctx ends, reconnecting with
	// backoff on its own. It returns early only on an error retrying cannot
	// fix, such as rejected credentials.
	Receive(ctx context.Context, in Inbox) error
}

// From is who sent a message, in the platform's ids: Telegram chat and user
// ids, Feishu chat_id and open_id.
type From struct {
	Chat string
	User string
	// Display name, kept with a binding.
	Name string
}

// Inbox takes what a Receiver gets. The manager implements it: it alone
// checks the binding, so receivers hand over everything from everyone.
// Calls may block on a node; a non-empty reply is sent back to from.Chat,
// quoting the message when the platform can.
type Inbox interface {
	// State reports the connection: NOTIFY_CHANNEL_STATE_READY once
	// receiving, NOTIFY_CHANNEL_STATE_CONNECTING with the error that broke
	// the connection while reconnecting.
	State(state hubv1.NotifyChannelState, err error)
	// Text takes a text message. quoted is the id of the message it quotes,
	// "" when none.
	Text(ctx context.Context, from From, quoted, text string) (reply string)
	// Press takes a press of button idx of the notice sent with route.
	Press(ctx context.Context, from From, route int64, idx int) (reply string)
}
