package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

type tgSentMsg struct {
	ChatID           string         `json:"chat_id"`
	Text             string         `json:"text"`
	ParseMode        string         `json:"parse_mode"`
	ReplyToMessageID int64          `json:"reply_to_message_id"`
	ReplyMarkup      *tgReplyMarkup `json:"reply_markup"`
}

type tgEditedMsg struct {
	ChatID      string         `json:"chat_id"`
	MessageID   int64          `json:"message_id"`
	Text        string         `json:"text"`
	ParseMode   string         `json:"parse_mode"`
	ReplyMarkup *tgReplyMarkup `json:"reply_markup"`
}

type fakeTelegramAPI struct {
	srv   *httptest.Server
	token string

	updatesCh chan []tgUpdate
	sentCh    chan tgSentMsg
	pollOffCh chan int64

	mu            sync.Mutex
	nextMsgID     int64
	sendAttempts  int
	rateLimitOnce int
	sent          []tgSentMsg
	edited        []tgEditedMsg
	answeredCB    []string
}

func newFakeTelegramAPI(t *testing.T, token string) *fakeTelegramAPI {
	t.Helper()
	f := &fakeTelegramAPI{
		token:     token,
		updatesCh: make(chan []tgUpdate, 8),
		sentCh:    make(chan tgSentMsg, 8),
		pollOffCh: make(chan int64, 16),
		nextMsgID: 50,
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTelegramAPI) serve(w http.ResponseWriter, r *http.Request) {
	prefix := "/bot" + f.token + "/"
	method, ok := strings.CutPrefix(r.URL.Path, prefix)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	switch method {
	case "getMe":
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"result": map[string]any{
				"id":       1,
				"is_bot":   true,
				"username": "trizano_bot",
			},
		})

	case "sendMessage":
		var req tgSentMsg
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.sendAttempts++
		if f.rateLimitOnce > 0 {
			retryAfter := f.rateLimitOnce
			f.rateLimitOnce = 0
			f.mu.Unlock()
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":          false,
				"error_code":  429,
				"description": "Too Many Requests",
				"parameters":  map[string]any{"retry_after": retryAfter},
			})
			return
		}
		f.nextMsgID++
		msgID := f.nextMsgID
		f.sent = append(f.sent, req)
		f.mu.Unlock()

		f.sentCh <- req
		chatID, _ := strconv.ParseInt(req.ChatID, 10, 64)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true,
			"result": map[string]any{
				"message_id": msgID,
				"chat":       map[string]any{"id": chatID},
			},
		})

	case "editMessageText":
		var req tgEditedMsg
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.edited = append(f.edited, req)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})

	case "answerCallbackQuery":
		var req struct {
			CallbackQueryID string `json:"callback_query_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.answeredCB = append(f.answeredCB, req.CallbackQueryID)
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})

	case "getUpdates":
		var req struct {
			Offset         int64    `json:"offset"`
			Timeout        int      `json:"timeout"`
			AllowedUpdates []string `json:"allowed_updates"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		select {
		case f.pollOffCh <- req.Offset:
		default:
		}
		var updates []tgUpdate
		if req.Timeout == 0 {
			select {
			case updates = <-f.updatesCh:
			default:
				updates = []tgUpdate{}
			}
		} else {
			select {
			case updates = <-f.updatesCh:
			case <-r.Context().Done():
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": updates})

	default:
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
	}
}

func (f *fakeTelegramAPI) answeredCallbacks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.answeredCB))
	copy(out, f.answeredCB)
	return out
}

type textCall struct {
	from   plugin.From
	quoted string
	text   string
}

type pressCall struct {
	from               plugin.From
	route              int64
	idx                int
	answeredBeforeCall []string
}

type fakeHost struct {
	api     *fakeTelegramAPI
	readyCh chan struct{}
	textCh  chan textCall
	pressCh chan pressCall
}

func newFakeHost(api *fakeTelegramAPI) *fakeHost {
	return &fakeHost{
		api:     api,
		readyCh: make(chan struct{}, 1),
		textCh:  make(chan textCall, 4),
		pressCh: make(chan pressCall, 4),
	}
}

func (i *fakeHost) State(state plugin.State, _ error) {
	if state == plugin.Ready {
		select {
		case i.readyCh <- struct{}{}:
		default:
		}
	}
}

func (i *fakeHost) Text(_ context.Context, from plugin.From, quoted, text string) string {
	i.textCh <- textCall{from: from, quoted: quoted, text: text}
	return "已绑定"
}

func (i *fakeHost) Press(_ context.Context, from plugin.From, route int64, idx int) string {
	i.pressCh <- pressCall{
		from:               from,
		route:              route,
		idx:                idx,
		answeredBeforeCall: i.api.answeredCallbacks(),
	}
	return "已提交"
}

func (i *fakeHost) SaveState(context.Context, json.RawMessage) error         { return nil }
func (i *fakeHost) Window(plugin.Window)                                     {}
func (i *fakeHost) BindProgress(plugin.BindProgress)                         {}
func (i *fakeHost) Bound(context.Context, map[string]string, plugin.Binding) error { return nil }

func TestTelegram(t *testing.T) {
	const token = "123456:TEST-TOKEN"
	api := newFakeTelegramAPI(t, token)

	values := map[string]string{
		"bot_token": token,
		"api_base":  api.srv.URL,
	}

	t.Run("getMe", func(t *testing.T) {
		ch, err := Open(values, nil)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		bot, err := ch.Check(t.Context())
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if bot != "@trizano_bot" {
			t.Fatalf("bot = %q, want %q", bot, "@trizano_bot")
		}
	})

	ch, err := Open(values, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	tg := ch.(*telegram)

	var sentRef plugin.Ref
	t.Run("send_with_buttons", func(t *testing.T) {
		n := plugin.Notice{
			Kind:     plugin.KindInput,
			Title:    "修复 <登录> & 鉴权 需要权限确认",
			Body:     "run cmd && echo <ok>",
			Location: "mac-mini · trizano",
			URL:      "https://hub.example.com/s/mac-mini/s1",
			Buttons:  []string{"允许一次", "拒绝", "其他"},
		}
		ref, err := tg.Send(t.Context(), "1001", n, 7)
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		sentRef = ref
		if ref.Chat != "1001" || ref.Message == "" {
			t.Fatalf("unexpected ref: %+v", ref)
		}

		msg := <-api.sentCh
		if msg.ChatID != "1001" {
			t.Fatalf("chat_id = %q, want 1001", msg.ChatID)
		}
		if msg.ParseMode != "HTML" {
			t.Fatalf("parse_mode = %q, want HTML", msg.ParseMode)
		}
		wantText := strings.Join([]string{
			"<b>修复 &lt;登录&gt; &amp; 鉴权 需要权限确认</b>",
			"<blockquote expandable>run cmd &amp;&amp; echo &lt;ok&gt;</blockquote>",
			"mac-mini · trizano",
			"https://hub.example.com/s/mac-mini/s1",
		}, "\n")
		if msg.Text != wantText {
			t.Fatalf("text =\n%s\nwant:\n%s", msg.Text, wantText)
		}
		if msg.ReplyMarkup == nil || len(msg.ReplyMarkup.InlineKeyboard) != 2 {
			t.Fatalf("unexpected reply_markup: %+v", msg.ReplyMarkup)
		}
		row0 := msg.ReplyMarkup.InlineKeyboard[0]
		row1 := msg.ReplyMarkup.InlineKeyboard[1]
		if len(row0) != 2 || len(row1) != 1 {
			t.Fatalf("unexpected button rows: %+v", msg.ReplyMarkup.InlineKeyboard)
		}
		if row0[0] != (tgButton{Text: "允许一次", CallbackData: "p:7:0"}) ||
			row0[1] != (tgButton{Text: "拒绝", CallbackData: "p:7:1"}) ||
			row1[0] != (tgButton{Text: "其他", CallbackData: "p:7:2"}) {
			t.Fatalf("unexpected buttons: %+v", msg.ReplyMarkup.InlineKeyboard)
		}
	})

	t.Run("edit", func(t *testing.T) {
		n := plugin.Notice{
			Kind:     plugin.KindInput,
			Title:    "修复 <登录> & 鉴权 需要权限确认",
			Body:     "run cmd && echo <ok>",
			Location: "mac-mini · trizano",
			URL:      "https://hub.example.com/s/mac-mini/s1",
			Handled:  "已处理",
		}
		if err := tg.Edit(t.Context(), sentRef, n); err != nil {
			t.Fatalf("Edit: %v", err)
		}
		api.mu.Lock()
		defer api.mu.Unlock()
		if len(api.edited) != 1 {
			t.Fatalf("edited count = %d, want 1", len(api.edited))
		}
		ed := api.edited[0]
		wantMsgID, _ := strconv.ParseInt(sentRef.Message, 10, 64)
		if ed.ChatID != "1001" || ed.MessageID != wantMsgID {
			t.Fatalf("edit target = (%q, %d), want (1001, %d)", ed.ChatID, ed.MessageID, wantMsgID)
		}
		if ed.ParseMode != "HTML" || !strings.HasSuffix(ed.Text, "\n已处理") {
			t.Fatalf("unexpected edit body: parse_mode=%q text=%q", ed.ParseMode, ed.Text)
		}
		if ed.ReplyMarkup == nil || len(ed.ReplyMarkup.InlineKeyboard) != 0 {
			t.Fatalf("expected empty inline_keyboard, got %+v", ed.ReplyMarkup)
		}
	})

	t.Run("receive_bind_and_callback", func(t *testing.T) {
		host := newFakeHost(api)
		recvCh, err := Open(values, nil)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		recvTG := recvCh.(*telegram)
		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		go func() { errCh <- recvTG.Receive(ctx, host) }()

		select {
		case <-host.readyCh:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for READY")
		}

		// 1. /bind text reaches Host.Text and non-empty reply quotes the original message.
		bindUpdate := tgUpdate{
			UpdateID: 100,
			Message: &tgInMessage{
				MessageID: 10,
				From:      &tgUser{ID: 2002, FirstName: "Alice"},
				Text:      "/bind 654321",
			},
		}
		bindUpdate.Message.Chat.ID = 1001
		api.updatesCh <- []tgUpdate{bindUpdate}

		tc := <-host.textCh
		if tc.from != (plugin.From{Chat: "1001", User: "2002", Name: "Alice"}) || tc.quoted != "" || tc.text != "/bind 654321" {
			t.Fatalf("unexpected Text call: %+v", tc)
		}
		reply := <-api.sentCh
		if reply.ChatID != "1001" || reply.ReplyToMessageID != 10 || reply.Text != "已绑定" {
			t.Fatalf("unexpected bind reply: %+v", reply)
		}

		// 2. Callback query calls answerCallbackQuery first, then Host.Press, and quotes the message with reply.
		cbMsg := &tgInMessage{MessageID: 55}
		cbMsg.Chat.ID = 1001
		cbUpdate := tgUpdate{
			UpdateID: 101,
			CallbackQuery: &tgCallbackQuery{
				ID:      "cb-42",
				From:    tgUser{ID: 2002, FirstName: "Alice"},
				Message: cbMsg,
				Data:    "p:7:1",
			},
		}
		api.updatesCh <- []tgUpdate{cbUpdate}

		pc := <-host.pressCh
		if pc.from != (plugin.From{Chat: "1001", User: "2002", Name: "Alice"}) || pc.route != 7 || pc.idx != 1 {
			t.Fatalf("unexpected Press call: %+v", pc)
		}
		if len(pc.answeredBeforeCall) != 1 || pc.answeredBeforeCall[0] != "cb-42" {
			t.Fatalf("answerCallbackQuery before Press = %v, want [cb-42]", pc.answeredBeforeCall)
		}
		cbReply := <-api.sentCh
		if cbReply.ChatID != "1001" || cbReply.ReplyToMessageID != 55 || cbReply.Text != "已提交" {
			t.Fatalf("unexpected callback reply: %+v", cbReply)
		}

		// Verify offset advances past 101 on the next getUpdates poll.
		deadline := time.After(3 * time.Second)
		for {
			select {
			case off := <-api.pollOffCh:
				if off == 102 {
					goto offsetOK
				}
			case <-deadline:
				t.Fatal("timed out waiting for getUpdates offset=102")
			}
		}
	offsetOK:
		cancel()
		if err := <-errCh; err != nil {
			t.Fatalf("Receive returned %v on cancel, want nil", err)
		}
	})

	t.Run("retry_after_429", func(t *testing.T) {
		api.mu.Lock()
		api.sendAttempts = 0
		api.rateLimitOnce = 1
		api.mu.Unlock()

		start := time.Now()
		ref, err := tg.Send(t.Context(), "1001", plugin.Notice{Title: "Trizano 测试通知"}, 0)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("Send after 429: %v", err)
		}
		<-api.sentCh
		if ref.Chat != "1001" || ref.Message == "" {
			t.Fatalf("unexpected ref: %+v", ref)
		}
		api.mu.Lock()
		attempts := api.sendAttempts
		api.mu.Unlock()
		if attempts != 2 {
			t.Fatalf("sendAttempts = %d, want 2", attempts)
		}
		if elapsed < 900*time.Millisecond {
			t.Fatalf("elapsed = %v, expected wait for retry_after=1s", elapsed)
		}
	})
}
