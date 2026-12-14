//go:build !js

package pdf

// Test hooks for package pdf_test.
var (
	TestMaxBitmapBytes     = &maxBitmapBytes
	TestMaxMetaBytes       = &maxMetaBytes
	TestMaxTotalSearchHits = &maxTotalSearchHits
	TestOnPageRendered     = &onPageRendered
)

// TriggerIdleStopForTest triggers idle shutdown on the active worker immediately
// without waiting for its process exit, exposing the idleStopped-before-exited window.
func TriggerIdleStopForTest() {
	mgr.mu.Lock()
	p := mgr.proc
	mgr.mu.Unlock()
	if p != nil {
		stopIdle(p)
	}
}
