package node

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func legacyLayout() (Layout, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Layout{}, err
	}
	return Layout{Root: filepath.Join(home, ".1molchuan", "node")}, nil
}

// MigrateLegacyRoot moves ~/.1molchuan/node to ~/.trizano/node when layout
// points at the default node location and the new directory does not exist yet.
// It returns legacyRunning=true without moving anything when a legacy daemon
// still holds ~/.1molchuan/node/run/node.lock.
func MigrateLegacyRoot(layout Layout) (legacyRunning bool, err error) {
	defaultLayout, err := DefaultLayout()
	if err != nil {
		return false, err
	}
	if !samePath(layout.Root, defaultLayout.Root) {
		return false, nil
	}
	legacy, err := legacyLayout()
	if err != nil {
		return false, err
	}

	if _, err := os.Stat(defaultLayout.Root); err == nil {
		if _, lerr := os.Stat(legacy.Root); lerr == nil {
			slog.Warn("both new and legacy node state directories exist; using the new one", "new", defaultLayout.Root, "legacy", legacy.Root)
		}
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	if _, err := os.Stat(legacy.Root); errors.Is(err, os.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}

	running, err := daemonRunning(legacy)
	if err != nil {
		return false, err
	}
	if running {
		return true, nil
	}

	if err := os.MkdirAll(filepath.Dir(defaultLayout.Root), 0o700); err != nil {
		return false, err
	}
	if err := renameWithRetry(legacy.Root, defaultLayout.Root); err != nil {
		return false, err
	}
	slog.Info("migrated legacy node state directory", "from", legacy.Root, "to", defaultLayout.Root)

	// Best-effort cleanup of ~/.1molchuan/bin and empty ~/.1molchuan.
	legacyParent := filepath.Dir(legacy.Root)
	legacyBin := filepath.Join(legacyParent, "bin")
	if err := os.RemoveAll(legacyBin); err != nil {
		slog.Warn("remove legacy node bin directory", "dir", legacyBin, "err", err)
	}
	if entries, err := os.ReadDir(legacyParent); err != nil {
		slog.Warn("read legacy directory", "dir", legacyParent, "err", err)
	} else if len(entries) == 0 {
		if err := os.Remove(legacyParent); err != nil {
			slog.Warn("remove empty legacy directory", "dir", legacyParent, "err", err)
		}
	}
	return false, nil
}

// renameWithRetry retries os.Rename with exponential backoff (starting at 50ms,
// capped at 5s total) to tolerate a recently exited legacy daemon still closing
// its node.log handle on Windows.
func renameWithRetry(oldPath, newPath string) error {
	err := os.Rename(oldPath, newPath)
	if err == nil {
		return nil
	}
	deadline := time.Now().Add(5 * time.Second)
	delay := 50 * time.Millisecond
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return err
		}
		if delay > remaining {
			delay = remaining
		}
		time.Sleep(delay)
		if err = os.Rename(oldPath, newPath); err == nil {
			return nil
		}
		delay *= 2
	}
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
