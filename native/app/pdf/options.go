package pdf

// Options configures a PDF viewer mounted in the files pane.
type Options struct {
	Src           func() string
	Version       func() int
	Title         string
	FallbackLabel string
	Fallback      func()
	BrowserEmbed  func(src func() string, title string)
	// OpenURL overrides opening external http/https links (defaults to ui.Context.OpenURL).
	OpenURL func(url string)
}
