package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"brainhydra/internal/bank"
	"brainhydra/internal/state"
)

// Conflict is one preserved managed block waiting for review. Text is the block
// BrainHydra replaced, kept so a hand edit is never silently lost. Name is only the
// file name inside .brainhydra/conflicts, never an absolute path.
type Conflict struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// Conflicts lists the preserved blocks for a project, oldest name first. A
// project with no conflicts is not an error.
func Conflicts(root string) ([]Conflict, error) {
	resolved, err := bank.Resolve(root)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(resolved, bank.Dir, "conflicts")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	conflicts := make([]Conflict, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		conflicts = append(conflicts, Conflict{Name: entry.Name(), Text: string(raw)})
	}
	sort.Slice(conflicts, func(a, b int) bool {
		return conflicts[a].Name < conflicts[b].Name
	})
	return conflicts, nil
}

// ConflictPrompt is the ready-to-send instruction for the agent the user was
// working with. It names the preserved copy, points at the live file when the
// state still records it, and includes the whole preserved block.
type ConflictPrompt struct {
	Name   string `json:"name"`
	Target string `json:"target,omitempty"`
	Prompt string `json:"prompt"`
}

// PromptForConflict builds an agent prompt for one preserved block. Generating
// it changes nothing; the user still reviews the result and dismisses the copy.
func PromptForConflict(root, name string) (ConflictPrompt, error) {
	if _, err := conflictPath(root, name); err != nil {
		return ConflictPrompt{}, err
	}
	conflicts, err := Conflicts(root)
	if err != nil {
		return ConflictPrompt{}, err
	}
	for _, conflict := range conflicts {
		if conflict.Name != name {
			continue
		}
		resolved, err := bank.Resolve(root)
		if err != nil {
			return ConflictPrompt{}, err
		}
		target := conflictTarget(resolved, name)
		return ConflictPrompt{
			Name:   name,
			Target: target,
			Prompt: buildConflictPrompt(resolved, conflict, target),
		}, nil
	}
	return ConflictPrompt{}, fmt.Errorf("no preserved block named %s", name)
}

// DismissConflict deletes one preserved block after the user has reviewed it.
// Only a plain file name inside .brainhydra/conflicts is accepted, so a command or a
// dashboard request cannot reach another file.
func DismissConflict(root, name string) error {
	path, err := conflictPath(root, name)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("no preserved block named %s", name)
		}
		return err
	}
	return nil
}

// DismissAllConflicts deletes every preserved block after the user has reviewed
// them. It reports how many were removed.
func DismissAllConflicts(root string) (int, error) {
	conflicts, err := Conflicts(root)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, conflict := range conflicts {
		if err := DismissConflict(root, conflict.Name); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

var conflictTimestamp = regexp.MustCompile(`^(.*)\.\d{8}-\d{6}(?:\.\d+)?\.md$`)

// shellSafeConflictName matches the names BrainHydra writes into .brainhydra/conflicts. The
// prompt may be run by an agent, so a hand-placed file name with shell syntax
// must not be interpolated into the dismiss command. A leading dash is refused
// too, so the name cannot be read as a flag.
var shellSafeConflictName = regexp.MustCompile(`^[A-Za-z0-9.][A-Za-z0-9._-]*$`)

// conflictTarget recovers the managed file a copy came from. The state's
// conflict sentence is authoritative; a copy with no sentence falls back to its
// timestamped bank file name.
func conflictTarget(root, name string) string {
	return canonicalTarget(rawConflictTarget(root, name))
}

// canonicalTarget maps a recorded name ("wiki.md") to the memory file's path
// relative to the project root; anything else is returned unchanged.
func canonicalTarget(target string) string {
	if rel, ok := bank.Canonical(target); ok {
		return rel
	}
	return target
}

func rawConflictTarget(root, name string) string {
	if st, err := state.Load(root); err == nil {
		for _, message := range st.Diagnostics.Conflicts {
			if !strings.HasSuffix(message, name) {
				continue
			}
			if index := strings.Index(message, " was edited outside BrainHydra"); index > 0 {
				target := strings.TrimSpace(message[:index])
				if safeConflictTarget(target) {
					return target
				}
			}
		}
	}
	if match := conflictTimestamp.FindStringSubmatch(name); match != nil {
		base := match[1]
		if safeConflictTarget(base) {
			return base
		}
	}
	return ""
}

func safeConflictTarget(target string) bool {
	if target == "" || filepath.IsAbs(target) || strings.ContainsRune(target, 0) {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(target))
	return clean != ".." && !strings.HasPrefix(clean, "../")
}

func buildConflictPrompt(root string, conflict Conflict, target string) string {
	copyRel := filepath.ToSlash(filepath.Join(bank.Dir, "conflicts", conflict.Name))
	var prompt strings.Builder
	prompt.WriteString("Resolve a BrainHydra managed-block conflict in this project.\n\n")
	fmt.Fprintf(&prompt, "Project root: %s\n", root)
	fmt.Fprintf(&prompt, "Preserved copy: %s\n", copyRel)
	if target != "" {
		fmt.Fprintf(&prompt, "Live file: %s\n", target)
	} else {
		prompt.WriteString("Live file: locate the managed file named by the preserved copy (run `brainhydra status` if unsure).\n")
	}
	prompt.WriteString("\nBrainHydra only owns the text between `<!-- brainhydra:start -->` and `<!-- brainhydra:end -->`.\n")
	prompt.WriteString("Someone edited that managed block outside BrainHydra, so BrainHydra saved the old text and\n")
	prompt.WriteString("replaced it with the freshly generated block. The hand edit may contain intent\n")
	prompt.WriteString("worth keeping, but it must not be put back inside the markers.\n\n")
	prompt.WriteString("1. Read the preserved copy and compare it with the current managed block.\n")
	prompt.WriteString("2. Identify what the hand edit was trying to change or record.\n")
	prompt.WriteString("3. Keep anything useful outside the brainhydra markers, or record it with\n")
	prompt.WriteString("   `brainhydra remember \"...\"` / in the notes, or change the code the block describes.\n")
	prompt.WriteString("4. Run `brainhydra sync` from the project root and confirm no new conflict appears\n")
	prompt.WriteString("   (if `brainhydra` is not on PATH, use `.brainhydra/bin/brainhydra`, or `.brainhydra/bin/brainhydra.cmd`\n")
	prompt.WriteString("   on Windows).\n")
	prompt.WriteString("5. Remove the reviewed copy, then report what you moved and why:\n")
	if shellSafeConflictName.MatchString(conflict.Name) {
		fmt.Fprintf(&prompt, "   `brainhydra conflicts --dismiss %s`\n", conflict.Name)
	} else {
		prompt.WriteString("   `brainhydra conflicts --dismiss` with the copy's file name, quoted for your shell\n")
	}
	prompt.WriteString("   (same launcher as step 4). Do not use `--dismiss-all`.\n\n")
	prompt.WriteString("Preserved block:\n")
	fence := markdownFence(conflict.Text)
	fmt.Fprintf(&prompt, "%smarkdown\n%s\n%s\n", fence, strings.TrimRight(conflict.Text, "\n"), fence)
	return prompt.String()
}

// markdownFence returns a backtick fence longer than any run in the block, so a
// preserved example cannot terminate the prompt's code block early.
func markdownFence(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
			continue
		}
		run = 0
	}
	if longest < 3 {
		return "```"
	}
	return strings.Repeat("`", longest+1)
}

func conflictPath(root, name string) (string, error) {
	if name == "" || name != filepath.Base(name) || strings.ContainsAny(name, `/\`) ||
		!strings.HasSuffix(strings.ToLower(name), ".md") {
		return "", fmt.Errorf("give one preserved-block file name from `brainhydra conflicts`")
	}
	resolved, err := bank.Resolve(root)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, bank.Dir, "conflicts", name), nil
}

// preservedBlockExists tells whether a conflict recorded in diagnostics still
// has its file. A dismissed block must stop being reported before the next sync
// rewrites the diagnostics.
func preservedBlockExists(root, message string) bool {
	const marker = bank.Dir + "/conflicts/"
	index := strings.Index(message, marker)
	if index < 0 {
		return true
	}
	rel := message[index:]
	if end := strings.LastIndex(rel, ".md"); end >= 0 {
		rel = rel[:end+len(".md")]
	}
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimSpace(rel))))
	return err == nil
}
