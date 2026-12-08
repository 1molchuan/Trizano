//go:build !js

package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// flushAfter is how long the first change waits for more before the file is
	// written: a slider dragged or a list marked read changes dozens of values
	// in a few hundred milliseconds, while the wait loses little on a crash.
	flushAfter = 250 * time.Millisecond
	// toastTime is how long a failed write stays on screen; long enough to read.
	toastTime = 8 * time.Second
)

// Path is the file of the local area when the program that runs the client
// sets it before the store is opened, as the desktop app does to keep it
// beside its other data; "" is the default file.
var Path string

// path is the file of the local area: Path, or by default one beside the
// credentials in the directory of this client alone.
func path() (string, error) {
	if Path != "" {
		return Path, nil
	}
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "top.onemolchuan.code.native", "storage.json"), err
}

// Open opens the store of this device. A file that cannot be read or is not a
// JSON object of strings stops the program; a write that fails later goes to
// report.
func Open(report func(error)) *Store {
	p, err := path()
	if err != nil {
		panic(err)
	}
	return openAt(p, report)
}

func openAt(p string, report func(error)) *Store {
	f := &file{path: p, report: report, values: map[string]string{}}
	data, err := os.ReadFile(p)
	if err == nil {
		err = json.Unmarshal(data, &f.values)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		panic(err)
	}
	return &Store{Local: f, Session: new(Memory), flush: f.Flush}
}

// file is the local area, kept in memory and written whole, a moment after the
// first change that is not written yet.
type file struct {
	path   string
	report func(error)

	mu     sync.Mutex
	values map[string]string
	timer  *time.Timer
	// writes counts the files written.
	writes int
}

func (f *file) Get(key string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.values[key]
	return v, ok
}

func (f *file) Set(key, value string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.values[key] = value
	f.schedule()
}

func (f *file) Remove(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.values, key)
	f.schedule()
}

// Watch does nothing: nothing else writes the file while the program runs.
func (f *file) Watch(func(string)) {}

// schedule arms the write unless one is already waiting. f.mu is held.
func (f *file) schedule() {
	if f.timer == nil {
		f.timer = time.AfterFunc(flushAfter, func() {
			if err := f.Flush(); err != nil {
				f.report(err)
			}
		})
	}
}

// Flush writes the file now if there is a change waiting for it.
func (f *file) Flush() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.timer == nil {
		return nil
	}
	f.timer.Stop()
	f.timer = nil
	data, err := json.Marshal(f.values)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return err
	}
	// A file made by CreateTemp is 0600; renaming it replaces the old one whole.
	t, err := os.CreateTemp(filepath.Dir(f.path), ".storage-*.json")
	if err != nil {
		return err
	}
	_, err = t.Write(data)
	if err := errors.Join(err, t.Close()); err != nil {
		os.Remove(t.Name())
		return err
	}
	f.writes++
	return os.Rename(t.Name(), f.path)
}
