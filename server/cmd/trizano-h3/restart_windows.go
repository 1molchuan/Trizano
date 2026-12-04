//go:build windows

package main

import "github.com/1molchuan/trizano/server/node"

func restartServe(exe string, layout node.Layout) error {
	return node.StartDaemon(exe, layout)
}
