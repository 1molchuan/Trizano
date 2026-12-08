// Package telegram is the official Telegram Bot notification plugin.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

// Info describes the Telegram plugin for the hub's channel form.
func Info() plugin.Info {
	return plugin.Info{
		Name:    "telegram",
		Title:   "Telegram",
		Version: version.Version,
		Fields: []plugin.Field{
			{
				Key:         "bot_token",
				Label:       "Bot Token",
				Type:        plugin.FieldSecret,
				Required:    true,
				Placeholder: "123456:ABC-DEF...",
			},
			{
				Key:         "proxy_url",
				Label:       "代理地址",
				Type:        plugin.FieldString,
				Advanced:    true,
				Placeholder: "http://127.0.0.1:7890 或 socks5://...",
			},
			{
				Key:         "api_base",
				Label:       "API 地址",
				Type:        plugin.FieldString,
				Advanced:    true,
				Placeholder: defaultTelegramAPIBase,
			},
		},
		Caps: plugin.Caps{
			Receive: true,
			Edit:    true,
		},
	}
}

const (
	defaultTelegramAPIBase = "https://api.telegram.org"
	tgCallTimeout          = 30 * time.Second
	tgPollTimeout          = 30
	tgMinBackoff           = time.Second
	tgMaxBackoff           = 30 * time.Second
)

var (
	_ plugin.Channel  = (*telegram)(nil)
	_ plugin.Editor   = (*telegram)(nil)
	_ plugin.Receiver = (*telegram)(nil)
)

var tgHTMLReplacer = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

type telegram struct {
	token  string
	base   string
	client *http.Client
}

// Open constructs a Telegram channel from its configured values.
func Open(values map[string]string, _ json.RawMessage) (plugin.Channel, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	if proxyURL := strings.TrimSpace(values["proxy_url"]); proxyURL != "" {
		u, err := url.Parse(proxyURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return nil, errors.New("无效的代理地址")
		}
		tr.Proxy = http.ProxyURL(u)
	}
	base := strings.TrimRight(strings.TrimSpace(values["api_base"]), "/")
	if base == "" {
		base = defaultTelegramAPIBase
	}
	return &telegram{
		token:  values["bot_token"],
		base:   base,
		client: &http.Client{Transport: tr},
	}, nil
}

func (t *telegram) Check(ctx context.Context) (string, error) {
	var me struct {
		Username string `json:"username"`
	}
	if err := t.call(ctx, "getMe", nil, &me, tgCallTimeout); err != nil {
		return "", err
	}
	return "@" + me.Username, nil
}

func (t *telegram) Send(ctx context.Context, to string, n plugin.Notice, route int64) (plugin.Ref, error) {
	req := struct {
		ChatID             string                `json:"chat_id"`
		Text               string                `json:"text"`
		ParseMode          string                `json:"parse_mode"`
		LinkPreviewOptions *tgLinkPreviewOptions `json:"link_preview_options,omitempty"`
		ReplyMarkup        *tgReplyMarkup        `json:"reply_markup,omitempty"`
	}{
		ChatID:             to,
		Text:               formatNotice(n),
		ParseMode:          "HTML",
		LinkPreviewOptions: &tgLinkPreviewOptions{IsDisabled: true},
		ReplyMarkup:        buildKeyboard(route, n.Buttons),
	}
	var msg tgMessage
	if err := t.call(ctx, "sendMessage", req, &msg, tgCallTimeout); err != nil {
		return plugin.Ref{}, err
	}
	return plugin.Ref{
		Chat:    strconv.FormatInt(msg.Chat.ID, 10),
		Message: strconv.FormatInt(msg.MessageID, 10),
	}, nil
}

func (t *telegram) Edit(ctx context.Context, ref plugin.Ref, n plugin.Notice) error {
	req := struct {
		ChatID             string                `json:"chat_id"`
		MessageID          json.RawMessage       `json:"message_id"`
		Text               string                `json:"text"`
		ParseMode          string                `json:"parse_mode"`
		LinkPreviewOptions *tgLinkPreviewOptions `json:"link_preview_options,omitempty"`
		ReplyMarkup        *tgReplyMarkup        `json:"reply_markup"`
	}{
		ChatID:             ref.Chat,
		MessageID:          json.RawMessage(ref.Message),
		Text:               formatNotice(n),
		ParseMode:          "HTML",
		LinkPreviewOptions: &tgLinkPreviewOptions{IsDisabled: true},
		ReplyMarkup:        &tgReplyMarkup{InlineKeyboard: [][]tgButton{}},
	}
	return t.call(ctx, "editMessageText", req, nil, tgCallTimeout)
}

func (t *telegram) Receive(ctx context.Context, h plugin.Host) error {
	var offset int64
	backoff := tgMinBackoff
	ready := false

	for {
		// Probe with timeout=0 until ready so status flips to READY immediately
		// rather than waiting out the first 30s long poll.
		pollTimeout := tgPollTimeout
		if !ready {
			pollTimeout = 0
		}
		req := struct {
			Offset         int64    `json:"offset,omitempty"`
			Timeout        int      `json:"timeout"`
			AllowedUpdates []string `json:"allowed_updates"`
		}{
			Offset:         offset,
			Timeout:        pollTimeout,
			AllowedUpdates: []string{"message", "callback_query"},
		}

		var updates []tgUpdate
		err := t.call(ctx, "getUpdates", req, &updates, time.Duration(pollTimeout)*time.Second+tgCallTimeout)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var apiErr *tgAPIError
			if errors.As(err, &apiErr) && (apiErr.Code == http.StatusUnauthorized || apiErr.Code == http.StatusNotFound) {
				return err
			}
			ready = false
			h.State(plugin.Connecting, err)
			if tgSleep(ctx, backoff) != nil {
				return nil
			}
			backoff = min(backoff*2, tgMaxBackoff)
			continue
		}

		if !ready {
			ready = true
			backoff = tgMinBackoff
			h.State(plugin.Ready, nil)
		}
		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if ctx.Err() != nil {
				return nil
			}
			t.handleUpdate(ctx, h, u)
		}
	}
}

func (t *telegram) handleUpdate(ctx context.Context, h plugin.Host, u tgUpdate) {
	if m := u.Message; m != nil {
		if m.From == nil || m.Text == "" {
			return
		}
		from := plugin.From{
			Chat: strconv.FormatInt(m.Chat.ID, 10),
			User: strconv.FormatInt(m.From.ID, 10),
			Name: tgDisplayName(m.From),
		}
		var quoted string
		if m.ReplyToMessage != nil {
			quoted = strconv.FormatInt(m.ReplyToMessage.MessageID, 10)
		}
		if reply := h.Text(ctx, from, quoted, m.Text); reply != "" {
			t.reply(ctx, from.Chat, m.MessageID, reply)
		}
		return
	}

	if cq := u.CallbackQuery; cq != nil {
		ans := struct {
			CallbackQueryID string `json:"callback_query_id"`
		}{CallbackQueryID: cq.ID}
		if err := t.call(ctx, "answerCallbackQuery", ans, nil, tgCallTimeout); err != nil && ctx.Err() == nil {
			slog.Warn("telegram answerCallbackQuery", "err", err)
		}
		if cq.Message == nil {
			return
		}
		route, idx, ok := parseCallbackData(cq.Data)
		if !ok {
			return
		}
		from := plugin.From{
			Chat: strconv.FormatInt(cq.Message.Chat.ID, 10),
			User: strconv.FormatInt(cq.From.ID, 10),
			Name: tgDisplayName(&cq.From),
		}
		if reply := h.Press(ctx, from, route, idx); reply != "" {
			t.reply(ctx, from.Chat, cq.Message.MessageID, reply)
		}
	}
}

func (t *telegram) reply(ctx context.Context, chatID string, replyTo int64, text string) {
	req := struct {
		ChatID           string `json:"chat_id"`
		Text             string `json:"text"`
		ReplyToMessageID int64  `json:"reply_to_message_id"`
	}{
		ChatID:           chatID,
		Text:             text,
		ReplyToMessageID: replyTo,
	}
	if err := t.call(ctx, "sendMessage", req, nil, tgCallTimeout); err != nil && ctx.Err() == nil {
		slog.Warn("telegram reply", "chat", chatID, "err", err)
	}
}

func (t *telegram) call(ctx context.Context, method string, payload any, out any, timeout time.Duration) error {
	var body []byte
	if payload != nil {
		var err error
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	}

	endpoint := t.base + "/bot" + t.token + "/" + method
	for {
		reqCtx, cancel := context.WithTimeout(ctx, timeout)
		var r io.Reader
		if body != nil {
			r = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, endpoint, r)
		if err != nil {
			cancel()
			return tgScrubError(method, err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := t.client.Do(req)
		if err != nil {
			cancel()
			return tgScrubError(method, err)
		}
		raw, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		if readErr != nil {
			return fmt.Errorf("telegram %s: %w", method, readErr)
		}

		var env struct {
			OK          bool            `json:"ok"`
			Result      json.RawMessage `json:"result"`
			ErrorCode   int             `json:"error_code"`
			Description string          `json:"description"`
			Parameters  struct {
				RetryAfter int `json:"retry_after"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			if resp.StatusCode >= 400 {
				return &tgAPIError{Code: resp.StatusCode, Description: strings.TrimSpace(string(raw))}
			}
			return fmt.Errorf("telegram %s: %w", method, err)
		}
		if !env.OK {
			code := env.ErrorCode
			if code == 0 {
				code = resp.StatusCode
			}
			if code == http.StatusTooManyRequests && env.Parameters.RetryAfter > 0 {
				if err := tgSleep(ctx, time.Duration(env.Parameters.RetryAfter)*time.Second); err != nil {
					return err
				}
				continue
			}
			return &tgAPIError{Code: code, Description: env.Description}
		}
		if out != nil {
			if err := json.Unmarshal(env.Result, out); err != nil {
				return fmt.Errorf("telegram %s: %w", method, err)
			}
		}
		return nil
	}
}

type tgAPIError struct {
	Code        int
	Description string
}

func (e *tgAPIError) Error() string {
	if e.Description != "" {
		return fmt.Sprintf("telegram %d: %s", e.Code, e.Description)
	}
	return fmt.Sprintf("telegram HTTP %d", e.Code)
}

type tgLinkPreviewOptions struct {
	IsDisabled bool `json:"is_disabled"`
}

type tgButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data"`
}

type tgReplyMarkup struct {
	InlineKeyboard [][]tgButton `json:"inline_keyboard"`
}

type tgMessage struct {
	MessageID int64 `json:"message_id"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

type tgUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Username  string `json:"username"`
}

type tgInMessage struct {
	MessageID int64   `json:"message_id"`
	From      *tgUser `json:"from"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
	Text           string       `json:"text"`
	ReplyToMessage *tgInMessage `json:"reply_to_message"`
}

type tgCallbackQuery struct {
	ID      string       `json:"id"`
	From    tgUser       `json:"from"`
	Message *tgInMessage `json:"message"`
	Data    string       `json:"data"`
}

type tgUpdate struct {
	UpdateID      int64            `json:"update_id"`
	Message       *tgInMessage     `json:"message"`
	CallbackQuery *tgCallbackQuery `json:"callback_query"`
}

func formatNotice(n plugin.Notice) string {
	lines := []string{"<b>" + tgHTMLReplacer.Replace(n.Title) + "</b>"}
	if n.Body != "" {
		lines = append(lines, "<blockquote expandable>"+tgHTMLReplacer.Replace(n.Body)+"</blockquote>")
	}
	lines = append(lines, tgHTMLReplacer.Replace(n.Location))
	if n.URL != "" {
		lines = append(lines, tgHTMLReplacer.Replace(n.URL))
	}
	if n.Handled != "" {
		lines = append(lines, tgHTMLReplacer.Replace(n.Handled))
	}
	return strings.Join(lines, "\n")
}

func buildKeyboard(route int64, buttons []string) *tgReplyMarkup {
	if len(buttons) == 0 {
		return nil
	}
	var rows [][]tgButton
	for i, label := range buttons {
		if i%2 == 0 {
			rows = append(rows, nil)
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], tgButton{Text: label, CallbackData: fmt.Sprintf("p:%d:%d", route, i)})
	}
	return &tgReplyMarkup{InlineKeyboard: rows}
}

func parseCallbackData(data string) (route int64, idx int, ok bool) {
	_, err := fmt.Sscanf(data, "p:%d:%d", &route, &idx)
	return route, idx, err == nil
}

func tgDisplayName(u *tgUser) string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" && u.Username != "" {
		return "@" + u.Username
	}
	return name
}

// tgScrubError removes the request URL (which carries the bot token) from
// *url.Error while keeping the underlying error wrappable for errors.Is.
func tgScrubError(method string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("telegram %s: %w", method, ue.Err)
	}
	return fmt.Errorf("telegram %s: %w", method, err)
}

func tgSleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
