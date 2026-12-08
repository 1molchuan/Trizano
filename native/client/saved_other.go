//go:build !js

package client

// Saved returns the hub this device is paired with, or nil before it paired.
func Saved() *Hub { panic("client.Saved: not implemented") }
