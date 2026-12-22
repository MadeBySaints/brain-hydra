package engine

import (
	"os"
	"testing"

	"brainhydra/internal/bank"
)

// TestMain keeps the committed layout for the package's tests and points every
// transcript provider at an empty folder, so no test reads this machine's real
// sessions. The zero-footprint tests switch both off for themselves.
func TestMain(m *testing.M) {
	os.Setenv("BRAINHYDRA_LAYOUT", "shared")
	bank.SetShared(true)
	empty, err := os.MkdirTemp("", "brainhydra-empty-sources")
	if err == nil {
		for _, name := range []string{
			"BRAINHYDRA_CLAUDE_DIR",
			"BRAINHYDRA_CODEX_DIR",
			"BRAINHYDRA_FREEBUFF_DIR",
			"BRAINHYDRA_FREEBUFF_DESKTOP_DIR",
			"BRAINHYDRA_FREECODE_DIR",
			"BRAINHYDRA_GEMINI_DIR",
			"BRAINHYDRA_STORE_DIR",
		} {
			if os.Getenv(name) == "" {
				os.Setenv(name, empty)
			}
		}
	}
	code := m.Run()
	if empty != "" {
		os.RemoveAll(empty)
	}
	os.Exit(code)
}
