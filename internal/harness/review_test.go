package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"brainhydra/internal/bank"
)

func TestGitignoreTextScanFindsUserRulesOutsideTheBlock(t *testing.T) {
	for _, rule := range []string{".brainhydra/", ".brainhydra", "/.brainhydra/", "/.brainhydra"} {
		for _, text := range []string{
			rule + "\n" + GitignoreBlock() + "\n",
			GitignoreBlock() + "\n" + rule + "\n",
			"node_modules/\r\n" + rule + "\r\n",
		} {
			if !gitignoreTextIgnores(text) {
				t.Errorf("rule %q not detected in %q", rule, text)
			}
		}
	}
	if gitignoreTextIgnores("node_modules/\n" + GitignoreBlock() + "\n") {
		t.Error("BrainHydra's own block must not count as a user rule")
	}
}

func TestIgnoredMemoryFilesUsesGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	for _, rule := range []string{".brainhydra/", "/.brainhydra", ".brainhydra"} {
		for _, before := range []bool{true, false} {
			root := t.TempDir()
			if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
				t.Fatalf("git init: %v %s", err, out)
			}
			text := rule + "\n"
			if before {
				text = rule + "\n" + GitignoreBlock() + "\n"
			} else {
				text = GitignoreBlock() + "\n" + rule + "\n"
			}
			if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := IgnoredMemoryFiles(root); len(got) != 2 {
				t.Fatalf("rule %q before=%v: ignored = %v", rule, before, got)
			}
			if !strings.Contains(IgnoreWarning(root), "Remove the line") {
				t.Fatalf("warning has no fix: %q", IgnoreWarning(root))
			}
		}
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	if _, err := EnsureGitignore(root); err != nil {
		t.Fatal(err)
	}
	if got := IgnoredMemoryFiles(root); len(got) != 0 || IgnoreWarning(root) != "" {
		t.Fatalf("our own block alone must not warn: %v", got)
	}
}

// escapedAmp is how encoding/json spells & unless HTML escaping is off.
var escapedAmp = "\\" + "u0026"

func TestJSONRewritesKeepHTMLCharactersAndDropBOM(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".mcp.json")
	seed := "\xef\xbb\xbf" + `{"mcpServers":{"other":{"command":"sh","args":["-c","a && b > c"]}}}`
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallClaudeMCP(root, "/bin/brainhydra"); err != nil {
		t.Fatalf("a BOM-prefixed file must install: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if strings.HasPrefix(string(raw), "\xef\xbb\xbf") {
		t.Fatal("BOM was written back")
	}
	if !strings.Contains(string(raw), "a && b > c") || strings.Contains(string(raw), escapedAmp) {
		t.Fatalf("HTML characters were escaped:\n%s", raw)
	}
	if !ClaudeMCPInstalled(root) {
		t.Fatal("not detected as installed")
	}
	// Removal path: BOM in, HTML characters preserved, BOM out.
	if err := os.WriteFile(path, append([]byte("\xef\xbb\xbf"), raw...), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := StripMCPServer(root, ClaudeMCPRel, true)
	if err != nil || !res.Found {
		t.Fatalf("strip = %+v, %v", res, err)
	}
	raw, _ = os.ReadFile(path)
	if !strings.Contains(string(raw), "a && b > c") || strings.Contains(string(raw), escapedAmp) || strings.HasPrefix(string(raw), "\xef\xbb\xbf") {
		t.Fatalf("strip rewrote the file badly:\n%q", raw)
	}
}

func TestClaudeSettingsWithBOM(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".claude", "settings.local.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("\xef\xbb\xbf"+`{"permissions":{"allow":["Read"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	exe, _ := os.Executable()
	if _, err := InstallClaude(root, exe); err != nil {
		t.Fatal(err)
	}
	if _, err := StripClaudeHooks(root, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "permissions") || strings.HasPrefix(string(raw), "\xef\xbb\xbf") {
		t.Fatalf("settings = %q", raw)
	}
}

func TestCutBlockKeepsCRLF(t *testing.T) {
	block := GitignoreBlock()
	text := "a\r\nb\r\n\r\n" + strings.ReplaceAll(block, "\n", "\r\n") + "\r\n"
	start, end, ok := GitignoreSpan(text)
	if !ok {
		t.Fatal("block not found")
	}
	if got := CutBlock(text, start, end); got != "a\r\nb\r\n" {
		t.Fatalf("CutBlock = %q", got)
	}
}

func TestEnsureGitignorePreservesCRLF(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(path, []byte("node_modules/\r\n*.log\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureGitignore(root); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(strings.ReplaceAll(string(raw), "\r\n", ""), "\n") {
		t.Fatalf("mixed line endings: %q", raw)
	}
	if changed, _ := EnsureGitignore(root); changed {
		t.Fatal("second call rewrote the file")
	}
	res, err := StripGitignoreBlock(root, true)
	if err != nil || !res.Found {
		t.Fatalf("strip: %+v %v", res, err)
	}
	raw, _ = os.ReadFile(path)
	if string(raw) != "node_modules/\r\n*.log\r\n" {
		t.Fatalf("not restored byte for byte: %q", raw)
	}
}

func TestGitignoreSpanIsLineAnchored(t *testing.T) {
	text := "# note: do not delete # brainhydra:start lines\nfoo\n"
	if _, _, ok := GitignoreSpan(text); ok {
		t.Fatal("a marker inside a comment line matched")
	}
	text = "x # brainhydra:start\n" + GitignoreBlock() + "\n"
	start, end, ok := GitignoreSpan(text)
	if !ok || text[start:end] != GitignoreBlock() {
		t.Fatalf("span = %q (%v)", text[start:end], ok)
	}
}

func TestEnsureGitignoreRepairsAStrayStartMarker(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, ".gitignore")
	stray := "keep-me\n" + GitignoreStart + "\n/.brainhydra/*\nafter\n"
	if err := os.WriteFile(path, []byte(stray), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureGitignore(root); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if n := strings.Count(string(raw), GitignoreStart); n != 1 {
		t.Fatalf("%d start markers after repair:\n%s", n, raw)
	}
	if !strings.Contains(string(raw), GitignoreBlock()) || !strings.Contains(string(raw), "keep-me") || !strings.Contains(string(raw), "after") {
		t.Fatalf("repair lost content:\n%s", raw)
	}
	if _, _, ok := GitignoreSpan(string(raw)); !ok {
		t.Fatal("repaired block is not recognised")
	}
	_ = bank.Dir
}

func TestIgnoringOnlyIndexIsAccepted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	root := t.TempDir()
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	text := GitignoreBlock() + "\n/.brainhydra/index.md\n"
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := IgnoredMemoryFiles(root); len(got) != 0 {
		t.Fatalf("a wiki-only commit policy was reported as a problem: %v", got)
	}
}
