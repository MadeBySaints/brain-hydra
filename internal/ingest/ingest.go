// Package ingest appends hooked agent events to a project's inbox.
//
// Capy keeps its conversations in the cloud, and a live plugin can see events
// before they reach any store BrainHydra can read, so both post what happened
// instead. Each event becomes one JSON line under the project's central store,
// never inside the project, and internal/transcripts turns those lines into the
// same digests every other provider produces.
package ingest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"brainhydra/internal/fsutil"
	"brainhydra/internal/store"
	"brainhydra/internal/transcripts"
)

// Sources that may post events.
const (
	SourceCapy     = "capy"
	SourceFreecode = "freecode"
)

// Events a source may post.
const (
	EventPrompt = "prompt"
	EventTool   = "tool"
	EventStop   = "stop"
)

// maxLineBytes bounds one inbox line. A long prompt is truncated instead of
// letting a single event grow the file without limit.
const maxLineBytes = 8 * 1024

// maxFileBytes is the size at which an inbox rotates to <source>.1.jsonl.
const maxFileBytes = 5 * 1024 * 1024

var (
	// ErrSource reports a source that has no inbox.
	ErrSource = errors.New(`ingest: source must be "capy" or "freecode"`)
	// ErrSession reports a missing session id.
	ErrSession = errors.New("ingest: session is required")
	// ErrEvent reports an event the inbox does not carry.
	ErrEvent = errors.New(`ingest: event must be "prompt", "tool" or "stop"`)
)

// Input is one event a hook observed.
type Input struct {
	Source  string
	Session string
	Event   string
	Text    string
	Tool    string
	Files   []string
	At      time.Time
}

// record is the JSON line written to the inbox. The field names are the wire
// format internal/transcripts/capy.go reads.
type record struct {
	At      string   `json:"at"`
	Session string   `json:"session"`
	Event   string   `json:"event"`
	Text    string   `json:"text"`
	Tool    string   `json:"tool"`
	Files   []string `json:"files"`
}

// Append validates in and appends it to the project's inbox for its source.
// The write is serialized per source, redacted, capped at 8 KB, and rotated at
// 5 MB, so a hook can call it once per event.
func Append(projectRoot string, in Input) error {
	if err := in.validate(); err != nil {
		return err
	}
	path := store.Path(projectRoot, store.InboxDir+"/"+in.Source+".jsonl")
	lockPath := store.Path(projectRoot, store.InboxDir+"/"+in.Source+".lock")
	if path == "" || lockPath == "" {
		return store.ErrNoProject
	}
	lock, err := fsutil.Acquire(lockPath)
	if err != nil {
		return err
	}
	defer lock.Release()
	if err := rotate(path); err != nil {
		return err
	}
	line, err := in.line()
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.Write(line); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

func (in Input) validate() error {
	switch in.Source {
	case SourceCapy, SourceFreecode:
	default:
		return ErrSource
	}
	if strings.TrimSpace(in.Session) == "" {
		return ErrSession
	}
	switch in.Event {
	case EventPrompt, EventTool, EventStop:
	default:
		return ErrEvent
	}
	return nil
}

// line renders in as one JSON line, truncating text (and, if a pathological
// file list still overflows, trailing files) until it fits the cap.
func (in Input) line() ([]byte, error) {
	at := in.At
	if at.IsZero() {
		at = time.Now()
	}
	rec := record{
		At:      at.UTC().Format(time.RFC3339),
		Session: strings.TrimSpace(in.Session),
		Event:   in.Event,
		Text:    transcripts.Redact(in.Text),
		Tool:    strings.TrimSpace(in.Tool),
		Files:   cleanFiles(in.Files),
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return nil, err
	}
	if len(line) > maxLineBytes {
		rec.Text = fitText(rec)
		if line, err = json.Marshal(rec); err != nil {
			return nil, err
		}
	}
	for len(line) > maxLineBytes && len(rec.Files) > 0 {
		rec.Files = rec.Files[:len(rec.Files)-1]
		if line, err = json.Marshal(rec); err != nil {
			return nil, err
		}
	}
	return append(line, '\n'), nil
}

// fitText returns the longest rune prefix of rec.Text whose marshaled line
// fits maxLineBytes. JSON escaping makes the byte cost of a rune vary, so the
// prefix is found by binary search rather than by subtracting the overflow.
func fitText(rec record) string {
	runes := []rune(rec.Text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		rec.Text = string(runes[:mid])
		line, err := json.Marshal(rec)
		if err == nil && len(line) <= maxLineBytes {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return string(runes[:lo])
}

func cleanFiles(files []string) []string {
	out := make([]string, 0, len(files))
	for _, file := range files {
		if file = strings.TrimSpace(file); file != "" {
			out = append(out, file)
		}
	}
	return out
}

// rotate moves the inbox aside once it reaches the cap, keeping one previous
// generation. The caller holds the lock, so no append can race the rename.
func rotate(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("ingest: %s is a directory, not an inbox", path)
	}
	if info.Size() < maxFileBytes {
		return nil
	}
	return os.Rename(path, strings.TrimSuffix(path, ".jsonl")+".1.jsonl")
}
