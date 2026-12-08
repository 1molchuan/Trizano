package weixin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

type wxSentReq struct {
	Auth string
	Msg  struct {
		ToUserID     string          `json:"to_user_id"`
		ClientID     string          `json:"client_id"`
		MessageType  int             `json:"message_type"`
		MessageState int             `json:"message_state"`
		ContextToken string          `json:"context_token"`
		ItemList     []wxMessageItem `json:"item_list"`
	} `json:"msg"`
	BaseInfo wxBaseInfo `json:"base_info"`
}

func (r wxSentReq) text() string {
	if len(r.Msg.ItemList) == 0 || r.Msg.ItemList[0].TextItem == nil {
		return ""
	}
	return r.Msg.ItemList[0].TextItem.Text
}

type fakeILink struct {
	srv  *httptest.Server
	done chan struct{}

	updatesCh chan wxGetUpdatesResp
	sentCh    chan wxSentReq

	mu             sync.Mutex
	notifyStarted  int
	pollCount      int
	sendAttempts   int
	sendRet        int
	nextMsgID      int64
	qrPollStep     int
	qrLocalTokens  []string
	qrLocalPresent bool
}

func newFakeILink(t *testing.T) *fakeILink {
	t.Helper()
	f := &fakeILink{
		done:      make(chan struct{}),
		updatesCh: make(chan wxGetUpdatesResp, 8),
		sentCh:    make(chan wxSentReq, 16),
		nextMsgID: 8000,
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(func() {
		close(f.done)
		f.srv.Close()
	})
	return f
}

func (f *fakeILink) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("iLink-App-Id") != wxAppID ||
		r.Header.Get("iLink-App-ClientVersion") != wxClientVersion ||
		r.Header.Get("X-WECHAT-UIN") == "" {
		http.Error(w, "missing ilink headers", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")

	switch r.URL.Path {
	case "/ilink/bot/get_bot_qrcode":
		if r.URL.Query().Get("bot_type") != wxBotType {
			http.Error(w, "bad bot_type", http.StatusBadRequest)
			return
		}
		var req struct {
			LocalTokenList []string `json:"local_token_list"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		f.qrLocalPresent = req.LocalTokenList != nil
		f.qrLocalTokens = req.LocalTokenList
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"qrcode":             "qr-tok-1",
			"qrcode_img_content": "https://liteapp.weixin.qq.com/q/qr-tok-1",
		})

	case "/ilink/bot/get_qrcode_status":
		if r.URL.Query().Get("qrcode") != "qr-tok-1" {
			http.Error(w, "bad qrcode", http.StatusBadRequest)
			return
		}
		code := r.URL.Query().Get("verify_code")
		f.mu.Lock()
		step := f.qrPollStep
		f.qrPollStep++
		f.mu.Unlock()
		switch {
		case step == 0:
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "wait"})
		case code == "":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "need_verifycode"})
		case code != "4242":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "need_verifycode"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "confirmed",
				"bot_token":     "wx-bot-tok",
				"baseurl":       f.srv.URL,
				"ilink_bot_id":  "bot-1@im.bot",
				"ilink_user_id": "wx-user-1",
			})
		}

	case "/ilink/bot/msg/notifystart":
		f.mu.Lock()
		f.notifyStarted++
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0})

	case "/ilink/bot/getupdates":
		var req struct {
			GetUpdatesBuf string `json:"get_updates_buf"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		first := f.pollCount == 0
		f.pollCount++
		f.mu.Unlock()
		if first {
			select {
			case resp := <-f.updatesCh:
				_ = json.NewEncoder(w).Encode(resp)
			default:
				_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0, "msgs": []any{}})
			}
			return
		}
		select {
		case resp := <-f.updatesCh:
			_ = json.NewEncoder(w).Encode(resp)
		case <-f.done:
			return
		case <-r.Context().Done():
			return
		}

	case "/ilink/bot/sendmessage":
		var req wxSentReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		req.Auth = r.Header.Get("Authorization")
		f.mu.Lock()
		f.sendAttempts++
		ret := f.sendRet
		f.nextMsgID++
		id := f.nextMsgID
		f.mu.Unlock()
		if ret != 0 {
			_ = json.NewEncoder(w).Encode(map[string]any{"ret": ret, "errmsg": "window closed"})
			return
		}
		f.sentCh <- req
		_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0, "message_id": id})

	default:
		http.NotFound(w, r)
	}
}

type wxTextCall struct {
	from   plugin.From
	quoted string
	text   string
}

type wxFakeHost struct {
	readyCh    chan struct{}
	textCh     chan wxTextCall
	progressCh chan plugin.BindProgress

	mu           sync.Mutex
	savedState   json.RawMessage
	lastWindow   plugin.Window
	boundSecrets map[string]string
	boundBinding plugin.Binding
	events       []string
}

func newWxFakeHost() *wxFakeHost {
	return &wxFakeHost{
		readyCh:    make(chan struct{}, 1),
		textCh:     make(chan wxTextCall, 8),
		progressCh: make(chan plugin.BindProgress, 8),
	}
}

func (h *wxFakeHost) State(state plugin.State, _ error) {
	if state == plugin.Ready {
		select {
		case h.readyCh <- struct{}{}:
		default:
		}
	}
}

func (h *wxFakeHost) Text(_ context.Context, from plugin.From, quoted, text string) string {
	h.textCh <- wxTextCall{from: from, quoted: quoted, text: text}
	return ""
}

func (h *wxFakeHost) Press(context.Context, plugin.From, int64, int) string { return "" }

func (h *wxFakeHost) SaveState(_ context.Context, state json.RawMessage) error {
	h.mu.Lock()
	h.savedState = append(json.RawMessage(nil), state...)
	h.events = append(h.events, "saveState")
	h.mu.Unlock()
	return nil
}

func (h *wxFakeHost) Window(w plugin.Window) {
	h.mu.Lock()
	h.lastWindow = w
	h.mu.Unlock()
}

func (h *wxFakeHost) BindProgress(p plugin.BindProgress) {
	h.progressCh <- p
}

func (h *wxFakeHost) Bound(_ context.Context, secrets map[string]string, b plugin.Binding) error {
	h.mu.Lock()
	h.boundSecrets = secrets
	h.boundBinding = b
	h.events = append(h.events, "bound")
	h.mu.Unlock()
	return nil
}

func TestWeixin(t *testing.T) {
	api := newFakeILink(t)

	t.Run("qr_login", func(t *testing.T) {
		prev := wxQRPollInterval
		wxQRPollInterval = 10 * time.Millisecond
		t.Cleanup(func() { wxQRPollInterval = prev })

		// Pass an existing token to ensure re-scan still sends empty local_token_list.
		wx, err := newWeixin(map[string]string{
			"api_base":  api.srv.URL,
			"bot_token": "stale-token",
		}, nil)
		if err != nil {
			t.Fatalf("newWeixin: %v", err)
		}

		host := newWxFakeHost()
		done := make(chan error, 1)
		go func() { done <- wx.BindQR(t.Context(), host) }()

		select {
		case p := <-host.progressCh:
			if !bytes.HasPrefix(p.QR, []byte("\x89PNG\r\n\x1a\n")) || p.URL != "https://liteapp.weixin.qq.com/q/qr-tok-1" || p.NeedsCode {
				t.Fatalf("initial BindProgress = %+v (qr len %d)", p, len(p.QR))
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for QR BindProgress")
		}

		select {
		case p := <-host.progressCh:
			if !p.NeedsCode {
				t.Fatalf("second BindProgress = %+v, want NeedsCode=true", p)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for NeedsCode BindProgress")
		}

		if err := wx.SubmitCode(t.Context(), "4242"); err != nil {
			t.Fatalf("SubmitCode: %v", err)
		}

		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("BindQR: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for BindQR completion")
		}

		api.mu.Lock()
		localPresent, localTokens := api.qrLocalPresent, api.qrLocalTokens
		api.mu.Unlock()
		if !localPresent || len(localTokens) != 0 {
			t.Fatalf("local_token_list = %v (present=%v), want empty array", localTokens, localPresent)
		}

		host.mu.Lock()
		defer host.mu.Unlock()
		if len(host.events) < 2 || host.events[len(host.events)-2] != "saveState" || host.events[len(host.events)-1] != "bound" {
			t.Fatalf("callback order = %v, want saveState before bound", host.events)
		}
		var st weixinWindowState
		if err := json.Unmarshal(host.savedState, &st); err != nil {
			t.Fatalf("unmarshal saved state: %v", err)
		}
		if st.Owner != "wx-user-1" {
			t.Fatalf("saved owner = %q, want wx-user-1", st.Owner)
		}
		if host.boundSecrets["bot_token"] != "wx-bot-tok" || host.boundSecrets["baseurl"] != api.srv.URL {
			t.Fatalf("bound secrets = %+v", host.boundSecrets)
		}
		wantBinding := plugin.Binding{Chat: "wx-user-1", User: "wx-user-1", Name: "微信"}
		if host.boundBinding != wantBinding {
			t.Fatalf("bound binding = %+v, want %+v", host.boundBinding, wantBinding)
		}
	})

	t.Run("window_inbound_send_summary_reminder", func(t *testing.T) {
		var clockMu sync.Mutex
		now := time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)

		wx, err := newWeixin(map[string]string{
			"api_base":  api.srv.URL,
			"bot_token": "wx-bot-tok",
			"baseurl":   api.srv.URL,
		}, json.RawMessage(`{"owner":"wx-user-1"}`))
		if err != nil {
			t.Fatalf("newWeixin: %v", err)
		}
		wx.win.now = func() time.Time {
			clockMu.Lock()
			defer clockMu.Unlock()
			return now
		}
		advance := func(d time.Duration) {
			clockMu.Lock()
			now = now.Add(d)
			clockMu.Unlock()
		}

		host := newWxFakeHost()
		ctx, cancel := context.WithCancel(t.Context())
		errCh := make(chan error, 1)
		go func() { errCh <- wx.Receive(ctx, host) }()

		select {
		case <-host.readyCh:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for READY")
		}

		// 1. Inbound message opens window and passes ref_msg.svr_id as quoted.
		api.updatesCh <- wxGetUpdatesResp{
			Ret:           0,
			GetUpdatesBuf: "buf-1",
			Msgs: []wxMessage{{
				FromUserID:   "wx-user-1",
				MessageType:  wxMsgTypeUser,
				ContextToken: "ctx-1",
				ItemList: []wxMessageItem{{
					Type:     wxItemTypeText,
					TextItem: &wxTextItem{Text: "继续"},
					RefMsg:   &wxRefMsg{SvrID: "9876543210987654321"},
				}},
			}},
		}
		select {
		case tc := <-host.textCh:
			if tc.from.User != "wx-user-1" || tc.quoted != "9876543210987654321" || tc.text != "继续" {
				t.Fatalf("unexpected Host.Text call: %+v", tc)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for Host.Text")
		}

		// 2. Send attaches context_token and renders buttons as numbered options.
		ref, err := wx.Send(t.Context(), "wx-user-1", plugin.Notice{
			Kind:     plugin.KindInput,
			Title:    "修复登录 需要权限确认",
			Body:     "echo hi",
			Location: "mac · trizano",
			URL:      "https://hub.example.com/s/n1/s1",
			Buttons:  []string{"仅允许本次", "拒绝"},
		}, 1)
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		if ref.Chat != "wx-user-1" || ref.Message == "" {
			t.Fatalf("unexpected ref: %+v", ref)
		}
		sent1 := <-api.sentCh
		if sent1.Auth != "Bearer wx-bot-tok" || sent1.Msg.ContextToken != "ctx-1" {
			t.Fatalf("unexpected auth/context_token: %+v", sent1)
		}
		wantText := strings.Join([]string{
			"修复登录 需要权限确认",
			"echo hi",
			"mac · trizano",
			"https://hub.example.com/s/n1/s1",
			"引用这条消息回复序号：1 仅允许本次　2 拒绝",
		}, "\n")
		if sent1.text() != wantText {
			t.Fatalf("sent text =\n%s\nwant:\n%s", sent1.text(), wantText)
		}

		// 3. Remaining time < 4h appends the renewal reminder line.
		advance(21 * time.Hour)
		if _, err := wx.Send(t.Context(), "wx-user-1", plugin.Notice{
			Kind:  plugin.KindCompleted,
			Title: "任务1 已完成",
		}, 2); err != nil {
			t.Fatalf("Send near expiry: %v", err)
		}
		sent2 := <-api.sentCh
		if !strings.Contains(sent2.text(), "回复任意消息续期通知窗口（还剩 3 小时 / 8 条）") {
			t.Fatalf("expected reminder line, got:\n%s", sent2.text())
		}

		// 4. Server returns -2 -> ErrWindowClosed + missed recorded; subsequent Send skips HTTP.
		api.mu.Lock()
		api.sendRet = -2
		attemptsBefore := api.sendAttempts
		api.mu.Unlock()
		if _, err := wx.Send(t.Context(), "wx-user-1", plugin.Notice{Title: "任务2 已完成"}, 3); !errors.Is(err, plugin.ErrWindowClosed) {
			t.Fatalf("Send on ret=-2: got %v, want ErrWindowClosed", err)
		}
		if _, err := wx.Send(t.Context(), "wx-user-1", plugin.Notice{Title: "任务3 失败了"}, 4); !errors.Is(err, plugin.ErrWindowClosed) {
			t.Fatalf("Send while closed: got %v, want ErrWindowClosed", err)
		}
		api.mu.Lock()
		attemptsAfter := api.sendAttempts
		api.mu.Unlock()
		if attemptsAfter != attemptsBefore+1 {
			t.Fatalf("sendAttempts delta = %d, want 1 (closed Send must not hit server)", attemptsAfter-attemptsBefore)
		}
		host.mu.Lock()
		gotWin := host.lastWindow
		host.mu.Unlock()
		if gotWin.Missed != 2 || gotWin.Sent != gotWin.Limit {
			t.Fatalf("reported window = %+v, want Missed=2 and Sent=Limit", gotWin)
		}

		// 5. Next inbound message reopens window and sends missed summary first.
		api.mu.Lock()
		api.sendRet = 0
		api.mu.Unlock()
		api.updatesCh <- wxGetUpdatesResp{
			Ret:           0,
			GetUpdatesBuf: "buf-2",
			Msgs: []wxMessage{{
				FromUserID:   "wx-user-1",
				MessageType:  wxMsgTypeUser,
				ContextToken: "ctx-2",
				ItemList: []wxMessageItem{{
					Type:     wxItemTypeText,
					TextItem: &wxTextItem{Text: "在吗"},
				}},
			}},
		}
		select {
		case sum := <-api.sentCh:
			if sum.Msg.ContextToken != "ctx-2" {
				t.Fatalf("summary context_token = %q, want ctx-2", sum.Msg.ContextToken)
			}
			wantSum := "窗口关闭期间有 2 条通知，最近的：\n任务2 已完成\n任务3 失败了"
			if sum.text() != wantSum {
				t.Fatalf("summary =\n%s\nwant:\n%s", sum.text(), wantSum)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for missed summary")
		}
		<-host.textCh

		// Verify ref.Message parsed numeric message_id losslessly.
		if _, err := strconv.ParseInt(ref.Message, 10, 64); err != nil {
			t.Fatalf("ref.Message = %q, want numeric id", ref.Message)
		}

		cancel()
		if err := <-errCh; err != nil {
			t.Fatalf("Receive on cancel returned %v, want nil", err)
		}
	})

	t.Run("getupdates_minus_14", func(t *testing.T) {
		expAPI := newFakeILink(t)
		wx, err := newWeixin(map[string]string{
			"api_base":  expAPI.srv.URL,
			"bot_token": "wx-bot-tok",
			"baseurl":   expAPI.srv.URL,
		}, json.RawMessage(`{"owner":"wx-user-1"}`))
		if err != nil {
			t.Fatalf("newWeixin: %v", err)
		}

		expAPI.updatesCh <- wxGetUpdatesResp{ErrCode: -14, ErrMsg: "session timeout"}
		err = wx.Receive(t.Context(), newWxFakeHost())
		if err == nil || !strings.Contains(err.Error(), "重新扫码") {
			t.Fatalf("Receive on -14 returned %v, want re-scan error", err)
		}
	})
}
