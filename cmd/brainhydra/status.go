package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"brainhydra/internal/bank"
	"brainhydra/internal/config"
	"brainhydra/internal/engine"
	"brainhydra/internal/harness"
	"brainhydra/internal/store"
	"brainhydra/internal/version"
)

// statusSchema is the version of the `status --json` document. Fields are only
// ever added within a schema.
const statusSchema = 1

// footprintRow is one managed path in `status`.
type footprintRow struct {
	Path     string    `json:"path"`
	Kind     string    `json:"kind"`
	Shared   bool      `json:"shared"`
	Scope    string    `json:"scope"` // "shared" (committed) or "local" (git-ignored)
	Dir      bool      `json:"dir,omitempty"`
	Optional bool      `json:"optional,omitempty"`
	Exists   bool      `json:"exists"`
	Size     int64     `json:"sizeBytes"`
	Note     string    `json:"note"`
	Clean    cleanJSON `json:"clean"`
}

// cleanJSON is what `brainhydra clean --yes` would do to one path.
type cleanJSON struct {
	Action     string `json:"action"`
	DeleteFile bool   `json:"deleteFile,omitempty"`
	Detail     string `json:"detail,omitempty"`
}

type footprintSummary struct {
	Present int `json:"present"`
	Files   int `json:"files"`
	Folders int `json:"folders"`
	Shared  int `json:"shared"`
	Local   int `json:"local"`
	Absent  int `json:"optionalAbsent"`
}

// statusDoc embeds engine.Status so every key `status --json` printed before
// is still there; the new keys are additions.
type statusDoc struct {
	engine.Status
	InspectError string           `json:"inspectError,omitempty"`
	Schema       int              `json:"schema"`
	Version      string           `json:"version"`
	Registered   bool             `json:"registered"`
	Watcher      string           `json:"watcher"` // watching, not-watching, not-running, unchecked
	Footprint    []footprintRow   `json:"footprint"`
	Summary      footprintSummary `json:"summary"`
}

func cmdStatus(args []string) {
	if code := runStatus(args, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}

func runStatus(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(errOut)
	project := fs.String("project", "", "project folder")
	jsonOut := fs.Bool("json", false, "print JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveProject(*project)
	if err != nil {
		fmt.Fprintf(errOut, "brainhydra: %v\n", err)
		return 1
	}
	bank.SetSharedFrom(root)
	doc := buildStatus(root)
	if *jsonOut {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(doc); err != nil {
			fmt.Fprintf(errOut, "brainhydra: %v\n", err)
			return 1
		}
		return 0
	}
	printStatus(out, doc)
	return 0
}

// resolveProject is projectRoot without the process exit: --project, then
// $BRAINHYDRA_PROJECT, then the current directory.
func resolveProject(value string) (string, error) {
	path := value
	if path == "" {
		path = os.Getenv("BRAINHYDRA_PROJECT")
	}
	if path == "" {
		path, _ = os.Getwd()
	}
	root, err := bank.Resolve(path)
	if err != nil {
		return "", fmt.Errorf("%v: %s (not a folder)", err, path)
	}
	return root, nil
}

func buildStatus(root string) statusDoc {
	doc := statusDoc{Schema: statusSchema, Version: version.Version}
	status, err := engine.Inspect(root)
	doc.Status = status
	if status.Root == "" {
		doc.Status.Root = root
		doc.Status.Name = bank.Name(root)
	}
	if err != nil {
		doc.InspectError = err.Error()
	}
	doc.Registered = isRegistered(root)
	doc.Watcher = dashboardWatcher(root)
	plan := planClean(root, false, false)
	byPath := map[string]cleanStep{}
	for _, step := range plan {
		byPath[step.Entry.Path] = step
	}
	doc.Footprint = []footprintRow{}
	for _, entry := range harness.Footprint(root) {
		row := footprintRow{
			Path: entry.Path, Kind: string(entry.Kind), Shared: entry.Shared, Dir: entry.Dir,
			Optional: entry.Optional, Exists: entry.Exists, Note: entry.Note, Scope: "local",
		}
		if entry.Shared {
			row.Scope = "shared"
		}
		if entry.Exists {
			row.Size = pathSize(entry.Abs)
		}
		step := byPath[entry.Path]
		row.Clean = cleanJSON{Action: step.Action, DeleteFile: step.DeleteFile, Detail: step.Detail}
		doc.Footprint = append(doc.Footprint, row)
		switch {
		case entry.Exists:
			doc.Summary.Present++
			if entry.Dir {
				doc.Summary.Folders++
			} else {
				doc.Summary.Files++
			}
			if entry.Shared {
				doc.Summary.Shared++
			} else {
				doc.Summary.Local++
			}
		case entry.Optional:
			doc.Summary.Absent++
		}
	}
	return doc
}

func printStatus(out io.Writer, doc statusDoc) {
	status := doc.Status
	fmt.Fprintln(out, "Project:   ", status.Root)
	fmt.Fprintf(out, "Version:    %s\n", doc.Version)
	if bank.Shared() {
		fmt.Fprintf(out, "Memory:     AGENTS.md %s · .brainhydra/wiki.md %s · .brainhydra/index.md %s\n",
			present(status.Agents), present(status.Wiki), present(status.Index))
	} else {
		storeRoot, _ := store.Root(status.Root)
		fmt.Fprintf(out, "Memory:     %s (nothing in the project)\n", storeRoot)
	}
	fmt.Fprintf(out, "Sessions:   %d\nNotes:      %d\n", status.Sessions, status.Notes)
	if status.Handoff != "" {
		fmt.Fprintf(out, "Handoff:    %s · %s\n", status.HandoffAt.Format("2 Jan 2006 15:04"), status.Handoff)
	}
	if status.CloudOnly > 0 && !engine.SuppressCloudWarnings() {
		fmt.Fprintf(out, "Cloud only: %d chat(s) with no local transcript\n", status.CloudOnly)
	}
	if status.ConflictCount > 0 {
		fmt.Fprintf(out, "Preserved:  %d block(s) in .brainhydra/conflicts need review\n", status.ConflictCount)
	}
	for _, conflict := range status.Conflicts {
		fmt.Fprintf(out, "            %s\n", conflict)
	}
	for _, issue := range status.Issues {
		fmt.Fprintf(out, "Unreadable: %s\n", issue)
	}
	if doc.InspectError != "" {
		fmt.Fprintf(out, "Unreadable: %s\n", doc.InspectError)
	}
	for i, cov := range status.Coverage {
		label := "Coverage:  "
		if i > 0 {
			label = "           "
		}
		line := fmt.Sprintf("%s%s: %d read(s), %d for this project", label, cov.Source, cov.Seen, cov.Matched)
		if cov.Other > 0 {
			line += fmt.Sprintf(", %d for other folders", cov.Other)
		}
		fmt.Fprintln(out, line)
	}
	if !status.LastSync.IsZero() {
		fmt.Fprintf(out, "Last sync:  %s\n", status.LastSync.Format("2 Jan 2006 15:04"))
	}
	fmt.Fprintf(out, "Claude hooks: %s\nClaude MCP:   %s\nFreebuff MCP: %s\n", onOff(status.Claude), onOff(status.ClaudeMCP), onOff(status.Freebuff))
	fmt.Fprintf(out, "Registered: %s\n", yesNo(doc.Registered, "yes (in your project list)", "no (not in your project list)"))
	fmt.Fprintf(out, "Watcher:    %s\n", watcherText(doc.Watcher))

	fmt.Fprintln(out)
	tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PATH\tKIND\tSCOPE\tSIZE\tCLEAN WOULD")
	for _, row := range doc.Footprint {
		if !row.Exists && row.Optional {
			continue
		}
		size, action := "-", "-"
		if row.Exists {
			size = humanSize(row.Size)
			action = describeAction(row.Clean)
		}
		path := row.Path
		if row.Dir {
			path += "/"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", path, row.Kind, row.Scope, size, action)
	}
	tw.Flush()
	s := doc.Summary
	line := fmt.Sprintf("%d files", s.Files)
	if s.Folders > 0 {
		line += fmt.Sprintf(", %d folders", s.Folders)
	}
	line += fmt.Sprintf(", %d shared/committed, %d local-only", s.Shared, s.Local)
	fmt.Fprintln(out, line)
}

func yesNo(value bool, yes, no string) string {
	if value {
		return yes
	}
	return no
}

func watcherText(value string) string {
	switch value {
	case "watching":
		return "the running dashboard is watching this project"
	case "not-watching":
		return "the running dashboard is not watching this project"
	case "unchecked":
		return "not checked (BRAINHYDRA_NO_SPAWN is set)"
	}
	return "no dashboard running"
}

func describeAction(c cleanJSON) string {
	switch c.Action {
	case actDelete:
		return "delete"
	case actDeleteTree:
		return "delete folder"
	case actRemoveBlock:
		if c.DeleteFile {
			return "remove block, delete file"
		}
		return "remove block"
	case actRemoveHooks:
		if c.DeleteFile {
			return "remove hooks, delete file"
		}
		return "remove hooks"
	case actRemoveMCP:
		if c.DeleteFile {
			return "remove server entry, delete file"
		}
		return "remove server entry"
	case actDeleteIfEmpty:
		return "delete if empty"
	case actKeep:
		if c.Detail != "" {
			return "keep (" + c.Detail + ")"
		}
		return "keep"
	}
	if c.Detail != "" {
		return "leave alone (" + c.Detail + ")"
	}
	return "leave alone"
}

func humanSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
}

// pathSize is a file's size or a folder's total.
func pathSize(path string) int64 {
	info, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		return info.Size()
	}
	var total int64
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, e := d.Info(); e == nil {
			total += fi.Size()
		}
		return nil
	})
	return total
}

func present(ok bool) string {
	if ok {
		return "present"
	}
	return "missing"
}

// samePath compares two folder paths the way the platform's file system does.
func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// isRegistered reports whether root is in the user's project list.
func isRegistered(root string) bool {
	for _, project := range config.Load().Projects {
		if samePath(project.Path, root) {
			return true
		}
		if resolved, err := bank.Resolve(project.Path); err == nil && samePath(resolved, root) {
			return true
		}
	}
	return false
}

// dashboardWatcher asks a running dashboard whether it watches root. It is
// skipped under BRAINHYDRA_NO_SPAWN so tests never talk to a real dashboard.
func dashboardWatcher(root string) string {
	if os.Getenv("BRAINHYDRA_NO_SPAWN") != "" {
		return "unchecked"
	}
	url := runningDashboard(7317)
	if url == "" {
		return "not-running"
	}
	client := http.Client{Timeout: 2 * time.Second}
	response, err := client.Get(url + "/api/status")
	if err != nil {
		return "not-running"
	}
	defer response.Body.Close()
	var payload struct {
		Portfolio []struct {
			Resolved string `json:"resolved"`
			Path     string `json:"path"`
			Watching bool   `json:"watching"`
		} `json:"portfolio"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&payload) != nil {
		return "not-watching"
	}
	for _, entry := range payload.Portfolio {
		if (samePath(entry.Resolved, root) || samePath(entry.Path, root)) && entry.Watching {
			return "watching"
		}
	}
	return "not-watching"
}
