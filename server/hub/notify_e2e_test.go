package hub_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
)

var notifyPluginDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "trizano-notify-plugins-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "mkdir notify plugins: %v\n", err)
		os.Exit(1)
	}
	for _, name := range []string{"webhook", "telegram", "weixin"} {
		out := filepath.Join(dir, "trizano-notify-"+name+exe)
		cmd := exec.Command("go", "build", "-o", out, "../cmd/trizano-notify-"+name)
		if b, err := cmd.CombinedOutput(); err != nil {
			os.RemoveAll(dir)
			fmt.Fprintf(os.Stderr, "build notify plugin %s: %v\n%s\n", name, err, b)
			os.Exit(1)
		}
	}
	notifyPluginDir = dir
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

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

	th := startHub(t, tools(t), hub.Config{NotifyPluginDir: notifyPluginDir})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	waitFor(t, th.events, "local node hello", nodeHello("nodes/"+th.local))

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))
	created, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:             "e2e-webhook",
			Plugin:            "webhook",
			Enabled:           true,
			Events:            []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED},
			InputDelaySeconds: 0,
			Values: map[string]string{
				"preset":        "custom",
				"url":           srv.URL,
				"headers":       "Content-Type: application/json\nX-Test-Token: secret-hdr",
				"body_template": `{"kind":"{{kind}}","title":"{{title}}","body":"{{body}}","location":"{{location}}","url":"{{url}}"}`,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if created.Channel.Values["url"] != "" || !slices.Contains(created.Channel.SecretsSet, "url") {
		t.Fatalf("write-only url leaked or secrets_set missing url: values=%v secrets_set=%v", created.Channel.Values, created.Channel.SecretsSet)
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
