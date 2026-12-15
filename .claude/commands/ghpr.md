---
description: Pull open GitHub pull requests onto the BoardHydra board
---

Run the board sync from the project root and report its summary:

    powershell -NoProfile -ExecutionPolicy Bypass -File bin/gh-board.ps1 -Command ghpr

It adds one card per open pull request to the board's "pull requests" list and
skips anything already there. Do not create, move or pin cards by hand.
