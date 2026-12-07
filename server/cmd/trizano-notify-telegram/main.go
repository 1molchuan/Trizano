// Command trizano-notify-telegram is the official Telegram notification plugin.
package main

import (
	"github.com/1molchuan/trizano/server/notify/plugin"
	"github.com/1molchuan/trizano/server/notify/telegram"
)

func main() {
	plugin.Serve(telegram.Info(), telegram.Open)
}
