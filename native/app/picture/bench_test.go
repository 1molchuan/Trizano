package picture

// The memory and time of decoding a picture, before and after the limit and the
// shrinking decoders: a screenshot, a photo and a PNG far larger than any screen.
//
// Run it in steps, each case in a process of its own (a high-water mark of the
// process cannot come down), under a memory limit:
//
//	export TRIZANO_PICTURE_FIXTURES=/tmp/picture-fixtures
//	go test -run TestWriteFixtures ./app/picture/
//	(ulimit -v 12000000; GOMEMLIMIT=6GiB go test -run '^$' -bench 'Decode/photo/' -benchtime 1x ./app/picture/)
//
// The fixtures are written once, by a process that does not measure: a PNG of
// 20000×20000 is a few hundred kilobytes, and decoding it whole takes 1.6 GB.

import (
	"bufio"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fixtures are the pictures the benchmark decodes: a name, its size and the format
// it is written in. A decode of the whole 20000×20000 holds 1.6 GB, and twice that
// while it is converted: the benchmark leaves it to whoever raised the limit.
var fixtures = []struct {
	name string
	w, h int
	png  bool
	// alpha puts a translucent patch in it, so that a PNG of it has an alpha channel
	// and decodes to NRGBA, which MyGo then converts to a second buffer.
	alpha bool
}{
	{"screenshot", 2880, 1800, true, false},
	{"photo", 8000, 6000, false, false},
	{"huge", 20000, 20000, true, false},
	{"hugealpha", 20000, 20000, true, true},
}

// painted is a picture made as it is read: a smooth sweep of colour, with the
// hard edges and flat areas of a screen, so that a PNG of it is small and a
// JPEG of it behaves like a photo's.
type painted struct {
	w, h  int
	alpha bool
}

func (p painted) ColorModel() color.Model { return color.NRGBAModel }
func (p painted) Bounds() image.Rectangle { return image.Rect(0, 0, p.w, p.h) }
func (p painted) At(x, y int) color.Color {
	switch {
	case (x/64+y/64)%7 == 0:
		a := uint8(255)
		if p.alpha {
			a = 200
		}
		return color.NRGBA{240, 240, 235, a}
	case x%97 < 3 || y%89 < 3:
		return color.NRGBA{30, 30, 40, 255}
	}
	return color.NRGBA{uint8(x * 255 / p.w), uint8(y * 255 / p.h), uint8((x + y) * 255 / (p.w + p.h)), 255}
}

func fixturePath(name string, isPNG bool) string {
	ext := "jpg"
	if isPNG {
		ext = "png"
	}
	return filepath.Join(os.Getenv("TRIZANO_PICTURE_FIXTURES"), name+"."+ext)
}

func TestWriteFixtures(t *testing.T) {
	if os.Getenv("TRIZANO_PICTURE_FIXTURES") == "" {
		t.Skip("TRIZANO_PICTURE_FIXTURES names the directory the benchmark's pictures are written to")
	}
	for _, f := range fixtures {
		path := fixturePath(f.name, f.png)
		if _, err := os.Stat(path); err == nil {
			continue
		}
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w := bufio.NewWriter(out)
		src := painted{f.w, f.h, f.alpha}
		if f.png {
			err = png.Encode(w, src)
		} else {
			// A photo has noise a PNG's flat areas do not: the encoder's job is the same.
			rgba := image.NewRGBA(src.Bounds())
			for y := range f.h {
				for x := range f.w {
					c := src.At(x, y).(color.NRGBA)
					n := uint8((x*7 ^ y*13) % 9)
					rgba.SetRGBA(x, y, color.RGBA{c.R ^ n, c.G ^ n, c.B ^ n, 255})
				}
			}
			err = jpeg.Encode(w, rgba, &jpeg.Options{Quality: 85})
		}
		if err == nil {
			err = w.Flush()
		}
		if err != nil {
			t.Fatal(err)
		}
		out.Close()
	}
}

// peak watches the process's memory while f runs once, and times it as it runs
// again, unwatched: the high-water marks of what
// the runtime has from the system (Sys), of the heap in use, and of the resident
// set of the process (VmHWM of /proc, where there is one), in MB.
func peak(f func()) (sys, heap, rss float64, took time.Duration) {
	runtime.GC()
	var stop atomic.Bool
	done := make(chan [2]uint64)
	go func() {
		var maxSys, maxHeap uint64
		var m runtime.MemStats
		for !stop.Load() {
			runtime.ReadMemStats(&m)
			maxSys, maxHeap = max(maxSys, m.Sys), max(maxHeap, m.HeapInuse)
			time.Sleep(2 * time.Millisecond)
		}
		done <- [2]uint64{maxSys, maxHeap}
	}()
	f()
	stop.Store(true)
	got := <-done
	sys, heap, rss = float64(got[0])/1e6, float64(got[1])/1e6, vmHWM()
	// The time is of a run no one watches: reading the memory stops the world.
	runtime.GC()
	start := time.Now()
	f()
	return sys, heap, rss, time.Since(start)
}

// vmHWM is the peak resident set of the process, in MB, or 0 where /proc has none.
func vmHWM() float64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, "VmHWM:"); ok {
			kb, _ := strconv.Atoi(strings.Fields(rest)[0])
			return float64(kb) / 1e3
		}
	}
	return 0
}

// BenchmarkDecode decodes each fixture the way the lightbox did before the limit
// ("whole", MyGo's DecodeBitmap) and the way it does now ("open", side 4096), and
// as a thumbnail of the timeline ("thumb"), and reports the peaks of its memory.
func BenchmarkDecode(b *testing.B) {
	if os.Getenv("TRIZANO_PICTURE_FIXTURES") == "" {
		b.Skip("TRIZANO_PICTURE_FIXTURES names the directory TestWriteFixtures wrote to")
	}
	for _, f := range fixtures {
		data, err := os.ReadFile(fixturePath(f.name, f.png))
		if err != nil {
			b.Fatal(err)
		}
		for _, way := range []string{"whole", "open", "thumb"} {
			b.Run(f.name+"/"+way, func(b *testing.B) {
				// The pictures whose bitmap would pass the 4 GB the experiments are
				// allowed are left for someone who has raised the limit.
				if way == "whole" && f.w*f.h*8 > 4<<30 && os.Getenv("TRIZANO_PICTURE_HUGE") == "" {
					b.Skip("decoded whole it takes 8 bytes a pixel at the peak: set TRIZANO_PICTURE_HUGE=1 under a memory limit")
				}
				var (
					size [2]int
					c    *ui.Context
				)
				ui.NewTester(func() { c = ui.Current() }, 10, 10)
				sys, heap, rss, took := peak(func() {
					switch way {
					case "whole":
						bm, err := ui.DecodeBitmap(data)
						if err != nil {
							b.Fatal(err)
						}
						size[0], size[1] = bm.Size()
					case "thumb":
						// The thumbnail of a strip of 256×208, as the timeline asks for it.
						img, err := Thumbnail(c, data, 256, 208)
						if err != nil {
							b.Fatal(err)
						}
						w, h := ui.ImageSize(img)
						size[0], size[1] = int(w), int(h)
					default:
						p, err := Open(c, data, 4096)
						if err != nil {
							b.Fatal(err)
						}
						w, h := ui.ImageSize(p.Source)
						size[0], size[1] = int(w), int(h)
					}
				})
				b.ReportMetric(sys, "sysMB")
				b.ReportMetric(heap, "heapMB")
				b.ReportMetric(rss, "rssMB")
				b.ReportMetric(float64(took.Milliseconds()), "ms")
				b.Logf("%s %s: %dx%d → %dx%d  sys %.0f MB  heap %.0f MB  rss %.0f MB  %v", f.name, way, f.w, f.h, size[0], size[1], sys, heap, rss, took)
			})
		}
	}
}
