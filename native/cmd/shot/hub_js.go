package main

import "log"

// serveHub runs no hub in a browser.
func serveHub() string {
	log.Fatal("-pair runs a hub, which browsers cannot")
	return ""
}
