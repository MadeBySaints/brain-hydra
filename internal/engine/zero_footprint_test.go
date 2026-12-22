package engine

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"brainhydra/internal/bank"
	"brainhydra/internal/store"
)

// emptySources points every transcript provider at an empty folder so a test
// never reads this machine's real sessions.
func emptySources(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"BRAINHYDRA_CLAUDE_DIR",
		"BRAINHYDRA_CODEX_DIR",
		"BRAINHYDRA_FREEBUFF_DIR",
		"BRAINHYDRA_FREEBUFF_DESKTOP_DIR",
		"BRAINHYDRA_GEMINI_DIR",
		"BRAINHYDRA_FREECODE_DIR",
	} {
		t.Setenv(name, t.TempDir())
	}
}

// tree lists every path under root, relative and sorted, so a before/after
// comparison catches any file BrainHydra created.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func sameTree(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestInstallAndSyncWriteNothingIntoTheProject(t *testing.T) {
	t.Setenv("BRAINHYDRA_LAYOUT", "")
	bank.SetShared(false)
	t.Cleanup(func() { bank.SetShared(true) })
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	t.Setenv("BRAINHYDRA_CLAUDE_SETTINGS", filepath.Join(t.TempDir(), "settings.json"))
	emptySources(t)

	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	before := tree(t, project)
	if _, err := Install(project, "brainhydra-test"); err != nil {
		t.Fatal(err)
	}
	after := tree(t, project)
	if !sameTree(before, after) {
		t.Fatalf("install changed the project:\nbefore: %v\nafter:  %v", before, after)
	}

	// The memory exists, in the central store.
	for _, name := range []string{"wiki.md", "index.md", "project.json"} {
		path := filepath.Join(os.Getenv("BRAINHYDRA_STORE_DIR"), "projects")
		matches, _ := filepath.Glob(filepath.Join(path, "*", name))
		if len(matches) != 1 {
			t.Fatalf("expected one %s in the store, found %v", name, matches)
		}
	}

	// A second sync is still silent.
	if _, err := Sync(project, time.Now()); err != nil {
		t.Fatal(err)
	}
	if again := tree(t, project); !sameTree(before, again) {
		t.Fatalf("sync changed the project: %v", again)
	}
}

func TestSharedLayoutKeepsMemoryInTheProject(t *testing.T) {
	t.Setenv("BRAINHYDRA_LAYOUT", "shared")
	bank.SetShared(true)
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	t.Setenv("BRAINHYDRA_CLAUDE_SETTINGS", filepath.Join(t.TempDir(), "settings.json"))
	emptySources(t)

	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	record, err := store.LoadProject(project)
	if err != nil {
		t.Fatal(err)
	}
	record.Shared = true
	if err := store.SaveProject(project, record); err != nil {
		t.Fatal(err)
	}

	if _, err := Install(project, "brainhydra-test"); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"AGENTS.md", ".brainhydra/wiki.md", ".brainhydra/index.md"} {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("shared layout should keep %s in the project: %v", rel, err)
		}
	}
}
