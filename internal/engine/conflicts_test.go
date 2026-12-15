package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"brainhydra/internal/bank"
	"brainhydra/internal/state"
	"brainhydra/internal/transcripts"
)

func TestPromptForConflictNamesTheCopyAndLiveFile(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".brainhydra", "conflicts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "wiki.md.20260101-120000.md"
	text := "# old note\n\n```go\nfmt.Println(\"kept\")\n```\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	message := "wiki.md was edited outside BrainHydra; the previous block was saved to .brainhydra/conflicts/" + name
	st := &state.State{
		Version:     state.Version,
		Diagnostics: transcripts.Diagnostics{Conflicts: []string{message}},
	}
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}

	resolution, err := PromptForConflict(root, name)
	if err != nil {
		t.Fatal(err)
	}
	if resolution.Target != bank.WikiFile {
		t.Fatalf("target = %q", resolution.Target)
	}
	for _, want := range []string{
		root,
		".brainhydra/conflicts/" + name,
		"Live file: " + bank.WikiFile,
		"outside the brainhydra markers",
		"brainhydra conflicts --dismiss",
		"# old note",
		"````markdown",
	} {
		if !strings.Contains(resolution.Prompt, want) {
			t.Fatalf("prompt is missing %q:\n%s", want, resolution.Prompt)
		}
	}
	if !strings.Contains(resolution.Prompt, "`brainhydra conflicts --dismiss "+name+"`") {
		t.Fatalf("prompt does not name the dismiss command:\n%s", resolution.Prompt)
	}
	if !strings.Contains(resolution.Prompt, ".brainhydra/bin/brainhydra.cmd") {
		t.Fatalf("prompt does not name the Windows launcher:\n%s", resolution.Prompt)
	}

	if _, err := PromptForConflict(root, "../wiki.md"); err == nil {
		t.Fatal("PromptForConflict accepted a path outside .brainhydra/conflicts")
	}
}

func TestConflictTargetFallsBackToTheFileName(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".brainhydra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (&state.State{Version: state.Version}).Save(root); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		// BrainHydra writes a timestamp with optional sub-second precision.
		"AGENTS.md.20261205-191338.875022500.md": "AGENTS.md",
	}
	for name, want := range cases {
		if got := conflictTarget(root, name); got != want {
			t.Errorf("conflictTarget(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestPromptForConflictDoesNotPutAnUnsafeNameInACommand(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".brainhydra", "conflicts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "wiki.md.$(touch pwned).md"
	if err := os.WriteFile(filepath.Join(dir, name), []byte("# preserved\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	resolution, err := PromptForConflict(root, name)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resolution.Prompt, "brainhydra conflicts --dismiss "+name) {
		t.Fatalf("prompt put a shell-unsafe file name in a command:\n%s", resolution.Prompt)
	}
	if !strings.Contains(resolution.Prompt, "quoted for your shell") {
		t.Fatalf("prompt does not tell the agent to quote the name:\n%s", resolution.Prompt)
	}
}

func TestConflictsListAndDismiss(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".brainhydra", "conflicts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"wiki.md.2026-01-01.md":  "# old wiki block\n",
		"index.md.2026-01-02.md": "# old index block\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	conflicts, err := Conflicts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 2 {
		t.Fatalf("conflicts = %+v", conflicts)
	}
	if conflicts[0].Name != "index.md.2026-01-02.md" || conflicts[1].Name != "wiki.md.2026-01-01.md" {
		t.Fatalf("conflicts are not sorted by name: %+v", conflicts)
	}
	if !strings.Contains(conflicts[1].Text, "old wiki block") {
		t.Fatalf("conflict text was not read: %+v", conflicts[1])
	}

	message := "wiki.md was edited outside BrainHydra; the previous block was saved to .brainhydra/conflicts/wiki.md.2026-01-01.md"
	if !preservedBlockExists(root, message) {
		t.Fatal("an existing preserved block was reported missing")
	}

	for _, name := range []string{"", "../wiki.md.2026-01-01.md", `..\wiki.md.2026-01-01.md`, "notes.txt"} {
		if err := DismissConflict(root, name); err == nil {
			t.Fatalf("DismissConflict accepted %q", name)
		}
	}

	if err := DismissConflict(root, "wiki.md.2026-01-01.md"); err != nil {
		t.Fatal(err)
	}
	if preservedBlockExists(root, message) {
		t.Fatal("a dismissed preserved block was still reported")
	}
	if err := DismissConflict(root, "wiki.md.2026-01-01.md"); err == nil {
		t.Fatal("dismissing a missing block succeeded")
	}

	removed, err := DismissAllConflicts(root)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 {
		t.Fatalf("DismissAllConflicts removed %d, want 1", removed)
	}
	conflicts, err = Conflicts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 0 {
		t.Fatalf("conflicts remain after dismiss-all: %+v", conflicts)
	}
}
