// fakewindow is a test notification plugin with QR binding and a closed reply
// window: Send always returns plugin.ErrWindowClosed so hub tests can verify
// QR binding, window reporting and fallback delivery.
package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

type fakeWindow struct {
	token string
	codes chan string
}

func (f *fakeWindow) Check(context.Context) (string, error) { return "", nil }

func (f *fakeWindow) Send(context.Context, string, plugin.Notice, int64) (plugin.Ref, error) {
	return plugin.Ref{}, plugin.ErrWindowClosed
}

func (f *fakeWindow) Receive(ctx context.Context, h plugin.Host) error {
	h.State(plugin.Ready, nil)
	_ = h.SaveState(ctx, json.RawMessage(`{"token":"`+f.token+`"}`))
	h.Window(plugin.Window{
		Expire: time.Now().Add(-time.Hour),
		Sent:   10,
		Limit:  10,
		Missed: 1,
	})
	<-ctx.Done()
	return nil
}

func (f *fakeWindow) BindQR(ctx context.Context, h plugin.Host) error {
	h.BindProgress(plugin.BindProgress{
		QR:  []byte{0x89, 'P', 'N', 'G'},
		URL: "https://qr.example/test",
	})
	h.BindProgress(plugin.BindProgress{NeedsCode: true})
	select {
	case code := <-f.codes:
		return h.Bound(ctx, map[string]string{"token": "tok-" + code}, plugin.Binding{
			Chat: "wx-chat",
			User: "wx-user",
			Name: "微信",
		})
	case <-ctx.Done():
		return nil
	}
}

func (f *fakeWindow) SubmitCode(_ context.Context, code string) error {
	f.codes <- code
	return nil
}

func main() {
	info := plugin.Info{
		Name:    "fakewindow",
		Title:   "假窗口渠道",
		Version: "1",
		Caps: plugin.Caps{
			Receive: true,
			BindQR:  true,
			Window:  true,
		},
	}
	plugin.Serve(info, func(values map[string]string, _ json.RawMessage) (plugin.Channel, error) {
		return &fakeWindow{token: values["token"], codes: make(chan string, 1)}, nil
	})
}
