# BrainHydra 2.0.0

BrainHydra is the AI brain of your coding agents: a local, single-binary tool that keeps
each project's memory (`AGENTS.md`, `wiki.md`, `index.md`) current and injects brief,
relevant context into agent sessions through a Claude Code hook and an MCP server.

Windows: run `BrainHydra-Setup-2.0.0.exe`. It installs per user under
`%LOCALAPPDATA%\Programs\BrainHydra` and needs no administrator rights. The installer is
unsigned, so Windows SmartScreen may ask you to confirm it.

macOS and Linux: unpack `brainhydra_2.0.0_<os>_<arch>.tar.gz` and run `install.sh`.