//go:build !js

package main

import (
	"context"
	"log"
	"net/http/httptest"
	"os"

	"github.com/1molchuan/trizano/server/hub"
)

// serveHub runs a hub with no node, in a home of its own, and returns its
// address.
func serveHub() string {
	home, err := os.MkdirTemp("", "shot-hub")
	if err != nil {
		log.Fatal(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("XDG_CONFIG_HOME", home)
	h, err := hub.New(context.Background(), hub.Config{DataDir: home, NoLocalNode: true})
	if err != nil {
		log.Fatal(err)
	}
	return httptest.NewServer(h.Handler()).URL
}
