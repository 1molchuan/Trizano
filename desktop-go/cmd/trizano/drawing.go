package main

import (
	"errors"
	"os"
	"path/filepath"

	appshell "github.com/1molchuan/trizano/native/app/shell"
)

// defaultDrawing is how the app draws until the person chooses, by system.
// On Windows the CPU: Direct3D's device and driver kept about 95 MiB more of a
// window that draws on the CPU, which drew a 1920×1200 window smoothly on an
// integrated GPU's laptop. Elsewhere the GPU, as MyGo does, until the CPU is
// measured there on a real machine: Retina and 4K screens are where it draws
// slowest.
func defaultDrawing(goos string) appshell.Drawing {
	if goos == "windows" {
		return appshell.DrawCPU
	}
	return appshell.DrawGPU
}

// drawingFile, beside hubs.json, keeps how the person chose the app draws:
// "cpu" or "gpu", none until they choose. The shell reads it before MyGo makes
// a window, and alone writes it, which it could not do in the client's
// storage.json, the store of the window's view, which writes the file whole
// as its settings change.
const drawingFile = "drawing"

// chosenDrawing is how the app draws from this start: as kept in dataDir, or
// else the system's default.
func chosenDrawing(dataDir, goos string) (appshell.Drawing, error) {
	data, err := os.ReadFile(filepath.Join(dataDir, drawingFile))
	if errors.Is(err, os.ErrNotExist) {
		return defaultDrawing(goos), nil
	}
	return appshell.Drawing(data), err
}

// keepDrawing keeps d in dataDir.
func keepDrawing(dataDir string, d appshell.Drawing) error {
	return os.WriteFile(filepath.Join(dataDir, drawingFile), []byte(d), 0o600)
}

// useDrawing has MyGo draw as chosen, the system's default being def, which
// it must be told before it makes the first window: MYGO_GPU=0 draws on the
// CPU, and without it MyGo draws with the GPU. A MYGO_GPU the environment set
// stays, over the choice.
func useDrawing(chosen, def appshell.Drawing) appshell.Render {
	r := appshell.Render{Chosen: chosen, Default: def, Using: appshell.DrawGPU}
	v, set := os.LookupEnv("MYGO_GPU")
	if !set && chosen == appshell.DrawCPU {
		os.Setenv("MYGO_GPU", "0")
		v = "0"
	}
	r.Forced = set
	if v == "0" {
		r.Using = appshell.DrawCPU
	}
	return r
}
