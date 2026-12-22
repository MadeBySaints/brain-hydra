package transcripts

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// newFreecodeDB builds the subset of the Freecode schema BrainHydra reads.
func newFreecodeDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`PRAGMA journal_mode=WAL`); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`CREATE TABLE session_v2 (
			id TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			workspace_id TEXT,
			parent_id TEXT,
			slug TEXT NOT NULL,
			directory TEXT NOT NULL,
			title TEXT,
			version TEXT NOT NULL,
			model TEXT,
			time_created INTEGER NOT NULL,
			time_updated INTEGER NOT NULL)`,
		`CREATE TABLE session_message (
			id TEXT PRIMARY KEY,
			session_id TEXT NOT NULL,
			type TEXT NOT NULL,
			seq INTEGER NOT NULL,
			time_created INTEGER NOT NULL,
			time_updated INTEGER NOT NULL,
			data TEXT NOT NULL)`,
		`CREATE TABLE session_part (
			message_id TEXT NOT NULL,
			session_id TEXT NOT NULL,
			ordinal INTEGER NOT NULL,
			type TEXT NOT NULL,
			call_id TEXT,
			time_created INTEGER NOT NULL,
			time_updated INTEGER NOT NULL,
			data TEXT NOT NULL,
			PRIMARY KEY (message_id, ordinal))`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func addFreecodeSession(t *testing.T, db *sql.DB, id, directory, title string, created, updated int64) {
	t.Helper()
	_, err := db.Exec(`INSERT INTO session_v2
		(id, project_id, slug, directory, title, version, time_created, time_updated)
		VALUES (?, 'project', ?, ?, ?, '1.0.0', ?, ?)`,
		id, id, directory, title, created, updated)
	if err != nil {
		t.Fatal(err)
	}
}

func addFreecodeMessage(t *testing.T, db *sql.DB, session, id, kind string, seq int, ts int64, data map[string]any) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO session_message
		(id, session_id, type, seq, time_created, time_updated, data)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, session, kind, seq, ts, ts, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func addFreecodePart(t *testing.T, db *sql.DB, session, message string, ordinal int, ts int64, data map[string]any) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	kind, _ := data["type"].(string)
	if _, err := db.Exec(`INSERT INTO session_part
		(message_id, session_id, ordinal, type, time_created, time_updated, data)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message, session, ordinal, kind, ts, ts, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func freecodeAt(hour, minute int) int64 {
	return time.Date(2026, 12, 20, hour, minute, 0, 0, time.UTC).UnixMilli()
}

// collectFreecode runs only the Freecode source, so the test does not depend
// on the source being registered in allSources.
func collectFreecode(t *testing.T, root string, known map[string]Stamp) ([]Session, map[string]Stamp, Diagnostics) {
	t.Helper()
	c := &collector{
		root:      filepath.Clean(root),
		matchRoot: canonicalPath(root),
		known:     known,
		seen:      map[string]Stamp{},
		failed:    map[string]struct{}{},
	}
	freecodeSource{}.Collect(c)
	c.diag.Coverage = c.coverage()
	return c.out, c.seen, c.diag
}

func TestCollectReadsFreecodeSessions(t *testing.T) {
	root := t.TempDir()
	isolateTranscripts(t)
	dir := t.TempDir()
	t.Setenv("BRAINHYDRA_FREECODE_DIR", dir)
	path := filepath.Join(dir, freecodeFile)
	db := newFreecodeDB(t, path)

	addFreecodeSession(t, db, "ses-inside", root, "Wire the retry into the queue", freecodeAt(10, 0), freecodeAt(10, 5))
	addFreecodeMessage(t, db, "ses-inside", "msg-u1", "user", 1, freecodeAt(10, 0),
		map[string]any{"text": "Wire the retry into the queue"})
	addFreecodeMessage(t, db, "ses-inside", "msg-a1", "assistant", 2, freecodeAt(10, 1),
		map[string]any{"content": []any{
			map[string]any{"type": "reasoning", "text": "hidden chain of thought"},
			map[string]any{"type": "tool", "name": "edit", "state": map[string]any{
				"input": map[string]any{"path": filepath.Join(root, "internal", "queue.go")},
			}},
			map[string]any{"type": "text", "text": "Wired retries into the queue."},
		}})
	addFreecodeMessage(t, db, "ses-inside", "msg-u2", "user", 3, freecodeAt(10, 3),
		map[string]any{"text": "Add a test for it"})
	addFreecodeMessage(t, db, "ses-inside", "msg-a2", "assistant", 4, freecodeAt(10, 3),
		map[string]any{
			"time": map[string]any{"created": freecodeAt(10, 3), "completed": freecodeAt(10, 4)},
			"content": []any{
				map[string]any{"type": "tool", "name": "read", "state": map[string]any{
					"input": map[string]any{"path": filepath.Join(root, "internal", "queue_test.go")},
				}},
				map[string]any{"type": "text", "text": "Added a test."},
			},
		})
	addFreecodeMessage(t, db, "ses-inside", "msg-idle", "idle", 5, freecodeAt(10, 5),
		map[string]any{"outcome": "succeeded"})

	// Newer builds keep the assistant parts in session_part instead of the
	// message JSON.
	addFreecodeSession(t, db, "ses-parts", filepath.Join(root, "sub"), "Tidy the sub package", freecodeAt(11, 0), freecodeAt(11, 2))
	addFreecodeMessage(t, db, "ses-parts", "msg-u3", "user", 1, freecodeAt(11, 0),
		map[string]any{"text": "Tidy the sub package"})
	addFreecodeMessage(t, db, "ses-parts", "msg-a3", "assistant", 2, freecodeAt(11, 1),
		map[string]any{"content": []any{}})
	addFreecodePart(t, db, "ses-parts", "msg-a3", 0, freecodeAt(11, 1),
		map[string]any{"type": "text", "text": "Tidied the sub package."})
	addFreecodePart(t, db, "ses-parts", "msg-a3", 1, freecodeAt(11, 1),
		map[string]any{"type": "tool", "name": "write", "state": map[string]any{
			"input": map[string]any{"path": filepath.Join(root, "sub", "main.go")},
		}})

	// Another project's session must not leak in.
	other := filepath.Join(t.TempDir(), "elsewhere")
	addFreecodeSession(t, db, "ses-outside", other, "Other project", freecodeAt(9, 0), freecodeAt(9, 30))
	addFreecodeMessage(t, db, "ses-outside", "msg-u4", "user", 1, freecodeAt(9, 0),
		map[string]any{"text": "Not this project"})
	addFreecodeMessage(t, db, "ses-outside", "msg-a4", "assistant", 2, freecodeAt(9, 1),
		map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "Should not appear."},
		}})

	sessions, seen, diag := collectFreecode(t, root, nil)
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions, want the two inside the project: %+v", len(sessions), sessions)
	}
	byID := make(map[string]Session, len(sessions))
	for _, session := range sessions {
		byID[session.ID] = session
	}
	inside, ok := byID["ses-inside"]
	if !ok {
		t.Fatalf("the project-root session was dropped: %+v", sessions)
	}
	if inside.Source != "freecode" || inside.Execution != "local" {
		t.Fatalf("source/execution = %q/%q", inside.Source, inside.Execution)
	}
	if inside.File != path {
		t.Fatalf("file = %q, want the store path", inside.File)
	}
	if inside.Title != "Wire the retry into the queue" {
		t.Fatalf("title = %q", inside.Title)
	}
	if len(inside.Asked) != 2 || inside.Asked[0] != "Wire the retry into the queue" || inside.Asked[1] != "Add a test for it" {
		t.Fatalf("asked = %v", inside.Asked)
	}
	if inside.Did != "Added a test." {
		t.Fatalf("did = %q", inside.Did)
	}
	if len(inside.Changed) != 1 || inside.Changed[0] != "internal/queue.go" {
		t.Fatalf("changed = %v, want the edit path", inside.Changed)
	}
	if len(inside.Read) != 1 || inside.Read[0] != "internal/queue_test.go" {
		t.Fatalf("read = %v, want the read path", inside.Read)
	}
	if inside.Records != 4 {
		t.Fatalf("records = %d, want the four user and assistant turns", inside.Records)
	}
	if got := inside.Started.UTC().Format(time.RFC3339); got != "2026-12-20T10:00:00Z" {
		t.Fatalf("started = %s", got)
	}
	if got := inside.Ended.UTC().Format(time.RFC3339); got != "2026-12-20T10:04:00Z" {
		t.Fatalf("ended = %s, want the assistant completion time", got)
	}
	if strings.Contains(inside.Did, "hidden") || strings.Contains(strings.Join(inside.Asked, " "), "hidden") {
		t.Fatal("reasoning leaked into the digest")
	}

	parts, ok := byID["ses-parts"]
	if !ok {
		t.Fatalf("the subdirectory session was dropped: %+v", sessions)
	}
	if parts.Title != "Tidy the sub package" {
		t.Fatalf("parts title = %q", parts.Title)
	}
	if len(parts.Asked) != 1 || parts.Asked[0] != "Tidy the sub package" {
		t.Fatalf("parts asked = %v", parts.Asked)
	}
	if parts.Did != "Tidied the sub package." {
		t.Fatalf("parts did = %q, want the session_part text", parts.Did)
	}
	if len(parts.Changed) != 1 || parts.Changed[0] != "sub/main.go" {
		t.Fatalf("parts changed = %v, want the session_part write", parts.Changed)
	}
	if parts.Records != 2 {
		t.Fatalf("parts records = %d", parts.Records)
	}

	var cov Coverage
	for _, item := range diag.Coverage {
		if item.Source == "freecode" {
			cov = item
		}
	}
	if cov.Seen != 3 || cov.Matched != 2 || cov.Other != 1 {
		t.Fatalf("coverage = %+v, want three read, two matched, one other", cov)
	}
	if len(seen) != 1 {
		t.Fatalf("seen = %v", seen)
	}
	if _, ok := seen[StampVersion+path]; !ok {
		t.Fatalf("the store was not stamped: %v", seen)
	}

	again, _, _ := collectFreecode(t, root, seen)
	if len(again) != 0 {
		t.Fatalf("an unchanged store was read again: %+v", again)
	}

	addFreecodeMessage(t, db, "ses-inside", "msg-a5", "assistant", 6, freecodeAt(10, 6),
		map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "Added a smoke test."},
		}})
	grown, _, _ := collectFreecode(t, root, seen)
	if len(grown) != 2 {
		t.Fatalf("a changed store did not re-read its sessions: %+v", grown)
	}
	var updated Session
	for _, session := range grown {
		if session.ID == "ses-inside" {
			updated = session
		}
	}
	if updated.Did != "Added a smoke test." {
		t.Fatalf("a later message was not picked up: %+v", grown)
	}
	if updated.Records != 5 {
		t.Fatalf("records after growth = %d", updated.Records)
	}

	// The source copies the store, so the app's own connection can still write.
	if _, err := db.Exec(`INSERT INTO session_v2
		(id, project_id, slug, directory, title, version, time_created, time_updated)
		VALUES ('ses-lock', 'project', 'ses-lock', ?, 'Lock check', '1.0.0', ?, ?)`,
		root, freecodeAt(12, 0), freecodeAt(12, 0)); err != nil {
		t.Fatalf("the app store was locked after collection: %v", err)
	}
}

func TestFreecodeReadsClosedStore(t *testing.T) {
	root := t.TempDir()
	isolateTranscripts(t)
	dir := t.TempDir()
	t.Setenv("BRAINHYDRA_FREECODE_DIR", dir)
	path := filepath.Join(dir, freecodeFile)
	db := newFreecodeDB(t, path)
	addFreecodeSession(t, db, "ses-closed", root, "Closed store chat", freecodeAt(8, 0), freecodeAt(8, 1))
	addFreecodeMessage(t, db, "ses-closed", "msg-u1", "user", 1, freecodeAt(8, 0),
		map[string]any{"text": "Read a closed store"})
	addFreecodeMessage(t, db, "ses-closed", "msg-a1", "assistant", 2, freecodeAt(8, 1),
		map[string]any{"content": []any{
			map[string]any{"type": "text", "text": "Read it."},
		}})
	// Closing checkpoints the WAL, so the copy has only the main file.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	sessions, _, diag := collectFreecode(t, root, nil)
	if len(sessions) != 1 || sessions[0].ID != "ses-closed" {
		t.Fatalf("a closed store was not read: %+v (issues=%v)", sessions, diag.Issues)
	}
	if sessions[0].Did != "Read it." {
		t.Fatalf("did = %q", sessions[0].Did)
	}
}

func TestFreecodeMissingStoreIsQuiet(t *testing.T) {
	root := t.TempDir()
	isolateTranscripts(t)
	t.Setenv("BRAINHYDRA_FREECODE_DIR", t.TempDir())

	sessions, seen, diag := collectFreecode(t, root, nil)
	if len(sessions) != 0 || len(seen) != 0 || len(diag.Issues) != 0 {
		t.Fatalf("a missing store was not quiet: sessions=%+v seen=%v issues=%v", sessions, seen, diag.Issues)
	}
}

func TestFreecodeReportsUnreadableStore(t *testing.T) {
	root := t.TempDir()
	isolateTranscripts(t)
	dir := t.TempDir()
	t.Setenv("BRAINHYDRA_FREECODE_DIR", dir)
	path := filepath.Join(dir, freecodeFile)
	writeText(t, path, "this is not a database")

	sessions, seen, diag := collectFreecode(t, root, nil)
	if len(sessions) != 0 {
		t.Fatalf("a broken store produced sessions: %+v", sessions)
	}
	if len(diag.Issues) == 0 {
		t.Fatal("a broken store was reported as an empty project")
	}
	if len(seen) != 0 {
		t.Fatalf("a failed read was stamped, so it would never be retried: %v", seen)
	}
}
