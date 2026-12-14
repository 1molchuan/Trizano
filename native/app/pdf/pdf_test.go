//go:build !js

package pdf_test

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/pdf"
	pdfworker "github.com/1molchuan/trizano/native/app/pdf/worker"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == "pdf-worker" {
		cacheBase := ""
		if len(os.Args) >= 3 {
			cacheBase = os.Args[2]
		}
		if err := pdfworker.Serve(os.Stdin, os.Stdout, cacheBase); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}

	tmp, err := os.MkdirTemp("", "pdf-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(tmp, "config"))
	pdf.WorkerSubcommand = "pdf-worker"
	pdf.CacheDir = filepath.Join(tmp, "pdfium-cache")

	code := m.Run()
	os.RemoveAll(tmp)
	os.Exit(code)
}

type bytesSource struct{ data []byte }

func (b *bytesSource) Size() int64 { return int64(len(b.data)) }

func (b *bytesSource) ReadAt(_ context.Context, offset int64, length int) ([]byte, error) {
	if offset >= int64(len(b.data)) || length == 0 {
		return nil, nil
	}
	end := min(offset+int64(length), int64(len(b.data)))
	return b.data[offset:end], nil
}

func hasNonWhitePixels(img *image.RGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 250 || c.G < 250 || c.B < 250 {
				return true
			}
		}
	}
	return false
}

// 1. Subprocess protocol: open embedded sample PDF, verify page count and page
// sizes, and confirm page 1 renders non-background pixels.
func TestWorkerProtocol(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	doc, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	pages := doc.Pages()
	want := []pdf.PageSize{
		{Width: 595, Height: 842},
		{Width: 842, Height: 595},
		{Width: 595, Height: 842},
		{Width: 595, Height: 842},
	}
	if len(pages) != len(want) {
		t.Fatalf("page count = %d, want %d", len(pages), len(want))
	}
	for i, w := range want {
		if math.Abs(pages[i].Width-w.Width) > 1 || math.Abs(pages[i].Height-w.Height) > 1 {
			t.Errorf("page %d size = %.1fx%.1f, want %.1fx%.1f", i+1, pages[i].Width, pages[i].Height, w.Width, w.Height)
		}
	}

	img, err := doc.Render(ctx, 0, 595, 842)
	if err != nil {
		t.Fatalf("Render page 1: %v", err)
	}
	if img.Bounds().Dx() < 100 || img.Bounds().Dy() < 100 {
		t.Fatalf("unexpected image bounds: %v", img.Bounds())
	}
	if !hasNonWhitePixels(img) {
		t.Fatal("rendered page 1 contains only white pixels")
	}
}

// buildLargeImagePDF generates a multi-page PDF where each page embeds a raw
// RGB image XObject so the file is several megabytes (> 2 MiB threshold).
func buildLargeImagePDF(pageCount, imgW, imgH int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")

	// Objects: 1=Catalog, 2=Pages; per page i: pageObj=3+3*i, contentObj=4+3*i, imgObj=5+3*i.
	totalObjs := 2 + 3*pageCount
	offsets := make([]int, totalObjs+1)

	writeObj := func(id int, fn func()) {
		offsets[id] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", id)
		fn()
		buf.WriteString("\nendobj\n")
	}

	writeObj(1, func() { buf.WriteString("<< /Type /Catalog /Pages 2 0 R >>") })
	writeObj(2, func() {
		var kids strings.Builder
		for i := range pageCount {
			if i > 0 {
				kids.WriteByte(' ')
			}
			fmt.Fprintf(&kids, "%d 0 R", 3+i)
		}
		fmt.Fprintf(&buf, "<< /Type /Pages /Kids [%s] /Count %d >>", kids.String(), pageCount)
	})

	// Emit all compact page/content dictionaries first, followed by the large
	// image streams, as standard PDF writers do.
	rgbLen := imgW * imgH * 3
	for i := range pageCount {
		pageID := 3 + i
		contentID := 3 + pageCount + i
		imgID := 3 + 2*pageCount + i
		writeObj(pageID, func() {
			fmt.Fprintf(&buf,
				"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R /Resources << /XObject << /Im0 %d 0 R >> >> >>",
				contentID, imgID,
			)
		})
	}
	for i := range pageCount {
		contentID := 3 + pageCount + i
		stream := "q 400 0 0 400 97 220 cm /Im0 Do Q"
		writeObj(contentID, func() {
			fmt.Fprintf(&buf, "<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream)
		})
	}
	for i := range pageCount {
		imgID := 3 + 2*pageCount + i
		writeObj(imgID, func() {
			fmt.Fprintf(&buf,
				"<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Length %d >>\nstream\n",
				imgW, imgH, rgbLen,
			)
			// Distinct non-white RGB pattern per page.
			row := make([]byte, imgW*3)
			r := byte(40 + (i*7)%180)
			g := byte(80 + (i*11)%140)
			b := byte(160)
			for x := range imgW {
				row[3*x], row[3*x+1], row[3*x+2] = r, g, b
			}
			for range imgH {
				buf.Write(row)
			}
			buf.WriteString("\nendstream")
		})
	}

	xrefPos := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", totalObjs+1)
	buf.WriteString("0000000000 65535 f \n")
	for id := 1; id <= totalObjs; id++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjs+1, xrefPos)
	return buf.Bytes()
}

// 2. On-demand reading: a multi-MB PDF with images on dozens of pages opens and
// renders page 1 using only HTTP Range requests and far less than 1/5 of the
// file's total bytes.
func TestOnDemandRangeRead(t *testing.T) {
	data := buildLargeImagePDF(40, 200, 200)
	if len(data) < 4<<20 {
		t.Fatalf("generated PDF too small: %d bytes", len(data))
	}

	var mu sync.Mutex
	var reqMethods []string
	var getRanges []string
	modTime := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		reqMethods = append(reqMethods, r.Method)
		if r.Method == http.MethodGet {
			getRanges = append(getRanges, r.Header.Get("Range"))
		}
		mu.Unlock()
		w.Header().Set("ETag", fmt.Sprintf(`W/"%d-%d"`, len(data), modTime.UnixNano()))
		http.ServeContent(w, r, "large.pdf", modTime, bytes.NewReader(data))
	}))
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	src, err := pdf.OpenRangeSource(ctx, srv.Client(), srv.URL+"/large.pdf")
	if err != nil {
		t.Fatalf("OpenRangeSource: %v", err)
	}
	doc, err := pdf.Open(ctx, src)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer doc.Close()

	if len(doc.Pages()) != 40 {
		t.Fatalf("pages = %d, want 40", len(doc.Pages()))
	}
	img, err := doc.Render(ctx, 0, 400, 560)
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !hasNonWhitePixels(img) {
		t.Fatal("rendered page 1 has no image pixels")
	}

	mu.Lock()
	methods := append([]string(nil), reqMethods...)
	ranges := append([]string(nil), getRanges...)
	mu.Unlock()
	if len(ranges) == 0 {
		t.Fatal("expected HTTP GET Range requests, got none")
	}
	for i, m := range methods {
		if m != http.MethodGet {
			t.Errorf("request #%d method = %q, want GET only (no HEAD RTT)", i, m)
		}
	}
	for i, rh := range ranges {
		if !strings.HasPrefix(rh, "bytes=") {
			t.Errorf("GET #%d missing Range header: %q", i, rh)
		}
	}
	// Parallel head + tail 256 KiB ranges open and render page 1 in 2 requests;
	// cap at 4 to catch regressions to small sequential reads or extra HEAD RTTs.
	const maxReqs = 4
	if len(ranges) > maxReqs {
		t.Fatalf("issued %d HTTP requests, want <= %d: %v", len(ranges), maxReqs, ranges)
	}
	limit := src.Size() / 5
	if src.BytesRead() >= limit {
		t.Fatalf("fetched %d bytes out of %d (>= 1/5 limit %d)", src.BytesRead(), src.Size(), limit)
	}
}

// 3. UI behaviors via ui.Tester: initial "1 / N", scroll updates page number,
// page input jumps, zoom enlarges page, file version change reloads, and
// unreadable file shows error plus fallback button.
func TestViewerUI(t *testing.T) {
	var (
		m        *state.App
		act      state.Actions
		ver      *ui.Signal[int]
		fallback bool
	)
	tt := ui.NewTester(func() {
		theme.Use()
		m = state.New()
		act = fixture.NewInstant(m)
		ver = ui.NewSignal(0)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			pdf.View(act, pdf.Options{
				Src: func() string {
					return fmt.Sprintf("/nodes/mac-mini/raw?workspace=workspaces%%2Ftrizano&path=docs%%2Fspec.pdf&v=%d", ver.Get())
				},
				Version:       ver.Get,
				Title:         "spec.pdf",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() { fallback = true },
			})
		})
	}, 900, 700)
	tt.SetLocale(theme.Locale)
	t.Cleanup(func() {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("read once: %v", u)
		}
		tt.Close()
	})

	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("1 / 4") {
		t.Fatalf("initial page indicator missing: %q", tt.Texts())
	}

	// Scroll down through the document and verify the page indicator updates.
	listBox, ok := tt.Find("PDF预览")
	if !ok {
		t.Fatalf("pdf list not found: %q", tt.Texts())
	}
	mid := ui.Point{X: listBox.X + listBox.W/2, Y: listBox.Y + listBox.H/2}
	for range 8 {
		tt.Scroll(mid, 0, 400)
		tt.Frame()
	}
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("1 / 4") {
		t.Fatalf("page indicator did not advance after scrolling: %q", tt.Texts())
	}

	// Click the page indicator, type "3", press Enter -> jumps to page 3.
	if err := tt.Click("页码"); err != nil {
		t.Fatalf("click page pill: %v", err)
	}
	tt.Frame()
	tt.Type("3")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("3 / 4") {
		t.Fatalf("expected 3 / 4 after jump, got %q", tt.Texts())
	}

	// Zoom in -> page box width increases.
	beforeBox, ok := tt.Find("第 3 页")
	if !ok {
		t.Fatalf("page 3 box not found: %q", tt.Texts())
	}
	if err := tt.Click("放大"); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Advance(300 * time.Millisecond)
	afterBox, ok := tt.Find("第 3 页")
	if !ok {
		t.Fatalf("page 3 box missing after zoom: %q", tt.Texts())
	}
	if afterBox.W <= beforeBox.W {
		t.Fatalf("page width did not grow on zoom in: before=%v after=%v", beforeBox.W, afterBox.W)
	}

	// File changes on disk (6-page PDF) and version increments -> reloads and keeps page 3.
	v2 := fixture.BuildSimplePDF([][2]float64{
		{595, 842}, {595, 842}, {595, 842}, {595, 842}, {595, 842}, {595, 842},
	}, "Reloaded Spec")
	fixture.SetFile(act, "mac-mini", "workspaces/trizano", "docs/spec.pdf", string(v2))
	ver.Set(1)
	tt.Advance(500 * time.Millisecond)
	if !tt.HasText("3 / 6") {
		t.Fatalf("expected reload to keep page 3 of 6, got %q", tt.Texts())
	}

	// Unreadable file shows error text and fallback button.
	errTT := ui.NewTester(func() {
		theme.Use()
		m2 := state.New()
		act2 := fixture.NewInstant(m2)
		fixture.SetFile(act2, "mac-mini", "workspaces/trizano", "docs/spec.pdf", "not a valid pdf file")
		v := ui.NewSignal(0)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			pdf.View(act2, pdf.Options{
				Src:           func() string { return "/nodes/mac-mini/raw?workspace=workspaces%2Ftrizano&path=docs%2Fspec.pdf" },
				Version:       v.Get,
				Title:         "spec.pdf",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() { fallback = true },
			})
		})
	}, 900, 700)
	errTT.SetLocale(theme.Locale)
	defer errTT.Close()

	errTT.Advance(300 * time.Millisecond)
	if !errTT.HasText("不是有效的 PDF 文件") {
		t.Fatalf("expected error message for broken PDF, got %q", errTT.Texts())
	}
	if _, ok := errTT.Find("重试"); !ok {
		t.Fatalf("expected Retry button on error view, got %q", errTT.Texts())
	}
	if err := errTT.Click("用本机默认程序打开"); err != nil {
		t.Fatalf("click fallback button: %v; texts %q", err, errTT.Texts())
	}
	if !fallback {
		t.Fatal("fallback callback did not fire")
	}
}

// Visible pages exceeding maxBitmapBytes are never evicted and do not thrash.
func TestVisiblePagesDoNotThrashCache(t *testing.T) {
	oldCap := *pdf.TestMaxBitmapBytes
	*pdf.TestMaxBitmapBytes = 100 << 10 // 100 KiB: far smaller than two zoomed pages combined
	var renders int
	*pdf.TestOnPageRendered = func(int) { renders++ }
	t.Cleanup(func() {
		*pdf.TestMaxBitmapBytes = oldCap
		*pdf.TestOnPageRendered = nil
	})

	// Tall viewport so two zoomed pages are visible simultaneously.
	tt := ui.NewTester(func() {
		theme.Use()
		m := state.New()
		act := fixture.NewInstant(m)
		v := ui.NewSignal(0)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			pdf.View(act, pdf.Options{
				Src:           func() string { return "/nodes/mac-mini/raw?workspace=workspaces%2Ftrizano&path=docs%2Fspec.pdf" },
				Version:       v.Get,
				Title:         "spec.pdf",
				FallbackLabel: "用本机默认程序打开",
				Fallback:      func() {},
			})
		})
	}, 900, 1600)
	tt.SetLocale(theme.Locale)
	t.Cleanup(tt.Close)

	tt.Advance(500 * time.Millisecond)
	if err := tt.Click("放大"); err != nil {
		t.Fatalf("click zoom in: %v", err)
	}
	tt.Advance(500 * time.Millisecond)

	p1, ok1 := tt.Find("第 1 页")
	p2, ok2 := tt.Find("第 2 页")
	if !ok1 || !ok2 {
		t.Fatalf("expected pages 1 and 2 visible together: ok1=%v ok2=%v", ok1, ok2)
	}
	// Verify both visible pages rendered actual non-uniform image pixels.
	img := tt.Image()
	for name, r := range map[string]ui.Rect{"page 1": p1, "page 2": p2} {
		box := image.Rect(int(r.X)+4, int(r.Y)+4, int(r.X+r.W)-4, int(r.Y+r.H)-4).Intersect(img.Bounds())
		first := img.RGBAAt(box.Min.X, box.Min.Y)
		inked := false
		for y := box.Min.Y; y < box.Max.Y && !inked; y += 2 {
			for x := box.Min.X; x < box.Max.X; x += 2 {
				if img.RGBAAt(x, y) != first {
					inked = true
					break
				}
			}
		}
		if !inked {
			t.Fatalf("%s has no rendered bitmap pixels (evicted?)", name)
		}
	}

	settled := renders
	if settled == 0 {
		t.Fatal("expected renders > 0")
	}
	// Advance more frames: render count must stay flat (no eviction thrash loop).
	for range 5 {
		tt.Advance(200 * time.Millisecond)
	}
	if renders != settled {
		t.Fatalf("cache thrashing: renders grew from %d to %d after settling", settled, renders)
	}
}

// 4. Worker exits after idle timeout and restarts cleanly when opening the same
// file again.
func TestWorkerIdleExitAndRestart(t *testing.T) {
	oldIdle := pdf.IdleTimeout
	pdf.IdleTimeout = 200 * time.Millisecond
	t.Cleanup(func() { pdf.IdleTimeout = oldIdle })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	doc1, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	pid1 := pdf.WorkerPID()
	if pid1 == 0 {
		t.Fatal("expected running worker PID after Open")
	}
	if _, err := doc1.Render(ctx, 0, 300, 420); err != nil {
		t.Fatalf("first Render: %v", err)
	}
	doc1.Close()

	deadline := time.Now().Add(5 * time.Second)
	for pdf.WorkerPID() != 0 && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if pid := pdf.WorkerPID(); pid != 0 {
		t.Fatalf("worker still alive (pid %d) after idle timeout", pid)
	}

	doc2, err := pdf.Open(ctx, &bytesSource{fixture.SamplePDF()})
	if err != nil {
		t.Fatalf("second Open after idle exit: %v", err)
	}
	defer doc2.Close()

	pid2 := pdf.WorkerPID()
	if pid2 == 0 || pid2 == pid1 {
		t.Fatalf("expected new worker PID after restart, got %d (previous %d)", pid2, pid1)
	}
	img, err := doc2.Render(ctx, 0, 300, 420)
	if err != nil {
		t.Fatalf("second Render: %v", err)
	}
	if !hasNonWhitePixels(img) {
		t.Fatal("restarted worker rendered blank page")
	}

	// Race window: idle stop marks idleStopped and closes stdin before the OS
	// process finishes exiting; a render on the open doc must transparently
	// restart a fresh worker instead of reporting ErrWorkerExited.
	pdf.TriggerIdleStopForTest()
	img2, err := doc2.Render(ctx, 1, 420, 300)
	if err != nil {
		t.Fatalf("Render racing with idle stop: %v", err)
	}
	if !hasNonWhitePixels(img2) {
		t.Fatal("restarted worker rendered blank page after idle race")
	}
	if pid3 := pdf.WorkerPID(); pid3 == 0 || pid3 == pid2 {
		t.Fatalf("expected fresh worker PID after idle race, got %d (previous %d)", pid3, pid2)
	}
}

// 5. Browser wasm build leaves go-pdfium and wazero out completely.
func TestBrowserBuildLeavesPDFOut(t *testing.T) {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/trizano-native")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	deps := string(out)
	if strings.Contains(deps, "klippa-app/go-pdfium") {
		t.Error("the browser build links go-pdfium")
	}
	if strings.Contains(deps, "tetratelabs/wazero") {
		t.Error("the browser build links wazero")
	}
}
