# Seeing and undoing what BrainHydra writes

BrainHydra writes in a small, fixed set of places in a project. `harness.Footprint` (`internal/harness/footprint.go`) is the single declaration of that set, and both `brainhydra status` and `brainhydra clean` are driven by it. A test installs and syncs a project and fails if a file appears that the footprint does not list.

## `brainhydra status`

```sh
brainhydra status [--project DIR] [--json]
```

Lists every path BrainHydra writes in the project: its kind, whether it is committed or local-only, whether it exists now, and its size. `--json` prints the same data for scripts (each entry carries `path`, `kind`, `shared`, `remove`, `optional`, `exists` and `note`).

## What each file is

| Path | Kind | Committed? | What BrainHydra owns |
| --- | --- | --- | --- |
| `AGENTS.md` | instruction | yes | Only the managed block between the brainhydra markers. It points agents at the two files below. |
| `.brainhydra/wiki.md` | memory | yes | The managed block: latest handoff, decisions, recent outcomes. |
| `.brainhydra/index.md` | memory | yes | The managed block: the code map. |
| `.gitignore` | gitignore | yes | The lines from `# brainhydra:start` to `# brainhydra:end`, which keep the local files out of git. |
| `.claude/settings.local.json` | hook-config | local only | BrainHydra's Claude Code hook handlers (they name this machine's executable). |
| `.mcp.json` | mcp-config | local only | The `brainhydra` entry under `mcpServers`. |
| `.agents/mcp.json` | mcp-config | local only | The `brainhydra` entry for Freebuff. |
| `.brainhydra/state.json` | state | local only | Notes, handoffs and session digests. |
| `.brainhydra/journal.md` | state | local only | Rendered journal of the digests. |
| `.brainhydra/bin/brainhydra` (`.cmd` on Windows) | state | local only | Project launcher named by the committed prompt. |
| `.brainhydra/conflicts/` | state | local only | Managed blocks that were edited by hand, kept for review. Created on demand. |
| `.brainhydra/state.json.pre-prune`, `.pre-import`, `.brainhydra/sync.lock` | state | local only | Backups from `prune` and `import`, and a transient write lock. Created on demand. |

"Committed" means meant to be committed: `.gitignore` itself is an ordinary project file whose BrainHydra lines are a managed block. Everything marked local-only is ignored by that block. The `.claude`, `.agents` and `.brainhydra` folders themselves are listed so `clean` can remove them once empty.

BrainHydra does not write `CLAUDE.md`, `GEMINI.md`, Copilot or Cursor files. `AGENTS.md` is the only agent entry file.

## `brainhydra clean`

```sh
brainhydra clean [--project DIR] [--yes] [--keep-memory] [--force]
```

Without `--yes` it is a dry run: it prints what it would do and changes nothing. With `--yes` it removes everything BrainHydra added and unregisters the project from the per-user list of attached projects.

Removal never touches anything that is not BrainHydra's:

- **Managed blocks** (`AGENTS.md`, `wiki.md`, `index.md`, `.gitignore`): only the text between the markers is deleted. Your text around it stays. A file is deleted only when nothing is left but whitespace or the heading BrainHydra generated when it created the file.
- **Hooks**: only BrainHydra's handlers are removed, plus any hook group that becomes empty. Your other hooks and settings stay; the file is deleted only if the settings object ends up empty.
- **MCP files**: only the `brainhydra` server entry is removed; the file is deleted only if the object ends up empty.
- **State, journal, launcher, conflicts, backups and lock**: BrainHydra's own files, deleted.
- **Folders** (`.claude`, `.agents`, `.brainhydra/bin`, `.brainhydra`): removed only when empty, after their contents.

`--force` also deletes `.brainhydra/conflicts/` when it holds hand-edited copies you have not reviewed; without it that folder is kept. The dry run warns how many conflict copies, notes and handoffs would be lost.

`--keep-memory` leaves `.brainhydra/wiki.md` and `.brainhydra/index.md` in place, so the committed memory survives while the hooks, MCP entries and local state are removed.

## Uninstalling BrainHydra from a project

1. `brainhydra status` to see what exists.
2. `brainhydra clean` to preview, then `brainhydra clean --yes` (add `--keep-memory` to keep the committed memory files).
3. Review `git status` and commit the removal.

`clean` removes the project's local state, including digests and notes in `.brainhydra/state.json`. To keep them first, run `brainhydra export --output FILE` ([`archive.md`](archive.md)). To remove BrainHydra from the machine, uninstall it from Add/Remove Programs on Windows, or delete the files `install.sh` placed on macOS and Linux.
