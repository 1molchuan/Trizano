package xlsx

// Options configures a read-only spreadsheet preview.
type Options struct {
	Src           func() string
	Version       func() int
	Title         string
	FallbackLabel string
	Fallback      func()
}
