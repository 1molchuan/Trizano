package picture

// A WebP, which MyGo's own decoders leave out, decodes to a bitmap of its
// size (TestWebPDecodes).

import (
	"encoding/base64"
	"testing"

	"github.com/egoist/mygo/ui"
)

// webp1x1 is a lossy WebP of one pixel.
const webp1x1 = "UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA"

func TestWebPDecodes(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(webp1x1)
	if err != nil {
		t.Fatal(err)
	}
	img, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := ui.ImageSize(img); w != 1 || h != 1 {
		t.Errorf("decoded %vx%v", w, h)
	}
}
