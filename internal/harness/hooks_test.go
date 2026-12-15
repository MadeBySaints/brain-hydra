package harness

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHookExecutableMustExist(t *testing.T) {
	root := t.TempDir()
	if _, err := InstallClaude(root, filepath.Join(t.TempDir(), "missing", "brainhydra.exe")); err != nil {
		t.Fatal(err)
	}
	if ClaudeInstalled(root) {
		t.Fatal("a missing hook executable was reported as healthy")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClaude(root, exe); err != nil {
		t.Fatal(err)
	}
	if !ClaudeInstalled(root) {
		t.Fatal("a runnable hook set was reported as unhealthy")
	}
	if events, commands := ClaudeHookInfo(root); events != len(ClaudeEvents()) || len(commands) == 0 {
		t.Fatalf("hook info = %d events, %d commands", events, len(commands))
	}
}

func TestHookWithoutCommandIsNotInstalled(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, ".claude", "settings.local.json")
	if err := os.WriteFile(path, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","statusMessage":"BrainHydra memory","args":["hook","--project","/x","--event","SessionStart"]}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if ClaudeInstalled(root) {
		t.Fatal("a commandless hook was reported as installed")
	}
	if events, commands := ClaudeHookInfo(root); events != 0 || len(commands) != 0 {
		t.Fatalf("hook info = %d events, %v commands", events, commands)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
