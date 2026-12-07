// Command trizano-notify-webhook is the official Webhook notification plugin.
package main

import (
	"github.com/1molchuan/trizano/server/notify/plugin"
	"github.com/1molchuan/trizano/server/notify/webhook"
)

func main() {
	plugin.Serve(webhook.Info(), webhook.Open)
}
