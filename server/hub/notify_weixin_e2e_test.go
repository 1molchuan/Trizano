package hub_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/hub"
)

func TestNotifyWeixinE2E(t *testing.T) {
	type webhookPayload struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	webhookCh := make(chan webhookPayload, 8)
	webhookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p webhookPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		webhookCh <- p
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(webhookSrv.Close)

	type wxSent struct {
		Text         string
		ContextToken string
		MessageID    int64
	}
	done := make(chan struct{})
	confirmCh := make(chan struct{})
	updatesCh := make(chan map[string]any, 8)
	sentCh := make(chan wxSent, 16)
	var pollCount atomic.Int64
	var nextMsgID atomic.Int64
	nextMsgID.Store(5000)
	var failMinus2 atomic.Bool

	var ilinkSrv *httptest.Server
	ilinkSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/ilink/bot/get_bot_qrcode":
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"qrcode":             "qr-e2e-1",
				"qrcode_img_content": "https://liteapp.weixin.qq.com/q/qr-e2e-1",
			})
		case "/ilink/bot/get_qrcode_status":
			select {
			case <-confirmCh:
				_ = json.NewEncoder(w).Encode(map[string]any{
					"status":        "confirmed",
					"bot_token":     "wx-e2e-token",
					"baseurl":       ilinkSrv.URL,
					"ilink_bot_id":  "e2e-bot@im.bot",
					"ilink_user_id": "wx-owner",
				})
			case <-done:
				return
			case <-r.Context().Done():
				return
			}
		case "/ilink/bot/msg/notifystart":
			_, _ = io.Copy(io.Discard, r.Body)
			_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0})
		case "/ilink/bot/getupdates":
			_, _ = io.Copy(io.Discard, r.Body)
			if pollCount.Add(1) == 1 {
				_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0, "msgs": []any{}})
				return
			}
			select {
			case resp := <-updatesCh:
				_ = json.NewEncoder(w).Encode(resp)
			case <-done:
				return
			case <-r.Context().Done():
				return
			}
		case "/ilink/bot/sendmessage":
			var body struct {
				Msg struct {
					ContextToken string `json:"context_token"`
					ItemList     []struct {
						TextItem *struct {
							Text string `json:"text"`
						} `json:"text_item"`
					} `json:"item_list"`
				} `json:"msg"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if failMinus2.Load() {
				_ = json.NewEncoder(w).Encode(map[string]any{"ret": -2, "errmsg": "window closed"})
				return
			}
			id := nextMsgID.Add(1)
			var text string
			if len(body.Msg.ItemList) > 0 && body.Msg.ItemList[0].TextItem != nil {
				text = body.Msg.ItemList[0].TextItem.Text
			}
			sentCh <- wxSent{Text: text, ContextToken: body.Msg.ContextToken, MessageID: id}
			_ = json.NewEncoder(w).Encode(map[string]any{"ret": 0, "message_id": id})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(func() {
		close(done)
		ilinkSrv.Close()
	})

	th := startHub(t, tools(t), hub.Config{NotifyPluginDir: notifyPluginDir})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	waitFor(t, th.events, "local node hello", nodeHello("nodes/"+th.local))

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))

	// 1. Create fallback CUSTOM webhook (fallback-only, no direct event subscriptions).
	fbResp, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:   "e2e-fallback-webhook",
			Enabled: true,
			Plugin:  "webhook",
			Values: map[string]string{
				"preset":        "custom",
				"url":           webhookSrv.URL,
				"headers":       "Content-Type: application/json",
				"body_template": `{"kind":"{{kind}}","title":"{{title}}","body":"{{body}}"}`,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel webhook: %v", err)
	}

	// 2. Create WeChat channel with the webhook as fallback and start QR binding.
	wxResp, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:             "e2e-weixin",
			Enabled:           true,
			Events:            []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED},
			InputDelaySeconds: 0,
			AllowInbound:      true,
			Plugin:            "weixin",
			Values:            map[string]string{"api_base": ilinkSrv.URL},
			FallbackChannel:   fbResp.Channel.Name,
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel weixin: %v", err)
	}
	wxName := wxResp.Channel.Name

	if _, err := notifyClient.StartBinding(th.ctx, &hubv1.StartBindingRequest{Name: wxName}); err != nil {
		t.Fatalf("StartBinding: %v", err)
	}

	waitFor(t, th.events, "weixin QR code in status", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == wxName &&
				bytes.HasPrefix(ch.GetStatus().GetBindQrPng(), []byte("\x89PNG\r\n\x1a\n")) &&
				ch.GetStatus().GetBindQrUrl() == "https://liteapp.weixin.qq.com/q/qr-e2e-1" {
				return true
			}
		}
		return false
	})

	// Confirm the QR scan and wait for binding + READY receiver.
	close(confirmCh)
	waitFor(t, th.events, "weixin bound and ready", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == wxName &&
				ch.GetBinding().GetUserId() == "wx-owner" &&
				ch.GetStatus().GetState() == hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY {
				return true
			}
		}
		return false
	})

	// 3. Inject an inbound message to open the reply window.
	updatesCh <- map[string]any{
		"ret":             0,
		"get_updates_buf": "buf-1",
		"msgs": []map[string]any{{
			"from_user_id":  "wx-owner",
			"message_type":  1,
			"context_token": "ctx-1",
			"item_list": []map[string]any{{
				"type":      1,
				"text_item": map[string]any{"text": "hello"},
			}},
		}},
	}
	waitFor(t, th.events, "weixin window opened", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == wxName && ch.GetStatus().GetWindow().GetExpireTime() != nil {
				return true
			}
		}
		return false
	})

	// 4. Start a session; fakeclaude asks for tool approval; verify numbered options in sendmessage.
	createSession(t, th, th.local, "please run it")

	var promptID string
	waitFor(t, th.events, "pending prompt", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.GetPrompt().GetState() == nodev1.PromptState_PROMPT_STATE_PENDING {
				promptID = it.Id
				return true
			}
		}
		return false
	})

	var inputMsg wxSent
	deadline := time.After(15 * time.Second)
	for {
		select {
		case msg := <-sentCh:
			if strings.Contains(msg.Text, "需要权限确认") {
				inputMsg = msg
				goto gotInput
			}
		case <-deadline:
			t.Fatal("timed out waiting for WeChat INPUT sendmessage")
		}
	}
gotInput:
	if inputMsg.ContextToken != "ctx-1" ||
		!strings.Contains(inputMsg.Text, "引用这条消息回复序号：1 ") ||
		!strings.Contains(inputMsg.Text, "　2 ") {
		t.Fatalf("unexpected WeChat INPUT message: %+v", inputMsg)
	}

	// 5. Make sendmessage return -2 before answering so the subsequent COMPLETED notice falls back.
	failMinus2.Store(true)

	// Inject quoted reply "1" to approve the prompt.
	updatesCh <- map[string]any{
		"ret":             0,
		"get_updates_buf": "buf-2",
		"msgs": []map[string]any{{
			"from_user_id":  "wx-owner",
			"message_type":  1,
			"context_token": "ctx-2",
			"item_list": []map[string]any{{
				"type":      1,
				"text_item": map[string]any{"text": "1"},
				"ref_msg":   map[string]any{"svr_id": strconv.FormatInt(inputMsg.MessageID, 10)},
			}},
		}},
	}

	waitFor(t, th.events, "prompt answered by quoted 1", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.Id == promptID && it.GetPrompt().GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
				return true
			}
		}
		return false
	})

	// 6. Verify COMPLETED notice went to the fallback webhook.
	select {
	case p := <-webhookCh:
		if p.Kind != "completed" || !strings.Contains(p.Title, "已完成") {
			t.Fatalf("unexpected fallback webhook payload: %+v", p)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for fallback webhook COMPLETED notice")
	}

	// 7. Re-enable sendmessage and inject another inbound message; verify missed summary.
	failMinus2.Store(false)
	updatesCh <- map[string]any{
		"ret":             0,
		"get_updates_buf": "buf-3",
		"msgs": []map[string]any{{
			"from_user_id":  "wx-owner",
			"message_type":  1,
			"context_token": "ctx-3",
			"item_list": []map[string]any{{
				"type":      1,
				"text_item": map[string]any{"text": "回来啦"},
			}},
		}},
	}

	deadline = time.After(15 * time.Second)
	for {
		select {
		case msg := <-sentCh:
			if strings.Contains(msg.Text, "窗口关闭期间有 1 条通知") {
				if msg.ContextToken != "ctx-3" || !strings.Contains(msg.Text, "已完成") {
					t.Fatalf("unexpected summary message: %+v", msg)
				}
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for missed summary message")
		}
	}
}
