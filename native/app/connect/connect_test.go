//go:build !js

package connect_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/connect"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/client"
	"github.com/1molchuan/trizano/server/hub"
)

// TestShowsCode pairs with a real hub from the form: the code shows once the
// address is submitted.
func TestShowsCode(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	ctx, cancel := context.WithCancel(context.Background())
	h, err := hub.New(ctx, hub.Config{DataDir: t.TempDir(), NoLocalNode: true})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h.Handler())
	t.Cleanup(func() {
		cancel()
		srv.Close()
		h.Close()
	})

	tt := ui.NewTester(func() {
		theme.Use()
		connect.View(func(*client.Hub) {})
	}, 480, 360)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)
	tt.Type(srv.URL)
	tt.Key(0, ui.KeyEnter)
	code := regexp.MustCompile(`^\d{6}$`)
	deadline := time.Now().Add(10 * time.Second)
	for !slices.ContainsFunc(tt.Texts(), code.MatchString) {
		if time.Now().After(deadline) {
			t.Fatalf("no code shows: %q", tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}
