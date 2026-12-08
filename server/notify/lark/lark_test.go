package lark

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

type recordedLarkReq struct {
	method string
	path   string
	query  string
	auth   string
	body   []byte
}

type fakeLarkText struct {
	from   plugin.From
	quoted string
	text   string
}

type fakeLarkPress struct {
	from  plugin.From
	route int64
	idx   int
}

type fakeLarkHost struct {
	readyCh      chan struct{}
	readyOnce    sync.Once
	textCh       chan fakeLarkText
	pressCh      chan fakeLarkPress
	pressRelease chan struct{}
}

func (f *fakeLarkHost) State(state plugin.State, _ error) {
	if state == plugin.Ready {
		f.readyOnce.Do(func() { close(f.readyCh) })
	}
}

func (f *fakeLarkHost) Text(_ context.Context, from plugin.From, quoted, text string) string {
	f.textCh <- fakeLarkText{from: from, quoted: quoted, text: text}
	return "收到"
}

func (f *fakeLarkHost) Press(_ context.Context, from plugin.From, route int64, idx int) string {
	<-f.pressRelease
	f.pressCh <- fakeLarkPress{from: from, route: route, idx: idx}
	return "已通过"
}

func (f *fakeLarkHost) SaveState(context.Context, json.RawMessage) error               { return nil }
func (f *fakeLarkHost) Window(plugin.Window)                                           {}
func (f *fakeLarkHost) BindProgress(plugin.BindProgress)                               {}
func (f *fakeLarkHost) Bound(context.Context, map[string]string, plugin.Binding) error { return nil }

func TestLark(t *testing.T) {
	var (
		mu         sync.Mutex
		tokenReqs  int
		sendReqs   []recordedLarkReq
		editReqs   []recordedLarkReq
		replyCh    = make(chan recordedLarkReq, 4)
		wsReadyCh  = make(chan *websocket.Conn, 1)
		wsRecvCh   = make(chan larkFrame, 8)
		wsDoneCh   = make(chan struct{})
		wsStopCh   = make(chan struct{})
		wsStopOnce sync.Once
	)
	stopWS := func() { wsStopOnce.Do(func() { close(wsStopCh) }) }

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/auth/v3/tenant_access_token/internal":
			var req struct {
				AppID     string `json:"app_id"`
				AppSecret string `json:"app_secret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if req.AppID != "cli_test" || req.AppSecret != "sec_test" {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 10014, "msg": "app secret invalid"})
				return
			}
			mu.Lock()
			tokenReqs++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code":                0,
				"msg":                 "ok",
				"tenant_access_token": "tok-1",
				"expire":              7200,
			})

		case r.Method == http.MethodPost && r.URL.Path == "/callback/ws/endpoint":
			var req struct {
				AppID     string `json:"AppID"`
				AppSecret string `json:"AppSecret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			if req.AppID != "cli_test" || req.AppSecret != "sec_test" {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 1000040343, "msg": "auth failed"})
				return
			}
			wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws?service_id=7"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"msg":  "ok",
				"data": map[string]any{
					"URL": wsURL,
					"ClientConfig": map[string]any{
						"ReconnectCount":    -1,
						"ReconnectInterval": 1,
						"ReconnectNonce":    0,
						"PingInterval":      60,
					},
				},
			})

		case r.URL.Path == "/ws":
			conn, err := websocket.Accept(w, r, nil)
			if err != nil {
				return
			}
			defer func() {
				_ = conn.CloseNow()
				close(wsDoneCh)
			}()
			wsReadyCh <- conn
			go func() {
				<-wsStopCh
				_ = conn.Close(websocket.StatusNormalClosure, "")
			}()
			for {
				typ, data, err := conn.Read(r.Context())
				if err != nil {
					return
				}
				if typ != websocket.MessageBinary {
					continue
				}
				frame, err := unmarshalLarkFrame(data)
				if err != nil {
					continue
				}
				wsRecvCh <- frame
			}

		case r.Method == http.MethodPost && r.URL.Path == "/open-apis/im/v1/messages":
			var raw json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&raw)
			mu.Lock()
			sendReqs = append(sendReqs, recordedLarkReq{
				method: r.Method,
				path:   r.URL.Path,
				query:  r.URL.RawQuery,
				auth:   r.Header.Get("Authorization"),
				body:   raw,
			})
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"msg":  "success",
				"data": map[string]any{"message_id": "om_sent_1"},
			})

		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/open-apis/im/v1/messages/"):
			var raw json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&raw)
			mu.Lock()
			editReqs = append(editReqs, recordedLarkReq{
				method: r.Method,
				path:   r.URL.Path,
				auth:   r.Header.Get("Authorization"),
				body:   raw,
			})
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "success"})

		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/reply"):
			var raw json.RawMessage
			_ = json.NewDecoder(r.Body).Decode(&raw)
			replyCh <- recordedLarkReq{
				method: r.Method,
				path:   r.URL.Path,
				auth:   r.Header.Get("Authorization"),
				body:   raw,
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"msg":  "success",
				"data": map[string]any{"message_id": "om_reply_1"},
			})

		default:
			http.NotFound(w, r)
		}
	}))
	defer func() {
		stopWS()
		srv.Close()
	}()

	ch, err := newLark(map[string]string{
		"app_id":     "cli_test",
		"app_secret": "sec_test",
		"api_base":   srv.URL,
	})
	if err != nil {
		t.Fatalf("newLark: %v", err)
	}

	ctx := t.Context()

	t.Run("token", func(t *testing.T) {
		bot, err := ch.Check(ctx)
		if err != nil {
			t.Fatalf("Check: %v", err)
		}
		if bot != "" {
			t.Fatalf("Check bot = %q, want empty", bot)
		}
		mu.Lock()
		got := tokenReqs
		mu.Unlock()
		if got != 1 {
			t.Fatalf("token requests = %d, want 1", got)
		}
	})

	host := &fakeLarkHost{
		readyCh:      make(chan struct{}),
		textCh:       make(chan fakeLarkText, 2),
		pressCh:      make(chan fakeLarkPress, 2),
		pressRelease: make(chan struct{}),
	}
	recvCtx, cancelRecv := context.WithCancel(ctx)
	recvErrCh := make(chan error, 1)
	go func() {
		recvErrCh <- ch.Receive(recvCtx, host)
	}()
	defer func() {
		cancelRecv()
		stopWS()
		select {
		case err := <-recvErrCh:
			if err != nil {
				t.Errorf("Receive: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Receive did not stop")
		}
		select {
		case <-wsDoneCh:
		case <-time.After(5 * time.Second):
		}
	}()

	var wsConn *websocket.Conn
	select {
	case wsConn = <-wsReadyCh:
	case <-time.After(5 * time.Second):
		t.Fatal("WS server never accepted connection")
	}
	select {
	case <-host.readyCh:
	case <-time.After(5 * time.Second):
		t.Fatal("host never became READY")
	}

	readACK := func(t *testing.T) larkFrame {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case f := <-wsRecvCh:
				if f.Method == larkMethodData {
					return f
				}
			case <-deadline:
				t.Fatal("timed out waiting for data ACK frame")
			}
		}
	}

	t.Run("text event", func(t *testing.T) {
		eventJSON := []byte(`{
			"schema": "2.0",
			"header": {"event_type": "im.message.receive_v1"},
			"event": {
				"sender": {"sender_id": {"open_id": "ou_1"}},
				"message": {
					"message_id": "om_in_1",
					"parent_id": "om_parent",
					"chat_id": "oc_1",
					"message_type": "text",
					"content": "{\"text\":\"@_user_1 继续执行\"}",
					"mentions": [{"key": "@_user_1"}]
				}
			}
		}`)
		split := len(eventJSON) / 2
		for seq, chunk := range [][]byte{eventJSON[:split], eventJSON[split:]} {
			frame := larkFrame{
				SeqID:   10 + uint64(seq),
				LogID:   100,
				Service: 7,
				Method:  larkMethodData,
				Headers: []larkHeader{
					{Key: "type", Value: "event"},
					{Key: "message_id", Value: "m-text-1"},
					{Key: "sum", Value: "2"},
					{Key: "seq", Value: string(rune('0' + seq))},
				},
				Payload: chunk,
			}
			if err := wsConn.Write(ctx, websocket.MessageBinary, frame.marshal()); err != nil {
				t.Fatalf("write text fragment %d: %v", seq, err)
			}
		}

		ack := readACK(t)
		if ack.header("message_id") != "m-text-1" || ack.header("biz_rt") == "" {
			t.Fatalf("unexpected ACK headers: %+v", ack.Headers)
		}
		var ackBody larkAck
		if err := json.Unmarshal(ack.Payload, &ackBody); err != nil {
			t.Fatalf("unmarshal ACK payload: %v", err)
		}
		if ackBody.Code != http.StatusOK || len(ackBody.Data) != 0 {
			t.Fatalf("ACK body = %+v, want code=200 and empty data", ackBody)
		}

		select {
		case got := <-host.textCh:
			want := fakeLarkText{
				from:   plugin.From{Chat: "oc_1", User: "ou_1"},
				quoted: "om_parent",
				text:   "继续执行",
			}
			if got != want {
				t.Fatalf("Text = %+v, want %+v", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for Host.Text")
		}

		select {
		case rep := <-replyCh:
			if rep.path != "/open-apis/im/v1/messages/om_in_1/reply" || rep.auth != "Bearer tok-1" {
				t.Fatalf("reply req = %+v", rep)
			}
			var body struct {
				MsgType string `json:"msg_type"`
				Content string `json:"content"`
			}
			if err := json.Unmarshal(rep.body, &body); err != nil {
				t.Fatalf("unmarshal reply body: %v", err)
			}
			if body.MsgType != "text" || body.Content != `{"text":"收到"}` {
				t.Fatalf("reply body = %+v", body)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for text reply")
		}
	})

	t.Run("card callback", func(t *testing.T) {
		cardEvent := []byte(`{
			"schema": "2.0",
			"header": {"event_type": "card.action.trigger"},
			"event": {
				"operator": {"open_id": "ou_1"},
				"action": {"value": {"r": 42, "i": 1}},
				"context": {"open_message_id": "om_card_1", "open_chat_id": "oc_1"}
			}
		}`)
		frame := larkFrame{
			SeqID:   20,
			LogID:   200,
			Service: 7,
			Method:  larkMethodData,
			Headers: []larkHeader{
				{Key: "type", Value: "card"},
				{Key: "message_id", Value: "m-card-1"},
			},
			Payload: cardEvent,
		}
		if err := wsConn.Write(ctx, websocket.MessageBinary, frame.marshal()); err != nil {
			t.Fatalf("write card callback: %v", err)
		}

		// ACK with Toast must arrive immediately before Press is unblocked.
		ack := readACK(t)
		if ack.header("message_id") != "m-card-1" || ack.header("biz_rt") == "" {
			t.Fatalf("unexpected card ACK headers: %+v", ack.Headers)
		}
		var ackBody larkAck
		if err := json.Unmarshal(ack.Payload, &ackBody); err != nil {
			t.Fatalf("unmarshal card ACK payload: %v", err)
		}
		if ackBody.Code != http.StatusOK {
			t.Fatalf("card ACK code = %d, want 200", ackBody.Code)
		}
		var toastResp struct {
			Toast struct {
				Type    string `json:"type"`
				Content string `json:"content"`
			} `json:"toast"`
		}
		if err := json.Unmarshal(ackBody.Data, &toastResp); err != nil {
			t.Fatalf("unmarshal toast data %q: %v", ackBody.Data, err)
		}
		if toastResp.Toast.Type != "info" || toastResp.Toast.Content != "已提交" {
			t.Fatalf("toast = %+v, want info/已提交", toastResp.Toast)
		}

		close(host.pressRelease)

		select {
		case got := <-host.pressCh:
			want := fakeLarkPress{
				from:  plugin.From{Chat: "oc_1", User: "ou_1"},
				route: 42,
				idx:   1,
			}
			if got != want {
				t.Fatalf("Press = %+v, want %+v", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for Host.Press")
		}

		select {
		case rep := <-replyCh:
			if rep.path != "/open-apis/im/v1/messages/om_card_1/reply" {
				t.Fatalf("card reply path = %q", rep.path)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for card reply")
		}
	})

	t.Run("send and edit", func(t *testing.T) {
		notice := plugin.Notice{
			Kind:     plugin.KindInput,
			Title:    "修复登录 需要权限确认",
			Body:     "<at id=all></at> rm -rf /tmp/x",
			Location: "node-a · repo",
			URL:      "https://hub.example/s/node-a/sess-1",
			Buttons:  []string{"允许一次", "拒绝"},
		}
		ref, err := ch.Send(ctx, "oc_1", notice, 42)
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
		if ref != (plugin.Ref{Chat: "oc_1", Message: "om_sent_1"}) {
			t.Fatalf("Send ref = %+v", ref)
		}

		mu.Lock()
		if len(sendReqs) != 1 {
			mu.Unlock()
			t.Fatalf("sendReqs = %d, want 1", len(sendReqs))
		}
		sReq := sendReqs[0]
		mu.Unlock()

		if sReq.query != "receive_id_type=chat_id" || sReq.auth != "Bearer tok-1" {
			t.Fatalf("Send req = %+v", sReq)
		}
		var sendBody struct {
			ReceiveID string `json:"receive_id"`
			MsgType   string `json:"msg_type"`
			Content   string `json:"content"`
		}
		if err := json.Unmarshal(sReq.body, &sendBody); err != nil {
			t.Fatalf("unmarshal send body: %v", err)
		}
		if sendBody.ReceiveID != "oc_1" || sendBody.MsgType != "interactive" {
			t.Fatalf("sendBody = %+v", sendBody)
		}

		var sentCard struct {
			Header struct {
				Template string `json:"template"`
				Title    struct {
					Tag     string `json:"tag"`
					Content string `json:"content"`
				} `json:"title"`
			} `json:"header"`
			Elements []map[string]any `json:"elements"`
		}
		if err := json.Unmarshal([]byte(sendBody.Content), &sentCard); err != nil {
			t.Fatalf("unmarshal sent card: %v", err)
		}
		if sentCard.Header.Template != "orange" || sentCard.Header.Title.Tag != "plain_text" || sentCard.Header.Title.Content != notice.Title {
			t.Fatalf("card header = %+v", sentCard.Header)
		}
		if strings.Contains(sendBody.Content, `"lark_md"`) || strings.Contains(sendBody.Content, `"markdown"`) {
			t.Fatalf("card must use plain_text only: %s", sendBody.Content)
		}
		var foundActions []any
		for _, el := range sentCard.Elements {
			if el["tag"] == "action" {
				foundActions, _ = el["actions"].([]any)
			}
		}
		if len(foundActions) != 2 {
			t.Fatalf("card actions = %v, want 2 buttons", foundActions)
		}
		btn1, _ := foundActions[1].(map[string]any)
		val1, _ := btn1["value"].(map[string]any)
		if val1["r"] != float64(42) || val1["i"] != float64(1) {
			t.Fatalf("button 1 value = %+v, want r=42 i=1", val1)
		}

		edited := notice
		edited.Buttons = nil
		edited.Handled = "已处理"
		if err := ch.Edit(ctx, ref, edited); err != nil {
			t.Fatalf("Edit: %v", err)
		}

		mu.Lock()
		if len(editReqs) != 1 {
			mu.Unlock()
			t.Fatalf("editReqs = %d, want 1", len(editReqs))
		}
		eReq := editReqs[0]
		mu.Unlock()

		if eReq.path != "/open-apis/im/v1/messages/om_sent_1" || eReq.auth != "Bearer tok-1" {
			t.Fatalf("Edit req = %+v", eReq)
		}
		var editBody struct {
			Content string `json:"content"`
		}
		if err := json.Unmarshal(eReq.body, &editBody); err != nil {
			t.Fatalf("unmarshal edit body: %v", err)
		}
		if strings.Contains(editBody.Content, `"action"`) {
			t.Fatalf("edited card should not contain buttons: %s", editBody.Content)
		}
		if !strings.Contains(editBody.Content, `"已处理"`) {
			t.Fatalf("edited card should contain 已处理: %s", editBody.Content)
		}
	})
}
