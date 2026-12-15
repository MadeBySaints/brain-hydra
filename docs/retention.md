# Journal retention and pruning

BrainHydra stores every session digest in `.brainhydra/state.json`; `.brainhydra/journal.md` is a
rendered view of those digests. Retention controls the view. Pruning is a
separate, deliberate archive-and-remove operation. Neither silently drops a
digest that cannot be read again.

## Cap the journal view

```sh
brainhydra retain --journal-sessions 50
brainhydra retain --journal-bytes 262144
brainhydra retain --journal-sessions 50 --journal-bytes 262144
brainhydra retain --clear
brainhydra retain
```

- `--journal-sessions N` shows only the newest N meaningful sessions. `0` (or
  omitting the flag) is unlimited.
- `--journal-bytes N` stops before the next digest would exceed N bytes. `0` is
  unlimited; a cap below 4096 is refused rather than producing an empty journal.
- `--clear` removes the policy; the journal renders every stored digest again.

The policy lives in `state.json` and applies on the next sync. Every digest stays
in state, so `brainhydra search`, `search` and the MCP tools still find a session
whose journal entry is no longer rendered. The journal footer says how many are
shown and that older digests remain searchable.

The first digest is always rendered when a byte cap is set; the cap applies to
the following digests. This is why a value below one digest is refused instead
of being treated as "show nothing".

## Prune old sessions

```sh
brainhydra prune --before 2025-01-01 --archive ~/brainhydra-archive-2025.json --dry-run
brainhydra prune --before 2025-01-01 --archive ~/brainhydra-archive-2025.json
```

`--before` accepts `YYYY-MM-DD` (local midnight) or an RFC3339 timestamp. A
session is old when its end time is before the cutoff; a digest with no end time
uses its start time, and a digest with neither is never pruned.

`brainhydra prune`:

1. selects the old, non-empty, non-forgotten session digests;
2. refuses to overwrite an existing archive;
3. writes them to a versioned `brainhydra-memory` archive with owner-only permissions;
4. copies the current state to `.brainhydra/state.json.pre-prune`;
5. removes exactly those digests from state and re-renders the memory files.

`--dry-run` reports the count and writes nothing. `--json` returns the counts and
the archive path.

## What pruning does not do

- It does not remove notes or handoffs. Export or forget those separately.
- It does not delete the provider transcript. That file belongs to the provider.
- It does not remove transcript stamps. An unchanged transcript is therefore not
  read again; if the transcript later changes, the provider can produce a fresh
  digest for that session. The archive is the durable copy of what was pruned.
- It does not put the archive back into project search. Search it directly with
  `brainhydra search "terms" --archive FILE`, or merge it into a project with
  `brainhydra import`; the archive is not indexed in the background.
- It does not run automatically. Nothing in the watcher prunes or expires a
  digest.

## Search or restore the archive

```sh
brainhydra search "terms" --archive ~/brainhydra-archive-2025.json
brainhydra search "source:codex lock" --archive ~/brainhydra-archive-2025.json --limit 3
```

Archive search is read-only and ranks only the archived session digests; it
supports the same `source:`, `file:` and `after:` filters as project search. It
does not need a project and never writes to the archive. `--json` returns the
archive path, query and rendered text.

## Restore

- Put `.brainhydra/state.json.pre-prune` back while BrainHydra is stopped to undo the whole
  operation, including notes and stamps.
- `brainhydra import --project DIR ARCHIVE` merges the archived digests into a project
  additively. An existing forget tombstone in that target still wins.

A state file has a schema version. This build writes schema 1 and
refuses a file with any other schema rather than overwriting it. The pre-prune copy is useful
only while it is readable by the build that wrote it.

## Related

- [`recovery.md`](recovery.md): state, journal, backups and conflict copies.
- [`archive.md`](archive.md): the archive format and additive merge rules.
- [`privacy.md`](privacy.md): what stays local and what may be shared.
