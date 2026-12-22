package harness

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"brainhydra/internal/bank"
)

// IgnoredMemoryFiles returns the memory files (.brainhydra/wiki.md, and
// index.md with it) that git would ignore because of a rule outside BrainHydra's own
// block, such as a user line `.brainhydra/`. A directory rule cannot be undone
// by the `!` lines in BrainHydra's block, so the files silently stop being
// committed. It asks git when the project is a repository and git is
// available, and falls back to scanning .gitignore for the obvious rules.
func IgnoredMemoryFiles(root string) []string {
	// The default layout keeps memory outside the project, so git cannot
	// ignore it.
	if !bank.Shared() {
		return nil
	}
	// Ignoring only index.md is a supported choice (the generated code map
	// changes on every sync), so it is reported only when wiki.md is ignored
	// too, which means the whole folder is.
	wiki := bank.WikiFile
	index := bank.IndexFile
	if !memoryIgnored(root, wiki) {
		return nil
	}
	ignored := []string{wiki}
	if memoryIgnored(root, index) {
		ignored = append(ignored, index)
	}
	return ignored
}

// IgnoreWarning is the message init, sync and doctor show when memory files
// are ignored, or "" when they are not.
func IgnoreWarning(root string) string {
	ignored := IgnoredMemoryFiles(root)
	if len(ignored) == 0 {
		return ""
	}
	return "git ignores " + strings.Join(ignored, " and ") + " because of a rule in .gitignore, so the shared memory will not be committed. " +
		"Remove the line that ignores " + bank.Dir + " (for example `" + bank.Dir + "/`); BrainHydra's own block already keeps local state out of git."
}

func memoryIgnored(root, rel string) bool {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		if _, lookErr := exec.LookPath("git"); lookErr == nil {
			err := exec.Command("git", "-C", root, "check-ignore", "-q", "--", rel).Run()
			if err == nil {
				return true
			}
			if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
				return false
			}
			// Any other failure (not a repository, broken git): scan the text.
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		return false
	}
	return gitignoreTextIgnores(string(raw))
}

// gitignoreTextIgnores reports whether a user line ignores the whole
// .brainhydra folder. Lines inside BrainHydra's own managed block are not
// counted.
func gitignoreTextIgnores(text string) bool {
	if start, end, ok := GitignoreSpan(text); ok {
		text = text[:start] + text[end:]
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case bank.Dir, bank.Dir + "/", "/" + bank.Dir, "/" + bank.Dir + "/":
			return true
		}
	}
	return false
}
