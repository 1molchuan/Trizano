//go:build !js

package client

// Saved returns the hub this device is paired with, in the default vault, or
// nil before it paired.
func Saved() *Hub {
	v := DefaultVault()
	if !v.Paired() {
		return nil
	}
	h, err := Open(v)
	if err != nil {
		panic(err)
	}
	return h
}
