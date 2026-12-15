# Memory lifecycle and recovery

BrainHydra keeps the committed memory (`AGENTS.md`, `.brainhydra/wiki.md`,
`.brainhydra/index.md`) separate from its local bookkeeping, also in
`.brainhydra/`. The memory files are what teammates and agents read; the rest of
`.brainhydra/` is machine state and is gitignored by a managed block in
`.gitignore`. `brainhydra status` lists every file with its kind and whether it
is committed or local-only ([`status-and-clean.md`](status-and-clean.md)). This page describes
what is stored where, what happens when BrainHydra finds an unreadable file,
and how to recover without deleting a note or a handoff.

## Where the state lives

| Path | Purpose | Back it up? |
| --- | --- | --- |
| `AGENTS.md`, `.brainhydra/wiki.md`, `.brainhydra/index.md` | The shared memory. Only text between the brainhydra markers is generated. | Yes, with the project (commit them). |
| `.brainhydra/state.json` | Versioned state: session digests, notes, handoffs, forget tombstones, transcript stamps, diagnostics and managed-block hashes. | Yes, if you want a complete local restore. |
| `.brainhydra/journal.md` | The rendered digest journal behind `wiki.md` headlines, capped by the retention policy. It is derived from state and rewritten on sync; search reads state, not this view. | Optional; it can be rebuilt from state. |
| `.brainhydra/sync.lock` | The one-writer lock shared by the watcher, hooks, MCP and dashboard. It is transient. | No. |
| `.brainhydra/conflicts/` | Copies of managed blocks that a person edited outside BrainHydra, kept before the next sync replaces them. | Yes; these are user text. |
| `.brainhydra/state.json.pre-import` | The state from before the most recent import that changed the project. | Optional; useful for rollback. |
| `.brainhydra/state.json.pre-prune` | The state from before the most recent prune, including notes and stamps the archive does not carry. | Optional; useful for rollback. |
| `.brainhydra/bin/brainhydra`, `.brainhydra/bin/brainhydra.cmd` | Project-local launcher used by the committed prompt. | It names the current executable; rerun `brainhydra init` after moving a project. |

Never edit `.brainhydra/state.json` or `.brainhydra/journal.md` by hand while BrainHydra is
running. Use `brainhydra remember`, `brainhydra handoff` and `brainhydra forget`; they write through
the same lock and redact credentials before storing text. If you need to inspect
the files, stop the dashboard or close the app first and copy them before
changing anything.

## Schema version

`state.json` carries a schema version (currently **1**). The lifecycle is:

1. **Missing state** is normal. BrainHydra creates an empty state and the memory files on the
   next sync.
2. **A different schema** is refused. The error says which schema the file uses and
   which schema this build reads. Use a matching BrainHydra, or copy the state aside and start
   a new one; do not downgrade by overwriting it, because it may contain notes
   this build cannot see. The shim, hooks and MCP servers run the installed
   binary, not a source build: on Windows `bin/deploy-local.ps1` rebuilds and
   installs it in place, then checks the version and the schema it can read.
3. **A corrupt state file** is also refused, untouched. A sync will not silently
   replace it with an empty state.

To recover a corrupt or accidentally replaced state:

Stop the dashboard or app first, then preserve the bad file. On macOS/Linux or
Git Bash:

```sh
mv .brainhydra/state.json .brainhydra/state.json.broken
brainhydra doctor
brainhydra sync
```

On Windows PowerShell:

```powershell
Move-Item .brainhydra/state.json .brainhydra/state.json.broken
brainhydra doctor
brainhydra sync
```

If there is no backup, move the corrupt file aside before creating a new state;
`brainhydra sync` (and `brainhydra init`) refuse to overwrite an unreadable state on
purpose:

```sh
mv .brainhydra/state.json .brainhydra/state.json.broken
brainhydra sync
```

PowerShell: `Move-Item .brainhydra/state.json .brainhydra/state.json.broken; brainhydra sync`.

Then re-add the important notes and the latest handoff from the committed
`.brainhydra/wiki.md`. Do not copy a `state.json` from another project: its transcript
stamps refer to that project's provider files. The journal alone is not a
substitute for state; it has no notes, handoffs or transcript stamps.

## Conflicts: a hand-edited managed block

BrainHydra only owns text between the brainhydra markers. If someone edits that block
outside BrainHydra, the next sync:

1. copies the old block to `.brainhydra/conflicts/<file>.<timestamp>.md`;
2. records a preserved-block warning in state and shows it in `brainhydra doctor`,
   `context mode=recent` and the dashboard health chip;
3. replaces the block with the newly rendered one.

Nothing is silently discarded. To resolve a conflict, read the copy and move
anything you want to keep **outside** the markers (or into a note/handoff). The
dashboard's preserved-block banner gives each file a **Resolve…** action, which
builds a prompt naming the copy, the live file and the preserved text; paste it
into the agent working in that project so it can compare the two and keep the
intent outside the markers. The same prompt is available as
`brainhydra conflicts --prompt FILE`.

After the agent has resolved it, retire the copy with **Dismiss** or
`brainhydra conflicts --dismiss FILE` (`--dismiss-all` clears the folder). Deleting the
copy is what retires the warning; `brainhydra sync` never removes `.brainhydra/conflicts` on
its own, and `brainhydra doctor` reports the copies that remain. If the file was edited by a merge
or a different line ending, check the copy before assuming the generated text
was wrong: brainhydra treats CRLF and LF as the same block.

## Forget tombstones

`brainhydra forget --note "text"` removes notes whose text matches exactly, ignoring
case and surrounding whitespace. `brainhydra forget --session ID --source NAME`
removes that session digest and records a tombstone in `state.forgotten`.

The tombstone matters because transcript files have stamps. A provider can
rewrite or append to a transcript after it was forgotten; without the
tombstone, the next sync would parse it again and resurrect the session. The
tombstone prevents that. Do not remove tombstones by editing state unless you
intend to allow the session to be read again. A forgotten session also
disappears from `brainhydra search`, `context` and the rendered recent list.

## Unreadable provider stores

A missing provider root is normal and quiet. A store that exists but cannot be
read is different: BrainHydra reports an issue instead of treating the project as
empty. Look for it in:

```sh
brainhydra doctor
brainhydra sync --json
```

`doctor` reports the issue; the sync result lists coverage per source (reads,
this project, other folders). A store that could not be read is not stamped, so the next sync retries
it. Common causes are file permissions, a provider app holding an exclusive
lock, a damaged SQLite file, or a path that points outside the current user's
profile.

Recovery steps:

1. Close the provider app that owns the store, or fix the file permissions.
2. Run `brainhydra doctor` and then `brainhydra sync`.
3. Confirm `brainhydra doctor` no longer lists the issue and the coverage in `brainhydra sync --json` moves.
4. If the store is permanently damaged, keep the project memory and report the
   source as unavailable; do not delete `state.json` just to clear the warning.

Freebuff Desktop stores are read through a copied, read-only SQLite file so a
running app is not locked. Freebuff Cloud chats have no local transcript; they
are counted in diagnostics rather than reported as missing local work.

## If the memory files are damaged

The committed memory is the easiest part to recover because it is in git and the
markers are explicit. Restore `AGENTS.md`, `.brainhydra/wiki.md` or `.brainhydra/index.md` from git,
leaving your own text outside the markers intact. Then run `brainhydra sync` to fill
the managed block again. If the markers themselves were deleted, BrainHydra appends a
new managed block rather than guessing where the old one was; review the file
before committing.

For a complete local restore, put back `.brainhydra/state.json` **and** the committed
memory files from the same backup, then run `brainhydra sync`. Do not restore state from a
different project or an older branch and expect its sessions to belong here.

## A short recovery checklist

- Stop the dashboard/app before moving local files.
- Copy the broken file; do not delete the only copy.
- Keep user text outside the markers and review `.brainhydra/conflicts/`.
- Re-run `brainhydra doctor` and `brainhydra sync`, then check `brainhydra doctor`.
- Commit only `AGENTS.md`, `.brainhydra/wiki.md` and `.brainhydra/index.md`; the rest of `.brainhydra/` stays local.
