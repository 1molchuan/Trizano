package hub

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/1molchuan/1molchuan-code/server/internal/sysproc"
)

// MigrateLegacyDataDir moves ~/.1molchuan/hub to ~/.trizano/hub when dataDir
// is the default hub location and the new directory does not exist yet.
func MigrateLegacyDataDir(dataDir string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	defaultDir := filepath.Join(home, ".trizano", "hub")
	if !samePath(dataDir, defaultDir) {
		return nil
	}
	legacyDir := filepath.Join(home, ".1molchuan", "hub")

	if _, err := os.Stat(defaultDir); err == nil {
		if _, lerr := os.Stat(legacyDir); lerr == nil {
			slog.Warn("both new and legacy hub data directories exist; using the new one", "new", defaultDir, "legacy", legacyDir)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	if _, err := os.Stat(legacyDir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	lockPath := filepath.Join(legacyDir, "hub.lock")
	lock, err := os.OpenFile(lockPath, os.O_RDWR, 0)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err == nil {
		locked, lerr := sysproc.LockExclusive(lock)
		lock.Close()
		if lerr != nil {
			return lerr
		}
		if !locked {
			return fmt.Errorf("旧版 hub 还在运行（%s），先停掉它再启动 trizano-carbon", legacyDir)
		}
	}

	if err := os.MkdirAll(filepath.Dir(defaultDir), 0o700); err != nil {
		return err
	}
	if err := os.Rename(legacyDir, defaultDir); err != nil {
		return err
	}
	slog.Info("migrated legacy hub data directory", "from", legacyDir, "to", defaultDir)
	return nil
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
