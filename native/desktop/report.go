//go:build !js

package desktop

import (
	"math"
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// windowReport is what the memory report tells of the window: what the size of
// the GPU's buffers and textures follows.
type windowReport struct {
	// Renderer is what MyGo draws native UI with on this system; the report's
	// mygoLog tells whether it gave up the GPU for the CPU. Env are MyGo's
	// switches set in the environment: MYGO_GPU=0 draws on the CPU, without a
	// device, which a report of each tells the GPU's share by.
	Renderer string            `json:"renderer"`
	Env      map[string]string `json:"env,omitempty"`
	// Content is the client area, in DIPs of the display it is the most on, whose
	// Scale makes it Pixels; the GPU's back buffers are that large. Zoom is the
	// content's own (ui's SetZoom).
	Content  mygo.Rectangle `json:"content"`
	Scale    float64        `json:"scale"`
	Pixels   [2]int         `json:"pixels"`
	Zoom     float32        `json:"zoom"`
	Displays []mygo.Display `json:"displays"`
	// MaskAtlas and ColorAtlas are the glyph atlases: the GPU holds a texture of
	// each, as large, and the Go heap a copy. Subpixel (ClearType) glyphs are in
	// the color atlas, at four bytes a pixel.
	MaskAtlas  atlas `json:"maskAtlas"`
	ColorAtlas atlas `json:"colorAtlas"`
}

type atlas struct {
	W     int `json:"w"`
	H     int `json:"h"`
	Bytes int `json:"bytes"`
}

// renderers is what MyGo draws native UI with, by system: Direct3D 11 on Windows
// (on WARP, Windows' software rasterizer, without a GPU), Metal on macOS, and on
// Linux Vulkan on a GPU, else the CPU.
var renderers = map[string]string{"windows": "Direct3D 11", "darwin": "Metal", "linux": "Vulkan, or the CPU without a GPU"}

// reportWindow is the window's part of the memory report.
func reportWindow(c *ui.Context, w *mygo.Window) windowReport {
	ts := c.TextSystem()
	m, cl := ts.MaskAtlas, ts.ColorAtlas
	r := windowReport{
		Renderer: renderers[runtime.GOOS], Env: map[string]string{}, Content: w.ContentBounds(), Zoom: c.Zoom(), Displays: mygo.Screen.Displays(),
		MaskAtlas: atlas{m.W, m.H, m.W * m.H * m.BPP}, ColorAtlas: atlas{cl.W, cl.H, cl.W * cl.H * cl.BPP},
	}
	r.Scale, r.Pixels = pixelsOn(r.Content, r.Displays)
	for _, kv := range os.Environ() {
		if k, v, _ := strings.Cut(kv, "="); strings.HasPrefix(k, "MYGO_") {
			r.Env[k] = v
		}
	}
	if r.Env["MYGO_GPU"] == "0" {
		r.Renderer = "the CPU (MYGO_GPU=0)"
	}
	return r
}

// pixelsOn is the scale of the display the content's middle is on, the primary
// one's (the first) when it is on none, and the content's size in its pixels.
func pixelsOn(content mygo.Rectangle, displays []mygo.Display) (float64, [2]int) {
	x, y := content.X+content.Width/2, content.Y+content.Height/2
	d := displays[0]
	for _, o := range displays {
		if b := o.Bounds; x >= b.X && x < b.X+b.Width && y >= b.Y && y < b.Y+b.Height {
			d = o
			break
		}
	}
	px := func(n int) int { return int(math.Round(float64(n) * d.ScaleFactor)) }
	return d.ScaleFactor, [2]int{px(content.Width), px(content.Height)}
}
