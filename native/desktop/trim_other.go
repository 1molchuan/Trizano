//go:build !js && !linux

package desktop

// trimNative has nothing to give back: the other systems' C heaps return their own.
func trimNative() {}
