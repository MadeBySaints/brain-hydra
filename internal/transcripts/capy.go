package transcripts

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"brainhydra/internal/store"
)

// capySource reads the events a Capy hook posts to the project's inbox. Capy
// keeps its conversations in the cloud, so there is no transcript on disk: the
// hook writes prompt, tool and stop events, and this source folds them into the
// same digest every other provider produces.
type capySource struct{}

func (capySource) Name() string { return "capy" }

// capyInboxFiles is the live inbox and its one rotation, oldest first, so a
// session that spans a rotation is still one digest.
var capyInboxFiles = []string{"capy.1.jsonl", "capy.jsonl"}

func (capySource) Collect(c *collector) {
	root, err := store.Root(c.root)
	if err != nil {
		return
	}
	dir := filepath.Join(root, store.InboxDir)
	paths := make([]string, 0, len(capyInboxFiles))
	changed := map[string]bool{}
	for _, name := range capyInboxFiles {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				c.storeError("Capy", path, err)
			}
			continue
		}
		if info.IsDir() {
			c.issue(fmt.Sprintf("Capy inbox %s is not a file", path))
			continue
		}
		paths = append(paths, path)
		stamp := Stamp{Size: info.Size(), Mod: info.ModTime().UnixNano()}
		key := StampVersion + path
		c.seen[key] = stamp
		if prev, ok := c.known[key]; !ok || prev != stamp {
			changed[path] = true
		}
	}
	if len(changed) == 0 {
		return
	}
	// Every existing file is read when either changed, because a session can
	// span a rotation and must stay one digest.
	var events []capyEvent
	for _, path := range paths {
		fileEvents, err := readCapyEvents(path)
		if err != nil {
			c.storeError("Capy", path, err)
			delete(c.seen, StampVersion+path)
			continue
		}
		if changed[path] {
			c.coverSeen("capy")
			if len(fileEvents) > 0 {
				c.coverMatched("capy")
			}
		}
		events = append(events, fileEvents...)
	}
	sessions := map[string]*Session{}
	for _, event := range events {
		session, ok := sessions[event.Session]
		if !ok {
			session = &Session{ID: event.Session, Source: "capy", Execution: "capy"}
			sessions[event.Session] = session
		}
		session.File = event.file
		session.Records++
		if !event.when.IsZero() {
			if session.Started.IsZero() || event.when.Before(session.Started) {
				session.Started = event.when
			}
			if event.when.After(session.Ended) {
				session.Ended = event.when
			}
		}
		switch event.Event {
		case "prompt":
			text := clean(event.Text)
			if text != "" && !ignorable(text) {
				addAsked(session, text)
			}
		case "tool":
			for _, file := range event.Files {
				if writeTool(event.Tool) {
					addChanged(session, c.matchRoot, file)
				} else {
					addRead(session, c.matchRoot, file)
				}
			}
		case "stop":
			text := clean(event.Text)
			if text != "" && !ignorable(text) {
				session.Did = clip(text, didLimit)
			}
		}
	}
	out := make([]Session, 0, len(sessions))
	for _, session := range sessions {
		if session.Title == "" {
			session.Title = "Untitled session"
		}
		if session.Started.IsZero() {
			session.Started = session.Ended
		}
		if session.Ended.IsZero() {
			session.Ended = session.Started
		}
		out = append(out, *session)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Started.Equal(out[j].Started) {
			return out[i].Started.Before(out[j].Started)
		}
		return out[i].ID < out[j].ID
	})
	c.out = append(c.out, out...)
}

// capyEvent is one line of the inbox. The ingest package writes it; the field
// names are the wire format both sides share.
type capyEvent struct {
	At      string   `json:"at"`
	Session string   `json:"session"`
	Event   string   `json:"event"`
	Text    string   `json:"text"`
	Tool    string   `json:"tool"`
	Files   []string `json:"files"`

	file string
	when time.Time
}

// readCapyEvents parses one inbox file. A torn last line is normal after a
// crash, so a malformed line is skipped rather than failing the whole file.
func readCapyEvents(path string) ([]capyEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var events []capyEvent
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var event capyEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Session == "" {
			continue
		}
		event.file = path
		event.when = parseTime(event.At)
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return events, nil
}
