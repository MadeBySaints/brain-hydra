package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"brainhydra/internal/bank"
	"brainhydra/internal/config"
	"brainhydra/internal/engine"
	"brainhydra/internal/fsutil"
)

// cleanEnv redirects every BrainHydra directory into temp folders so no test
// can see the real profile, and stops any dashboard probing.
func cleanEnv(t *testing.T) {
	t.Helper()
	t.Setenv("BRAINHYDRA_NO_SPAWN", "1")
	t.Setenv("BRAINHYDRA_PROJECT", "")
	t.Setenv("BRAINHYDRA_CONFIG_DIR", t.TempDir())
	t.Setenv("BRAINHYDRA_CLAUDE_DIR", filepath.Join(t.TempDir(), "claude"))
	t.Setenv("BRAINHYDRA_CODEX_DIR", filepath.Join(t.TempDir(), "codex"))
	t.Setenv("BRAINHYDRA_FREEBUFF_DIR", filepath.Join(t.TempDir(), "freebuff"))
	t.Setenv("BRAINHYDRA_GEMINI_DIR", filepath.Join(t.TempDir(), "gemini"))
	old := cleanLockWait
	cleanLockWait = 0
	t.Cleanup(func() { cleanLockWait = old })
}

// snapshot maps every path under root to a hash of its content (or "dir").
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			out[filepath.ToSlash(rel)] = "dir"
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		out[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func writeFile(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// canonicalJSON is the exact form BrainHydra writes, so a byte comparison is fair.
func canonicalJSON(t *testing.T, value map[string]any) string {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw) + "\n"
}

type userFiles map[string]string

func userProject(t *testing.T) (string, userFiles) {
	t.Helper()
	files := userFiles{
		"AGENTS.md": "# My project\n\nAlways run the tests first.\n",
		".claude/settings.local.json": canonicalJSON(t, map[string]any{
			"permissions": map[string]any{"allow": []any{"Bash(go test:*)"}},
			"hooks": map[string]any{
				"Stop": []any{map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "echo user-stop"}}}},
			},
		}),
		".mcp.json": canonicalJSON(t, map[string]any{
			"mcpServers": map[string]any{"other": map[string]any{"command": "other-tool", "args": []any{"serve"}}},
		}),
		".gitignore": "node_modules/\n*.log\n",
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, "go.mod", "module demo\n")
	return root, files
}

func install(t *testing.T, root string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Install(root, exe); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Sync(root, timeNow()); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load()
	cfg.Remember(root, bank.Name(root))
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, fn func([]string, *bytes.Buffer, *bytes.Buffer) int, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := fn(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func doClean(args []string, out, errOut *bytes.Buffer) int  { return runClean(args, out, errOut) }
func doStatus(args []string, out, errOut *bytes.Buffer) int { return runStatus(args, out, errOut) }

func projectListed(root string) bool { return isRegistered(root) }

func TestCleanDryRunChangesNothing(t *testing.T) {
	cleanEnv(t)
	root, files := userProject(t)
	for rel, text := range files {
		writeFile(t, root, rel, text)
	}
	install(t, root)
	before := snapshot(t, root)
	code, out, errOut := run(t, doClean, "--project", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(out, "Dry run") || !strings.Contains(out, "would remove the managed block from AGENTS.md") ||
		!strings.Contains(out, "--yes") {
		t.Fatalf("dry-run output unexpected:\n%s", out)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("dry run changed the project")
	}
	if !projectListed(root) {
		t.Fatal("dry run unregistered the project")
	}
}

func TestCleanRestoresUserContent(t *testing.T) {
	cases := []struct {
		name      string
		withUser  bool
		keepsUser []string
	}{
		{"empty project", false, nil},
		{"user files", true, []string{"AGENTS.md", ".claude/settings.local.json", ".mcp.json", ".gitignore"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cleanEnv(t)
			root, files := userProject(t)
			if tc.withUser {
				for rel, text := range files {
					writeFile(t, root, rel, text)
				}
			}
			before := snapshot(t, root)
			install(t, root)
			if reflect.DeepEqual(before, snapshot(t, root)) {
				t.Fatal("install changed nothing; the test is vacuous")
			}
			code, out, errOut := run(t, doClean, "--project", root, "--yes")
			if code != 0 {
				t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
			}
			after := snapshot(t, root)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("tree differs after clean\nbefore: %v\nafter:  %v\n%s", before, after, out)
			}
			for _, rel := range tc.keepsUser {
				got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
				if err != nil || string(got) != files[rel] {
					t.Fatalf("%s not byte-for-byte preserved: %q (%v)", rel, got, err)
				}
			}
			if projectListed(root) {
				t.Fatal("project still in the project list")
			}
			// A second run has nothing left to do and succeeds.
			code, out, errOut = run(t, doClean, "--project", root, "--yes")
			if code != 0 || !strings.Contains(out, "Nothing to clean") {
				t.Fatalf("second run: exit %d\n%s\n%s", code, out, errOut)
			}
			if !reflect.DeepEqual(before, snapshot(t, root)) {
				t.Fatal("second run changed the project")
			}
		})
	}
}

func TestCleanKeepMemory(t *testing.T) {
	cleanEnv(t)
	root, files := userProject(t)
	writeFile(t, root, "AGENTS.md", files["AGENTS.md"])
	install(t, root)
	wiki, _ := os.ReadFile(filepath.Join(root, ".brainhydra", "wiki.md"))
	index, _ := os.ReadFile(filepath.Join(root, ".brainhydra", "index.md"))
	code, out, errOut := run(t, doClean, "--project", root, "--yes", "--keep-memory")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".brainhydra"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !reflect.DeepEqual(names, []string{"index.md", "wiki.md"}) {
		t.Fatalf(".brainhydra holds %v", names)
	}
	gotWiki, _ := os.ReadFile(filepath.Join(root, ".brainhydra", "wiki.md"))
	gotIndex, _ := os.ReadFile(filepath.Join(root, ".brainhydra", "index.md"))
	if !bytes.Equal(wiki, gotWiki) || !bytes.Equal(index, gotIndex) {
		t.Fatal("memory files were modified")
	}
	if got, _ := os.ReadFile(filepath.Join(root, "AGENTS.md")); string(got) != files["AGENTS.md"] {
		t.Fatalf("AGENTS.md = %q", got)
	}
	for _, rel := range []string{".claude", ".agents", ".mcp.json"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Fatalf("%s should be gone", rel)
		}
	}
	if projectListed(root) {
		t.Fatal("project still in the project list")
	}
	if !strings.Contains(out, "kept") {
		t.Fatalf("summary does not mention what was kept:\n%s", out)
	}
}

func TestCleanKeepsUserTextInMemoryFile(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	install(t, root)
	wikiPath := filepath.Join(root, ".brainhydra", "wiki.md")
	raw, _ := os.ReadFile(wikiPath)
	if err := os.WriteFile(wikiPath, append(raw, []byte("\nMy own notes.\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	got, err := os.ReadFile(wikiPath)
	if err != nil || !strings.Contains(string(got), "My own notes.") || strings.Contains(string(got), bank.StartMarker) {
		t.Fatalf("wiki.md = %q (%v)", got, err)
	}
	if !strings.Contains(out, "not empty") {
		t.Fatalf("expected a note that .brainhydra was kept:\n%s", out)
	}
}

func TestCleanNotAProject(t *testing.T) {
	cleanEnv(t)
	root := t.TempDir()
	writeFile(t, root, "AGENTS.md", "# Mine\n\nNo markers here.\n")
	writeFile(t, root, ".gitignore", "bin/\n")
	writeFile(t, root, ".mcp.json", `{"mcpServers": {"other": {}}}`)
	before := snapshot(t, root)
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code != 0 || !strings.Contains(out, "Nothing to clean") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("a non-project changed")
	}

	// Not a directory, and a missing path, are errors.
	file := filepath.Join(root, "AGENTS.md")
	for _, path := range []string{file, filepath.Join(root, "missing")} {
		code, _, errOut = run(t, doClean, "--project", path, "--yes")
		if code == 0 || !strings.Contains(errOut, "not a folder") {
			t.Fatalf("%s: exit %d, stderr %q", path, code, errOut)
		}
	}
}

func TestCleanRefusesWhileLockHeld(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	install(t, root)
	lock, err := fsutil.Acquire(filepath.Join(root, ".brainhydra", "sync.lock"))
	if err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code == 0 || !strings.Contains(errOut, "another BrainHydra process") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !reflect.DeepEqual(before, snapshot(t, root)) {
		t.Fatal("clean changed files while the lock was held")
	}
	if !projectListed(root) {
		t.Fatal("clean unregistered the project while the lock was held")
	}
	lock.Release()
	if code, out, errOut = run(t, doClean, "--project", root, "--yes"); code != 0 {
		t.Fatalf("after release: exit %d\n%s\n%s", code, out, errOut)
	}
}

func TestCleanUnregistersOnlyThisProject(t *testing.T) {
	cleanEnv(t)
	a, _ := userProject(t)
	b, _ := userProject(t)
	install(t, a)
	install(t, b)
	if code, out, errOut := run(t, doClean, "--project", a, "--yes"); code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if projectListed(a) || !projectListed(b) {
		t.Fatalf("registered a=%v b=%v", projectListed(a), projectListed(b))
	}
}

func TestCleanReportsUnparseableConfig(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	install(t, root)
	writeFile(t, root, ".mcp.json", "{ this is not json")
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code == 0 || !strings.Contains(errOut, "FAILED   .mcp.json") {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if got, _ := os.ReadFile(filepath.Join(root, ".mcp.json")); string(got) != "{ this is not json" {
		t.Fatalf(".mcp.json was modified: %q", got)
	}
	if _, err := os.Stat(filepath.Join(root, ".brainhydra", "state.json")); err == nil {
		t.Fatal("the rest of the clean did not run")
	}
}

func TestCleanKeepsUnreviewedConflictsUnlessForced(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	install(t, root)
	writeFile(t, root, ".brainhydra/conflicts/AGENTS-1.md", "my hand edit\n")
	writeFile(t, root, ".brainhydra/conflicts/AGENTS-2.md", "another\n")
	if err := os.MkdirAll(filepath.Join(root, ".brainhydra"), 0o755); err != nil {
		t.Fatal(err)
	}
	code, out, _ := run(t, doClean, "--project", root)
	if code != 0 || !strings.Contains(out, "WARNING") || !strings.Contains(out, "2 unreviewed") {
		t.Fatalf("dry run did not warn about conflicts (exit %d):\n%s", code, out)
	}
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if !strings.Contains(out, "kept     .brainhydra/conflicts/") {
		t.Fatalf("conflicts were not reported as kept:\n%s", out)
	}
	for _, name := range []string{"AGENTS-1.md", "AGENTS-2.md"} {
		if _, err := os.Stat(filepath.Join(root, ".brainhydra", "conflicts", name)); err != nil {
			t.Fatalf("%s was deleted without --force", name)
		}
	}
	code, out, errOut = run(t, doClean, "--project", root, "--yes", "--force")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, ".brainhydra")); err == nil {
		t.Fatalf("--force left .brainhydra behind:\n%s", out)
	}
}

func TestCleanWarnsAboutNotesAndHandoffsItWillDelete(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	install(t, root)
	if _, _, err := engine.Remember(root, "Only copy of this note", timeNow()); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--project", root}, {"--project", root, "--yes", "--keep-memory"}} {
		code, out, errOut := run(t, doClean, args...)
		if code != 0 {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
		if !strings.Contains(out, "1 note(s)") || !strings.Contains(out, "brainhydra export") {
			t.Fatalf("no data-loss warning for %v:\n%s", args, out)
		}
	}
}

func TestCleanDeletesRenamedFolderGeneratedHeading(t *testing.T) {
	cleanEnv(t)
	root, files := userProject(t)
	before := snapshot(t, root)
	install(t, root)
	// The generated heading was written under another case of the folder name.
	for _, rel := range []string{"AGENTS.md", ".brainhydra/wiki.md", ".brainhydra/index.md"} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.SplitN(string(raw), "\n", 2)
		lines[0] = strings.ToUpper(lines[0])
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_ = files
	code, out, errOut := run(t, doClean, "--project", root, "--yes")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("a re-cased heading blocked a full clean\nbefore: %v\nafter:  %v\n%s", before, after, out)
	}
}

func TestCleanExplainsAMalformedAgentsMarker(t *testing.T) {
	cleanEnv(t)
	root, _ := userProject(t)
	writeFile(t, root, "AGENTS.md", "# Mine\n\n"+bank.StartMarker+"\nhalf a block, no end\n")
	code, out, _ := run(t, doClean, "--project", root)
	if code != 0 || !strings.Contains(out, "AGENTS.md") || !strings.Contains(out, "marker") {
		t.Fatalf("no note about the skipped AGENTS.md (exit %d):\n%s", code, out)
	}
}
