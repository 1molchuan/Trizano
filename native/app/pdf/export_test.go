//go:build !js

package pdf

// Test hooks for package pdf_test.
var (
	TestMaxBitmapBytes = &maxBitmapBytes
	TestOnPageRendered = &onPageRendered
)
