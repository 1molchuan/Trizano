package client

import (
	"context"
	"net/http"
	"syscall/js"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"

	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
	"github.com/1molchuan/trizano/server/gen/trizano/hub/v1/hubv1connect"
)

// Saved returns nil in a browser: the hub's cookie, which signs the page in,
// is out of the page's reach, so the sign-in screen asks the hub with
// SignedIn instead.
func Saved() *Hub { return nil }

// Origin is the hub at the page's origin, which serves it. The browser signs
// requests to it in with the hub's cookie, or a proxy such as serve-web does.
func Origin() *Hub {
	return &Hub{BaseURL: js.Global().Get("location").Get("origin").String(), HTTP: http.DefaultClient}
}

// SignedIn reports whether the browser is signed in to the hub at its origin,
// as it stays after signing in on the hub's web client.
func SignedIn(ctx context.Context) (bool, error) {
	_, err := authService().Me(ctx, &hubv1.MeRequest{})
	if connect.CodeOf(err) == connect.CodeUnauthenticated {
		return false, nil
	}
	return err == nil, err
}

func authService() hubv1connect.AuthServiceClient {
	h := Origin()
	return hubv1connect.NewAuthServiceClient(connect.NewClient(connecthttp.NewTransport(h.HTTP, h.BaseURL)))
}
