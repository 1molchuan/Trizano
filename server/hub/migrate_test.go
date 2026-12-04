package hub

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/1molchuan/1molchuan-code/server/internal/sysproc"
)

func TestMigrateLegacyDataDir(t *testing.T) {
	t.Run("moves legacy hub directory to default location", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		legacyDir := filepath.Join(home, ".1molchuan", "hub")
		if err := os.MkdirAll(legacyDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(legacyDir, "hub.db"), []byte("hub-state"), 0o600); err != nil {
			t.Fatal(err)
		}

		defaultDir := filepath.Join(home, ".trizano", "hub")
		if err := MigrateLegacyDataDir(defaultDir); err != nil {
			t.Fatalf("MigrateLegacyDataDir: %v", err)
		}

		got, err := os.ReadFile(filepath.Join(defaultDir, "hub.db"))
		if err != nil {
			t.Fatalf("read migrated file: %v", err)
		}
		if string(got) != "hub-state" {
			t.Fatalf("migrated content = %q, want %q", got, "hub-state")
		}
		if _, err := os.Stat(legacyDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("legacy dir still exists: err=%v", err)
		}
	})

	t.Run("returns error and does not move when legacy hub lock is held", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)

		legacyDir := filepath.Join(home, ".1molchuan", "hub")
		if err := os.MkdirAll(legacyDir, 0o700); err != nil {
			t.Fatal(err)
		}
		lockFile, err := os.OpenFile(filepath.Join(legacyDir, "hub.lock"), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer lockFile.Close()
		locked, err := sysproc.LockExclusive(lockFile)
		if err != nil || !locked {
			t.Fatalf("hold legacy lock: locked=%v err=%v", locked, err)
		}

		defaultDir := filepath.Join(home, ".trizano", "hub")
		if err := MigrateLegacyDataDir(defaultDir); err == nil {
			t.Fatal("expected error when legacy hub.lock is held")
		}
		if _, err := os.Stat(legacyDir); err != nil {
			t.Fatalf("legacy dir should remain in place: %v", err)
		}
		if _, err := os.Stat(defaultDir); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("default dir should not be created: err=%v", err)
		}
	})
}
