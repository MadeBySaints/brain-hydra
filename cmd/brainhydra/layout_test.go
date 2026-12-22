package main

import (
	"os"
	"testing"

	"brainhydra/internal/bank"
)

// TestMain keeps the committed layout for the package's tests: they describe
// the project files the shared layout writes.
func TestMain(m *testing.M) {
	os.Setenv("BRAINHYDRA_LAYOUT", "shared")
	bank.SetShared(true)
	os.Exit(m.Run())
}
