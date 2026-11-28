// Package buildid identifies node executables, so the hub can tell whether a
// running daemon is the build it ships.
package buildid

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// Of returns the first 12 hex digits of the sha256 of the file at path.
func Of(path string) (string, error) {
	sum, err := Sum(path)
	if err != nil {
		return "", err
	}
	return sum[:12], nil
}

// Sum returns the hex sha256 of the file at path.
func Sum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
