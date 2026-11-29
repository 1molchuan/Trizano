package claude

import (
	"os"
	"testing"
)

// The tests describe a node run by a user; TestRoot covers root.
func TestMain(m *testing.M) {
	asRoot = false
	os.Exit(m.Run())
}
