<p align="center">
  <img src="assets/brainhydra-logo.png" alt="BrainHydra" width="160">
</p>

<h1 align="center">BrainHydra</h1>

<p align="center"><strong>A local brain for your coding agents.</strong></p>

BrainHydra, from [Hydra Software](https://hydrasoftware.dev/brainhydra), is a single local binary. It keeps a project's memory current while you work and hands each new agent session a short briefing, so the next session starts where the last one stopped. No account, no cloud, no runtime dependencies.

- **Remembers.** It reads session transcripts from Claude Code, Codex, Freebuff, Aider and Gemini CLI, and turns them into short digests, decisions and a code map.
- **Briefs.** At the start of a session the agent gets the latest handoff, the decisions and the code map, through Claude Code hooks, an MCP server, and `AGENTS.md` for agents that read it.
- **Stays in view.** A dashboard on your own machine, a tray icon on Windows, and `brainhydra status` / `brainhydra clean` to see and undo everything it wrote.

<p align="center">
  <img src="docs/screenshots/dashboard.png" alt="The BrainHydra dashboard showing a project's wiki: the latest handoff, decisions and notes" width="100%">
</p>

## See it in action

A real run on a small demo project, `orbit-notes` (a Go note-taking API with eight commits and three Claude Code sessions). The project and its sessions are synthetic; every screenshot shows the actual output of the `brainhydra` binary and dashboard.

**1. Connect the project.** `brainhydra init` writes the memory files, hooks and MCP entries, and the first sync reads the three existing sessions. Only the shared files show up in `git status`.

![Terminal: brainhydra init, git status and the files it created](docs/screenshots/seed-1-init.png)

**2. Record decisions and a handoff.** Three `remember` calls capture decisions; `handoff` says where the work stopped, what comes next and what to avoid.

![Terminal: three brainhydra remember commands, a brainhydra handoff command and a sync](docs/screenshots/seed-2-remember-handoff.png)

**3. Brief the next session.** `brainhydra context --recent` is what a new agent session starts with: the handoff first, then recent outcomes with the commits they landed in, then the decisions.

![Terminal: the briefing printed by brainhydra context --recent](docs/screenshots/seed-3-briefing.png)

**4. Search the memory.** `brainhydra search` ranks session digests, notes and memory lines for a term.

![Terminal: brainhydra search for pagination, showing a session digest, a note and memory lines](docs/screenshots/seed-6-search.png)

**5. See the footprint.** `brainhydra status` lists every file BrainHydra manages, which are committed and what `clean` would do.

![Terminal: brainhydra status with session and note counts and the list of managed files](docs/screenshots/seed-4-status.png)

**6. Undo it.** `brainhydra clean` is a dry run until you pass `--yes`: it previews everything it would remove and warns about memory that exists nowhere else.

![Terminal: brainhydra clean dry run listing what would be removed](docs/screenshots/seed-5-clean-dry-run.png)

**7. The dashboard.** The same memory in a window: counts for sessions and notes, the handoff, decisions and recent sessions, and the code map on the `index.md` tab.

<table>
  <tr>
    <td width="50%"><img src="docs/screenshots/dashboard.png" alt="The wiki tab for orbit-notes with 3 sessions and 3 notes, the latest handoff and the decisions"></td>
    <td width="50%"><img src="docs/screenshots/code-map.png" alt="The index tab for orbit-notes: tests, recent git history, languages and layout"></td>
  </tr>
</table>

## What it writes in your project

Only `AGENTS.md` and a hidden `.brainhydra/` folder. BrainHydra does not create `CLAUDE.md`, `GEMINI.md` or any other per-agent instruction file.

```text
your-project/
  AGENTS.md                  committed   a small managed block pointing agents at the two files below
  .gitignore                 committed   a small managed block that keeps the local files out of git
  .brainhydra/
    wiki.md                  committed   latest handoff, decisions, recent outcomes
    index.md                 committed   code map
    state.json, journal.md   local only  digests, notes, handoffs; rendered journal
    conflicts/, bin/         local only  preserved edits; project launcher
  .claude/settings.local.json  local only  Claude Code hooks
  .mcp.json, .agents/mcp.json  local only  MCP registration
```

The committed files are meant for your team: `AGENTS.md`, `.brainhydra/wiki.md` and `.brainhydra/index.md`. Everything else names this machine and is gitignored through the managed block. BrainHydra only ever rewrites text between its own markers (`<!-- brainhydra:start -->` and `<!-- brainhydra:end -->`); the rest of your files is yours. Run `brainhydra status` for the live list.

## Quick start

**Windows.** Download `BrainHydra-Setup-2.0.0.exe` from the [releases page](https://github.com/MadeBySaints/brain-hydra/releases) and run it. It installs for the current user under `%LOCALAPPDATA%\Programs\BrainHydra` and needs no administrator rights. The installer is not code-signed, so SmartScreen may say "Windows protected your PC": choose **More info**, then **Run anyway**.

**macOS and Linux.** Download the archive for your platform, then:

```sh
tar -xzf brainhydra_2.0.0_<os>_<arch>.tar.gz
./brainhydra_2.0.0_<os>_<arch>/install.sh        # installs to ~/.local; --prefix DIR to change
```

Builds are not signed or notarized; on macOS, open the app once with right-click, then **Open**. Check downloads against `SHA256SUMS.txt`.

**Connect a project.** Either open the dashboard and pick a folder, or from a terminal:

```sh
cd your-project
brainhydra init        # writes the files, hooks and MCP entry, then runs a first sync
brainhydra doctor      # checks the result; --fix repairs BrainHydra's own integrations
```

In Claude Code, approve the BrainHydra server once with `/mcp`.

## Daily use

You mostly do nothing: the hooks keep the memory current, and the dashboard runs a 30-second watcher for every attached project. When you want control:

```sh
brainhydra desktop                      # dashboard on 127.0.0.1 (--tray keeps it in the tray)
brainhydra remember "We use SQLite, not Postgres"
brainhydra handoff --summary "Added login" --next "Write tests" --avoid "Do not touch the session store"
brainhydra search "login"               # --all searches every attached project
brainhydra context --recent             # what a new session would see
brainhydra sync                         # refresh now
```

Every command is listed in [`docs/commands.md`](docs/commands.md).

## See and undo what it wrote

```sh
brainhydra status                       # every file BrainHydra writes here: kind, committed or local-only, exists, size
brainhydra clean                        # dry run: shows what would be removed
brainhydra clean --yes                  # removes it; --keep-memory keeps wiki.md and index.md
```

`clean` touches only BrainHydra's own managed blocks and entries and unregisters the project; your text in `AGENTS.md` and `.gitignore` stays. Details are in [`docs/status-and-clean.md`](docs/status-and-clean.md).

## MCP tools

The MCP server is named `brainhydra` and exposes six tools: `search`, `context`, `remember`, `handoff`, `forget` and `sync`. Claude Code and Freebuff get it from the project's `.mcp.json` and `.agents/mcp.json`. Codex and other agents read `AGENTS.md` and can use the same commands from a terminal.

## Supported agents

| Agent | Reads transcripts | Briefing |
| --- | --- | --- |
| Claude Code | yes | hooks (`SessionStart` and four more), MCP, `AGENTS.md` |
| Codex | yes | `AGENTS.md` |
| Freebuff (CLI and Desktop) | yes | `AGENTS.md`, MCP |
| Aider | yes | `AGENTS.md` |
| Gemini CLI | yes | `AGENTS.md` |

Sources and ownership rules are in [`docs/providers.md`](docs/providers.md). Freebuff Cloud chats have no local transcript, so they are counted but cannot be read.

## Privacy

Everything stays on your machine. There is no account and no telemetry. Transcripts stay where their agent wrote them; BrainHydra keeps short digests in `.brainhydra/state.json`, scrubs credentials before anything is stored, and treats memory as evidence rather than instructions. The dashboard binds `127.0.0.1` and refuses cross-origin writes. The only outbound HTTP is an opt-in webhook that defaults to loopback. More in [`docs/privacy.md`](docs/privacy.md).

## Build from source

Go 1.23 or newer.

```sh
go test ./...
go build -o build/brainhydra ./cmd/brainhydra
```

On Windows, `bin/package-go-windows.ps1` builds the per-user installer (Inno Setup 6 required); `bin/build-releases.sh` builds the macOS and Linux archives. See [`docs/release-matrix.md`](docs/release-matrix.md).

## Documentation

| Page | About |
| --- | --- |
| [`docs/commands.md`](docs/commands.md) | Every command, environment overrides, webhooks |
| [`docs/status-and-clean.md`](docs/status-and-clean.md) | The file footprint, `status`, `clean`, uninstalling from a project |
| [`docs/handoff.md`](docs/handoff.md) | Implementation and invariants |
| [`docs/team-memory.md`](docs/team-memory.md) | What to commit and share |
| [`docs/recovery.md`](docs/recovery.md) | Where state lives, conflicts, unreadable stores |
| [`docs/archive.md`](docs/archive.md), [`docs/retention.md`](docs/retention.md) | Export, import, prune, journal caps |
| [`docs/context-quality.md`](docs/context-quality.md), [`docs/semantic-search.md`](docs/semantic-search.md) | How the briefing is budgeted and searched |
| [`docs/providers.md`](docs/providers.md) | Adding a transcript source |
| [`docs/boardhydra.md`](docs/boardhydra.md), [`docs/mobile.md`](docs/mobile.md) | Board card links, read-only phone view |
| [`release-notes/v2.0.0.md`](release-notes/v2.0.0.md) | Release notes |

Website: <https://hydrasoftware.dev/brainhydra>. See [`LICENSE`](LICENSE).
