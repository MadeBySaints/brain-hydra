package ingest

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"brainhydra/internal/fsutil"
	"brainhydra/internal/store"
)

// tempProject points the store at a temporary root and returns a project
// folder that exists but must stay empty.
func tempProject(t *testing.T) string {
	t.Helper()
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	return t.TempDir()
}

func inboxPath(project, name string) string {
	return store.Path(project, store.InboxDir+"/"+name)
}

func TestAppendWritesARedactedLine(t *testing.T) {
	project := tempProject(t)
	secret := "ghp_" + strings.Repeat("a", 36)
	at := time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC)
	err := Append(project, Input{
		Source:  SourceCapy,
		Session: "capy:abc",
		Event:   EventStop,
		Text:    "Done. token " + secret,
		At:      at,
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(inboxPath(project, "capy.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), secret) {
		t.Fatalf("secret leaked into the inbox: %q", raw)
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("inbox has %d lines, want 1: %q", len(lines), raw)
	}
	var got struct {
		At      string   `json:"at"`
		Session string   `json:"session"`
		Event   string   `json:"event"`
		Text    string   `json:"text"`
		Tool    string   `json:"tool"`
		Files   []string `json:"files"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("inbox line is not JSON: %v: %q", err, lines[0])
	}
	if got.At != "2026-12-21T03:00:00Z" {
		t.Fatalf("at = %q, want RFC3339 UTC", got.At)
	}
	if got.Session != "capy:abc" || got.Event != "stop" {
		t.Fatalf("session/event = %q/%q", got.Session, got.Event)
	}
	if !strings.Contains(got.Text, "[redacted]") {
		t.Fatalf("text was not redacted: %q", got.Text)
	}
	if !strings.Contains(lines[0], `"files":[]`) {
		t.Fatalf("empty files should be an array, not null: %q", lines[0])
	}
	entries, err := os.ReadDir(project)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("project folder was written to: %v", entries)
	}
}

func TestAppendTruncatesTextToTheLineCap(t *testing.T) {
	project := tempProject(t)
	text := strings.Repeat("é", 10_000)
	if err := Append(project, Input{Source: SourceCapy, Session: "s1", Event: EventPrompt, Text: text}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(inboxPath(project, "capy.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(string(raw), "\n")
	if len(line) > maxLineBytes {
		t.Fatalf("line = %d bytes, cap is %d", len(line), maxLineBytes)
	}
	var got struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		t.Fatalf("truncated line is not JSON: %v", err)
	}
	if got.Text == "" {
		t.Fatal("text was dropped entirely")
	}
	if !utf8.ValidString(got.Text) {
		t.Fatal("truncation split a rune")
	}
	if len(got.Text) >= len(text) {
		t.Fatalf("text was not truncated: %d bytes", len(got.Text))
	}
}

func TestAppendRotatesAFullInbox(t *testing.T) {
	project := tempProject(t)
	path := inboxPath(project, "capy.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	full := bytes.Repeat([]byte("x"), maxFileBytes+1)
	if err := os.WriteFile(path, full, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Append(project, Input{Source: SourceCapy, Session: "s1", Event: EventStop, Text: "done"}); err != nil {
		t.Fatal(err)
	}
	rotated, err := os.ReadFile(inboxPath(project, "capy.1.jsonl"))
	if err != nil {
		t.Fatalf("inbox was not rotated: %v", err)
	}
	if len(rotated) != len(full) {
		t.Fatalf("rotated file = %d bytes, want %d", len(rotated), len(full))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != 1 {
		t.Fatalf("fresh inbox has %d lines, want 1: %q", lines, raw)
	}
}

func TestAppendRefusesInvalidInput(t *testing.T) {
	project := tempProject(t)
	cases := []struct {
		name string
		in   Input
	}{
		{"source", Input{Source: "claude", Session: "s", Event: EventPrompt}},
		{"session", Input{Source: SourceCapy, Session: "  ", Event: EventPrompt}},
		{"event", Input{Source: SourceCapy, Session: "s", Event: "start"}},
	}
	for _, tc := range cases {
		if err := Append(project, tc.in); err == nil {
			t.Fatalf("%s: Append accepted %+v", tc.name, tc.in)
		}
	}
	if _, err := os.Stat(store.Path(project, store.InboxDir)); !os.IsNotExist(err) {
		t.Fatalf("a refused event created the inbox: %v", err)
	}
}

func TestAppendTakesTheInboxLock(t *testing.T) {
	project := tempProject(t)
	lock, err := fsutil.Acquire(inboxPath(project, "capy.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Release()
	in := Input{Source: SourceCapy, Session: "s1", Event: EventPrompt, Text: "hi"}
	if err := Append(project, in); !errors.Is(err, fsutil.ErrLocked) {
		t.Fatalf("Append with a held lock = %v, want ErrLocked", err)
	}
	lock.Release()
	if err := Append(project, in); err != nil {
		t.Fatalf("Append after release: %v", err)
	}
}
