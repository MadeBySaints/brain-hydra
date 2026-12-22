// Package harness installs BrainHydra's agent integrations (Claude Code
// lifecycle hooks, the MCP registrations, the managed .gitignore block) and
// declares every project file BrainHydra may write; see Footprint.
package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"brainhydra/internal/bank"
	"brainhydra/internal/fsutil"
)

var claudeEvents = []string{"SessionStart", "UserPromptSubmit", "Stop", "PreCompact", "SessionEnd"}

// ClaudeEvents is the lifecycle set BrainHydra manages. Doctor uses it to name a
// partial install instead of only saying the hooks are off.
func ClaudeEvents() []string { return append([]string{}, claudeEvents...) }

// Project-relative paths of the integration configs BrainHydra edits.
const (
	ClaudeSettingsRel = ".claude/settings.local.json"
	ClaudeMCPRel      = ".mcp.json"
	FreebuffMCPRel    = ".agents/mcp.json"

	GitignoreStart = "# brainhydra:start"
	GitignoreEnd   = "# brainhydra:end"
)

func claudeSettings(root string) string {
	return filepath.Join(root, filepath.FromSlash(ClaudeSettingsRel))
}

func freebuffConfig(root string) string {
	return filepath.Join(root, filepath.FromSlash(FreebuffMCPRel))
}

func claudeMCPConfig(root string) string {
	return filepath.Join(root, filepath.FromSlash(ClaudeMCPRel))
}

// InstallClaude merges BrainHydra's hooks into .claude/settings.local.json, keeping
// every unrelated hook and setting. It replaces earlier BrainHydra hooks in place.
func InstallClaude(root, exe string) (bool, error) {
	path := claudeSettings(root)
	settings := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(StripBOM(raw))) > 0 {
		raw = StripBOM(raw)
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&settings); err != nil {
			return false, fmt.Errorf("could not parse %s: %w", path, err)
		}
	}
	before, _ := json.Marshal(settings)

	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		settings["hooks"] = hooks
	}
	for _, event := range claudeEvents {
		list, _ := hooks[event].([]any)
		kept := make([]any, 0, len(list)+1)
		for _, group := range list {
			groupMap, ok := group.(map[string]any)
			if !ok {
				kept = append(kept, group)
				continue
			}
			inner, _ := groupMap["hooks"].([]any)
			sub := make([]any, 0, len(inner))
			for _, handler := range inner {
				if !isBrainHydraHandler(handler) {
					sub = append(sub, handler)
				}
			}
			if len(sub) == 0 {
				continue
			}
			groupMap["hooks"] = sub
			kept = append(kept, groupMap)
		}
		kept = append(kept, map[string]any{"hooks": []any{brainhydraHandler(root, exe, event)}})
		hooks[event] = kept
	}

	after, _ := json.Marshal(settings)
	if bytes.Equal(before, after) {
		return false, nil
	}
	out, err := marshalJSON(settings)
	if err != nil {
		return false, err
	}
	return true, fsutil.Write(path, out)
}

func brainhydraHandler(root, exe, event string) map[string]any {
	return map[string]any{
		"type":          "command",
		"command":       exe,
		"args":          []any{"hook", "--project", root, "--event", event},
		"timeout":       20,
		"statusMessage": "BrainHydra memory",
	}
}

// isBrainHydraHandler recognizes only BrainHydra's own hook shape, so a different tool
// that happens to accept `hook --project` is never removed on reconnect.
func isBrainHydraHandler(value any) bool {
	handler, ok := value.(map[string]any)
	if !ok {
		return false
	}
	args, _ := handler["args"].([]any)
	if len(args) < 2 || fmt.Sprint(args[0]) != "hook" || fmt.Sprint(args[1]) != "--project" {
		return false
	}
	if command, _ := handler["command"].(string); strings.Contains(strings.ToLower(filepath.Base(command)), "brainhydra") {
		return true
	}
	status, _ := handler["statusMessage"].(string)
	return strings.HasPrefix(status, "BrainHydra")
}

// InstallClaudeMCP registers BrainHydra's MCP server in the project .mcp.json, which
// Claude Code reads. Without it the session prompt names context and
// search but Claude has no way to call them. Existing servers are kept.
func InstallClaudeMCP(root, exe string) (bool, error) {
	return installMCPServer(claudeMCPConfig(root), root, exe)
}

// InstallFreebuff registers BrainHydra's MCP server in .agents/mcp.json, the
// project file Freebuff reads for MCP servers. Existing servers are kept.
func InstallFreebuff(root, exe string) (bool, error) {
	return installMCPServer(freebuffConfig(root), root, exe)
}

func installMCPServer(path, root, exe string) (bool, error) {
	config := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(StripBOM(raw))) > 0 {
		raw = StripBOM(raw)
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&config); err != nil {
			return false, fmt.Errorf("could not parse %s: %w", path, err)
		}
	}
	before, _ := json.Marshal(config)
	servers, ok := config["mcpServers"].(map[string]any)
	if !ok {
		servers = map[string]any{}
		config["mcpServers"] = servers
	}
	servers["brainhydra"] = map[string]any{
		"command": exe,
		"args":    []any{"mcp", "--project", root},
	}
	after, _ := json.Marshal(config)
	if bytes.Equal(before, after) {
		return false, nil
	}
	out, err := marshalJSON(config)
	if err != nil {
		return false, err
	}
	return true, fsutil.Write(path, out)
}

// GitignoreBlock is the managed .gitignore section. Everything BrainHydra keeps
// in .brainhydra is local except the two memory files meant to be committed,
// and the integration configs name this machine's executable and paths.
func GitignoreBlock() string {
	return strings.Join([]string{
		GitignoreStart,
		"/" + bank.Dir + "/*",
		"!/" + bank.WikiFile,
		"!/" + bank.IndexFile,
		"/" + ClaudeSettingsRel,
		"/" + ClaudeMCPRel,
		"/" + FreebuffMCPRel,
		GitignoreEnd,
	}, "\n")
}

// EnsureGitignore keeps BrainHydra's local bookkeeping and integration configs
// out of version control without touching the rest of the file.
func EnsureGitignore(root string) (bool, error) {
	path := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	text := string(raw)
	eol := bank.DominantEOL(text)
	block := bank.WithEOL(GitignoreBlock(), eol)
	var next string
	if start, end, ok := GitignoreSpan(text); ok {
		next = text[:start] + block + text[end:]
	} else if start, end, ok := strayGitignoreMarker(text); ok {
		// A lone marker is a damaged block. Replace it and any of our own
		// lines that follow it instead of appending a second block.
		end = skipBlockLines(text, end)
		next = text[:start] + block + eol + text[end:]
		if end >= len(text) {
			next = text[:start] + block + eol
		}
	} else if strings.TrimSpace(text) == "" {
		next = block + eol
	} else {
		next = strings.TrimRight(text, "\r\n") + eol + eol + block + eol
	}
	if next == text {
		return false, nil
	}
	return true, fsutil.WriteString(path, next)
}

// skipBlockLines advances past consecutive lines that are exactly lines of
// BrainHydra's own block, starting at offset.
func skipBlockLines(text string, offset int) int {
	own := map[string]bool{}
	for _, line := range strings.Split(GitignoreBlock(), "\n") {
		own[line] = true
	}
	for offset < len(text) {
		lineEnd := strings.IndexByte(text[offset:], '\n')
		next := len(text)
		if lineEnd >= 0 {
			next = offset + lineEnd + 1
		}
		if !own[strings.TrimSpace(text[offset:next])] {
			break
		}
		offset = next
	}
	return offset
}

// ClaudeHookInfo returns how many lifecycle events have a BrainHydra handler and the
// command paths those handlers name. Shape alone is not enough: a moved or
// deleted executable must not look healthy.
func ClaudeHookInfo(root string) (events int, commands []string) {
	raw, err := os.ReadFile(claudeSettings(root))
	if err != nil {
		return 0, nil
	}
	var settings map[string]any
	if json.Unmarshal(StripBOM(raw), &settings) != nil {
		return 0, nil
	}
	hooks, _ := settings["hooks"].(map[string]any)
	for _, event := range claudeEvents {
		list, _ := hooks[event].([]any)
		found := false
		for _, group := range list {
			groupMap, _ := group.(map[string]any)
			inner, _ := groupMap["hooks"].([]any)
			for _, handler := range inner {
				if !isBrainHydraHandler(handler) {
					continue
				}
				// A handler without a command cannot run. Counting it as
				// installed would hide a broken integration.
				if handlerMap, ok := handler.(map[string]any); ok {
					if command, _ := handlerMap["command"].(string); command != "" {
						found = true
						commands = append(commands, command)
					}
				}
			}
		}
		if found {
			events++
		}
	}
	return events, commands
}

// ClaudeInstalled reports whether every BrainHydra lifecycle hook is present and its
// executable still exists.
func ClaudeInstalled(root string) bool {
	events, commands := ClaudeHookInfo(root)
	if events != len(claudeEvents) || len(commands) == 0 {
		return false
	}
	for _, command := range commands {
		if _, err := os.Stat(command); err != nil {
			return false
		}
	}
	return true
}

// ClaudeMCPInstalled reports whether BrainHydra's MCP server is in .mcp.json.
func ClaudeMCPInstalled(root string) bool {
	return mcpInstalled(claudeMCPConfig(root))
}

// FreebuffInstalled reports whether BrainHydra's MCP server is registered.
func FreebuffInstalled(root string) bool {
	return mcpInstalled(freebuffConfig(root))
}

func mcpInstalled(path string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var config map[string]any
	if json.Unmarshal(StripBOM(raw), &config) != nil {
		return false
	}
	servers, _ := config["mcpServers"].(map[string]any)
	_, ok := servers["brainhydra"]
	return ok
}

// UserClaudeSettings is Claude Code's user-level settings file. Hooks there run
// for every project, which is how the default layout briefs an agent without
// writing anything into the project.
func UserClaudeSettings() string {
	if path := os.Getenv("BRAINHYDRA_CLAUDE_SETTINGS"); path != "" {
		return path
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".claude", "settings.json")
}

// InstallUserClaude merges BrainHydra's lifecycle hooks into the user-level
// settings, keeping every unrelated hook and setting. The handler carries no
// --project: the hook resolves the project from the payload's cwd.
func InstallUserClaude(exe string) (bool, error) {
	path := UserClaudeSettings()
	settings := map[string]any{}
	if raw, err := os.ReadFile(path); err == nil && len(bytes.TrimSpace(StripBOM(raw))) > 0 {
		raw = StripBOM(raw)
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&settings); err != nil {
			return false, fmt.Errorf("could not parse %s: %w", path, err)
		}
	}
	before, _ := json.Marshal(settings)

	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		hooks = map[string]any{}
		settings["hooks"] = hooks
	}
	for _, event := range claudeEvents {
		list, _ := hooks[event].([]any)
		kept := make([]any, 0, len(list)+1)
		for _, group := range list {
			groupMap, ok := group.(map[string]any)
			if !ok {
				kept = append(kept, group)
				continue
			}
			inner, _ := groupMap["hooks"].([]any)
			sub := make([]any, 0, len(inner))
			for _, handler := range inner {
				if !isBrainHydraUserHandler(handler) {
					sub = append(sub, handler)
				}
			}
			if len(sub) == 0 {
				continue
			}
			groupMap["hooks"] = sub
			kept = append(kept, groupMap)
		}
		kept = append(kept, map[string]any{"hooks": []any{userHandler(exe, event)}})
		hooks[event] = kept
	}

	after, _ := json.Marshal(settings)
	if bytes.Equal(before, after) {
		return false, nil
	}
	out, err := marshalJSON(settings)
	if err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	return true, fsutil.Write(path, out)
}

func userHandler(exe, event string) map[string]any {
	return map[string]any{
		"type":          "command",
		"command":       exe,
		"args":          []any{"hook", "--event", event},
		"timeout":       20,
		"statusMessage": "BrainHydra memory",
	}
}

// isBrainHydraUserHandler recognizes only the user-level shape, so a project
// hook installed by an older build is left alone.
func isBrainHydraUserHandler(value any) bool {
	handler, ok := value.(map[string]any)
	if !ok {
		return false
	}
	args, _ := handler["args"].([]any)
	if len(args) < 2 || fmt.Sprint(args[0]) != "hook" || fmt.Sprint(args[1]) != "--event" {
		return false
	}
	if command, _ := handler["command"].(string); strings.Contains(strings.ToLower(filepath.Base(command)), "brainhydra") {
		return true
	}
	status, _ := handler["statusMessage"].(string)
	return strings.HasPrefix(status, "BrainHydra")
}

// UserClaudeInstalled reports whether every lifecycle event has a BrainHydra
// handler in the user-level settings and its executable still exists.
func UserClaudeInstalled() bool {
	raw, err := os.ReadFile(UserClaudeSettings())
	if err != nil {
		return false
	}
	var settings map[string]any
	if json.Unmarshal(StripBOM(raw), &settings) != nil {
		return false
	}
	hooks, _ := settings["hooks"].(map[string]any)
	events := 0
	for _, event := range claudeEvents {
		list, _ := hooks[event].([]any)
		found := false
		for _, group := range list {
			groupMap, _ := group.(map[string]any)
			inner, _ := groupMap["hooks"].([]any)
			for _, handler := range inner {
				if !isBrainHydraUserHandler(handler) {
					continue
				}
				handlerMap, _ := handler.(map[string]any)
				command, _ := handlerMap["command"].(string)
				if command == "" {
					continue
				}
				if _, err := os.Stat(command); err != nil {
					continue
				}
				found = true
			}
		}
		if found {
			events++
		}
	}
	return events == len(claudeEvents)
}
