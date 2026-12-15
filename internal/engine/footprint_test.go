package engine

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"brainhydra/internal/bank"
	"brainhydra/internal/harness"
	"brainhydra/internal/state"
)

// projectFiles lists every regular file below root as a slash-separated
// relative path, skipping git's own folder.
func projectFiles(t *testing.T, root string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	return files
}

// covered reports whether the footprint declares rel: an exact file entry, or
// a file below a directory entry that owns its whole tree.
func covered(entries []harness.Entry, rel string) (harness.Entry, bool) {
	for _, entry := range entries {
		if entry.Path == rel && !entry.Dir {
			return entry, true
		}
		if entry.Remove == harness.RemoveTree && strings.HasPrefix(rel, entry.Path+"/") {
			return entry, true
		}
	}
	return harness.Entry{}, false
}

func TestFootprintMatchesEveryFileBrainHydraWrites(t *testing.T) {
	root := demoProject(t)
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Mine\n\nKeep this.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	baseline := map[string]bool{}
	for _, rel := range projectFiles(t, root) {
		baseline[rel] = true
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Install(root, exe); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Remember(root, "Use the footprint list", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Handoff(root, state.Handoff{Summary: "Footprint done"}, now); err != nil {
		t.Fatal(err)
	}
	// A hand-edited managed block makes the next sync write a conflict copy.
	wiki := filepath.Join(root, filepath.FromSlash(bank.WikiFile))
	raw := read(t, wiki)
	if err := os.WriteFile(wiki, []byte(strings.Replace(raw, "## Decisions and notes", "## Mine", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(root, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	// Importing into a second project writes the pre-import state copy.
	exported, err := Export(root, now)
	if err != nil {
		t.Fatal(err)
	}
	other := demoProject(t)
	if _, err := Sync(other, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(other, exported.Data, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := Doctor(root, true); err != nil {
		t.Fatal(err)
	}

	for name, project := range map[string]string{"installed project": root, "imported project": other} {
		entries := harness.Footprint(project)
		created := map[string]bool{}
		for _, rel := range projectFiles(t, project) {
			if baseline[rel] && rel != "AGENTS.md" {
				continue
			}
			created[rel] = true
			if _, ok := covered(entries, rel); !ok {
				t.Errorf("%s: %s was written but is not in the footprint", name, rel)
			}
			if strings.Contains(filepath.Base(rel), ".brainhydra-tmp-") {
				t.Errorf("%s: a temporary file was left behind: %s", name, rel)
			}
		}
		if name != "installed project" {
			// Only synced, never installed: no hooks, MCP config or gitignore.
			continue
		}
		for _, entry := range entries {
			if entry.Dir || entry.Optional {
				continue
			}
			if !created[entry.Path] {
				t.Errorf("%s: footprint lists %s but it was not created", name, entry.Path)
			}
			if !entry.Exists {
				t.Errorf("%s: Exists for %s is false", name, entry.Path)
			}
		}
	}

	entries := harness.Footprint(root)
	if conflicts, _ := filepath.Glob(filepath.Join(root, ".brainhydra", "conflicts", "*.md")); len(conflicts) == 0 {
		t.Fatal("the fixture did not produce a conflict copy")
	}
	if _, err := os.Stat(filepath.Join(other, ".brainhydra", "state.json.pre-import")); err != nil {
		t.Fatalf("the fixture did not produce a pre-import copy: %v", err)
	}

	// The user's own AGENTS.md text survives and the old entry files are never made.
	if !strings.Contains(read(t, filepath.Join(root, "AGENTS.md")), "Keep this.") {
		t.Fatal("user text in AGENTS.md was lost")
	}
	for _, stray := range []string{"CLAUDE.md", "GEMINI.md", ".github", "wiki.md", "index.md", ".cursor", ".cursorrules"} {
		if _, err := os.Stat(filepath.Join(root, stray)); err == nil {
			t.Errorf("%s must not be created", stray)
		}
	}

	seen := map[string]bool{}
	for _, entry := range entries {
		if seen[entry.Path] {
			t.Errorf("duplicate footprint entry %s", entry.Path)
		}
		seen[entry.Path] = true
		if entry.Path == "" || filepath.IsAbs(entry.Path) || strings.Contains(entry.Path, `\`) || strings.Contains(entry.Path, "..") {
			t.Errorf("footprint path %q is not a clean relative slash path", entry.Path)
		}
		if entry.Abs != filepath.Join(root, filepath.FromSlash(entry.Path)) {
			t.Errorf("Abs for %s = %s", entry.Path, entry.Abs)
		}
		wantShared := entry.Path == "AGENTS.md" || entry.Path == bank.WikiFile || entry.Path == bank.IndexFile || entry.Path == ".gitignore"
		if entry.Shared != wantShared {
			t.Errorf("Shared for %s = %v", entry.Path, entry.Shared)
		}
	}
}

// The memory files must really be committable while everything else BrainHydra
// writes stays local, whatever git decides about the managed .gitignore block.
func TestGitTracksOnlyTheSharedFootprint(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := demoProject(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Skipf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	exe, _ := os.Executable()
	if _, err := Install(root, exe); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Remember(root, "A decision", time.Now()); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	tracked := map[string]bool{}
	for _, line := range strings.Split(git("ls-files"), "\n") {
		tracked[strings.TrimSpace(line)] = true
	}
	for _, rel := range []string{"AGENTS.md", ".gitignore", bank.WikiFile, bank.IndexFile, "go.mod"} {
		if !tracked[rel] {
			t.Errorf("git does not track %s; tracked: %v", rel, tracked)
		}
	}
	for _, entry := range harness.Footprint(root) {
		if entry.Dir || !entry.Exists {
			continue
		}
		if entry.Shared != tracked[entry.Path] {
			t.Errorf("%s: footprint says shared=%v but git tracked=%v", entry.Path, entry.Shared, tracked[entry.Path])
		}
		ignored := exec.Command("git", "-C", root, "check-ignore", "-q", "--", entry.Path).Run() == nil
		if entry.Shared == ignored {
			t.Errorf("%s: shared=%v but git ignored=%v", entry.Path, entry.Shared, ignored)
		}
	}
}
