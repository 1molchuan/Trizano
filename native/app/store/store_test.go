//go:build !js

package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFileSurvivesReopenAndMergesWrites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "dir", "storage.json")
	report := func(err error) { t.Error(err) }
	f := openAt(p, report).Local.(*file)
	for i := range 100 {
		f.Set("trizano:settings:v1", string(rune('a'+i%26)))
	}
	f.Set("other", "x")
	f.Remove("other")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		f.mu.Lock()
		writes := f.writes
		f.mu.Unlock()
		if writes > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nothing was written")
		}
	}
	time.Sleep(2 * flushAfter)
	f.mu.Lock()
	writes := f.writes
	f.mu.Unlock()
	if writes != 1 {
		t.Fatalf("102 changes made %d writes", writes)
	}
	if info, err := os.Stat(p); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("file %v, mode %v", err, info.Mode())
	}
	g := openAt(p, report).Local
	if v, _ := g.Get("trizano:settings:v1"); v != "v" {
		t.Fatalf("read back %q, want the last of the writes", v)
	}
	if _, ok := g.Get("other"); ok {
		t.Fatal("a removed key came back")
	}
}
