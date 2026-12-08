//go:build parity

package main

// The parity bench's build: MyGo's automation, reached from the page
// (package parity).
import (
	_ "github.com/1molchuan/trizano/native/app/parity"
	_ "github.com/egoist/mygo/plugins/automation"
)
