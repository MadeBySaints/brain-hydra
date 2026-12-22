package bank

import (
	"os"
	"testing"
)

// TestMain keeps the committed layout for the package's tests: they describe
// the shared memory files, which the default layout no longer writes.
func TestMain(m *testing.M) {
	os.Setenv("BRAINHYDRA_LAYOUT", "shared")
	SetShared(true)
	os.Exit(m.Run())
}
