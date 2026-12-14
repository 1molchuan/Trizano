//go:build !js

package markdown_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline"
	"github.com/1molchuan/trizano/native/fixture"
	"github.com/1molchuan/trizano/native/state"
)

func TestBrowserBuildLeavesGomathgoOut(t *testing.T) {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "list", "-deps", "-f", "{{.ImportPath}}", "./cmd/trizano-native")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "GOOS=js", "GOARCH=wasm")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if strings.Contains(string(out), "github.com/polestorm/gomathgo") {
		t.Error("browser build links gomathgo")
	}
}

func TestMathIsReadyOnFirstMessageFrame(t *testing.T) {
	tt := ui.NewTester(func() {
		theme.Use()
		settings.Use()
		m := state.New()
		act := fixture.NewInstant(m)
		key := state.SessionKey{Node: "home", Session: "s6"}
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { timeline.View(m, act, key, timeline.Hooks{}) })
	}, 900, 3000)
	defer tt.Close()
	if !tt.HasExactText("按拍摄时间排序，复杂度是 ￼，其中 ￼ 是照片数。") || tt.HasText("\\sum_") {
		t.Fatalf("first frame: %q", tt.Texts())
	}
}
