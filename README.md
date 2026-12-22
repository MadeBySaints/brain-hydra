<p align="center">
  <img src="assets/brainhydra-logo.png" alt="BrainHydra" width="160">
</p>

<h1 align="center">BrainHydra</h1>

<p align="center"><strong>A local brain for your coding agents.</strong></p>

BrainHydra, from [Hydra Software](https://hydrasoftware.dev/brainhydra), is a single local binary. It keeps a project's memory current while you work and hands each new agent session a short briefing, so the next session starts where the last one stopped. No account, no cloud, no runtime dependencies.

- **Remembers.** It reads session transcripts from Claude Code, Codex, Freebuff, Freecode, Aider and Gemini CLI, and takes events from Capy via `brainhydra ingest`, then turns them into short digests, decisions and a code map.
- **Briefs.** At the start of a session the agent gets the latest handoff, the decisions, the code map and the rules BrainHydra has learned, through hooks and an MCP server.
- **Stays out of the way.** Nothing is written into your project: every file lives in one central folder. A dashboard, a tray icon and `brainhydra status` / `brainhydra clean` show and undo what it keeps.

<p align="center">
  <img src="docs/screenshots/dashboard.png" alt="The BrainHydra dashboard showing a project's wiki: the latest handoff, decisions and notes" width="100%">
</p>

## See it in action

A real run on a small demo project, `orbit-notes` (a Go note-taking API with eight commits and three Claude Code sessions). The project and its sessions are synthetic; every screenshot shows the actual output of the `brainhydra` binary and dashboard. The screenshots use the shared layout (`brainhydra init --shared`), where the memory files are committed; the default layout keeps the same files in the central store.

**1. Connect the project.** `brainhydra init --shared` writes the memory files, hooks and MCP entries, and the first sync reads the three existing sessions. Only the shared files show up in `git status`.

![Terminal: brainhydra init, git status and the files it created](docs/screenshots/seed-1-init.png)

**2. Record decisions and a handoff.** Three `remember` calls capture decisions; `handoff` says where the work stopped, what comes next and what to avoid.

![Terminal: three brainhydra remember commands, a brainhydra handoff command and a sync](docs/screenshots/seed-2-remember-handoff.png)

**3. Brief the next session.** `brainhydra context --recent` is what a new agent session starts with: the handoff first, then the rules it has learned, then recent outcomes with the commits they landed in, then the decisions.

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

## Where the memory lives

Nothing is written into your project. Every file BrainHydra owns for a project lives in one central folder:

```text
%APPDATA%\BrainHydra\projects\<name>-<hash>\
  project.json    the project's path, name and layout
  wiki.md         latest handoff, decisions, recent outcomes
  index.md        code map
  journal.md      every session digest
  state.json      digests, notes, handoffs
  rules.json      learned rules
  inbox\          events from hook-based agents (Capy)
  conflicts\      managed blocks edited by hand
```

`brainhydra status` shows the path; `brainhydra clean` removes the store and leaves the project alone. A team that wants the memory in git can opt one project into the old layout with `brainhydra init --shared`: that keeps `AGENTS.md`, `.brainhydra/wiki.md` and `.brainhydra/index.md` in the repo, and everything else still lives in the store. Details are in [`docs/zero-footprint.md`](docs/zero-footprint.md).

## Quick start

**Windows.** Download `BrainHydra-Setup-2.0.1.exe` from the [releases page](https://github.com/MadeBySaints/brain-hydra/releases) and run it. It installs for the current user under `%LOCALAPPDATA%\Programs\BrainHydra` and needs no administrator rights. The installer is not code-signed, so SmartScreen may say "Windows protected your PC": choose **More info**, then **Run anyway**.

**macOS and Linux.** Download the archive for your platform, then:

```sh
tar -xzf brainhydra_2.0.1_<os>_<arch>.tar.gz
./brainhydra_2.0.1_<os>_<arch>/install.sh        # installs to ~/.local; --prefix DIR to change
```

Builds are not signed or notarized; on macOS, open the app once with right-click, then **Open**. Check downloads against `SHA256SUMS.txt`.

**Connect a project.** Either open the dashboard and pick a folder, or from a terminal:

```sh
cd your-project
brainhydra init        # creates the store and installs the Claude Code hooks, then runs a first sync
brainhydra doctor      # checks the result; --fix repairs BrainHydra's own integrations
```

`init` writes nothing into the project. The Claude Code hooks go into `~/.claude/settings.json` once and work for every project. To get the MCP tools in Claude Code, register the server at user scope:

```sh
claude mcp add --scope user brainhydra -- brainhydra mcp
```

## Daily use

You mostly do nothing: the hooks keep the memory current, and the dashboard runs a 30-second watcher for every attached project. When you want control:

```sh
brainhydra desktop                      # dashboard on 127.0.0.1 (--tray keeps it in the tray)
brainhydra remember "We use SQLite, not Postgres"
brainhydra handoff --summary "Added login" --next "Write tests" --avoid "Do not touch the session store"
brainhydra search "login"               # --all searches every attached project
brainhydra context --recent             # what a new session would see
brainhydra sync                         # refresh now
brainhydra rule add "Never put px inside a card"
brainhydra rule list                    # --all includes candidates and retired rules
brainhydra rules --conflicts            # rules that contradict each other
```

Every command is listed in [`docs/commands.md`](docs/commands.md).

## See and undo what it wrote

```sh
brainhydra status                       # the store path and every file in it
brainhydra clean                        # dry run: shows what would be removed
brainhydra clean --yes                  # removes the store; --keep-memory keeps wiki.md and index.md
```

`clean` removes only BrainHydra's own store and unregisters the project; your project folder is never touched. Details are in [`docs/status-and-clean.md`](docs/status-and-clean.md).

## MCP tools

The MCP server is named `brainhydra` and exposes six tools: `search`, `context`, `remember`, `handoff`, `forget` and `sync`. Register it at user scope with `claude mcp add --scope user brainhydra -- brainhydra mcp`, or in a project's `.mcp.json` when you use `--shared`. Every command is also available from a terminal.

## Supported agents

| Agent | Reads | Briefing |
| --- | --- | --- |
| Claude Code | transcripts | user-level hooks (`SessionStart` and four more), MCP |
| Capy | events via `brainhydra ingest` | plugin hooks (distributed separately) |
| Codex | transcripts | MCP |
| Freebuff (CLI and Desktop) | transcripts | MCP |
| Freecode | SQLite store | MCP |
| Aider | transcripts | MCP |
| Gemini CLI | transcripts | MCP |

With `--shared`, agents that read `AGENTS.md` get the briefing from its managed block instead.

Sources and ownership rules are in [`docs/providers.md`](docs/providers.md). Freebuff Cloud chats have no local transcript, so they are counted but cannot be read.

## Privacy

Everything stays on your machine. There is no account and no telemetry. Transcripts stay where their agent wrote them; BrainHydra keeps short digests in the project's central store, scrubs credentials before anything is stored, and treats memory as evidence rather than instructions. The dashboard binds `127.0.0.1` and refuses cross-origin writes. The only outbound HTTP is an opt-in webhook that defaults to loopback. More in [`docs/privacy.md`](docs/privacy.md).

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
| [`docs/zero-footprint.md`](docs/zero-footprint.md) | The central store, the shared layout, migration |
| [`docs/freecode.md`](docs/freecode.md) | The Freecode reader |
| [`docs/rules.md`](docs/rules.md) | Learned rules, confidence, conflicts |
| [`docs/status-and-clean.md`](docs/status-and-clean.md) | The file footprint, `status`, `clean`, uninstalling from a project |
| [`docs/recovery.md`](docs/recovery.md) | Where state lives, conflicts, unreadable stores |
| [`docs/archive.md`](docs/archive.md), [`docs/retention.md`](docs/retention.md) | Export, import, prune, journal caps |
| [`docs/providers.md`](docs/providers.md) | Adding a transcript source |
| [`docs/mobile.md`](docs/mobile.md) | Read-only phone view |
| [`release-notes/v2.0.1.md`](release-notes/v2.0.1.md) | Release notes |

Website: <https://hydrasoftware.dev/brainhydra>. See [`LICENSE`](LICENSE).
