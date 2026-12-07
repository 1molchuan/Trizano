package lark

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

const (
	defaultLarkAPIBase      = "https://open.feishu.cn"
	larkTokenRefreshMargin  = 5 * time.Minute
	larkDefaultPingInterval = 120 * time.Second
	larkMinBackoff          = time.Second
	larkMaxBackoff          = 30 * time.Second
)

var larkCardToastPayload = []byte(`{"toast":{"type":"info","content":"已提交"}}`)

var (
	_ plugin.Channel  = (*lark)(nil)
	_ plugin.Editor   = (*lark)(nil)
	_ plugin.Receiver = (*lark)(nil)
)

// larkAuthError marks a credential rejection that retrying cannot fix.
type larkAuthError struct{ err error }

func (e *larkAuthError) Error() string { return e.err.Error() }
func (e *larkAuthError) Unwrap() error { return e.err }

func isLarkAuthCode(code int) bool {
	switch code {
	case 10002, 10003, 10012, 10014, 20001, 20002, 20003, 1000040343:
		return true
	}
	return false
}

// lark implements plugin.Channel, plugin.Editor, and plugin.Receiver for a
// Feishu / Lark self-built app over the official REST API and WebSocket long
// connection.
type lark struct {
	appID     string
	appSecret string
	apiBase   string
	client    *http.Client

	tokenMu  sync.Mutex
	tok      string
	tokUntil time.Time
}

// Open constructs a Feishu / Lark channel from plugin configuration values.
func Open(values map[string]string, _ json.RawMessage) (plugin.Channel, error) {
	return newLark(values)
}

func newLark(values map[string]string) (*lark, error) {
	appID := strings.TrimSpace(values["app_id"])
	appSecret := strings.TrimSpace(values["app_secret"])
	if appID == "" || appSecret == "" {
		return nil, errors.New("缺少飞书 App ID 或 App Secret")
	}
	base := strings.TrimRight(strings.TrimSpace(values["api_base"]), "/")
	if base == "" {
		base = defaultLarkAPIBase
	}
	return &lark{
		appID:     appID,
		appSecret: appSecret,
		apiBase:   base,
		client:    &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (l *lark) Check(ctx context.Context) (string, error) {
	_, err := l.fetchToken(ctx)
	return "", err
}

func (l *lark) Send(ctx context.Context, to string, n plugin.Notice, route int64) (plugin.Ref, error) {
	if to == "" {
		return plugin.Ref{}, errors.New("飞书渠道尚未绑定")
	}
	card, err := marshalLarkCard(n, route)
	if err != nil {
		return plugin.Ref{}, err
	}
	msgID, err := l.sendMessage(ctx, to, "interactive", string(card))
	if err != nil {
		return plugin.Ref{}, err
	}
	return plugin.Ref{Chat: to, Message: msgID}, nil
}

func (l *lark) Edit(ctx context.Context, ref plugin.Ref, n plugin.Notice) error {
	tok, err := l.token(ctx)
	if err != nil {
		return err
	}
	card, err := marshalLarkCard(n, 0)
	if err != nil {
		return err
	}
	path := "/open-apis/im/v1/messages/" + url.PathEscape(ref.Message)
	return l.doAPI(ctx, http.MethodPatch, path, tok, map[string]string{"content": string(card)}, nil)
}

func (l *lark) sendMessage(ctx context.Context, chatID, msgType, content string) (string, error) {
	tok, err := l.token(ctx)
	if err != nil {
		return "", err
	}
	var data struct {
		MessageID string `json:"message_id"`
	}
	body := map[string]string{
		"receive_id": chatID,
		"msg_type":   msgType,
		"content":    content,
	}
	err = l.doAPI(ctx, http.MethodPost, "/open-apis/im/v1/messages?receive_id_type=chat_id", tok, body, &data)
	return data.MessageID, err
}

func (l *lark) reply(ctx context.Context, messageID, text string) error {
	tok, err := l.token(ctx)
	if err != nil {
		return err
	}
	content, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	path := "/open-apis/im/v1/messages/" + url.PathEscape(messageID) + "/reply"
	return l.doAPI(ctx, http.MethodPost, path, tok, map[string]string{
		"msg_type": "text",
		"content":  string(content),
	}, nil)
}

func (l *lark) sendText(ctx context.Context, chatID, text string) error {
	content, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return err
	}
	_, err = l.sendMessage(ctx, chatID, "text", string(content))
	return err
}

func (l *lark) token(ctx context.Context) (string, error) {
	l.tokenMu.Lock()
	if l.tok != "" && time.Now().Before(l.tokUntil) {
		tok := l.tok
		l.tokenMu.Unlock()
		return tok, nil
	}
	l.tokenMu.Unlock()
	return l.fetchToken(ctx)
}

func (l *lark) fetchToken(ctx context.Context) (string, error) {
	var resp struct {
		Code              int    `json:"code"`
		Msg               string `json:"msg"`
		TenantAccessToken string `json:"tenant_access_token"`
		Expire            int64  `json:"expire"`
	}
	body := map[string]string{"app_id": l.appID, "app_secret": l.appSecret}
	if err := l.doJSON(ctx, http.MethodPost, "/open-apis/auth/v3/tenant_access_token/internal", "", body, &resp); err != nil {
		return "", err
	}
	if resp.Code != 0 {
		return "", larkCodeErr(resp.Code, resp.Msg)
	}
	if resp.TenantAccessToken == "" {
		return "", errors.New("飞书未返回 tenant_access_token")
	}
	ttl := max(time.Duration(resp.Expire)*time.Second-larkTokenRefreshMargin, 0)
	l.tokenMu.Lock()
	l.tok = resp.TenantAccessToken
	l.tokUntil = time.Now().Add(ttl)
	l.tokenMu.Unlock()
	return resp.TenantAccessToken, nil
}

type larkClientConfig struct {
	ReconnectCount    int `json:"ReconnectCount"`
	ReconnectInterval int `json:"ReconnectInterval"`
	ReconnectNonce    int `json:"ReconnectNonce"`
	PingInterval      int `json:"PingInterval"`
}

type larkEndpoint struct {
	URL          string            `json:"URL"`
	ClientConfig *larkClientConfig `json:"ClientConfig"`
}

func (l *lark) fetchEndpoint(ctx context.Context) (larkEndpoint, error) {
	var ep larkEndpoint
	body := map[string]string{"AppID": l.appID, "AppSecret": l.appSecret}
	if err := l.doAPI(ctx, http.MethodPost, "/callback/ws/endpoint", "", body, &ep); err != nil {
		return larkEndpoint{}, err
	}
	if ep.URL == "" {
		return larkEndpoint{}, errors.New("飞书未返回长连接地址")
	}
	return ep, nil
}

// doAPI calls a Feishu endpoint whose JSON body wraps its payload in
// {"code", "msg", "data"}.
func (l *lark) doAPI(ctx context.Context, method, path, bearer string, body, dataOut any) error {
	var env struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := l.doJSON(ctx, method, path, bearer, body, &env); err != nil {
		return err
	}
	if env.Code != 0 {
		return larkCodeErr(env.Code, env.Msg)
	}
	if dataOut != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, dataOut); err != nil {
			return fmt.Errorf("解析飞书响应失败: %w", err)
		}
	}
	return nil
}

func (l *lark) doJSON(ctx context.Context, method, path, bearer string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	for {
		req, err := http.NewRequestWithContext(ctx, method, l.apiBase+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		resp, err := l.client.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			wait := parseRetryAfter(resp.Header)
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if err := sleepCtx(ctx, wait); err != nil {
				return err
			}
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if readErr != nil {
			return readErr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			var apiErr struct {
				Code int    `json:"code"`
				Msg  string `json:"msg"`
			}
			if json.Unmarshal(raw, &apiErr) == nil && apiErr.Code != 0 {
				return larkCodeErr(apiErr.Code, apiErr.Msg)
			}
			err := fmt.Errorf("飞书接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
			if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
				return &larkAuthError{err: err}
			}
			return err
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("解析飞书响应失败: %w", err)
		}
		return nil
	}
}

func larkCodeErr(code int, msg string) error {
	err := fmt.Errorf("飞书返回错误 %d: %s", code, msg)
	if isLarkAuthCode(code) {
		return &larkAuthError{err: err}
	}
	return err
}

func parseRetryAfter(h http.Header) time.Duration {
	for _, key := range []string{"Retry-After", "X-Ogw-Ratelimit-Reset"} {
		if secs, err := strconv.Atoi(strings.TrimSpace(h.Get(key))); err == nil && secs > 0 {
			return time.Duration(secs) * time.Second
		}
	}
	return time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *lark) Receive(ctx context.Context, h plugin.Host) error {
	var wg sync.WaitGroup
	defer wg.Wait()

	var (
		cfg            larkClientConfig
		backoff        = larkMinBackoff
		firstReconnect bool
	)

	// waitReconnect fails only when ctx ends: the hub keeps reconnecting
	// however often it fails, ignoring the server's ReconnectCount.
	waitReconnect := func(err error) error {
		h.State(plugin.Connecting, err)
		var d time.Duration
		if cfg.ReconnectInterval > 0 {
			d = time.Duration(cfg.ReconnectInterval) * time.Second
			if firstReconnect && cfg.ReconnectNonce > 0 {
				d += time.Duration(rand.IntN(cfg.ReconnectNonce)) * time.Second
			}
		} else {
			d = backoff
			backoff = min(backoff*2, larkMaxBackoff)
		}
		firstReconnect = false
		return sleepCtx(ctx, d)
	}

	for {
		if ctx.Err() != nil {
			return nil
		}
		conn, serviceID, epCfg, err := l.connect(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var authErr *larkAuthError
			if errors.As(err, &authErr) {
				return err
			}
			if waitReconnect(err) != nil {
				return nil
			}
			continue
		}
		if epCfg != nil {
			cfg = *epCfg
		}

		conn.SetReadLimit(1 << 20)
		backoff = larkMinBackoff
		firstReconnect = true
		h.State(plugin.Ready, nil)

		err = l.serveConn(ctx, conn, serviceID, &cfg, h, &wg)
		if ctx.Err() != nil {
			_ = conn.Close(websocket.StatusNormalClosure, "")
			return nil
		}
		_ = conn.CloseNow()
		if waitReconnect(err) != nil {
			return nil
		}
	}
}

func (l *lark) connect(ctx context.Context) (*websocket.Conn, int32, *larkClientConfig, error) {
	if _, err := l.token(ctx); err != nil {
		return nil, 0, nil, err
	}
	ep, err := l.fetchEndpoint(ctx)
	if err != nil {
		return nil, 0, nil, err
	}
	dialCtx, dialCancel := context.WithTimeout(ctx, 20*time.Second)
	conn, _, err := websocket.Dial(dialCtx, ep.URL, nil)
	dialCancel()
	if err != nil {
		return nil, 0, nil, err
	}
	return conn, parseLarkServiceID(ep.URL), ep.ClientConfig, nil
}

func parseLarkServiceID(rawURL string) int32 {
	u, err := url.Parse(rawURL)
	if err != nil {
		return 0
	}
	v, _ := strconv.ParseInt(u.Query().Get("service_id"), 10, 32)
	return int32(v)
}

func larkPingInterval(seconds int) time.Duration {
	if seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	return larkDefaultPingInterval
}

type larkAck struct {
	Code int    `json:"code"`
	Data []byte `json:"data,omitempty"`
}

func (l *lark) serveConn(
	ctx context.Context,
	conn *websocket.Conn,
	serviceID int32,
	cfg *larkClientConfig,
	h plugin.Host,
	wg *sync.WaitGroup,
) error {
	connCtx, cancel := context.WithCancel(ctx)
	var writeMu sync.Mutex
	writeFrame := func(f larkFrame) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.Write(connCtx, websocket.MessageBinary, f.marshal())
	}

	pingCh := make(chan time.Duration, 1)
	var pingWg sync.WaitGroup
	pingWg.Add(1)
	go func() {
		defer pingWg.Done()
		ticker := time.NewTicker(larkPingInterval(cfg.PingInterval))
		defer ticker.Stop()
		for {
			select {
			case <-connCtx.Done():
				return
			case next := <-pingCh:
				ticker.Reset(next)
			case <-ticker.C:
				ping := larkFrame{
					Service: serviceID,
					Method:  larkMethodControl,
					Headers: []larkHeader{{Key: "type", Value: "ping"}},
				}
				if err := writeFrame(ping); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() {
		cancel()
		pingWg.Wait()
	}()

	var asm larkAssembler
	for {
		typ, data, err := conn.Read(connCtx)
		if err != nil {
			return err
		}
		if typ != websocket.MessageBinary {
			continue
		}
		frame, err := unmarshalLarkFrame(data)
		if err != nil {
			continue
		}

		switch frame.Method {
		case larkMethodControl:
			switch frame.header("type") {
			case "ping":
				pong := frame
				pong.Headers = frame.cloneHeaders()
				pong.setHeader("type", "pong")
				pong.Payload = nil
				if err := writeFrame(pong); err != nil {
					return err
				}
			case "pong":
				if len(frame.Payload) > 0 {
					var next larkClientConfig
					if json.Unmarshal(frame.Payload, &next) == nil {
						*cfg = next
						if next.PingInterval > 0 {
							select {
							case pingCh <- larkPingInterval(next.PingInterval):
							default:
							}
						}
					}
				}
			}

		case larkMethodData:
			start := time.Now()
			payload, ok := asm.push(&frame, start)
			if !ok {
				continue
			}
			ackData := l.dispatchEvent(ctx, payload, h, wg)
			ackBytes, _ := json.Marshal(larkAck{Code: http.StatusOK, Data: ackData})
			ack := frame
			ack.Headers = frame.cloneHeaders()
			ack.setHeader("biz_rt", strconv.FormatInt(time.Since(start).Milliseconds(), 10))
			ack.Payload = ackBytes
			if err := writeFrame(ack); err != nil {
				return err
			}
		}
	}
}

// dispatchEvent routes a reassembled Feishu event or card callback payload and
// returns optional response data to embed in the ACK frame.
func (l *lark) dispatchEvent(ctx context.Context, payload []byte, h plugin.Host, wg *sync.WaitGroup) []byte {
	var env struct {
		Header struct {
			EventType string `json:"event_type"`
		} `json:"header"`
		Event json.RawMessage `json:"event"`
	}
	if err := json.Unmarshal(payload, &env); err != nil {
		return nil
	}

	switch env.Header.EventType {
	case "im.message.receive_v1":
		var ev struct {
			Sender struct {
				SenderID struct {
					OpenID string `json:"open_id"`
				} `json:"sender_id"`
			} `json:"sender"`
			Message struct {
				MessageID   string `json:"message_id"`
				ParentID    string `json:"parent_id"`
				ChatID      string `json:"chat_id"`
				MessageType string `json:"message_type"`
				Content     string `json:"content"`
				Mentions    []struct {
					Key string `json:"key"`
				} `json:"mentions"`
			} `json:"message"`
		}
		if err := json.Unmarshal(env.Event, &ev); err != nil || ev.Message.MessageType != "text" {
			return nil
		}
		var body struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(ev.Message.Content), &body); err != nil {
			return nil
		}
		text := body.Text
		for _, m := range ev.Message.Mentions {
			if m.Key != "" {
				text = strings.ReplaceAll(text, m.Key, "")
			}
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return nil
		}
		from := plugin.From{Chat: ev.Message.ChatID, User: ev.Sender.SenderID.OpenID}
		msgID, parentID := ev.Message.MessageID, ev.Message.ParentID
		wg.Add(1)
		go func() {
			defer wg.Done()
			if reply := h.Text(ctx, from, parentID, text); reply != "" {
				if err := l.reply(ctx, msgID, reply); err != nil {
					slog.Warn("lark reply failed", "err", err)
				}
			}
		}()
		return nil

	case "card.action.trigger":
		var ev struct {
			Operator struct {
				OpenID string `json:"open_id"`
			} `json:"operator"`
			Action struct {
				Value struct {
					R int64 `json:"r"`
					I int   `json:"i"`
				} `json:"value"`
			} `json:"action"`
			Context struct {
				OpenMessageID string `json:"open_message_id"`
				OpenChatID    string `json:"open_chat_id"`
			} `json:"context"`
		}
		if err := json.Unmarshal(env.Event, &ev); err != nil {
			return larkCardToastPayload
		}
		from := plugin.From{Chat: ev.Context.OpenChatID, User: ev.Operator.OpenID}
		route, idx := ev.Action.Value.R, ev.Action.Value.I
		openMsgID := ev.Context.OpenMessageID
		wg.Add(1)
		go func() {
			defer wg.Done()
			reply := h.Press(ctx, from, route, idx)
			if reply == "" {
				return
			}
			var err error
			if openMsgID != "" {
				err = l.reply(ctx, openMsgID, reply)
			} else {
				err = l.sendText(ctx, from.Chat, reply)
			}
			if err != nil {
				slog.Warn("lark card reply failed", "err", err)
			}
		}()
		return larkCardToastPayload
	}
	return nil
}

func marshalLarkCard(n plugin.Notice, route int64) ([]byte, error) {
	template := "blue"
	switch n.Kind {
	case plugin.KindInput:
		template = "orange"
	case plugin.KindCompleted:
		template = "green"
	case plugin.KindFailed:
		template = "red"
	}

	plainText := func(s string) map[string]any {
		return map[string]any{"tag": "plain_text", "content": s}
	}
	div := func(s string) map[string]any {
		return map[string]any{"tag": "div", "text": plainText(s)}
	}
	note := func(s string) map[string]any {
		return map[string]any{"tag": "note", "elements": []any{plainText(s)}}
	}

	elements := make([]any, 0, 4)
	if n.Body != "" {
		elements = append(elements, div(n.Body))
	}
	if n.Location != "" {
		elements = append(elements, note(n.Location))
	}
	if n.URL != "" {
		elements = append(elements, div(n.URL))
	}
	if len(n.Buttons) > 0 {
		actions := make([]any, len(n.Buttons))
		for i, label := range n.Buttons {
			actions[i] = map[string]any{
				"tag":   "button",
				"text":  plainText(label),
				"type":  "default",
				"value": map[string]any{"r": route, "i": i},
			}
		}
		elements = append(elements, map[string]any{
			"tag":     "action",
			"actions": actions,
		})
	} else if n.Handled != "" {
		elements = append(elements, note(n.Handled))
	}

	return json.Marshal(map[string]any{
		// update_multi makes the card shared, which PATCH needs to edit it.
		"config": map[string]any{"wide_screen_mode": true, "update_multi": true},
		"header": map[string]any{
			"title":    plainText(n.Title),
			"template": template,
		},
		"elements": elements,
	})
}
