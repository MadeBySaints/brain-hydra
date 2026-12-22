# Zero-footprint memory

BrainHydra writes nothing into the projects it watches. Every file it owns for a
project lives in one central folder:

```
%APPDATA%\BrainHydra\projects\<name>-<8 hex of the path hash>\
  project.json    original path, name, remote, layout, timestamps
  wiki.md         decisions, latest handoff, recent sessions
  index.md        code map
  journal.md      every session digest
  state.json      notes, handoffs, digests, stamps
  rules.json      learned rules
  rules.md        rendered rules
  inbox\          events posted by hook-based agents (Capy, Freecode)
  conflicts\      managed blocks edited by hand
  sync.lock
```

The slug is the folder name plus eight hex characters of the canonical absolute
path, case-folded on Windows, so two folders with the same name never share a
store and a re-cased path keeps its own.

## What is not written

`AGENTS.md`, `.brainhydra/`, `.gitignore`, `.claude/settings.local.json`,
`.mcp.json` and `.agents/mcp.json` are never created or changed. `brainhydra
status` shows the store path; `brainhydra clean` removes the store and leaves the
project alone.

## How an agent gets briefed

Hooks, not files:

- **Claude Code:** `brainhydra init` merges the lifecycle hooks into
  `~/.claude/settings.json`. The hook reads the project from the payload's `cwd`.
- **Capy:** a separately distributed plugin can call `brainhydra context --recent`
  at session start and `brainhydra ingest` as work happens.
- **Freecode:** the transcript reader picks up sessions from its SQLite store.
- **Codex, Gemini, Aider:** no hook. They get memory through the MCP server, or
  not at all.

## Shared layout

A team that wants the memory in git can opt one project in:

```sh
brainhydra init --shared
```

That keeps `AGENTS.md`, `.brainhydra/wiki.md`, `.brainhydra/index.md` and the
`.gitignore` block in the project, exactly as before. Everything else still lives
in the central store. `BRAINHYDRA_LAYOUT=shared` forces the layout for every
project, which the test suite uses.

`brainhydra share --to <path>` writes a redacted copy of the two memory documents
to a path you choose. It is a copy, not a managed block.

## Migration

`brainhydra init` on a project that still has the old layout moves
`.brainhydra/wiki.md`, `index.md`, `state.json`, `journal.md` and `conflicts/`
into the store, then removes the managed blocks and BrainHydra's hook entries.
`--dry-run` prints the plan without writing. Take a backup of `state.json` first:
the move is the one destructive step.
