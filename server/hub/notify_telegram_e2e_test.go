package hub_test

import (
	"encoding/json"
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

func TestNotifyTelegramE2E(t *testing.T) {
	type button struct {
		Text         string `json:"text"`
		CallbackData string `json:"callback_data"`
	}
	type markup struct {
		InlineKeyboard [][]button `json:"inline_keyboard"`
	}
	type sentMsg struct {
		ChatID      string  `json:"chat_id"`
		Text        string  `json:"text"`
		ReplyMarkup *markup `json:"reply_markup"`
		MessageID   int64   `json:"-"`
	}
	type editedMsg struct {
		ChatID      string  `json:"chat_id"`
		MessageID   int64   `json:"message_id"`
		Text        string  `json:"text"`
		ReplyMarkup *markup `json:"reply_markup"`
	}

	const token = "123456:E2E-TOKEN"
	updates := make(chan map[string]any, 4)
	sent := make(chan sentMsg, 8)
	edited := make(chan editedMsg, 4)
	answered := make(chan string, 4)
	var nextMsgID atomic.Int64
	nextMsgID.Store(100)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, ok := strings.CutPrefix(r.URL.Path, "/bot"+token+"/")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":401,"description":"Unauthorized"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch method {
		case "getMe":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":     true,
				"result": map[string]any{"id": 1, "is_bot": true, "username": "trizano_bot"},
			})
		case "getUpdates":
			var batch []map[string]any
			select {
			case u := <-updates:
				batch = []map[string]any{u}
			case <-time.After(50 * time.Millisecond):
				batch = []map[string]any{}
			case <-r.Context().Done():
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": batch})
		case "sendMessage":
			var req sentMsg
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			req.MessageID = nextMsgID.Add(1)
			sent <- req
			chatID, _ := strconv.ParseInt(req.ChatID, 10, 64)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":     true,
				"result": map[string]any{"message_id": req.MessageID, "chat": map[string]any{"id": chatID}},
			})
		case "answerCallbackQuery":
			var req struct {
				CallbackQueryID string `json:"callback_query_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			answered <- req.CallbackQueryID
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		case "editMessageText":
			var req editedMsg
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			edited <- req
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": true})
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":404,"description":"Not Found"}`))
		}
	}))
	t.Cleanup(srv.Close)

	th := startHub(t, tools(t), hub.Config{NotifyPluginDir: notifyPluginDir})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	waitFor(t, th.events, "local node hello", nodeHello("nodes/"+th.local))

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))
	created, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:             "e2e-telegram",
			Plugin:            "telegram",
			Enabled:           true,
			Events:            []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT},
			InputDelaySeconds: 0,
			AllowInbound:      true,
			Values: map[string]string{
				"bot_token": token,
				"api_base":  srv.URL,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if created.Channel.Bot != "@trizano_bot" {
		t.Fatalf("bot = %q, want @trizano_bot", created.Channel.Bot)
	}

	bind, err := notifyClient.StartBinding(th.ctx, &hubv1.StartBindingRequest{Name: created.Channel.Name})
	if err != nil {
		t.Fatalf("StartBinding: %v", err)
	}
	updates <- map[string]any{
		"update_id": 1,
		"message": map[string]any{
			"message_id": 10,
			"from":       map[string]any{"id": 2002, "first_name": "Alice"},
			"chat":       map[string]any{"id": 1001},
			"text":       "/bind " + bind.Code,
		},
	}

	waitFor(t, th.events, "telegram channel bound", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == created.Channel.Name && ch.GetBinding().GetChatId() == "1001" && ch.GetBinding().GetUserId() == "2002" {
				return true
			}
		}
		return false
	})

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

	// Wait for the INPUT notice with inline_keyboard (skipping the /bind reply).
	var noticeMsg sentMsg
	deadline := time.After(15 * time.Second)
	for {
		select {
		case msg := <-sent:
			if msg.ReplyMarkup != nil && len(msg.ReplyMarkup.InlineKeyboard) > 0 {
				noticeMsg = msg
				goto gotNotice
			}
		case <-deadline:
			t.Fatal("timed out waiting for Telegram INPUT sendMessage with inline_keyboard")
		}
	}
gotNotice:
	if noticeMsg.ChatID != "1001" || !strings.Contains(noticeMsg.Text, "需要权限确认") {
		t.Fatalf("unexpected Telegram INPUT notice: %+v", noticeMsg)
	}
	row := noticeMsg.ReplyMarkup.InlineKeyboard[0]
	if len(row) < 2 || !strings.HasPrefix(row[0].CallbackData, "p:") {
		t.Fatalf("unexpected inline_keyboard: %+v", noticeMsg.ReplyMarkup.InlineKeyboard)
	}
	allowData := row[0].CallbackData

	// Simulate pressing the ALLOW button.
	updates <- map[string]any{
		"update_id": 2,
		"callback_query": map[string]any{
			"id":   "cb-allow",
			"from": map[string]any{"id": 2002, "first_name": "Alice"},
			"message": map[string]any{
				"message_id": noticeMsg.MessageID,
				"chat":       map[string]any{"id": 1001},
			},
			"data": allowData,
		},
	}

	select {
	case cbID := <-answered:
		if cbID != "cb-allow" {
			t.Fatalf("answerCallbackQuery id = %q, want cb-allow", cbID)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for answerCallbackQuery")
	}

	waitFor(t, th.events, "prompt answered on node", func(ev *hubv1.Event) bool {
		for _, it := range ev.GetNodeEvent().GetEvent().GetItems().GetUpsert() {
			if it.Id == promptID && it.GetPrompt().GetState() != nodev1.PromptState_PROMPT_STATE_PENDING {
				return true
			}
		}
		return false
	})

	select {
	case ed := <-edited:
		if ed.ChatID != "1001" || ed.MessageID != noticeMsg.MessageID {
			t.Fatalf("editMessageText target = (%q, %d), want (1001, %d)", ed.ChatID, ed.MessageID, noticeMsg.MessageID)
		}
		if !strings.Contains(ed.Text, "已处理") {
			t.Fatalf("editMessageText text missing 已处理: %q", ed.Text)
		}
		if ed.ReplyMarkup == nil || len(ed.ReplyMarkup.InlineKeyboard) != 0 {
			t.Fatalf("expected empty inline_keyboard on edit, got %+v", ed.ReplyMarkup)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("timed out waiting for editMessageText")
	}
}
