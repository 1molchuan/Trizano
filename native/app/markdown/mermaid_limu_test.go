//go:build !js

package markdown

// The behaviors of the desktop's diagrams, which limu lays out in this
// process (mermaid_limu.go), beside those of markdown_test.go (18 to 21):
//
// 24. A diagram of a closed fence is drawn by limu, in place of its source,
//     with its Chinese, its subgraph and its shapes: the picture has ink.
//     (TestMermaidLimuDrawsDiagram)
// 25. A diagram in error shows its source and where limu found fault, its
//     line and column. (TestMermaidSyntaxErrorTellsWhere)
// 26. A source past 32 KB or 1000 lines is not laid out, and says so.
//     (TestMermaidOverLimitIsNotLaidOut)
// 27. A layout that outlasts its time says so, and gives its slot back while
//     it still runs, so that the next diagram is laid out at once.
//     (TestMermaidTimeoutReleasesItsSlot)
// 28. The theme turning dark, or another palette, draws the diagram again in
//     the new theme's colors. (TestMermaidRecolorsWithTheme)
// 29. A diagram larger than the most it is shown at is shown smaller, whole
//     and drawn; one a tenth of its size is no longer to be read is refused.
//     (TestMermaidLargeIsShownWithinTheLimit)
// 30. The browser build leaves limu out. (TestBrowserBuildLeavesLimuOut)

import (
	"fmt"
	"image"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/1molchuan/trizano/native/app/theme"
)

// laid is a diagram rendered with the look it was rendered in.
type laid struct {
	svg  string
	look mermaidLook
}

// spyRender wraps the real render, recording what it rendered.
func spyRender(t *testing.T) func() []laid {
	var mu sync.Mutex
	var got []laid
	old := render
	render = func(code string, l mermaidLook) (string, error) {
		svg, err := old(code, l)
		mu.Lock()
		got = append(got, laid{svg, l})
		mu.Unlock()
		return svg, err
	}
	t.Cleanup(func() { render = old })
	return func() []laid {
		mu.Lock()
		defer mu.Unlock()
		return append([]laid(nil), got...)
	}
}

// inked reports whether the diagram's picture shows more than one color.
func inked(p *page, t *testing.T) bool {
	t.Helper()
	r, ok := p.Find("图表图像")
	if !ok {
		t.Fatalf("no diagram in %q", p.Texts())
	}
	img := p.Image()
	box := image.Rect(int(r.X), int(r.Y), int(r.X+r.W), int(r.Y+r.H)).Intersect(img.Bounds())
	first := img.RGBAAt(box.Min.X, box.Min.Y)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if img.RGBAAt(x, y) != first {
				return true
			}
		}
	}
	return false
}

func TestMermaidLimuDrawsDiagram(t *testing.T) {
	p := finished(t, "```mermaid\nflowchart TD\n  A[开始] --> B{检查}\n  subgraph 子图\n    B -->|是| C([完成])\n  end\n```")
	p.waitFor(t, "diagram", func() bool { return p.HasExactText("放大查看") })
	if p.HasText("开始") || p.HasText("渲染失败") || !inked(p, t) {
		t.Errorf("texts %q", p.Texts())
	}
}

func TestMermaidSyntaxErrorTellsWhere(t *testing.T) {
	p := finished(t, "```mermaid\ngraph TD\n  A-->B\n  B--\n```")
	p.waitFor(t, "failure", func() bool { return p.HasText("Mermaid 渲染失败：第 3 行第 6 列：") })
	if !p.HasText("B--") || p.HasExactText("放大查看") {
		t.Errorf("texts %q", p.Texts())
	}
}

func TestMermaidOverLimitIsNotLaidOut(t *testing.T) {
	var count int
	old := laidOut
	laidOut = func(code string, l mermaidLook) (string, error) { count++; return old(code, l) }
	t.Cleanup(func() { laidOut = old })
	for _, src := range []string{
		"graph TD\n" + strings.Repeat("A-->B\n", 6000),
		"graph TD\n" + strings.Repeat("\n", maxLines),
	} {
		if _, err := render(src, mermaidLook{}); err == nil || !strings.Contains(err.Error(), "不排版") {
			t.Errorf("%d bytes: %v", len(src), err)
		}
	}
	if count != 0 {
		t.Errorf("laid out %d", count)
	}
	if _, err := render("graph TD\n"+strings.Repeat("\n", maxLines-2)+"A-->B", mermaidLook{}); err != nil || count != 1 {
		t.Errorf("at the limit: %v, laid out %d", err, count)
	}
}

func TestMermaidTimeoutReleasesItsSlot(t *testing.T) {
	stuck := make(chan struct{})
	old, oldFor := laidOut, layoutFor
	laidOut = func(code string, l mermaidLook) (string, error) {
		if strings.Contains(code, "stuck") {
			<-stuck
		}
		return old(code, l)
	}
	layoutFor = 50 * time.Millisecond
	t.Cleanup(func() { close(stuck); laidOut, layoutFor = old, oldFor })
	errs := make(chan error, parallel)
	for i := range parallel {
		go func() { _, err := render(fmt.Sprintf("graph TD\n  stuck%d", i), mermaidLook{}); errs <- err }()
	}
	for range parallel {
		if err := <-errs; err == nil || !strings.Contains(err.Error(), "排版超过") {
			t.Errorf("stuck layout: %v", err)
		}
	}
	// Both layouts still run: the next one is laid out all the same.
	done := make(chan error, 1)
	go func() { _, err := render("graph TD\n  A-->B", mermaidLook{}); done <- err }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("next layout: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the next layout waits for a slot")
	}
}

func TestMermaidRecolorsWithTheme(t *testing.T) {
	rendered := spyRender(t)
	p := finished(t, "```mermaid\ngraph LR\n  Recolor-->B\n```")
	p.waitFor(t, "diagram", func() bool { return p.HasExactText("放大查看") })
	t.Cleanup(func() { theme.Current().Variant.Set(theme.Codex) })
	for i, change := range []func(){func() { p.SetDark(true) }, func() { theme.Current().Variant.Set(theme.Ember) }} {
		change()
		p.waitFor(t, "diagram again", func() bool { return len(rendered()) == i+2 })
		before, after := rendered()[i], rendered()[i+1]
		// What the shapes are filled with and the text drawn in, as the theme
		// gives them, written into the diagram.
		if before.look == after.look || before.svg == after.svg {
			t.Errorf("change %d: drawn alike", i)
		}
		for _, c := range []s.Color{after.look.surface, after.look.fg} {
			if hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B); !strings.Contains(after.svg, hex) {
				t.Errorf("change %d: no %s in %.300s", i, hex, after.svg)
			}
		}
	}
}

func TestMermaidLargeIsShownWithinTheLimit(t *testing.T) {
	chain := func(n int) string {
		var b strings.Builder
		b.WriteString("```mermaid\ngraph TD\n")
		for i := range n {
			fmt.Fprintf(&b, "  N%d --> N%d\n", i, i+1)
		}
		b.WriteString("```")
		return b.String()
	}
	// Some 5000 high: a quarter of it is shown.
	p := finished(t, chain(60))
	p.waitFor(t, "diagram", func() bool { return p.HasExactText("放大查看") })
	if r, _ := p.Find("图表图像"); r.H > shownMax || r.H < shownMax-1 || !inked(p, t) {
		t.Errorf("shown %v", r)
	}
	// Eighty thousand high: a hundredth.
	p = finished(t, chain(900))
	p.waitFor(t, "refusal", func() bool { return p.HasText("Mermaid 渲染失败：图表太大") })
}

func TestBrowserBuildLeavesLimuOut(t *testing.T) {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/trizano-native")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if strings.Contains(string(out), "firede/limu") {
		t.Error("the browser build links limu")
	}
}
