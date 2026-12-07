// Package webhook is the official generic Webhook notification plugin.
package webhook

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
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/1molchuan/trizano/server/internal/version"
	"github.com/1molchuan/trizano/server/notify/plugin"
)

const (
	webhookResponseLimit = 64 << 10

	presetServerChan = "serverchan"
	presetLarkBot    = "lark_bot"
	presetWecomBot   = "wecom_bot"
	presetDingTalk   = "dingtalk"
	presetNtfy       = "ntfy"
	presetCustom     = "custom"
)

// Info describes the Webhook plugin for the hub's channel form.
func Info() plugin.Info {
	return plugin.Info{
		Name:    "webhook",
		Title:   "Webhook",
		Version: version.Version,
		Fields: []plugin.Field{
			{
				Key:      "preset",
				Label:    "预设",
				Type:     plugin.FieldSelect,
				Default:  presetServerChan,
				Required: true,
				Options: []plugin.Option{
					{Value: presetServerChan, Label: "Server酱"},
					{Value: presetLarkBot, Label: "飞书群机器人"},
					{Value: presetWecomBot, Label: "企业微信群机器人"},
					{Value: presetDingTalk, Label: "钉钉群机器人"},
					{Value: presetNtfy, Label: "ntfy"},
					{Value: presetCustom, Label: "自定义"},
				},
			},
			{
				Key:         "url",
				Label:       "Webhook 地址",
				Type:        plugin.FieldSecret,
				Required:    true,
				Placeholder: "https://...",
			},
			{
				Key:          "sign_secret",
				Label:        "签名密钥",
				Type:         plugin.FieldSecret,
				Placeholder:  "留空则不签名",
				ShowIfKey:    "preset",
				ShowIfValues: []string{presetLarkBot, presetDingTalk},
			},
			{
				Key:          "headers",
				Label:        "请求头",
				Type:         plugin.FieldText,
				Placeholder:  "Content-Type: application/json",
				Help:         "每行一条，格式为 Name: Value",
				ShowIfKey:    "preset",
				ShowIfValues: []string{presetCustom},
			},
			{
				Key:          "body_template",
				Label:        "正文模板",
				Type:         plugin.FieldText,
				Placeholder:  `{"kind":"{{kind}}","title":"{{title}}","body":"{{body}}","location":"{{location}}","url":"{{url}}"}`,
				Help:         "可用占位符：{{kind}} {{title}} {{body}} {{location}} {{url}}（自动转义为 JSON 字符串内容，不含外层引号）",
				ShowIfKey:    "preset",
				ShowIfValues: []string{presetCustom},
			},
		},
	}
}

var _ plugin.Channel = (*webhook)(nil)

type webhook struct {
	preset       string
	targetURL    string
	signSecret   string
	headers      map[string]string
	bodyTemplate string
	client       *http.Client
}

// Open constructs a Webhook channel from its configured values.
func Open(values map[string]string, _ json.RawMessage) (plugin.Channel, error) {
	u, err := url.Parse(strings.TrimSpace(values["url"]))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("Webhook 地址无效，需要 http:// 或 https://")
	}
	w := &webhook{
		preset:       values["preset"],
		targetURL:    u.String(),
		signSecret:   values["sign_secret"],
		bodyTemplate: values["body_template"],
		client:       &http.Client{Timeout: 30 * time.Second},
	}
	switch w.preset {
	case presetCustom:
		headers, err := parseHeaders(values["headers"])
		if err != nil {
			return nil, err
		}
		w.headers = headers
	case presetServerChan, presetLarkBot, presetWecomBot, presetDingTalk, presetNtfy:
	default:
		return nil, errors.New("请选择 Webhook 预设")
	}
	return w, nil
}

func parseHeaders(raw string) (map[string]string, error) {
	out := make(map[string]string)
	for line := range strings.SplitSeq(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("无效的请求头行：%q（格式应为 Name: Value）", line)
		}
		out[k] = strings.TrimSpace(v)
	}
	return out, nil
}

func (w *webhook) Check(context.Context) (string, error) { return "", nil }

func (w *webhook) Send(ctx context.Context, _ string, n plugin.Notice, _ int64) (plugin.Ref, error) {
	req, err := w.buildRequest(ctx, n)
	if err != nil {
		return plugin.Ref{}, err
	}
	resp, err := w.client.Do(req)
	if err != nil {
		return plugin.Ref{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, webhookResponseLimit))
	if err != nil {
		return plugin.Ref{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return plugin.Ref{}, errors.New(msg)
		}
		return plugin.Ref{}, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	switch w.preset {
	case presetLarkBot, presetWecomBot, presetDingTalk:
		var res struct {
			Code    int `json:"code"`
			ErrCode int `json:"errcode"`
		}
		if json.Unmarshal(body, &res) == nil && (res.Code != 0 || res.ErrCode != 0) {
			return plugin.Ref{}, errors.New(strings.TrimSpace(string(body)))
		}
	}
	return plugin.Ref{}, nil
}

func (w *webhook) buildRequest(ctx context.Context, n plugin.Notice) (*http.Request, error) {
	switch w.preset {
	case presetServerChan:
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

	case presetLarkBot:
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

	case presetWecomBot:
		payload := map[string]any{
			"msgtype": "text",
			"text":    map[string]string{"content": plainText(n)},
		}
		return jsonPost(ctx, w.targetURL, payload)

	case presetDingTalk:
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

	case presetNtfy:
		// Title and link go as query parameters: ntfy takes UTF-8 there,
		// while headers would need RFC 2047 for Chinese.
		u, err := url.Parse(w.targetURL)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("title", n.Title)
		if n.URL != "" {
			q.Set("click", n.URL)
		}
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(strings.TrimSpace(n.Body+"\n"+n.Location)))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		return req, nil

	case presetCustom:
		body := strings.NewReplacer(
			"{{kind}}", jsonStringContent(n.Kind),
			"{{title}}", jsonStringContent(n.Title),
			"{{body}}", jsonStringContent(n.Body),
			"{{location}}", jsonStringContent(n.Location),
			"{{url}}", jsonStringContent(n.URL),
		).Replace(w.bodyTemplate)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.targetURL, strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		for k, v := range w.headers {
			req.Header.Set(k, v)
		}
		return req, nil
	}
	return nil, fmt.Errorf("不支持的 Webhook 预设 %q", w.preset)
}

// jsonStringContent returns s escaped for embedding inside a JSON string
// literal, without the surrounding quotes.
func jsonStringContent(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	raw := b.String()
	return raw[1 : len(raw)-2]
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

func plainText(n plugin.Notice) string {
	var parts []string
	for _, s := range []string{n.Title, n.Body, n.Location, n.URL} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

func markdownDesp(n plugin.Notice) string {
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
