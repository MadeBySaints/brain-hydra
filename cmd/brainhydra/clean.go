package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"brainhydra/internal/bank"
	"brainhydra/internal/config"
	"brainhydra/internal/fsutil"
	"brainhydra/internal/harness"
	"brainhydra/internal/state"
)

// What clean does to one footprint entry.
const (
	actNone          = "none"
	actDelete        = "delete"
	actDeleteTree    = "delete-tree"
	actRemoveBlock   = "remove-block"
	actRemoveHooks   = "remove-hooks"
	actRemoveMCP     = "remove-mcp-server"
	actDeleteIfEmpty = "delete-if-empty"
	actKeep          = "keep"
)

// cleanLockWait is how long clean waits for a running sync before refusing.
var cleanLockWait = 5 * time.Second

// cleanStep is the plan for one footprint entry. Touches is true when BrainHydra
// content was found there; planning never writes.
type cleanStep struct {
	Entry      harness.Entry
	Action     string
	DeleteFile bool
	Detail     string
	Touches    bool
	run        func() error
}

func cmdClean(args []string) {
	if code := runClean(args, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func runClean(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("clean", flag.ContinueOnError)
	fs.SetOutput(errOut)
	project := fs.String("project", "", "project folder")
	yes := fs.Bool("yes", false, "apply the changes (default is a dry run)")
	keepMemory := fs.Bool("keep-memory", false, "keep .brainhydra/wiki.md and .brainhydra/index.md")
	force := fs.Bool("force", false, "also delete .brainhydra/conflicts when it holds unreviewed copies")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(errOut, "brainhydra: clean takes no arguments, got %q\n", fs.Arg(0))
		return 2
	}
	root, err := resolveProject(*project)
	if err != nil {
		fmt.Fprintf(errOut, "brainhydra: %v\n", err)
		return 1
	}

	registered := isRegistered(root)
	plan := planClean(root, *keepMemory, *force)
	touched := 0
	for _, step := range plan {
		if step.Touches {
			touched++
		}
	}
	if touched == 0 && !registered {
		fmt.Fprintf(out, "Nothing to clean: %s has no BrainHydra files or settings and is not in your project list.\n", root)
		for _, step := range plan {
			if step.Action == actKeep && strings.Contains(step.Detail, "marker") {
				fmt.Fprintf(out, "Note: %s was left alone (%s).\n", step.Entry.Path, step.Detail)
			}
		}
		return 0
	}

	if !*yes {
		fmt.Fprintf(out, "Dry run for %s: nothing will be changed.\n", root)
		printLossWarnings(out, root, *force)
		for _, step := range plan {
			if step.Action == actNone {
				continue
			}
			fmt.Fprintf(out, "  would %s\n", describeStep(step))
		}
		if registered {
			fmt.Fprintln(out, "  would remove this project from your project list")
		}
		fmt.Fprintf(out, "Run again with --yes to apply.\n")
		return 0
	}

	printLossWarnings(out, root, *force)

	// Stop a running dashboard from watching the folder before its files go,
	// so it cannot regenerate them.
	if os.Getenv("BRAINHYDRA_NO_SPAWN") == "" {
		if note, err := detachDashboard(root); err != nil {
			fmt.Fprintf(errOut, "brainhydra: warning: could not stop the running dashboard watching this project: %v\n", err)
		} else if note != "" {
			fmt.Fprintln(out, note)
		}
	}

	lockPath := filepath.Join(root, bank.Dir, "sync.lock")
	lock, err := fsutil.AcquireWithin(lockPath, cleanLockWait)
	if err != nil {
		if errors.Is(err, fsutil.ErrLocked) {
			fmt.Fprintf(errOut, "brainhydra: another BrainHydra process is writing %s; nothing was changed. Try again in a moment.\n", root)
		} else {
			fmt.Fprintf(errOut, "brainhydra: could not take the project lock: %v\n", err)
		}
		return 1
	}
	released := false
	release := func() {
		if !released {
			released = true
			lock.Release()
		}
	}
	defer release()

	// Plan again under the lock: the dry-run view may be stale.
	plan = planClean(root, *keepMemory, *force)
	failures, changed, kept := 0, 0, 0
	for _, step := range plan {
		if step.Entry.Path == bank.Dir {
			// The lock file is the last thing inside the folder.
			release()
		}
		if step.Action == actNone || step.run == nil {
			continue
		}
		if step.Entry.Path == bank.Dir+"/sync.lock" {
			continue
		}
		if err := step.run(); err != nil {
			failures++
			fmt.Fprintf(errOut, "  FAILED   %s: %v\n", step.Entry.Path, err)
			continue
		}
		if step.Action == actKeep {
			if step.Entry.Dir {
				if _, statErr := os.Stat(step.Entry.Abs); statErr != nil {
					changed++
					fmt.Fprintf(out, "  done     delete folder %s/ (it was empty)\n", step.Entry.Path)
					continue
				}
				if step.Detail != "" && step.Detail != "not empty" {
					fmt.Fprintf(out, "  kept     %s/ (%s)\n", step.Entry.Path, step.Detail)
				} else {
					fmt.Fprintf(out, "  kept     %s/ (not empty: it holds files that are not BrainHydra's)\n", step.Entry.Path)
				}
			} else {
				fmt.Fprintf(out, "  kept     %s (%s)\n", step.Entry.Path, step.Detail)
			}
			kept++
			continue
		}
		if step.Action == actDeleteIfEmpty {
			if _, statErr := os.Stat(step.Entry.Abs); statErr == nil {
				kept++
				fmt.Fprintf(out, "  kept     %s/ (not empty: it holds files that are not BrainHydra's)\n", step.Entry.Path)
				continue
			}
		}
		changed++
		if step.Action == actDeleteIfEmpty {
			fmt.Fprintf(out, "  done     delete empty folder %s/\n", step.Entry.Path)
			continue
		}
		fmt.Fprintf(out, "  done     %s\n", describeStep(step))
	}
	release()

	unregistered, err := unregister(root)
	if err != nil {
		failures++
		fmt.Fprintf(errOut, "  FAILED   project list: %v\n", err)
	} else if unregistered {
		changed++
		fmt.Fprintln(out, "  done     removed this project from your project list")
	}

	if failures > 0 {
		fmt.Fprintf(errOut, "Clean finished with %d failure(s); %d change(s) made, %d item(s) kept. Fix the errors above and run it again.\n", failures, changed, kept)
		return 1
	}
	fmt.Fprintf(out, "Cleaned %s: %d change(s) made, %d item(s) kept.\n", root, changed, kept)
	return 0
}

// printLossWarnings says, before anything is deleted, which local data clean
// removes that cannot be regenerated: conflict copies and notes or handoffs
// that live only in .brainhydra/state.json.
func printLossWarnings(out io.Writer, root string, force bool) {
	conflicts := countFiles(filepath.Join(root, bank.Dir, "conflicts"))
	notes, handoffs := 0, 0
	if _, err := os.Stat(filepath.Join(root, bank.Dir, "state.json")); err == nil {
		if st, err := state.Load(root); err == nil && st != nil {
			notes, handoffs = len(st.Notes), len(st.Handoffs)
		}
	}
	if conflicts > 0 {
		if force {
			fmt.Fprintf(out, "WARNING: --force will delete %d unreviewed copy/copies in .brainhydra/conflicts.\n", conflicts)
		} else {
			fmt.Fprintf(out, "WARNING: .brainhydra/conflicts holds %d unreviewed copy/copies of hand-edited blocks; they are kept unless you pass --force.\n", conflicts)
		}
	}
	if notes > 0 || handoffs > 0 {
		fmt.Fprintf(out, "WARNING: .brainhydra/state.json holds %d note(s) and %d handoff(s) that exist nowhere else and will be deleted (even with --keep-memory).\n", notes, handoffs)
		fmt.Fprintf(out, "         Save them first with: brainhydra export --project \"%s\" --output <file>\n", root)
	}
}

func describeStep(step cleanStep) string {
	path := step.Entry.Path
	if strings.HasPrefix(step.Detail, "unreadable") {
		return "fail on " + path + " (" + step.Detail + "); the file is left untouched"
	}
	switch step.Action {
	case actDelete:
		return "delete " + path
	case actDeleteTree:
		return "delete folder " + path + "/" + detailSuffix(step.Detail)
	case actRemoveBlock:
		if step.DeleteFile {
			return "remove the managed block from " + path + " and delete the file (nothing else is in it)"
		}
		return "remove the managed block from " + path + ", keeping the rest"
	case actRemoveHooks:
		s := "remove BrainHydra's hooks from " + path
		if step.DeleteFile {
			return s + " and delete the file (nothing else is in it)"
		}
		return s + ", keeping the rest"
	case actRemoveMCP:
		s := "remove the brainhydra server from " + path
		if step.DeleteFile {
			return s + " and delete the file (nothing else is in it)"
		}
		return s + ", keeping the rest"
	case actDeleteIfEmpty:
		return "delete folder " + path + "/ if empty"
	case actKeep:
		if step.Entry.Dir {
			return "keep " + path + "/" + detailSuffix(step.Detail)
		}
		return "keep " + path + detailSuffix(step.Detail)
	}
	return path
}

func detailSuffix(detail string) string {
	if detail == "" {
		return ""
	}
	return " (" + detail + ")"
}

// planClean works out, without writing anything, what clean does to every
// footprint entry. Only paths Footprint names are ever looked at.
func planClean(root string, keepMemory, force bool) []cleanStep {
	entries := harness.Footprint(root)
	// gone collects what the plan deletes, so an enclosing folder can be
	// predicted empty.
	gone := map[string]bool{}
	st, stErr := state.Load(root)
	expected := func(name string) string {
		if stErr != nil || st == nil {
			return ""
		}
		return st.Blocks[name]
	}
	steps := make([]cleanStep, 0, len(entries))
	for _, entry := range entries {
		step := cleanStep{Entry: entry, Action: actNone}
		if !entry.Exists {
			step.Detail = "not present"
			steps = append(steps, step)
			continue
		}
		switch entry.Remove {
		case harness.RemoveManagedBlock:
			if keepMemory && entry.Kind == harness.KindMemory {
				step.Action, step.Detail = actKeep, "--keep-memory"
				step.run = func() error { return nil }
				break
			}
			planBlock(root, &step, expected(entry.Path))
		case harness.RemoveGitignoreBlock:
			res, err := harness.StripGitignoreBlock(root, false)
			if err != nil {
				step.Detail = "unreadable: " + err.Error()
				break
			}
			if res.Found {
				step.Action, step.Touches, step.DeleteFile = actRemoveBlock, true, res.DeleteFile
				step.run = func() error { _, err := harness.StripGitignoreBlock(root, true); return err }
			} else {
				step.Detail = "no BrainHydra block"
			}
		case harness.RemoveHookEntries:
			res, err := harness.StripClaudeHooks(root, false)
			if err != nil {
				step.Detail = "unreadable: " + err.Error()
				step.run = func() error { return err }
				step.Action = actRemoveHooks
				break
			}
			if res.Found {
				step.Action, step.Touches, step.DeleteFile, step.Detail = actRemoveHooks, true, res.DeleteFile, res.Detail
				step.run = func() error { _, err := harness.StripClaudeHooks(root, true); return err }
			} else {
				step.Detail = "no BrainHydra hooks"
			}
		case harness.RemoveMCPServer:
			rel := entry.Path
			res, err := harness.StripMCPServer(root, rel, false)
			if err != nil {
				step.Detail = "unreadable: " + err.Error()
				step.Action = actRemoveMCP
				step.run = func() error { return err }
				break
			}
			if res.Found {
				step.Action, step.Touches, step.DeleteFile = actRemoveMCP, true, res.DeleteFile
				step.run = func() error { _, err := harness.StripMCPServer(root, rel, true); return err }
			} else {
				step.Detail = "no brainhydra server"
			}
		case harness.RemoveFile:
			step.Action, step.Touches = actDelete, true
			abs := entry.Abs
			step.run = func() error {
				if err := os.Remove(abs); err != nil && !os.IsNotExist(err) {
					return err
				}
				return nil
			}
			gone[abs] = true
		case harness.RemoveTree:
			step.Action, step.Touches = actDeleteTree, true
			n := countFiles(entry.Abs)
			if n > 0 {
				step.Detail = fmt.Sprintf("%d file(s)", n)
			}
			if n > 0 && entry.Path == bank.Dir+"/conflicts" && !force {
				// Unreviewed copies of hand-edited blocks: keep unless --force.
				step.Action = actKeep
				step.Detail = fmt.Sprintf("%d unreviewed file(s); review them, or pass --force to delete", n)
				step.run = func() error { return nil }
				break
			}
			abs := entry.Abs
			step.run = func() error { return os.RemoveAll(abs) }
			gone[abs] = true
		case harness.RemoveDirIfEmpty:
			abs := entry.Abs
			step.Action = actDeleteIfEmpty
			if emptyAfter(abs, gone) {
				gone[abs] = true
			} else {
				step.Action, step.Detail = actKeep, "not empty"
			}
			// Decided again at run time, when the earlier steps have happened.
			step.run = func() error {
				children, err := os.ReadDir(abs)
				if err != nil {
					if os.IsNotExist(err) {
						return nil
					}
					return err
				}
				if len(children) > 0 {
					return nil
				}
				return os.Remove(abs)
			}
		}
		if step.DeleteFile {
			gone[entry.Abs] = true
		}
		steps = append(steps, step)
	}
	return steps
}

// emptyAfter reports whether every child of dir is already planned for deletion.
func emptyAfter(dir string, gone map[string]bool) bool {
	children, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, child := range children {
		if !gone[filepath.Join(dir, child.Name())] {
			return false
		}
	}
	return true
}

func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}

// planBlock plans removing the managed block from a markdown file.
func planBlock(root string, step *cleanStep, expected string) {
	entry := step.Entry
	raw, err := os.ReadFile(entry.Abs)
	if err != nil {
		step.Detail = "unreadable: " + err.Error()
		step.Action = actRemoveBlock
		step.run = func() error { return err }
		return
	}
	text := string(raw)
	_, start, end, ok := bank.SelectBlock(text, expected)
	if !ok {
		step.Detail = "no BrainHydra block"
		if strings.Contains(text, bank.StartMarker) || strings.Contains(text, bank.EndMarker) {
			// Say why the file is left alone instead of silently skipping it.
			step.Action = actKeep
			step.Detail = "a brainhydra marker is unmatched or not BrainHydra's own; remove it by hand if you want it gone"
			step.run = func() error { return nil }
		}
		return
	}
	next := harness.CutBlock(text, start, end)
	trimmed := strings.TrimSpace(next)
	step.Action, step.Touches = actRemoveBlock, true
	step.DeleteFile = trimmed == "" || bank.IsGeneratedHeading(root, entry.Path, trimmed)
	abs := entry.Abs
	deleteFile := step.DeleteFile
	step.run = func() error {
		if deleteFile {
			return os.Remove(abs)
		}
		return fsutil.WriteString(abs, next)
	}
}

// unregister removes root from the user's project list, so the background
// watcher does not bring the files back. It reports whether anything changed.
func unregister(root string) (bool, error) {
	cfg := config.Load()
	kept := make([]config.Project, 0, len(cfg.Projects))
	for _, project := range cfg.Projects {
		if samePath(project.Path, root) {
			continue
		}
		if resolved, err := bank.Resolve(project.Path); err == nil && samePath(resolved, root) {
			continue
		}
		kept = append(kept, project)
	}
	if len(kept) == len(cfg.Projects) {
		return false, nil
	}
	cfg.Projects = kept
	return true, cfg.Save()
}

// detachDashboard asks a running dashboard to stop watching root and forget it.
func detachDashboard(root string) (string, error) {
	url := runningDashboard(7317)
	if url == "" {
		return "", nil
	}
	body, _ := json.Marshal(map[string]string{"path": root})
	client := http.Client{Timeout: 3 * time.Second}
	response, err := client.Post(url+"/api/detach", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s", strings.TrimSpace(string(raw)))
	}
	var reply struct {
		Detached string `json:"detached"`
	}
	if json.Unmarshal(raw, &reply) != nil || reply.Detached == "" {
		return "", errors.New("the running dashboard is an older version; restart it so it stops watching this project")
	}
	return "  done     the running dashboard stopped watching this project", nil
}
