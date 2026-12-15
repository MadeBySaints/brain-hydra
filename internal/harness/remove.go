package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"brainhydra/internal/fsutil"
)

// RemovalResult is what taking BrainHydra back out of one file did, or would do.
type RemovalResult struct {
	// Found is true when the file held anything of BrainHydra's.
	Found bool
	// DeleteFile is true when nothing is left afterwards, so the file goes.
	DeleteFile bool
	// Detail is a short human note ("5 hook handlers", "mcpServers.brainhydra").
	Detail string
}

// CutBlock removes text[start:end] and the line break that closes it. Install
// appends a block after a blank line, so when nothing follows the block the
// blank separator it added is taken back too and the user's text ends exactly
// as it did before.
func CutBlock(text string, start, end int) string {
	if strings.HasPrefix(text[end:], "\r\n") {
		end += 2
	} else if strings.HasPrefix(text[end:], "\n") {
		end++
	}
	before, after := text[:start], text[end:]
	if strings.TrimSpace(after) == "" {
		trimmed := strings.TrimRight(before, "\r\n")
		if trimmed == "" {
			return ""
		}
		nl := "\n"
		if strings.HasSuffix(before, "\r\n") {
			nl = "\r\n"
		}
		return trimmed + nl
	}
	return before + after
}

// GitignoreSpan locates the managed .gitignore block: from the start marker
// line through the end marker.
func GitignoreSpan(text string) (start, end int, ok bool) {
	start = strings.Index(text, GitignoreStart)
	if start < 0 {
		return 0, 0, false
	}
	rel := strings.Index(text[start:], GitignoreEnd)
	if rel < 0 {
		return 0, 0, false
	}
	return start, start + rel + len(GitignoreEnd), true
}

// StripGitignoreBlock deletes the managed block and nothing else. With apply
// false it only reports what it would do.
func StripGitignoreBlock(root string, apply bool) (RemovalResult, error) {
	path := filepath.Join(root, ".gitignore")
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return RemovalResult{}, nil
	}
	if err != nil {
		return RemovalResult{}, err
	}
	text := string(raw)
	start, end, ok := GitignoreSpan(text)
	if !ok {
		return RemovalResult{}, nil
	}
	next := CutBlock(text, start, end)
	result := RemovalResult{Found: true, DeleteFile: strings.TrimSpace(next) == "", Detail: "managed block"}
	if !apply {
		return result, nil
	}
	if result.DeleteFile {
		return result, os.Remove(path)
	}
	return result, fsutil.WriteString(path, next)
}

// readJSONObject parses a settings-style file, keeping numbers exact.
func readJSONObject(path string) (map[string]any, bool, error) {
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	object := map[string]any{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return object, true, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&object); err != nil {
		return nil, true, fmt.Errorf("could not parse %s: %w", path, err)
	}
	return object, true, nil
}

func writeJSONObject(path string, object map[string]any) error {
	out, err := json.MarshalIndent(object, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.Write(path, append(out, '\n'))
}

// StripClaudeHooks deletes only BrainHydra's hook handlers from
// .claude/settings.local.json, then any hook group, event or "hooks" key that
// became empty because of it. The file goes only when the settings object is
// then empty. With apply false nothing is written.
func StripClaudeHooks(root string, apply bool) (RemovalResult, error) {
	path := claudeSettings(root)
	settings, exists, err := readJSONObject(path)
	if err != nil || !exists {
		return RemovalResult{}, err
	}
	hooks, ok := settings["hooks"].(map[string]any)
	if !ok {
		return RemovalResult{}, nil
	}
	removed := 0
	for event, value := range hooks {
		list, ok := value.([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(list))
		changed := false
		for _, group := range list {
			groupMap, ok := group.(map[string]any)
			if !ok {
				kept = append(kept, group)
				continue
			}
			inner, ok := groupMap["hooks"].([]any)
			if !ok {
				kept = append(kept, group)
				continue
			}
			sub := make([]any, 0, len(inner))
			for _, handler := range inner {
				if isBrainHydraHandler(handler) {
					removed++
					changed = true
					continue
				}
				sub = append(sub, handler)
			}
			if len(sub) == len(inner) {
				kept = append(kept, group)
				continue
			}
			if len(sub) == 0 {
				continue
			}
			groupMap["hooks"] = sub
			kept = append(kept, groupMap)
		}
		if !changed {
			continue
		}
		if len(kept) == 0 {
			delete(hooks, event)
		} else {
			hooks[event] = kept
		}
	}
	if removed == 0 {
		return RemovalResult{}, nil
	}
	if len(hooks) == 0 {
		delete(settings, "hooks")
	}
	result := RemovalResult{Found: true, DeleteFile: len(settings) == 0,
		Detail: fmt.Sprintf("%d hook handler(s)", removed)}
	if !apply {
		return result, nil
	}
	if result.DeleteFile {
		return result, os.Remove(path)
	}
	return result, writeJSONObject(path, settings)
}

// StripMCPServer deletes only mcpServers["brainhydra"] from the config at the
// project-relative path rel (ClaudeMCPRel or FreebuffMCPRel). The file goes
// only when the object is then empty. With apply false nothing is written.
func StripMCPServer(root, rel string, apply bool) (RemovalResult, error) {
	path := filepath.Join(root, filepath.FromSlash(rel))
	config, exists, err := readJSONObject(path)
	if err != nil || !exists {
		return RemovalResult{}, err
	}
	servers, ok := config["mcpServers"].(map[string]any)
	if !ok {
		return RemovalResult{}, nil
	}
	if _, found := servers["brainhydra"]; !found {
		return RemovalResult{}, nil
	}
	delete(servers, "brainhydra")
	if len(servers) == 0 {
		delete(config, "mcpServers")
	}
	result := RemovalResult{Found: true, DeleteFile: len(config) == 0, Detail: "mcpServers.brainhydra"}
	if !apply {
		return result, nil
	}
	if result.DeleteFile {
		return result, os.Remove(path)
	}
	return result, writeJSONObject(path, config)
}
