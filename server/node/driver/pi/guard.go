package pi

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"
)

//go:embed guard.js
var guardScript []byte

// guardConfirmPrefix distinguishes confirmation requests emitted by Trizano's
// bundled guard extension from prompts sent by a user's own Pi extensions.
const guardConfirmPrefix = "[trizano:guard]"

// EnsureGuard writes the embedded Pi permission guard extension to path when
// missing or outdated (matched by content SHA-256).
func EnsureGuard(path string) error {
	want := sha256Hex(guardScript)
	if cur, err := os.ReadFile(path); err == nil && sha256Hex(cur) == want {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, guardScript, 0o644)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".trizano-guard-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
