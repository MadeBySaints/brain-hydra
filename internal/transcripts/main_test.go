package transcripts

import (
	"os"
	"testing"
)

// TestMain points every provider at an empty folder by default, so a test that
// does not care about a provider never reads this machine's real sessions. A
// test that needs a provider sets its own directory with t.Setenv.
func TestMain(m *testing.M) {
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
