# Freecode

Freecode is an Electron app built on opencode. It keeps its sessions in SQLite,
so BrainHydra reads them the same way it reads Freebuff Desktop: copy the store,
open the copy read-only, never lock the app.

## Where the sessions are

```
~/.freecode/native/data/opencode/opencode.db   (+ -wal, -shm)
```

Override the folder with `BRAINHYDRA_FREECODE_DIR`.

Tables used:

| Table | Holds |
|---|---|
| `session_v2` | id, project_id, directory, title, times, model |
| `session_message` | one row per message; `data` is JSON |
| `session_part` | newer builds put assistant parts here |
| `project`, `project_directory`, `worktree` | ownership |

A session belongs to the project when its `directory` is the project, a folder
below it, or a linked worktree. The reader copies the DB and its WAL to a temp
folder, opens it `mode=ro`, and deletes the copy.

## The digest

- User text (`data.text`, or a `text` part) becomes the asks: first three and the
  last.
- Assistant text becomes the outcome. Newer builds keep it in `session_part`;
  older ones keep it in `session_message.data.content`. The reader uses whichever
  is present.
- Tool parts (`{"type":"tool","name":"edit","state":{"input":{"path":...}}}`)
  become the changed and read file lists.
- `Source` is `freecode`, `Execution` is `local`.

A missing store is normal: Freecode may not be installed. A store that cannot be
read is reported as an issue, not as an empty project.

## Live events

The reader is the supported integration; no live plugin is shipped. Events can
also be posted with `brainhydra ingest --source freecode ...`, and the reader
picks them up unchanged.
