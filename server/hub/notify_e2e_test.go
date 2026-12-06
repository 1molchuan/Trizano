package hub_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

func TestNotifyWebhookE2E(t *testing.T) {
	type payload struct {
		Kind     string `json:"kind"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Location string `json:"location"`
		URL      string `json:"url"`
		Header   string `json:"-"`
	}
	received := make(chan payload, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		p.Header = r.Header.Get("X-Test-Token")
		received <- p
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	th := startHub(t, tools(t), hub.Config{})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	waitFor(t, th.events, "local node hello", nodeHello("nodes/"+th.local))

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))
	created, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:             "e2e-webhook",
			Enabled:           true,
			Events:            []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED},
			InputDelaySeconds: 0,
			Config: &hubv1.NotifyChannel_Webhook{
				Webhook: &hubv1.WebhookConfig{
					Preset:       hubv1.WebhookPreset_WEBHOOK_PRESET_CUSTOM,
					Url:          srv.URL,
					Headers:      map[string]string{"Content-Type": "application/json", "X-Test-Token": "secret-hdr"},
					BodyTemplate: `{"kind":{{json .Kind}},"title":{{json .Title}},"body":{{json .Body}},"location":{{json .Location}},"url":{{json .URL}}}`,
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if created.Channel.GetWebhook().GetUrl() != "" || !created.Channel.GetWebhook().GetHasUrl() {
		t.Fatalf("write-only url leaked or has_url unset: %+v", created.Channel.GetWebhook())
	}

	sessions := nodev1connect.NewSessionServiceClient(th.client("/nodes/" + th.local))
	name := createSession(t, th, th.local, "please run it")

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

	awaitNotice := func(wantKind string) payload {
		t.Helper()
		select {
		case p := <-received:
			if p.Kind != wantKind {
				t.Fatalf("got notice kind %q (%+v), want %q", p.Kind, p, wantKind)
			}
			return p
		case <-time.After(15 * time.Second):
			t.Fatalf("timed out waiting for %q webhook notice", wantKind)
			return payload{}
		}
	}

	in := awaitNotice("input")
	if !strings.Contains(in.Title, "需要权限确认") || !strings.Contains(in.Body, "echo hi") || in.Location == "" || in.Header != "secret-hdr" {
		t.Fatalf("unexpected INPUT notice: %+v", in)
	}

	if _, err := sessions.AnswerPrompt(th.ctx, &nodev1.AnswerPromptRequest{Session: name, Item: promptID, Option: "allow"}); err != nil {
		t.Fatalf("AnswerPrompt: %v", err)
	}

	done := awaitNotice("completed")
	if !strings.Contains(done.Title, "已完成") || !strings.Contains(done.Body, "echo: please run it") || done.Location == "" {
		t.Fatalf("unexpected COMPLETED notice: %+v", done)
	}
}
