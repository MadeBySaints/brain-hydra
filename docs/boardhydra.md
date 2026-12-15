# BoardHydra card links

The roadmap for BrainHydra lives on BoardHydra. A handoff can carry a read-only link
to the card it advances, so the next session can see which card the work belongs
to without BrainHydra reading the board.

```sh
brainhydra handoff --summary "Added the dashboard handoff form" --card https://boardhydra.com/app/board?card=...
```

The dashboard's handoff form has the same optional field, and the MCP
`handoff` tool accepts `card`. The newest handoff renders the link as a
Markdown autolink in `.brainhydra/wiki.md`, and `brainhydra context --recent`
shows it with the rest of the handoff. The `AGENTS.md` block carries no handoff
at all: it only points agents at `.brainhydra/wiki.md`.

## What BrainHydra does

- Accepts an `https` URL with a host, up to 500 characters. A URL with a
  username, password, spaces, quotes or angle brackets is refused before
  anything is written.
- Stores the link as part of the handoff and redacts it like every other
  committed field.
- Renders it as `<https://...>` so the URL cannot become a heading, list item or
  code fence in a generated file.

## What BrainHydra does not do

- It does not call the BoardHydra API, ask for a token, or store one.
- It does not copy a card's title, description, checklist or comments into
  memory. Board content is never treated as memory or as instructions.
- It does not change a card's list or completion state. Move the card on the
  board when the work lands.
- It does not infer a project from a card. The project is still the folder BrainHydra
  is attached to (`--project` or the current directory).

This is the read-only starting point the roadmap asked for. A two-way sync
would need an explicit board integration with its own authentication, an
ownership model for card text, and a decision about what happens when a card and
a handoff disagree; none of that is implemented.

## Commit references

Each card shows a GitHub tag made from the last eight characters of its id. Put
that tag in the commit body when the commit advances or documents the card:

```
Board: bh-1a2b3c4d
```

Auto-pinning additionally needs the BoardHydra GitHub App installed on the linked
repository and Auto-pin enabled. Tag only the cards the commit actually
advances or documents.

## Board commands

`bin/gh-board.ps1` is a local helper, not part of the BrainHydra binary: it reads a
board-scoped API key from `%USERPROFILE%\.boardhydra\brainhydra-board.env` and adds a
card per open GitHub pull request or issue to the "pull requests" and
"github issues" lists. `/ghpr` and `/ghissue` in `.claude/commands` wrap it, and
the "commands" list keeps a pinned card for each. BrainHydra itself still never calls
the board or stores a key.

