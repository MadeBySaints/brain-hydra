---
description: Pull open GitHub issues onto the BoardHydra board
---

Run the board sync from the project root and report its summary:

    powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghissue

It adds one card per open issue to the board's "github issues" list and skips
anything already there. Do not create, move or pin cards by hand.
