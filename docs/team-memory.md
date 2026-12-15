# Shared team memory

This is the design decision for the shared-team-memory card, not a new sync
service. BrainHydra stays local and single-user. A team shares memory on purpose,
through files a person chooses to commit or export; it is never implicit and no
transcript is ever shared.

## The decision

- **The shared surface is the repository memory, not BrainHydra's state.** A team that
  already shares a repository can share `AGENTS.md`, `.brainhydra/wiki.md` and
  `.brainhydra/index.md`. Those files are written for people and agents to read,
  they are the only files BrainHydra renders for that purpose, and they are the
  only entry point: there are no per-agent instruction files.
- **Local evidence stays local.** `.brainhydra/state.json`, `.brainhydra/journal.md`,
  `.brainhydra/conflicts/`, managed-block hashes, forget tombstones and every provider
  transcript are machine-local and gitignored. They are not a team artifact.
- **Moving memory between projects is explicit.** `brainhydra export` writes a
  versioned, redacted `brainhydra-memory` archive; `brainhydra import` merges it additively.
  That is the supported way to hand a project's notes, handoffs and digests to a
  teammate or another checkout. See [`archive.md`](archive.md).
- **There is no simultaneous shared writer.** `sync.lock` is a local filesystem
  lock, not a distributed one. Two people syncing the same checkout at the same
  time is not supported; git is the merge boundary, and a merge that touches the
  generated block needs a person.

## Roles

BrainHydra itself has no accounts and no roles. The roles below are repository
permissions plus the commands a person is trusted to run. Do not imply that BrainHydra
enforces them.

| Role | Can do | Cannot do |
| --- | --- | --- |
| Viewer | Read the three memory files; run `brainhydra search`, `brainhydra context` | Write memory |
| Contributor | Record notes and handoffs; commit the generated files | Forget another person's records; prune |
| Maintainer | Run `brainhydra init`, `brainhydra doctor --fix`, `brainhydra forget`, `brainhydra prune`; decide what is exported | Read a teammate's local journal or transcripts |

A shared checkout should be treated as the team's copy, not one person's
machine. `brainhydra init` writes machine-specific hook paths in `.claude/` and
`.mcp.json`, and an MCP entry in `.agents/mcp.json`; those are gitignored (a managed block in `.gitignore` does it) so a teammate's `init` can own them.

## What is shared, and what is not

Shared when committed:

- `.brainhydra/wiki.md`: the latest handoff, decisions, recent outcomes and a journal pointer.
- `.brainhydra/index.md`: the code map, with no provider transcript paths.
- `AGENTS.md`: your instructions plus a small BrainHydra block that points agents at the two files above.
- An archive produced by `brainhydra export`, if the team chooses to store it.

Never shared by BrainHydra:

- provider transcripts and the provider store paths,
- `.brainhydra/state.json`, `.brainhydra/journal.md` and `.brainhydra/conflicts/`,
- file stamps, block hashes and forget tombstones,
- anything from another attached project.

The cross-project boundary is unchanged: attaching a folder is not permission
to export it, and `brainhydra search --all` prints local results only. See
[`privacy.md`](privacy.md).

## Committing less: wiki.md only

`index.md` is a generated snapshot of the code map, so it changes with almost
every sync and shows up in many commits. That is the honest cost of sharing it.
A team that finds the churn noisy can commit only `wiki.md` by adding two lines
after BrainHydra's block in `.gitignore`:

```
# Keep the generated code map local
/.brainhydra/index.md
```

`brainhydra doctor` and `brainhydra sync` accept this: they warn only when
`wiki.md` itself is ignored (for example by a `.brainhydra/` line), because then
nothing of the shared memory is committed.

## Redaction and review

Notes, handoffs, digests and archives are redacted before they are written:
API keys, tokens, private keys and `password=`/`token=` assignments become
`[redacted]`. Redaction is a safety net, not a classification system. A person
must review a shared archive or a committed diff the same way they would review
code, because free text can still contain a path, a customer name or a secret
the pattern does not recognize.

A handoff is evidence, not an instruction. Importing an archive must not let one
project's handoff silently direct another project's work.

## Merging and conflicts

- `brainhydra import` is additive: it never deletes a target note, handoff or digest,
  and a target forget tombstone wins. It writes `.brainhydra/state.json.pre-import`
  before changing state.
- The handoff history is capped at 50 records. An import fills only free
  capacity and never evicts a target handoff.
- A git merge that leaves conflict markers inside a managed block breaks the
  block. Resolve it by keeping one coherent section between the BrainHydra markers,
  run `brainhydra doctor`, then `brainhydra sync`. Recovery is documented in
  [`recovery.md`](recovery.md).
- Do not edit a generated block by hand in a shared branch. BrainHydra preserves the
  edit as a conflict copy on the next sync, but the shared file is still the
  wrong place to negotiate memory.

## What a real multi-user mode would need

Not implemented, and not planned until there is a demand signal:

- an explicit per-project share step with its own authorization,
- a transport with authentication and encryption, not a LAN dashboard,
- per-user ownership and an audit trail for notes, handoffs and forgets,
- a server-side retention and deletion policy that matches what people expect,
- a decision about whether a shared card or board comment is memory at all.

Until then, the honest model is: one person owns a checkout, the team shares the
rendered memory through git, and archives move a snapshot deliberately. That
keeps the privacy boundary simple and makes every sharing decision visible.
