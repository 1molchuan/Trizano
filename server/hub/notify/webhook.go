package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"text/template"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

const webhookResponseLimit = 64 << 10

type webhook struct {
	preset     hubv1.WebhookPreset
	targetURL  string
	signSecret string
	headers    map[string]string
	tmpl       *template.Template
	client     *http.Client
}

type webhookTemplateData struct {
	Kind     string
	Title    string
	Body     string
	Location string
	URL      string
}

var webhookFuncs = template.FuncMap{
	"json": func(s string) (string, error) {
		b, err := json.Marshal(s)
		return string(b), err
	},
}

func newWebhook(ch *hubv1.NotifyChannel) (*webhook, error) {
	cfg := ch.GetWebhook()
	u, err := url.Parse(strings.TrimSpace(cfg.Url))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, "Webhook 地址无效，需要 http:// 或 https://")
	}
	w := &webhook{
		preset:     cfg.Preset,
		targetURL:  u.String(),
		signSecret: cfg.SignSecret,
		headers:    maps.Clone(cfg.Headers),
		client:     &http.Client{Timeout: 30 * time.Second},
	}
	switch cfg.Preset {
	case hubv1.WebhookPreset_WEBHOOK_PRESET_CUSTOM:
		tmpl, err := template.New("body").Funcs(webhookFuncs).Parse(cfg.BodyTemplate)
		if err != nil {
			return nil, connect.Errorf(connect.CodeInvalidArgument, "正文模板语法错误：%v", err)
		}
		w.tmpl = tmpl
	case hubv1.WebhookPreset_WEBHOOK_PRESET_SERVERCHAN,
		hubv1.WebhookPreset_WEBHOOK_PRESET_LARK_BOT,
		hubv1.WebhookPreset_WEBHOOK_PRESET_WECOM_BOT,
		hubv1.WebhookPreset_WEBHOOK_PRESET_DINGTALK,
		hubv1.WebhookPreset_WEBHOOK_PRESET_NTFY:
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "请选择 Webhook 预设")
	}
	return w, nil
}

func (w *webhook) Check(context.Context) (string, error) { return "", nil }

func (w *webhook) Send(ctx context.Context, n Notice, _ int64) (Ref, error) {
	req, err := w.buildRequest(ctx, n)
	if err != nil {
		return Ref{}, err
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return Ref{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, webhookResponseLimit))
	if err != nil {
		return Ref{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return Ref{}, errors.New(msg)
		}
		return Ref{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	switch w.preset {
	case hubv1.WebhookPreset_WEBHOOK_PRESET_LARK_BOT,
		hubv1.WebhookPreset_WEBHOOK_PRESET_WECOM_BOT,
		hubv1.WebhookPreset_WEBHOOK_PRESET_DINGTALK:
		var res struct {
			Code    int `json:"code"`
			ErrCode int `json:"errcode"`
		}
		if json.Unmarshal(body, &res) == nil && (res.Code != 0 || res.ErrCode != 0) {
			return Ref{}, errors.New(strings.TrimSpace(string(body)))
		}
	}
	return Ref{}, nil
}

func (w *webhook) buildRequest(ctx context.Context, n Notice) (*http.Request, error) {
	switch w.preset {
	case hubv1.WebhookPreset_WEBHOOK_PRESET_SERVERCHAN:
		form := url.Values{
			"title": {n.Title},
			"desp":  {markdownDesp(n)},
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.targetURL, strings.NewReader(form.Encode()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		return req, nil

	case hubv1.WebhookPreset_WEBHOOK_PRESET_LARK_BOT:
		payload := map[string]any{
			"msg_type": "text",
			"content":  map[string]string{"text": plainText(n)},
		}
		if w.signSecret != "" {
			ts := strconv.FormatInt(time.Now().Unix(), 10)
			mac := hmac.New(sha256.New, []byte(ts+"\n"+w.signSecret))
			payload["timestamp"] = ts
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		return jsonPost(ctx, w.targetURL, payload)

	case hubv1.WebhookPreset_WEBHOOK_PRESET_WECOM_BOT:
		payload := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": plainText(n)},
		}
		return jsonPost(ctx, w.targetURL, payload)

	case hubv1.WebhookPreset_WEBHOOK_PRESET_DINGTALK:
		target := w.targetURL
		if w.signSecret != "" {
			u, err := url.Parse(target)
			if err != nil {
				return nil, err
			}
			ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
			mac := hmac.New(sha256.New, []byte(w.signSecret))
			mac.Write([]byte(ts + "\n" + w.signSecret))
			q := u.Query()
			q.Set("timestamp", ts)
			q.Set("sign", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			u.RawQuery = q.Encode()
			target = u.String()
		}
		payload := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": plainText(n)},
		}
		return jsonPost(ctx, target, payload)

	case hubv1.WebhookPreset_WEBHOOK_PRESET_NTFY:
		var parts []string
		if n.Body != "" {
			parts = append(parts, n.Body)
		}
		if n.Location != "" {
			parts = append(parts, n.Location)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.targetURL, strings.NewReader(strings.Join(parts, "\n")))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		req.Header.Set("Title", singleLine(n.Title))
		if n.URL != "" {
			req.Header.Set("Click", singleLine(n.URL))
		}
		return req, nil

	case hubv1.WebhookPreset_WEBHOOK_PRESET_CUSTOM:
		var buf bytes.Buffer
		err := w.tmpl.Execute(&buf, webhookTemplateData{
			Kind:     noticeKindString(n.Kind),
			Title:    n.Title,
			Body:     n.Body,
			Location: n.Location,
			URL:      n.URL,
		})
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.targetURL, &buf)
		if err != nil {
			return nil, err
		}
		for k, v := range w.headers {
			req.Header.Set(k, v)
		}
		return req, nil
	}
	return nil, fmt.Errorf("unsupported webhook preset %v", w.preset)
}

func jsonPost(ctx context.Context, target string, payload any) (*http.Request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func plainText(n Notice) string {
	var parts []string
	for _, s := range []string{n.Title, n.Body, n.Location, n.URL} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func markdownDesp(n Notice) string {
	var parts []string
	if n.Body != "" {
		parts = append(parts, n.Body)
	}
	if n.Location != "" {
		parts = append(parts, n.Location)
	}
	if n.URL != "" {
		parts = append(parts, fmt.Sprintf("[查看会话](%s)", n.URL))
	}
	return strings.Join(parts, "\n\n")
}

func singleLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
}

func noticeKindString(k hubv1.NoticeKind) string {
	switch k {
	case hubv1.NoticeKind_NOTICE_KIND_INPUT:
		return "input"
	case hubv1.NoticeKind_NOTICE_KIND_COMPLETED:
		return "completed"
	case hubv1.NoticeKind_NOTICE_KIND_FAILED:
		return "failed"
	default:
		return ""
	}
}
