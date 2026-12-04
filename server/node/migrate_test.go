package node

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/1molchuan/1molchuan-code/server/internal/sysproc"
)

func TestMigrateLegacyRoot(t *testing.T) {
	t.Run("moves legacy node root and removes empty legacy parent", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		legacyParent := filepath.Join(home, ".1molchuan")
		legacyRoot := filepath.Join(legacyParent, "node")
		if err := os.MkdirAll(legacyRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyRoot, "state.db"), []byte("node-state"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(legacyParent, "bin", "x"), 0o700); err != nil {
			t.Fatal(err)
		}

		layout, err := DefaultLayout()
		if err != nil {
			t.Fatal(err)
		}
		legacyRunning, err := MigrateLegacyRoot(layout)
		if err != nil {
			t.Fatalf("MigrateLegacyRoot: %v", err)
		}
		if legacyRunning {
			t.Fatal("legacyRunning = true, want false")
		}

		got, err := os.ReadFile(filepath.Join(layout.Root, "state.db"))
		if err != nil {
			t.Fatalf("read migrated state.db: %v", err)
		}
		if string(got) != "node-state" {
			t.Fatalf("migrated state.db = %q, want %q", got, "node-state")
		}
		if _, err := os.Stat(legacyParent); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("legacy parent %s should be removed: err=%v", legacyParent, err)
		}
	})

	t.Run("returns legacyRunning and does not move when legacy node lock is held", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		legacyRoot := filepath.Join(home, ".1molchuan", "node")
		runDir := filepath.Join(legacyRoot, "run")
		if err := os.MkdirAll(runDir, 0o700); err != nil {
			t.Fatal(err)
		}
		lockFile, err := os.OpenFile(filepath.Join(runDir, "node.lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer lockFile.Close()
		locked, err := sysproc.LockExclusive(lockFile)
		if err != nil || !locked {
			t.Fatalf("hold legacy node lock: locked=%v err=%v", locked, err)
		}

		layout, err := DefaultLayout()
		if err != nil {
			t.Fatal(err)
		}
		legacyRunning, err := MigrateLegacyRoot(layout)
		if err != nil {
			t.Fatalf("MigrateLegacyRoot: %v", err)
		}
		if !legacyRunning {
			t.Fatal("legacyRunning = false, want true")
		}
		if _, err := os.Stat(legacyRoot); err != nil {
			t.Fatalf("legacy root should remain in place: %v", err)
		}
		if _, err := os.Stat(layout.Root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("new root should not exist: err=%v", err)
		}
	})
}
