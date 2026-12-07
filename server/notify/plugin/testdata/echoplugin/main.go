// echoplugin is a plugin for testing Start: it prints to stdout, which
// Serve must keep off the protocol, and echoes the token on Check.
package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/1molchuan/trizano/server/notify/plugin"
)

type echo struct{ token string }

func (e echo) Check(context.Context) (string, error) { return "@" + e.token, nil }

func (e echo) Send(_ context.Context, to string, n plugin.Notice, _ int64) (plugin.Ref, error) {
	return plugin.Ref{Chat: to, Message: n.Title}, nil
}

func main() {
	plugin.Serve(plugin.Info{Name: "echo", Title: "Echo", Version: "1"}, func(values map[string]string, _ json.RawMessage) (plugin.Channel, error) {
		fmt.Println("opened", values["token"])
		return echo{values["token"]}, nil
	})
}
