package harness

import (
	"os"
	"path/filepath"

	"brainhydra/internal/bank"
	"brainhydra/internal/render"
	"brainhydra/internal/store"
)

// Kind classifies what a footprint entry is for.
type Kind string

const (
	KindMemory      Kind = "memory"      // generated memory document (wiki.md, index.md)
	KindInstruction Kind = "instruction" // the agent-facing entry file (AGENTS.md)
	KindHookConfig  Kind = "hook-config" // Claude Code hooks
	KindMCPConfig   Kind = "mcp-config"  // MCP server registration
	KindState       Kind = "state"       // BrainHydra's own local bookkeeping
	KindGitignore   Kind = "gitignore"   // the managed .gitignore block
)

// Removal says how to take an entry back out without harming anything that is
// not BrainHydra's.
type Removal string

const (
	// RemoveFile: the whole file is BrainHydra's own; delete it.
	RemoveFile Removal = "delete-file"
	// RemoveTree: the whole directory is BrainHydra's own; delete it recursively.
	RemoveTree Removal = "delete-tree"
	// RemoveManagedBlock: delete only the text between the brainhydra start and
	// end markers (bank.RemoveBlock). Everything outside stays. Then delete the
	// file when nothing is left except whitespace or the heading BrainHydra
	// generated when it created the file (bank.GeneratedHeading).
	RemoveManagedBlock Removal = "managed-block"
	// RemoveHookEntries: delete only BrainHydra's hook handlers (those
	// ClaudeHookInfo recognizes) and any hook group or "hooks" key that becomes
	// empty; delete the file when the settings object is then empty.
	RemoveHookEntries Removal = "hook-entries"
	// RemoveMCPServer: delete only mcpServers["brainhydra"]; delete the file
	// when the JSON object is then empty.
	RemoveMCPServer Removal = "mcp-server"
	// RemoveGitignoreBlock: delete the lines from "# brainhydra:start" through
	// "# brainhydra:end"; delete the file when nothing else is left.
	RemoveGitignoreBlock Removal = "gitignore-block"
	// RemoveDirIfEmpty: remove the directory only when nothing else is in it;
	// the user's other files there are never touched. Run after its children.
	RemoveDirIfEmpty Removal = "delete-dir-if-empty"
)

// Entry is one path BrainHydra may create or modify in a project.
type Entry struct {
	// Path is relative to the project root, slash-separated. A directory entry
	// covers everything below it.
	Path string `json:"path"`
	// Abs is the absolute, OS-native path.
	Abs  string `json:"abs"`
	Kind Kind   `json:"kind"`
	// Shared is true when the path is meant to be committed and shared with the
	// team; false when it is local-only (gitignored) and names this machine.
	Shared bool `json:"shared"`
	// Dir marks a directory entry.
	Dir    bool    `json:"dir,omitempty"`
	Remove Removal `json:"remove"`
	// Optional entries are only created on demand (a conflict copy, a prune
	// backup); a plain install plus sync does not create them.
	Optional bool `json:"optional,omitempty"`
	// Exists reports whether the path is present right now.
	Exists bool `json:"exists"`
	// Note is a short human description for `status`.
	Note string `json:"note"`
}

// Footprint returns every path BrainHydra may create or modify in the project
// at root, parents after their children so removing in order is safe. It is the
// single declaration `status` and `clean` rely on: every writer in this module
// must stay within it, and a test installs and syncs a project and fails when a
// file appears that is not listed here.
func Footprint(root string) []Entry {
	if !bank.Shared() {
		return centralFootprint(root)
	}
	shim, err := filepath.Rel(root, render.ShimPath(root))
	if err != nil {
		shim = ".brainhydra/bin/brainhydra"
	}
	shim = filepath.ToSlash(shim)
	local := func(path string, kind Kind, remove Removal, optional bool, note string) Entry {
		return Entry{Path: path, Kind: kind, Remove: remove, Optional: optional, Note: note}
	}
	entries := []Entry{
		{Path: bank.AgentsFile, Kind: KindInstruction, Shared: true, Remove: RemoveManagedBlock,
			Note: "agent entry file; BrainHydra owns only its managed block"},
		{Path: bank.WikiFile, Kind: KindMemory, Shared: true, Remove: RemoveManagedBlock,
			Note: "decisions, latest handoff, recent sessions (commit this)"},
		{Path: bank.IndexFile, Kind: KindMemory, Shared: true, Remove: RemoveManagedBlock,
			Note: "code map (commit this)"},
		{Path: ".gitignore", Kind: KindGitignore, Shared: true, Remove: RemoveGitignoreBlock,
			Note: "keeps local state and integration configs out of git"},
		local(ClaudeSettingsRel, KindHookConfig, RemoveHookEntries, false, "Claude Code hooks (names this machine's executable)"),
		local(ClaudeMCPRel, KindMCPConfig, RemoveMCPServer, false, "Claude Code MCP registration"),
		local(FreebuffMCPRel, KindMCPConfig, RemoveMCPServer, false, "Freebuff MCP registration"),
		local(bank.Dir+"/state.json", KindState, RemoveFile, false, "notes, handoffs and session digests"),
		local(bank.Dir+"/state.json.pre-prune", KindState, RemoveFile, true, "state copy made by prune"),
		local(bank.Dir+"/state.json.pre-import", KindState, RemoveFile, true, "state copy made by import"),
		local(bank.Dir+"/journal.md", KindState, RemoveFile, false, "rendered journal of every session digest"),
		local(bank.Dir+"/sync.lock", KindState, RemoveFile, true, "write lock; present only while a sync runs"),
		local(shim, KindState, RemoveFile, false, "project launcher used by the committed prompt"),
		local(bank.Dir+"/conflicts", KindState, RemoveTree, true, "managed blocks that were edited by hand, kept for review"),
		local(".claude", KindHookConfig, RemoveDirIfEmpty, false, "parent folder of the Claude Code settings"),
		local(".agents", KindMCPConfig, RemoveDirIfEmpty, false, "parent folder of the Freebuff MCP config"),
	}
	// .brainhydra/bin holds only the launcher.
	entries = append(entries, local(bank.Dir+"/bin", KindState, RemoveDirIfEmpty, false, "launcher folder"))
	entries = append(entries, Entry{Path: bank.Dir, Kind: KindState, Remove: RemoveDirIfEmpty,
		Note: "BrainHydra's folder; removed once empty (wiki.md and index.md are removed first)"})
	for i := range entries {
		e := &entries[i]
		e.Abs = filepath.Join(root, filepath.FromSlash(e.Path))
		_, statErr := os.Stat(e.Abs)
		e.Exists = statErr == nil
		e.Dir = e.Remove == RemoveTree || e.Remove == RemoveDirIfEmpty
	}
	return entries
}

// centralFootprint is every file the default layout owns for a project. All of
// them live in the central store, so clean removes the store and never touches
// the project.
func centralFootprint(root string) []Entry {
	storeRoot, err := store.Root(root)
	if err != nil {
		return nil
	}
	local := func(name string, kind Kind, remove Removal, optional bool, note string) Entry {
		return Entry{
			Path:     "store/" + name,
			Abs:      filepath.Join(storeRoot, filepath.FromSlash(name)),
			Kind:     kind,
			Remove:   remove,
			Optional: optional,
			Note:     note,
		}
	}
	entries := []Entry{
		local("wiki.md", KindMemory, RemoveFile, false, "decisions, latest handoff, recent sessions"),
		local("index.md", KindMemory, RemoveFile, false, "code map"),
		local("journal.md", KindState, RemoveFile, false, "every session digest"),
		local("state.json", KindState, RemoveFile, false, "notes, handoffs and session digests"),
		local("rules.json", KindState, RemoveFile, false, "learned rules"),
		local("rules.md", KindState, RemoveFile, false, "rendered rules"),
		local("inbox", KindState, RemoveTree, true, "events posted by hook-based agents"),
		local("conflicts", KindState, RemoveTree, true, "managed blocks edited by hand"),
		local("project.json", KindState, RemoveFile, false, "project identity record"),
	}
	entries = append(entries, Entry{
		Path:   "store",
		Abs:    storeRoot,
		Kind:   KindState,
		Remove: RemoveDirIfEmpty,
		Note:   "BrainHydra's store for this project",
	})
	for i := range entries {
		_, statErr := os.Stat(entries[i].Abs)
		entries[i].Exists = statErr == nil
		entries[i].Dir = entries[i].Remove == RemoveTree || entries[i].Remove == RemoveDirIfEmpty
	}
	return entries
}
