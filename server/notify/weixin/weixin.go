package weixin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"rsc.io/qr"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

const (
	defaultWeixinAPIBase = "https://ilinkai.weixin.qq.com"
	wxChannelVersion     = "2.4.10"
	wxBotAgent           = "Trizano"
	wxAppID              = "bot"
	wxClientVersion      = "132106" // 2<<16 | 4<<8 | 10
	wxBotType            = "3"

	wxCallTimeout     = 15 * time.Second
	wxConfigTimeout   = 10 * time.Second
	wxLongPollTimeout = 35 * time.Second
	wxMinBackoff      = time.Second
	wxMaxBackoff      = 30 * time.Second
	wxMaxQRRefreshes  = 3

	wxWindowDuration = 24 * time.Hour
	wxWindowRemindAt = 20 * time.Hour
	wxWindowLimit    = 10
	wxRemindSentAt   = 8
	wxMaxMissed      = 20
	wxSummaryLines   = 10

	wxMsgTypeUser = 1
	wxMsgTypeBot  = 2
	wxMsgStateEnd = 2

	wxItemTypeText  = 1
	wxItemTypeVoice = 3
)

var (
	_ plugin.Channel  = (*weixin)(nil)
	_ plugin.Receiver = (*weixin)(nil)
	_ plugin.QRBinder = (*weixin)(nil)

	wxQRPollInterval = time.Second
)

type wxBaseInfo struct {
	ChannelVersion string `json:"channel_version"`
	BotAgent       string `json:"bot_agent"`
}

var weixinBaseInfo = wxBaseInfo{
	ChannelVersion: wxChannelVersion,
	BotAgent:       wxBotAgent,
}

// weixinID decodes a JSON string or integer (uint64 on the wire) losslessly.
type weixinID string

func (id *weixinID) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*id = ""
		return nil
	}
	if data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*id = weixinID(s)
		return nil
	}
	*id = weixinID(data)
	return nil
}

// --- QR code login helpers ---

type weixinQRCode struct {
	QRCode           string `json:"qrcode"`
	QRCodeImgContent string `json:"qrcode_img_content"`
}

type weixinQRStatus struct {
	Status       string `json:"status"`
	BotToken     string `json:"bot_token"`
	ILinkBotID   string `json:"ilink_bot_id"`
	BaseURL      string `json:"baseurl"`
	ILinkUserID  string `json:"ilink_user_id"`
	RedirectHost string `json:"redirect_host"`
}

func weixinAPIBase(apiBase string) string {
	if base := strings.TrimRight(strings.TrimSpace(apiBase), "/"); base != "" {
		return base
	}
	return defaultWeixinAPIBase
}

func weixinQRPNG(content string) ([]byte, error) {
	code, err := qr.Encode(content, qr.M)
	if err != nil {
		return nil, err
	}
	return code.PNG(), nil
}

func weixinFetchQRCode(ctx context.Context, client *http.Client, apiBase string) (weixinQRCode, error) {
	payload := struct {
		LocalTokenList []string   `json:"local_token_list"`
		BaseInfo       wxBaseInfo `json:"base_info"`
	}{
		LocalTokenList: []string{},
		BaseInfo:       weixinBaseInfo,
	}
	var out weixinQRCode
	if err := wxPostJSON(ctx, client, weixinAPIBase(apiBase), "/ilink/bot/get_bot_qrcode?bot_type="+wxBotType, "", payload, &out, wxCallTimeout); err != nil {
		return weixinQRCode{}, err
	}
	if out.QRCode == "" || out.QRCodeImgContent == "" {
		return weixinQRCode{}, errors.New("微信二维码接口返回缺少 qrcode")
	}
	return out, nil
}

func weixinPollQRStatus(ctx context.Context, client *http.Client, apiBase, qrcode, verifyCode string) (weixinQRStatus, error) {
	q := url.Values{"qrcode": {qrcode}}
	if verifyCode != "" {
		q.Set("verify_code", verifyCode)
	}
	endpoint := weixinAPIBase(apiBase) + "/ilink/bot/get_qrcode_status?" + q.Encode()

	reqCtx, cancel := context.WithTimeout(ctx, wxLongPollTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return weixinQRStatus{}, err
	}
	setWeixinHeaders(req, "")

	resp, err := client.Do(req)
	if err != nil {
		if reqCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return weixinQRStatus{Status: "wait"}, nil
		}
		return weixinQRStatus{}, err
	}
	raw, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		if reqCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return weixinQRStatus{Status: "wait"}, nil
		}
		return weixinQRStatus{}, readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return weixinQRStatus{}, fmt.Errorf("weixin get_qrcode_status HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var st weixinQRStatus
	if err := json.Unmarshal(raw, &st); err != nil {
		return weixinQRStatus{}, fmt.Errorf("weixin get_qrcode_status: %w", err)
	}
	return st, nil
}

// --- Window state ---

type weixinWindowState struct {
	Owner         string    `json:"owner,omitempty"`
	ContextToken  string    `json:"context_token,omitempty"`
	LastInbound   time.Time `json:"last_inbound,omitempty"`
	Sent          int       `json:"sent,omitempty"`
	Closed        bool      `json:"closed,omitempty"`
	Reminded      bool      `json:"reminded,omitempty"`
	Missed        []string  `json:"missed,omitempty"`
	GetUpdatesBuf string    `json:"get_updates_buf,omitempty"`
}

// weixinWindow holds the per-channel iLink reply window and persisted state.
type weixinWindow struct {
	mu  sync.Mutex
	s   weixinWindowState
	now func() time.Time
}

func newWeixinWindow(raw json.RawMessage) *weixinWindow {
	w := &weixinWindow{now: time.Now}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &w.s)
	}
	return w
}

func (w *weixinWindow) marshal() (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return json.Marshal(w.s)
}

func (w *weixinWindow) owner() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.s.Owner
}

func (w *weixinWindow) setOwner(userID string) (json.RawMessage, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.s.Owner != "" && w.s.Owner != userID {
		w.s = weixinWindowState{}
	}
	w.s.Owner = userID
	return json.Marshal(w.s)
}

func (w *weixinWindow) isOpenLocked(now time.Time) bool {
	return w.s.ContextToken != "" &&
		!w.s.LastInbound.IsZero() &&
		now.Before(w.s.LastInbound.Add(wxWindowDuration)) &&
		w.s.Sent < wxWindowLimit &&
		!w.s.Closed
}

func (w *weixinWindow) recordMissedLocked(title string) {
	if title == "" {
		return
	}
	if len(w.s.Missed) >= wxMaxMissed {
		copy(w.s.Missed, w.s.Missed[1:])
		w.s.Missed[len(w.s.Missed)-1] = title
	} else {
		w.s.Missed = append(w.s.Missed, title)
	}
}

func (w *weixinWindow) snapshot() plugin.Window {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := plugin.Window{
		Sent:   w.s.Sent,
		Limit:  wxWindowLimit,
		Missed: len(w.s.Missed),
	}
	if !w.s.LastInbound.IsZero() {
		if w.s.Closed {
			out.Expire = w.s.LastInbound
			out.Sent = wxWindowLimit
		} else {
			out.Expire = w.s.LastInbound.Add(wxWindowDuration)
		}
	}
	return out
}

func (w *weixinWindow) prepareSend(title string) (token, reminder string, open, changed bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if !w.isOpenLocked(now) {
		if title != "" {
			w.recordMissedLocked(title)
			changed = true
		}
		return "", "", false, changed
	}
	token = w.s.ContextToken
	remaining := w.s.LastInbound.Add(wxWindowDuration).Sub(now)
	if remaining < wxWindowDuration-wxWindowRemindAt || w.s.Sent >= wxRemindSentAt {
		reminder = formatWeixinReminder(remaining, wxWindowLimit-(w.s.Sent+1))
	}
	return token, reminder, true, false
}

func (w *weixinWindow) recordSent(token string, reminded bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.s.ContextToken != token {
		return false
	}
	w.s.Sent++
	if reminded {
		w.s.Reminded = true
	}
	return true
}

func (w *weixinWindow) markClosed(token, title string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	changed := false
	if w.s.ContextToken == token && !w.s.Closed {
		w.s.Closed = true
		changed = true
	}
	if title != "" {
		w.recordMissedLocked(title)
		changed = true
	}
	return changed
}

func (w *weixinWindow) onInbound(contextToken string) (token string, missed []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if contextToken != "" {
		w.s.ContextToken = contextToken
	}
	w.s.LastInbound = w.now()
	w.s.Sent = 0
	w.s.Closed = false
	w.s.Reminded = false
	missed = w.s.Missed
	w.s.Missed = nil
	return w.s.ContextToken, missed
}

func (w *weixinWindow) checkReminder() (owner, token, reminder string, ok bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if !w.isOpenLocked(now) || w.s.Reminded || now.Before(w.s.LastInbound.Add(wxWindowRemindAt)) {
		return "", "", "", false
	}
	remaining := w.s.LastInbound.Add(wxWindowDuration).Sub(now)
	return w.s.Owner, w.s.ContextToken, formatWeixinReminder(remaining, wxWindowLimit-(w.s.Sent+1)), true
}

func (w *weixinWindow) contextToken() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.s.ContextToken
}

func (w *weixinWindow) getUpdatesBuf() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.s.GetUpdatesBuf
}

func (w *weixinWindow) setUpdatesBuf(buf string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.s.GetUpdatesBuf == buf {
		return false
	}
	w.s.GetUpdatesBuf = buf
	return true
}

// --- Channel, Receiver, and QRBinder implementation ---

type weixin struct {
	apiBase string
	token   string
	base    string
	win     *weixinWindow
	client  *http.Client

	hostMu sync.Mutex
	host   plugin.Host

	qrMu     sync.Mutex
	qrCodeCh chan string
	qrNeeds  bool
}

// Open constructs a WeChat ClawBot (iLink) channel from plugin configuration
// values and persisted state.
func Open(values map[string]string, state json.RawMessage) (plugin.Channel, error) {
	return newWeixin(values, state)
}

func newWeixin(values map[string]string, state json.RawMessage) (*weixin, error) {
	apiBase := weixinAPIBase(values["api_base"])
	base := strings.TrimRight(strings.TrimSpace(values["baseurl"]), "/")
	if base == "" {
		base = apiBase
	}
	return &weixin{
		apiBase: apiBase,
		token:   strings.TrimSpace(values["bot_token"]),
		base:    base,
		win:     newWeixinWindow(state),
		client:  &http.Client{},
	}, nil
}

func (w *weixin) setHost(h plugin.Host) {
	w.hostMu.Lock()
	w.host = h
	w.hostMu.Unlock()
}

func (w *weixin) getHost() plugin.Host {
	w.hostMu.Lock()
	defer w.hostMu.Unlock()
	return w.host
}

func (w *weixin) persist(ctx context.Context, reportWindow bool) {
	h := w.getHost()
	if h == nil {
		return
	}
	raw, err := w.win.marshal()
	if err != nil {
		slog.Warn("marshal weixin state", "err", err)
	} else if err := h.SaveState(ctx, raw); err != nil && ctx.Err() == nil {
		slog.Warn("save weixin state", "err", err)
	}
	if reportWindow {
		h.Window(w.win.snapshot())
	}
}

func (w *weixin) Check(context.Context) (string, error) { return "", nil }

func (w *weixin) Send(ctx context.Context, to string, n plugin.Notice, _ int64) (plugin.Ref, error) {
	if to == "" {
		return plugin.Ref{}, errors.New("微信渠道尚未绑定")
	}
	token, reminder, open, changed := w.win.prepareSend(n.Title)
	if !open {
		if changed {
			w.persist(ctx, true)
		}
		return plugin.Ref{}, plugin.ErrWindowClosed
	}
	text := formatWeixinNotice(n, reminder)
	msgID, err := w.postMessage(ctx, to, token, text)
	if err != nil {
		if errors.Is(err, plugin.ErrWindowClosed) && w.win.markClosed(token, n.Title) {
			w.persist(ctx, true)
		}
		return plugin.Ref{}, err
	}
	if w.win.recordSent(token, reminder != "") {
		w.persist(ctx, true)
	}
	return plugin.Ref{Chat: to, Message: msgID}, nil
}

func (w *weixin) setQRNeeds(ch chan string, needs bool) {
	w.qrMu.Lock()
	if w.qrCodeCh == ch {
		w.qrNeeds = needs
	}
	w.qrMu.Unlock()
}

func (w *weixin) BindQR(ctx context.Context, h plugin.Host) error {
	w.setHost(h)
	codeCh := make(chan string, 1)
	w.qrMu.Lock()
	w.qrCodeCh = codeCh
	w.qrNeeds = false
	w.qrMu.Unlock()
	defer func() {
		w.qrMu.Lock()
		if w.qrCodeCh == codeCh {
			w.qrCodeCh = nil
			w.qrNeeds = false
		}
		w.qrMu.Unlock()
	}()

	qrCode, err := weixinFetchQRCode(ctx, w.client, w.apiBase)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	png, err := weixinQRPNG(qrCode.QRCodeImgContent)
	if err != nil {
		return err
	}
	qrcode := qrCode.QRCode
	qrURL := qrCode.QRCodeImgContent
	h.BindProgress(plugin.BindProgress{QR: png, URL: qrURL})

	pollBase := w.apiBase
	verifyCode := ""
	refreshes := 0

	for {
		st, err := weixinPollQRStatus(ctx, w.client, pollBase, qrcode, verifyCode)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		switch st.Status {
		case "wait":
			if wxSleep(ctx, wxQRPollInterval) != nil {
				return nil
			}
		case "scaned":
			if verifyCode != "" {
				verifyCode = ""
				w.setQRNeeds(codeCh, false)
				h.BindProgress(plugin.BindProgress{QR: png, URL: qrURL})
			}
			if wxSleep(ctx, wxQRPollInterval) != nil {
				return nil
			}
		case "need_verifycode":
			w.setQRNeeds(codeCh, true)
			h.BindProgress(plugin.BindProgress{QR: png, URL: qrURL, NeedsCode: true})
			select {
			case code := <-codeCh:
				verifyCode = code
				w.setQRNeeds(codeCh, false)
				h.BindProgress(plugin.BindProgress{QR: png, URL: qrURL})
			case <-ctx.Done():
				return nil
			}
		case "verify_code_blocked", "expired":
			verifyCode = ""
			w.setQRNeeds(codeCh, false)
			refreshes++
			if refreshes > wxMaxQRRefreshes {
				if st.Status == "verify_code_blocked" {
					return errors.New("验证码多次输入错误，请重新扫码绑定")
				}
				return errors.New("二维码多次失效，请重新扫码绑定")
			}
			next, err := weixinFetchQRCode(ctx, w.client, w.apiBase)
			if err != nil {
				if ctx.Err() != nil {
					return nil
				}
				return err
			}
			nextPNG, err := weixinQRPNG(next.QRCodeImgContent)
			if err != nil {
				return err
			}
			qrcode = next.QRCode
			qrURL = next.QRCodeImgContent
			png = nextPNG
			pollBase = w.apiBase
			h.BindProgress(plugin.BindProgress{QR: png, URL: qrURL})
		case "scaned_but_redirect":
			if st.RedirectHost != "" {
				pollBase = "https://" + st.RedirectHost
			}
		case "binded_redirect":
			return nil
		case "confirmed":
			if st.BotToken == "" || st.ILinkUserID == "" {
				return errors.New("微信登录确认响应缺少凭据")
			}
			baseURL := strings.TrimRight(strings.TrimSpace(st.BaseURL), "/")
			if baseURL == "" {
				baseURL = w.apiBase
			}
			raw, err := w.win.setOwner(st.ILinkUserID)
			if err != nil {
				return err
			}
			if err := h.SaveState(ctx, raw); err != nil {
				return err
			}
			return h.Bound(ctx, map[string]string{
				"bot_token": st.BotToken,
				"baseurl":   baseURL,
			}, plugin.Binding{
				Chat: st.ILinkUserID,
				User: st.ILinkUserID,
				Name: "微信",
			})
		}
	}
}

func (w *weixin) SubmitCode(_ context.Context, code string) error {
	code = strings.TrimSpace(code)
	if code == "" {
		return errors.New("请输入验证码")
	}
	w.qrMu.Lock()
	ch, needs := w.qrCodeCh, w.qrNeeds
	w.qrMu.Unlock()
	if ch == nil || !needs {
		return errors.New("当前不需要输入验证码")
	}
	select {
	case ch <- code:
		return nil
	default:
		return errors.New("验证码已提交，请等待确认")
	}
}

func (w *weixin) Receive(ctx context.Context, h plugin.Host) error {
	w.setHost(h)
	h.Window(w.win.snapshot())

	startReq := struct {
		BaseInfo wxBaseInfo `json:"base_info"`
	}{BaseInfo: weixinBaseInfo}
	if err := wxPostJSON(ctx, w.client, w.base, "/ilink/bot/msg/notifystart", w.token, startReq, nil, wxConfigTimeout); err != nil && ctx.Err() == nil {
		slog.Warn("weixin notifystart", "err", err)
	}

	backoff := wxMinBackoff
	ready := false
	for {
		buf := w.win.getUpdatesBuf()
		resp, err := w.getUpdates(ctx, buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			ready = false
			h.State(plugin.Connecting, err)
			if wxSleep(ctx, backoff) != nil {
				return nil
			}
			backoff = min(backoff*2, wxMaxBackoff)
			continue
		}
		if code := wxErrCode(resp.Ret, resp.ErrCode); code == -14 {
			return errors.New("微信登录已失效，请重新扫码")
		} else if code != 0 {
			ready = false
			h.State(plugin.Connecting, wxAPIError("getupdates", code, resp.ErrMsg))
			if wxSleep(ctx, backoff) != nil {
				return nil
			}
			backoff = min(backoff*2, wxMaxBackoff)
			continue
		}

		if !ready {
			ready = true
			backoff = wxMinBackoff
			h.State(plugin.Ready, nil)
		}
		if resp.GetUpdatesBuf != "" && w.win.setUpdatesBuf(resp.GetUpdatesBuf) {
			w.persist(ctx, false)
		}
		for _, msg := range resp.Msgs {
			if ctx.Err() != nil {
				return nil
			}
			w.handleMessage(ctx, h, msg)
		}
		if ctx.Err() != nil {
			return nil
		}
		if owner, token, reminder, ok := w.win.checkReminder(); ok && owner != "" {
			if _, err := w.postMessage(ctx, owner, token, reminder); err != nil {
				if errors.Is(err, plugin.ErrWindowClosed) {
					if w.win.markClosed(token, "") {
						w.persist(ctx, true)
					}
				} else if ctx.Err() == nil {
					slog.Warn("weixin window reminder", "err", err)
				}
			} else if w.win.recordSent(token, true) {
				w.persist(ctx, true)
			}
		}
	}
}

func (w *weixin) handleMessage(ctx context.Context, h plugin.Host, msg wxMessage) {
	if msg.MessageType == wxMsgTypeBot {
		return
	}
	owner := w.win.owner()
	if owner == "" || msg.FromUserID != owner {
		return
	}
	token, missed := w.win.onInbound(msg.ContextToken)
	w.persist(ctx, true)
	if len(missed) > 0 && token != "" {
		summary := formatWeixinSummary(missed)
		if _, err := w.postMessage(ctx, owner, token, summary); err != nil {
			if errors.Is(err, plugin.ErrWindowClosed) {
				if w.win.markClosed(token, "") {
					w.persist(ctx, true)
				}
			} else if ctx.Err() == nil {
				slog.Warn("weixin missed summary", "err", err)
			}
		} else if w.win.recordSent(token, false) {
			w.persist(ctx, true)
		}
	}

	text, quoted := extractWeixinContent(msg.ItemList)
	if text == "" {
		return
	}
	from := plugin.From{Chat: msg.FromUserID, User: msg.FromUserID, Name: "微信"}
	if reply := h.Text(ctx, from, quoted, text); reply != "" {
		tok := w.win.contextToken()
		if tok == "" {
			return
		}
		if _, err := w.postMessage(ctx, owner, tok, reply); err != nil {
			if errors.Is(err, plugin.ErrWindowClosed) {
				if w.win.markClosed(tok, "") {
					w.persist(ctx, true)
				}
			} else if ctx.Err() == nil {
				slog.Warn("weixin reply", "err", err)
			}
		} else if w.win.recordSent(tok, false) {
			w.persist(ctx, true)
		}
	}
}

func (w *weixin) getUpdates(ctx context.Context, buf string) (wxGetUpdatesResp, error) {
	reqBody := struct {
		GetUpdatesBuf string     `json:"get_updates_buf"`
		BaseInfo      wxBaseInfo `json:"base_info"`
	}{
		GetUpdatesBuf: buf,
		BaseInfo:      weixinBaseInfo,
	}
	reqCtx, cancel := context.WithTimeout(ctx, wxLongPollTimeout)
	defer cancel()

	var resp wxGetUpdatesResp
	err := wxPostJSON(reqCtx, w.client, w.base, "/ilink/bot/getupdates", w.token, reqBody, &resp, 0)
	if err != nil {
		if reqCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return wxGetUpdatesResp{GetUpdatesBuf: buf}, nil
		}
		return wxGetUpdatesResp{}, err
	}
	return resp, nil
}

func (w *weixin) postMessage(ctx context.Context, to, contextToken, text string) (string, error) {
	reqBody := struct {
		Msg struct {
			FromUserID   string          `json:"from_user_id"`
			ToUserID     string          `json:"to_user_id"`
			ClientID     string          `json:"client_id"`
			MessageType  int             `json:"message_type"`
			MessageState int             `json:"message_state"`
			ContextToken string          `json:"context_token,omitempty"`
			ItemList     []wxMessageItem `json:"item_list"`
		} `json:"msg"`
		BaseInfo wxBaseInfo `json:"base_info"`
	}{
		BaseInfo: weixinBaseInfo,
	}
	reqBody.Msg.ToUserID = to
	reqBody.Msg.ClientID = wxClientID()
	reqBody.Msg.MessageType = wxMsgTypeBot
	reqBody.Msg.MessageState = wxMsgStateEnd
	reqBody.Msg.ContextToken = contextToken
	reqBody.Msg.ItemList = []wxMessageItem{{
		Type:     wxItemTypeText,
		TextItem: &wxTextItem{Text: text},
	}}

	var resp wxSendMessageResp
	if err := wxPostJSON(ctx, w.client, w.base, "/ilink/bot/sendmessage", w.token, reqBody, &resp, wxCallTimeout); err != nil {
		return "", err
	}
	if code := wxErrCode(resp.Ret, resp.ErrCode); code == -2 {
		return "", plugin.ErrWindowClosed
	} else if code == -14 {
		return "", errors.New("微信登录已失效，请重新扫码")
	} else if code != 0 {
		return "", wxAPIError("sendmessage", code, resp.ErrMsg)
	}
	return string(resp.MessageID), nil
}

// --- Protocol types & helpers ---

type wxGetUpdatesResp struct {
	Ret           int         `json:"ret"`
	ErrCode       int         `json:"errcode"`
	ErrMsg        string      `json:"errmsg"`
	Msgs          []wxMessage `json:"msgs"`
	GetUpdatesBuf string      `json:"get_updates_buf"`
}

type wxSendMessageResp struct {
	Ret       int      `json:"ret"`
	ErrCode   int      `json:"errcode"`
	ErrMsg    string   `json:"errmsg"`
	MessageID weixinID `json:"message_id"`
}

type wxMessage struct {
	MessageID    weixinID        `json:"message_id"`
	FromUserID   string          `json:"from_user_id"`
	ToUserID     string          `json:"to_user_id"`
	MessageType  int             `json:"message_type"`
	ItemList     []wxMessageItem `json:"item_list"`
	ContextToken string          `json:"context_token"`
}

type wxMessageItem struct {
	Type      int          `json:"type"`
	MsgID     weixinID     `json:"msg_id,omitempty"`
	RefMsg    *wxRefMsg    `json:"ref_msg,omitempty"`
	TextItem  *wxTextItem  `json:"text_item,omitempty"`
	VoiceItem *wxVoiceItem `json:"voice_item,omitempty"`
}

type wxRefMsg struct {
	MessageItem *wxMessageItem `json:"message_item,omitempty"`
	Title       string         `json:"title,omitempty"`
	SvrID       weixinID       `json:"svr_id,omitempty"`
}

type wxTextItem struct {
	Text string `json:"text"`
}

type wxVoiceItem struct {
	Text string `json:"text"`
}

func extractWeixinContent(items []wxMessageItem) (text, quoted string) {
	for _, it := range items {
		if quoted == "" && it.RefMsg != nil {
			if s := strings.TrimSpace(string(it.RefMsg.SvrID)); s != "" {
				quoted = s
			} else if it.RefMsg.MessageItem != nil {
				quoted = strings.TrimSpace(string(it.RefMsg.MessageItem.MsgID))
			}
		}
		if text == "" {
			switch it.Type {
			case wxItemTypeText:
				if it.TextItem != nil {
					text = it.TextItem.Text
				}
			case wxItemTypeVoice:
				if it.VoiceItem != nil {
					text = it.VoiceItem.Text
				}
			}
		}
	}
	return text, quoted
}

func formatWeixinNotice(n plugin.Notice, reminder string) string {
	var lines []string
	for _, s := range []string{n.Title, n.Body, n.Location, n.URL} {
		if s != "" {
			lines = append(lines, s)
		}
	}
	if len(n.Buttons) > 0 {
		opts := make([]string, len(n.Buttons))
		for i, label := range n.Buttons {
			opts[i] = fmt.Sprintf("%d %s", i+1, label)
		}
		lines = append(lines, "引用这条消息回复序号："+strings.Join(opts, "　"))
	}
	if reminder != "" {
		lines = append(lines, reminder)
	}
	return strings.Join(lines, "\n")
}

func formatWeixinReminder(remaining time.Duration, left int) string {
	hours := max(1, int(math.Ceil(remaining.Hours())))
	return fmt.Sprintf("回复任意消息续期通知窗口（还剩 %d 小时 / %d 条）", hours, max(0, left))
}

func formatWeixinSummary(missed []string) string {
	recent := missed
	if len(recent) > wxSummaryLines {
		recent = recent[len(recent)-wxSummaryLines:]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "窗口关闭期间有 %d 条通知，最近的：", len(missed))
	for _, title := range recent {
		b.WriteByte('\n')
		b.WriteString(title)
	}
	return b.String()
}

func wxPostJSON(ctx context.Context, client *http.Client, base, path, token string, payload, out any, timeout time.Duration) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	reqCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	setWeixinHeaders(req, token)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	raw, readErr := io.ReadAll(resp.Body)
	resp.Body.Close()
	if readErr != nil {
		return readErr
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("weixin %s HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("weixin %s: %w", path, err)
		}
	}
	return nil
}

func setWeixinHeaders(req *http.Request, token string) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("AuthorizationType", "ilink_bot_token")
	req.Header.Set("X-WECHAT-UIN", randomWechatUIN())
	req.Header.Set("iLink-App-Id", wxAppID)
	req.Header.Set("iLink-App-ClientVersion", wxClientVersion)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
}

func randomWechatUIN() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	dec := strconv.FormatUint(uint64(binary.BigEndian.Uint32(b[:])), 10)
	return base64.StdEncoding.EncodeToString([]byte(dec))
}

func wxClientID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return "trizano-" + hex.EncodeToString(b[:])
}

func wxErrCode(ret, errcode int) int {
	if ret != 0 {
		return ret
	}
	return errcode
}

func wxAPIError(method string, code int, msg string) error {
	if msg != "" {
		return fmt.Errorf("weixin %s ret=%d: %s", method, code, msg)
	}
	return fmt.Errorf("weixin %s ret=%d", method, code)
}

func wxSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
