package pdf

// Options configures a PDF viewer mounted inside a files pane.
type Options struct {
	// Src returns the hub-relative URL (/nodes/.../raw?... or /media?...) of
	// the PDF file, carrying any refresh query parameter.
	Src func() string
	// Version increments when the file changes on disk or the user refreshes.
	Version func() int
	// Title is the file name used for accessibility and browser iframe titles.
	Title string
	// FallbackLabel and Fallback provide the files pane's exit action when the
	// PDF cannot be opened (open locally, download, or copy path).
	FallbackLabel string
	Fallback      func()
	// BrowserEmbed mounts the browser's built-in PDF viewer iframe on js/wasm.
	BrowserEmbed func(src func() string, title string)
}
