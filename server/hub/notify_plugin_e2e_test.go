package hub_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/node/v1/nodev1connect"
	"github.com/1molchuan/trizano/server/hub"
	"github.com/1molchuan/trizano/server/internal/version"
)

func TestNotifyFallbackE2E(t *testing.T) {
	fakeBin := filepath.Join(t.TempDir(), "fakewindow"+exe)
	build(t, fakeBin, "./testdata/fakewindow")

	type payload struct {
		Kind  string `json:"kind"`
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	received := make(chan payload, 8)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p payload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		received <- p
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	th := startHub(t, tools(t), hub.Config{NotifyPluginDir: notifyPluginDir})
	waitFor(t, th.events, "local node online", nodeOnline("nodes/"+th.local))
	waitFor(t, th.events, "local node hello", nodeHello("nodes/"+th.local))

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))

	// Install fakewindow as a third-party plugin.
	installed, err := notifyClient.InstallPlugin(th.ctx, &hubv1.InstallPluginRequest{
		Source: &hubv1.InstallPluginRequest_Path{Path: fakeBin},
	})
	if err != nil {
		t.Fatalf("InstallPlugin(fakewindow): %v", err)
	}
	if installed.Plugin.Name != "fakewindow" || !installed.Plugin.Capabilities.GetWindow() || !installed.Plugin.Capabilities.GetBindQr() {
		t.Fatalf("unexpected fakewindow plugin: %+v", installed.Plugin)
	}

	// Create a webhook channel that serves strictly as the fallback target.
	wh, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:   "fallback-webhook",
			Plugin:  "webhook",
			Enabled: true,
			Values: map[string]string{
				"preset":        "custom",
				"url":           srv.URL,
				"headers":       "Content-Type: application/json",
				"body_template": `{"kind":"{{kind}}","title":"{{title}}","body":"{{body}}"}`,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel(webhook): %v", err)
	}

	// Create the windowed channel pointing to the webhook as its fallback.
	fw, err := notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:             "fake-window",
			Plugin:            "fakewindow",
			Enabled:           true,
			Events:            []hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED},
			InputDelaySeconds: 0,
			FallbackChannel:   wh.Channel.Name,
		},
	})
	if err != nil {
		t.Fatalf("CreateChannel(fakewindow): %v", err)
	}

	// A windowed channel cannot be selected as another channel's fallback.
	_, err = notifyClient.CreateChannel(th.ctx, &hubv1.CreateChannelRequest{
		Channel: &hubv1.NotifyChannel{
			Title:           "bad-fallback",
			Plugin:          "fakewindow",
			Enabled:         false,
			FallbackChannel: fw.Channel.Name,
		},
	})
	if connect.CodeOf(err) != connect.CodeInvalidArgument {
		t.Fatalf("fallback to windowed channel err = %v, want InvalidArgument", err)
	}

	// Run QR binding and submit the verification code.
	if _, err := notifyClient.StartBinding(th.ctx, &hubv1.StartBindingRequest{Name: fw.Channel.Name}); err != nil {
		t.Fatalf("StartBinding: %v", err)
	}
	waitFor(t, th.events, "QR bind needs code", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == fw.Channel.Name &&
				len(ch.GetStatus().GetBindQrPng()) > 0 &&
				ch.GetStatus().GetBindQrUrl() == "https://qr.example/test" &&
				ch.GetStatus().GetBindNeedsCode() {
				return true
			}
		}
		return false
	})
	if _, err := notifyClient.SubmitBindingCode(th.ctx, &hubv1.SubmitBindingCodeRequest{
		Name: fw.Channel.Name,
		Code: "654321",
	}); err != nil {
		t.Fatalf("SubmitBindingCode: %v", err)
	}
	waitFor(t, th.events, "fakewindow bound and window reported", func(ev *hubv1.Event) bool {
		for _, ch := range ev.GetNotifyChannels().GetChannels() {
			if ch.Name == fw.Channel.Name &&
				ch.GetBinding().GetChatId() == "wx-chat" &&
				slices.Contains(ch.SecretsSet, "token") &&
				ch.GetStatus().GetWindow().GetLimit() == 10 {
				return true
			}
		}
		return false
	})

	// Trigger a prompt and completion; fakewindow returns ErrWindowClosed, so
	// both notices must land on the fallback webhook.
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
			t.Fatalf("timed out waiting for %q fallback notice", wantKind)
			return payload{}
		}
	}

	in := awaitNotice("input")
	if !strings.Contains(in.Title, "需要权限确认") {
		t.Fatalf("unexpected fallback INPUT notice: %+v", in)
	}
	if _, err := sessions.AnswerPrompt(th.ctx, &nodev1.AnswerPromptRequest{Session: name, Item: promptID, Option: "allow"}); err != nil {
		t.Fatalf("AnswerPrompt: %v", err)
	}
	done := awaitNotice("completed")
	if !strings.Contains(done.Title, "已完成") {
		t.Fatalf("unexpected fallback COMPLETED notice: %+v", done)
	}

	// Deleting the fallback target clears fallback_channel on fakewindow.
	if _, err := notifyClient.DeleteChannel(th.ctx, &hubv1.DeleteChannelRequest{Name: wh.Channel.Name}); err != nil {
		t.Fatalf("DeleteChannel(webhook): %v", err)
	}
	listed, err := notifyClient.ListChannels(th.ctx, &hubv1.ListChannelsRequest{})
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	for _, ch := range listed.Channels {
		if ch.Name == fw.Channel.Name && ch.FallbackChannel != "" {
			t.Fatalf("fallback_channel was not cleared after deleting target: %q", ch.FallbackChannel)
		}
	}
}

func TestNotifyPluginDownload(t *testing.T) {
	origVer := version.Version
	version.Version = "0.13.0"
	t.Cleanup(func() { version.Version = origVer })

	webhookBytes, err := os.ReadFile(filepath.Join(notifyPluginDir, "trizano-notify-webhook"+exe))
	if err != nil {
		t.Fatalf("read built webhook plugin: %v", err)
	}
	webhookSum := sha256.Sum256(webhookBytes)
	webhookAsset := fmt.Sprintf("trizano-notify-webhook_%s_%s%s", runtime.GOOS, runtime.GOARCH, exe)
	telegramAsset := fmt.Sprintf("trizano-notify-telegram_%s_%s%s", runtime.GOOS, runtime.GOARCH, exe)
	sumsBody := fmt.Sprintf("%s  %s\n%s  %s\n",
		hex.EncodeToString(webhookSum[:]), webhookAsset,
		strings.Repeat("0", 64), telegramAsset,
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/1molchuan/Trizano/releases/download/notify-v0.13.0/SHA256SUMS":
			w.Write([]byte(sumsBody))
		case "/1molchuan/Trizano/releases/download/notify-v0.13.0/" + webhookAsset:
			w.Write(webhookBytes)
		case "/1molchuan/Trizano/releases/download/notify-v0.13.0/" + telegramAsset:
			w.Write([]byte("corrupted-binary"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	th := runHub(t, hub.Config{
		DataDir:         t.TempDir(),
		NoLocalNode:     true,
		ReleaseDownload: srv.URL,
	})
	_, signIn := pairDevice(t, th, "test runner")
	th.token = signIn.Token

	notifyClient := hubv1connect.NewNotifyServiceClient(th.client(""))

	before, err := notifyClient.ListPlugins(th.ctx, &hubv1.ListPluginsRequest{})
	if err != nil {
		t.Fatalf("ListPlugins before install: %v", err)
	}
	var foundWebhook bool
	for _, p := range before.Plugins {
		if p.Name == "webhook" {
			foundWebhook = true
			if !p.Official || p.Installed {
				t.Fatalf("unexpected webhook before install: %+v", p)
			}
		}
	}
	if !foundWebhook {
		t.Fatalf("official catalog missing webhook: %+v", before.Plugins)
	}

	// Valid checksum downloads, installs and describes the plugin.
	res, err := notifyClient.InstallPlugin(th.ctx, &hubv1.InstallPluginRequest{
		Source: &hubv1.InstallPluginRequest_Name{Name: "webhook"},
	})
	if err != nil {
		t.Fatalf("InstallPlugin(webhook): %v", err)
	}
	if res.Plugin.Name != "webhook" || !res.Plugin.Official || !res.Plugin.Installed || len(res.Plugin.Fields) == 0 {
		t.Fatalf("unexpected installed webhook plugin: %+v", res.Plugin)
	}

	// Wrong checksum fails and does not leave the plugin installed.
	_, err = notifyClient.InstallPlugin(th.ctx, &hubv1.InstallPluginRequest{
		Source: &hubv1.InstallPluginRequest_Name{Name: "telegram"},
	})
	if err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("InstallPlugin(telegram) with bad checksum err = %v, want SHA-256 mismatch", err)
	}

	after, err := notifyClient.ListPlugins(th.ctx, &hubv1.ListPluginsRequest{})
	if err != nil {
		t.Fatalf("ListPlugins after install: %v", err)
	}
	for _, p := range after.Plugins {
		if p.Name == "webhook" && !p.Installed {
			t.Fatalf("webhook should be installed: %+v", p)
		}
		if p.Name == "telegram" && p.Installed {
			t.Fatalf("telegram should not be installed after checksum mismatch: %+v", p)
		}
	}
}
