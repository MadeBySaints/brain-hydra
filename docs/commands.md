# Commands and configuration

The project defaults to the current directory or `$BRAINHYDRA_PROJECT`; every command that takes a project also accepts `--project DIR`. `brainhydra --help` prints the same list.

## Commands

| Command | Does |
| --- | --- |
| `brainhydra init [--project DIR]` | Create the memory files, the project launcher, Claude Code hooks, both MCP registrations and the `.gitignore` block, then run a first sync. Existing instructions, unrelated hooks and other MCP servers are kept. |
| `brainhydra status [--project DIR] [--json]` | List every file BrainHydra writes in the project. See [`status-and-clean.md`](status-and-clean.md). |
| `brainhydra clean [--project DIR] [--yes] [--keep-memory] [--force]` | Dry run by default; with `--yes`, remove everything BrainHydra added. See [`status-and-clean.md`](status-and-clean.md). |
| `brainhydra sync [--project DIR] [--quiet]` | Read new sessions and refresh `.brainhydra/wiki.md`, `.brainhydra/index.md` and the `AGENTS.md` block. |
| `brainhydra remember "text"` | Record a decision in `.brainhydra/wiki.md`. `brainhydra note "text"` is a shortcut. |
| `brainhydra handoff --summary "..." [--next STEP] [--avoid NOTE] [--open QUESTION] [--card URL]` | Record where this session stopped; the next session sees it first. `--card` links a BoardHydra card ([`boardhydra.md`](boardhydra.md)). |
| `brainhydra forget --note "text"` or `--session ID --source NAME` | Remove a note, or tombstone a session. |
| `brainhydra retain [--journal-sessions N] [--journal-bytes N] [--clear]` | Cap the rendered journal. See [`retention.md`](retention.md). |
| `brainhydra prune --before DATE --archive FILE [--dry-run]` | Archive old digests, then remove exactly those. |
| `brainhydra export [--output FILE]` / `brainhydra import FILE [--json]` | Portable, redacted archive and additive merge. See [`archive.md`](archive.md). |
| `brainhydra context [--recent] [--query Q] [--max-bytes N]` | Print the prioritized memory within a byte budget. |
| `brainhydra search "terms" [--limit N] [--all] [--archive FILE]` | Rank notes, digests and memory lines; filters `source:`, `file:`, `after:`. `--all` searches every attached project; `--archive` searches a pruned archive. |
| `brainhydra conflicts [--show FILE] [--prompt FILE] [--dismiss FILE\|--dismiss-all] [--json]` | Review managed blocks preserved in `.brainhydra/conflicts/`. See [`recovery.md`](recovery.md). |
| `brainhydra projects [--json] [--prune]` | List attached projects; `--prune` forgets folders that no longer exist. |
| `brainhydra recap [--days N] [--json]` | A dated recap extracted from stored sessions, commits, decisions and handoffs. |
| `brainhydra doctor [--fix]` | Check markers, state, integrations, stores and secrets; `--fix` repairs only BrainHydra's own integrations. |
| `brainhydra prompt` | Print the session-start note. |
| `brainhydra hook` | Claude Code hook entry point (reads JSON on stdin). |
| `brainhydra mcp` | MCP stdio server. |
| `brainhydra desktop [--port 7317] [--tray]` | Local dashboard with a folder picker, a portfolio of attached projects and one silent watcher per project. |

## MCP tools

The server is named `brainhydra`: `search`, `context` (accepts `mode: "recent"` and `maxBytes`), `remember`, `handoff`, `forget`, `sync`.

## The dashboard

`brainhydra desktop` serves on `127.0.0.1` and opens a standalone window (Edge app mode, falling back to the default browser). **Projects** shows each project's freshness, counts, latest handoff and preserved conflicts; the project view previews the memory files and records notes and handoffs. A health chip lists anything that needs attention. `/mobile` is a read-only phone-sized view ([`mobile.md`](mobile.md)).

On Windows, `--tray` keeps BrainHydra running from the notification area after the window closes (right-click for **Open BrainHydra** and **Quit BrainHydra**). On macOS and Linux there is no tray icon: `--tray` keeps the server in the foreground until Ctrl+C. Running `brainhydra desktop` again focuses the open dashboard; with `--project` it switches the running dashboard to that folder.

## What BrainHydra reads

- Claude Code: `~/.claude/projects/**/*.jsonl`, filtered by each record's `cwd`.
- Codex: `~/.codex/sessions/**/*.jsonl`, filtered by `session_meta.cwd`.
- Freebuff CLI: `~/.config/manicode/projects/<folder>/chats/*/chat-messages.json`. The store is keyed by folder name, so two projects with the same folder name share one store.
- Freebuff Desktop: `<project>/.freebuff/desktop-v2.db`, or the older `~/.config/freebuff-desktop/projects/<slug>/desktop-v2.db`. Only locally executed threads have messages.
- Aider: `<project>/.aider.chat.history.md`.
- Gemini CLI: `~/.gemini/tmp/<project-slug>/chats/*.jsonl` (and the older `.json`), filtered by `.project_root` or `~/.gemini/projects.json`.

`BRAINHYDRA_CLAUDE_DIR`, `BRAINHYDRA_CODEX_DIR`, `BRAINHYDRA_FREEBUFF_DIR`, `BRAINHYDRA_FREEBUFF_DESKTOP_DIR` and `BRAINHYDRA_GEMINI_DIR` override those roots (tests use temporary ones). Unchanged files are not read again. A digest keeps the first three prompts and the latest, the last assistant text, the model and the files touched. Every digest and note passes a credential scrub (keys, tokens, private keys, `password=`/`token=`) before it is written.

## Webhooks

Set `BRAINHYDRA_WEBHOOK_URL` to have BrainHydra POST a small JSON event after a sync that changed memory, a note, a handoff or a forget. The endpoint must be loopback unless `BRAINHYDRA_WEBHOOK_ALLOW_REMOTE=1` is set deliberately. `BRAINHYDRA_WEBHOOK_TOKEN`, when set, is sent as a bearer token.

```json
{ "event": "note", "project": "my-project", "at": "2026-12-06T12:00:00Z", "notes": 11, "text": "The board links the current card." }
```

Events are `sync`, `note`, `handoff` and `forget`. The body never contains a transcript or a path BrainHydra adds; the project is only its base name. Text you record is sent verbatim after redaction. Delivery is one attempt with a two-second timeout; a failure prints a warning (and appears as `webhookError` in JSON) but never fails the memory write.
