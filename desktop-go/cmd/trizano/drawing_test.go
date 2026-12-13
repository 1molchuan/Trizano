package main

import (
	"os"
	"testing"

	appshell "github.com/1molchuan/trizano/native/app/shell"
)

// TestDrawingDefaultsBySystem: until the person chooses, Windows draws on the
// CPU and macOS and Linux with the GPU; a choice kept is what the next start
// reads.
func TestDrawingDefaultsBySystem(t *testing.T) {
	dir := t.TempDir()
	for goos, want := range map[string]appshell.Drawing{"windows": appshell.DrawCPU, "darwin": appshell.DrawGPU, "linux": appshell.DrawGPU} {
		if got, err := chosenDrawing(dir, goos); err != nil || got != want {
			t.Errorf("%s draws %q (%v), want %q", goos, got, err, want)
		}
	}
	if err := keepDrawing(dir, appshell.DrawGPU); err != nil {
		t.Fatal(err)
	}
	if got, err := chosenDrawing(dir, "windows"); err != nil || got != appshell.DrawGPU {
		t.Errorf("Windows, the GPU chosen, draws %q (%v)", got, err)
	}
}

// TestUseDrawingSetsMyGoGPU: the CPU chosen sets MYGO_GPU=0, the GPU sets
// nothing, and a MYGO_GPU the environment set stays and decides.
func TestUseDrawingSetsMyGoGPU(t *testing.T) {
	unset := func() {
		t.Setenv("MYGO_GPU", "")
		os.Unsetenv("MYGO_GPU")
	}
	for _, c := range []struct {
		env     string
		set     bool
		chosen  appshell.Drawing
		wantEnv string
		want    appshell.Render
	}{
		{chosen: appshell.DrawCPU, wantEnv: "0", want: appshell.Render{Chosen: appshell.DrawCPU, Default: appshell.DrawCPU, Using: appshell.DrawCPU}},
		{chosen: appshell.DrawGPU, want: appshell.Render{Chosen: appshell.DrawGPU, Default: appshell.DrawCPU, Using: appshell.DrawGPU}},
		{set: true, env: "1", chosen: appshell.DrawCPU, wantEnv: "1", want: appshell.Render{Chosen: appshell.DrawCPU, Default: appshell.DrawCPU, Using: appshell.DrawGPU, Forced: true}},
		{set: true, env: "0", chosen: appshell.DrawGPU, wantEnv: "0", want: appshell.Render{Chosen: appshell.DrawGPU, Default: appshell.DrawCPU, Using: appshell.DrawCPU, Forced: true}},
	} {
		unset()
		if c.set {
			t.Setenv("MYGO_GPU", c.env)
		}
		got := useDrawing(c.chosen, appshell.DrawCPU)
		v, set := os.LookupEnv("MYGO_GPU")
		if got != c.want || v != c.wantEnv || set != (c.wantEnv != "") {
			t.Errorf("MYGO_GPU %q (set %v), %q chosen: %+v, MYGO_GPU %q (set %v); want %+v, %q", c.env, c.set, c.chosen, got, v, set, c.want, c.wantEnv)
		}
	}
}
