// Package store is where the client keeps what it remembers on this device:
// string values under string keys, in the two lifetimes the web page has.
//
// Local lasts. On the desktop it is one file in the user's config directory
// (a JSON object of key to string), in the browser the page's localStorage.
// Session lasts as long as the window, as the page's sessionStorage does.
//
// In the browser the keys and values are the ones the web page writes under
// the same names, and the page at / and the one at /native/ share the origin's
// localStorage, so a setting changed in one applies in the other.
package store

import (
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Area is one of the two stores. Its methods may be called from any goroutine.
type Area interface {
	Get(key string) (value string, ok bool)
	Set(key, value string)
	Remove(key string)
	// Watch calls fn, on a goroutine of its own, when another page changes the
	// area, with the key it changed, or "" when it cleared the area. Only the
	// browser's local area has other pages.
	Watch(fn func(key string))
}

// Store is the two areas.
type Store struct {
	Local, Session Area
	// flush writes what Local still holds to where it lives.
	flush func() error
}

// Flush writes what is waiting to be written, for the program to call before
// it exits.
func (s *Store) Flush() error {
	if s.flush == nil {
		return nil
	}
	return s.flush()
}

// NewMemory makes a store that keeps everything in memory, for tests.
func NewMemory() *Store { return &Store{Local: new(Memory), Session: new(Memory)} }

// Memory is an Area held in memory.
type Memory struct {
	mu       sync.Mutex
	values   map[string]string
	watchers []func(string)
}

func (m *Memory) Get(key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.values[key]
	return v, ok
}

func (m *Memory) Set(key, value string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.values == nil {
		m.values = map[string]string{}
	}
	m.values[key] = value
}

func (m *Memory) Remove(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, key)
}

func (m *Memory) Watch(fn func(string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.watchers = append(m.watchers, fn)
}

// Elsewhere changes a value as another page would and tells the watchers; an
// empty value removes the key.
func (m *Memory) Elsewhere(key, value string) {
	if value == "" {
		m.Remove(key)
	} else {
		m.Set(key, value)
	}
	m.mu.Lock()
	ws := append([]func(string){}, m.watchers...)
	m.mu.Unlock()
	for _, fn := range ws {
		fn(key)
	}
}

var (
	useOnce sync.Once
	shared  *Store
)

// Use returns the store of this process, opening it on the first call. It must
// be called while a window's view is made: a write that fails later shows as
// that window's error toast.
func Use() *Store {
	useOnce.Do(func() {
		c := ui.Current()
		shared = Open(func(err error) {
			c.Post(func() {
				c.AddToast(ui.Toast{Description: fmt.Sprintf("无法保存本机设置：%v", err), Type: "error", Timeout: toastTime})
			})
		})
	})
	return shared
}
