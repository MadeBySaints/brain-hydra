package transcripts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brainhydra/internal/store"
)

// capyCollector builds the collector a source sees, with the project root and
// the stamp maps Collect would have prepared.
func capyCollector(root string) *collector {
	return &collector{
		root:      root,
		matchRoot: canonicalPath(root),
		known:     map[string]Stamp{},
		seen:      map[string]Stamp{},
		failed:    map[string]struct{}{},
	}
}

// capyInbox creates the project's inbox and writes one file into it.
func capyInbox(t *testing.T, project, name string, lines []string) string {
	t.Helper()
	root, err := store.Root(project)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, store.InboxDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCapySourceTurnsInboxIntoDigest(t *testing.T) {
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	project := t.TempDir()
	path := capyInbox(t, project, "capy.jsonl", []string{
		`{"at":"2026-12-21T10:00:00Z","session":"capy:abc","event":"prompt","text":"Fix the hook timeout","tool":"","files":[]}`,
		`{"at":"2026-12-21T10:01:00Z","session":"capy:abc","event":"tool","text":"","tool":"Edit","files":["src/main.go"]}`,
		`{"at":"2026-12-21T10:02:00Z","session":"capy:abc","event":"tool","text":"","tool":"Read","files":["src/hook.go"]}`,
		`{"at":"2026-12-21T10:03:00Z","session":"capy:abc","event":"prompt","text":"Add a retry","tool":"","files":[]}`,
		`{"at":"2026-12-21T10:04:00Z","session":"capy:abc","event":"prompt","text":"Update the docs","tool":"","files":[]}`,
		`{"at":"2026-12-21T10:05:00Z","session":"capy:abc","event":"prompt","text":"Ship it","tool":"","files":[]}`,
		`{"at":"2026-12-21T10:06:00Z","session":"capy:abc","event":"stop","text":"Updated the hook.","tool":"","files":[]}`,
	})

	c := capyCollector(project)
	capySource{}.Collect(c)
	if len(c.out) != 1 {
		t.Fatalf("got %d digests, want 1: %+v", len(c.out), c.out)
	}
	session := c.out[0]
	if session.ID != "capy:abc" || session.Source != "capy" || session.Execution != "capy" {
		t.Fatalf("identity = %q/%q/%q", session.ID, session.Source, session.Execution)
	}
	if session.File != path {
		t.Fatalf("file = %q, want %q", session.File, path)
	}
	if session.Title != "Fix the hook timeout" {
		t.Fatalf("title = %q", session.Title)
	}
	wantAsked := []string{"Fix the hook timeout", "Add a retry", "Update the docs", "Ship it"}
	if len(session.Asked) != len(wantAsked) {
		t.Fatalf("asked = %v, want %v", session.Asked, wantAsked)
	}
	for i := range wantAsked {
		if session.Asked[i] != wantAsked[i] {
			t.Fatalf("asked = %v, want %v", session.Asked, wantAsked)
		}
	}
	if len(session.Changed) != 1 || session.Changed[0] != "src/main.go" {
		t.Fatalf("changed = %v", session.Changed)
	}
	if len(session.Read) != 1 || session.Read[0] != "src/hook.go" {
		t.Fatalf("read = %v", session.Read)
	}
	if len(session.Files) != 2 || session.Files[0] != "src/main.go" || session.Files[1] != "src/hook.go" {
		t.Fatalf("files = %v", session.Files)
	}
	if session.Did != "Updated the hook." {
		t.Fatalf("did = %q", session.Did)
	}
	if session.Records != 7 {
		t.Fatalf("records = %d, want 7", session.Records)
	}
	started := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ended := time.Date(2026, 12, 21, 10, 6, 0, 0, time.UTC)
	if !session.Started.Equal(started) || !session.Ended.Equal(ended) {
		t.Fatalf("started/ended = %v/%v", session.Started, session.Ended)
	}
	if cov := c.cover["capy"]; cov == nil || cov.Seen != 1 || cov.Matched != 1 {
		t.Fatalf("coverage = %+v, want one inbox read and one digest", cov)
	}

	again := capyCollector(project)
	again.known = c.seen
	capySource{}.Collect(again)
	if len(again.out) != 0 {
		t.Fatalf("unchanged inbox was read again: %+v", again.out)
	}
	if _, ok := again.seen[StampVersion+path]; !ok {
		t.Fatal("the unchanged inbox lost its stamp")
	}
}

func TestCapySourceMergesASessionAcrossRotation(t *testing.T) {
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	project := t.TempDir()
	capyInbox(t, project, "capy.1.jsonl", []string{
		`{"at":"2026-12-21T09:00:00Z","session":"capy:abc","event":"prompt","text":"Start the work","tool":"","files":[]}`,
	})
	path := capyInbox(t, project, "capy.jsonl", []string{
		`{"at":"2026-12-21T09:05:00Z","session":"capy:abc","event":"stop","text":"Finished.","tool":"","files":[]}`,
	})

	c := capyCollector(project)
	capySource{}.Collect(c)
	if len(c.out) != 1 {
		t.Fatalf("got %d digests, want 1: %+v", len(c.out), c.out)
	}
	session := c.out[0]
	if len(session.Asked) != 1 || session.Asked[0] != "Start the work" {
		t.Fatalf("asked = %v", session.Asked)
	}
	if session.Did != "Finished." || session.Records != 2 {
		t.Fatalf("did/records = %q/%d", session.Did, session.Records)
	}
	if session.File != path {
		t.Fatalf("file = %q, want the live inbox %q", session.File, path)
	}
	if !session.Started.Equal(time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("started = %v", session.Started)
	}
	if !session.Ended.Equal(time.Date(2026, 12, 21, 9, 5, 0, 0, time.UTC)) {
		t.Fatalf("ended = %v", session.Ended)
	}
}

func TestCapySourceIgnoresAMissingInbox(t *testing.T) {
	t.Setenv("BRAINHYDRA_STORE_DIR", t.TempDir())
	project := t.TempDir()
	c := capyCollector(project)
	capySource{}.Collect(c)
	if len(c.out) != 0 || len(c.diag.Issues) != 0 {
		t.Fatalf("missing inbox produced %+v / %+v", c.out, c.diag.Issues)
	}
}
