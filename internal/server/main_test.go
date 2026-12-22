package server

import (
	"os"
	"testing"

	"brainhydra/internal/bank"
)

// TestMain keeps the committed layout for the package's tests: they describe
// the shared memory files, which the default layout no longer writes. The
// zero-footprint tests switch it off for themselves.
func TestMain(m *testing.M) {
	os.Setenv("BRAINHYDRA_LAYOUT", "shared")
	bank.SetShared(true)
	os.Exit(m.Run())
}
