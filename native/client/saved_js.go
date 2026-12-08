package client

import (
	"context"
	"errors"
	"net/http"
	"syscall/js"
)

// Saved returns the hub this device is paired with, or nil before it paired.
// In a browser that is the page's own origin, which signs the requests in.
func Saved() *Hub {
	return &Hub{BaseURL: js.Global().Get("location").Get("origin").String(), HTTP: http.DefaultClient}
}

// Pair is for desktops: a browser has the hub at its origin from the start.
func Pair(ctx context.Context, addr string, code func(string)) (*Hub, error) {
	return nil, errors.New("浏览器版不配对：请从 trizano-native serve-web 打开")
}
