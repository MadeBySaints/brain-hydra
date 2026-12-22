# Learned rules

BrainHydra learns rules from what the agents were asked, and injects the ones
with enough evidence at the start of every session. It is deterministic: no
model, no network, no daemon.

## Where rules come from

| Source | Example | Explicitness |
|---|---|---|
| Explicit | `brainhydra rule add "Never put px inside a card"` | 1.0 |
| Constraint sentence | "always use tabs", "don't touch the session store" | 0.7 |
| Correction | "no, not that file", "wrong, use the other one" | 0.4 |
| Repetition | the same instruction in two sessions or two agents | 0.2 |

Normalization lowercases, strips punctuation and drops leading please/also/just.
The subject is the normalized text without the polarity word, so "always use
tabs" and "never use spaces" stay separate subjects.

## Confidence

```
0.40 * min(1, hits / 3)
+ 0.30 * exp(-daysSinceLastSeen / 30)
+ 0.20 * explicitness
+ 0.10 * min(1, agents / 2)
```

- `candidate` below 0.50, `active` at or above.
- No new evidence for 90 days retires a rule. Retired rules stay searchable and
  are never deleted.
- A rule seen from two agents outranks one seen twice from one agent, which is
  what "learned from all the hooked agents" means in practice.

## Injection

`brainhydra context` and `context --recent` add a `Rules` section after the
handoff:

```
Rules (learned, 2):
- Never put px inside a card. (4x, claude-code+capy)
- Use --force-with-lease, never --force. (2x, claude-code)
```

At most 8 rules and 1.5 KB, highest confidence first. Every hook uses the same
view, so all agents see the same rules.

## Conflicts

Two rules with the same subject and opposite polarity are both marked `conflict`
and neither is injected. `brainhydra rules --conflicts` shows the pair;
`brainhydra rule retire <id>` resolves it. Nothing is resolved automatically.

## Commands

```sh
brainhydra rule add "text" [--scope project|global]
brainhydra rule list [--all] [--json]
brainhydra rule retire <id>
brainhydra rules --conflicts
```

Rules live in the project's central store (`rules.json`), never in the project.
They inherit the transcript redaction, and `rule export` is the only way one
leaves the machine.
