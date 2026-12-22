package transcripts

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Freecode is an Electron app built on opencode. Every session lives in one
// SQLite store under the app's data folder: session_v2 holds the session row,
// session_message the user and assistant turns, and session_part the assistant
// parts in builds that keep them out of the message JSON. The store is copied
// with its WAL and shared-memory files before it is opened, so a running app is
// never locked and a torn read of a live file is not possible.
const freecodeFile = "opencode.db"

const freecodeSourceName = "freecode"

// freecodeSource reads the Freecode SQLite store for this project.
type freecodeSource struct{}

func (freecodeSource) Name() string { return freecodeSourceName }

func (freecodeSource) Collect(c *collector) { c.freecode() }

func freecodeRoot() string {
	if dir := os.Getenv("BRAINHYDRA_FREECODE_DIR"); dir != "" {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".freecode", "native", "data", "opencode")
}

// freecode reads the one store Freecode keeps for every project. Sessions are
// filtered by their own directory, so another project's chats are counted but
// never folded into a digest.
func (c *collector) freecode() {
	path := filepath.Join(freecodeRoot(), freecodeFile)
	info, err := os.Stat(path)
	if err != nil {
		c.storeError(freecodeSourceName, path, err)
		return
	}
	if info.IsDir() {
		c.issue(fmt.Sprintf("%s is a directory, not a SQLite store", path))
		return
	}
	// The same WAL-folding stamp the Desktop store uses: the main file can stay
	// at its original size while a chat is running, and only the -wal grows.
	stamp := desktopStamp(path)
	key := StampVersion + path
	if prev, ok := c.known[key]; ok && prev == stamp {
		return
	}
	sessions, err := parseFreecode(path, c)
	if err != nil {
		// A failed read is not stamped: the next sync retries it, and the issue
		// stays visible instead of the store silently looking empty.
		c.storeError(freecodeSourceName, path, err)
		return
	}
	c.seen[key] = stamp
	c.out = append(c.out, sessions...)
}

// parseFreecode copies the store and queries the copy, then folds each owned
// session's messages into a digest.
func parseFreecode(path string, c *collector) ([]Session, error) {
	dir, err := os.MkdirTemp("", "brainhydra-freecode-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := copyFile(path+suffix, filepath.Join(dir, freecodeFile+suffix)); err != nil && suffix == "" {
			return nil, err
		}
	}

	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, freecodeFile))+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()

	sessions, err := freecodeSessions(db, path, c)
	if err != nil {
		return nil, err
	}
	if len(sessions) == 0 {
		return nil, nil
	}
	byID := make(map[string]*Session, len(sessions))
	for _, session := range sessions {
		byID[session.ID] = session
	}
	if err := freecodeMessages(db, byID, c.matchRoot); err != nil {
		return nil, err
	}

	var out []Session
	for _, session := range sessions {
		if session.Records == 0 {
			continue
		}
		if len(session.Asked) == 0 && session.Did == "" && len(session.Files) == 0 {
			continue
		}
		if session.Title == "" {
			session.Title = "Untitled session"
		}
		if session.Ended.IsZero() {
			session.Ended = session.Started
		}
		out = append(out, *session)
	}
	return out, nil
}

// freecodeSessions reads the session rows and keeps the ones whose directory
// is the project, below it, or a linked worktree.
func freecodeSessions(db *sql.DB, file string, c *collector) ([]*Session, error) {
	rows, err := db.Query(`SELECT id, title, directory, time_created, time_updated
		FROM session_v2 ORDER BY time_updated`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Session
	for rows.Next() {
		var (
			id, title, directory sql.NullString
			created, updated     sql.NullInt64
		)
		if err := rows.Scan(&id, &title, &directory, &created, &updated); err != nil {
			return nil, err
		}
		if id.String == "" {
			continue
		}
		c.coverSeen(freecodeSourceName)
		if !c.owns(directory.String) {
			c.coverOther(freecodeSourceName)
			continue
		}
		c.coverMatched(freecodeSourceName)
		session := &Session{
			ID:        id.String,
			Source:    freecodeSourceName,
			Title:     clean(title.String),
			File:      file,
			Execution: "local",
		}
		session.Started = msTime(created.Int64)
		session.Ended = msTime(updated.Int64)
		out = append(out, session)
	}
	return out, rows.Err()
}

// freecodeMessage is the part of a session_message row the digest needs. Newer
// builds leave content empty and keep the parts in session_part instead.
type freecodeMessage struct {
	Text    string           `json:"text"`
	Content []map[string]any `json:"content"`
	Time    struct {
		Completed int64 `json:"completed"`
	} `json:"time"`
}

// freecodeMessages folds one session's turns into the digest. Only user and
// assistant messages are conversation; idle, system, compaction and synthetic
// rows are skipped. Tool parts contribute file paths, and reasoning is left
// out because it is not something the agent said.
func freecodeMessages(db *sql.DB, sessions map[string]*Session, root string) error {
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	parts, err := freecodeParts(db, ids)
	if err != nil {
		return err
	}

	first := make(map[string]time.Time)
	last := make(map[string]time.Time)
	err = freecodeEach(db, `SELECT id, session_id, type, data, time_created
		FROM session_message WHERE session_id IN (%s) ORDER BY session_id, seq`, ids, func(rows *sql.Rows) error {
		var (
			id, sessionID, kind, data sql.NullString
			created                   sql.NullInt64
		)
		if err := rows.Scan(&id, &sessionID, &kind, &data, &created); err != nil {
			return err
		}
		session, ok := sessions[sessionID.String]
		if !ok || (kind.String != "user" && kind.String != "assistant") {
			return nil
		}
		var message freecodeMessage
		if data.String != "" {
			// A malformed row still counts as read; its parts may be in
			// session_part even when the message JSON is unusable.
			_ = json.Unmarshal([]byte(data.String), &message)
		}
		if at := msTime(created.Int64); !at.IsZero() {
			if seen, ok := first[sessionID.String]; !ok || at.Before(seen) {
				first[sessionID.String] = at
			}
			end := at
			if completed := msTime(message.Time.Completed); completed.After(end) {
				end = completed
			}
			if end.After(last[sessionID.String]) {
				last[sessionID.String] = end
			}
		}
		session.Records++
		blocks := parts[id.String]
		if len(blocks) == 0 {
			blocks = message.Content
		}
		text := clean(message.Text)
		if text == "" {
			text = clean(contentText(blocks))
		}
		switch kind.String {
		case "user":
			if text != "" && !ignorable(text) {
				addAsked(session, text)
			}
		case "assistant":
			for _, block := range blocks {
				if block["type"] != "tool" {
					continue
				}
				state, _ := block["state"].(map[string]any)
				input, _ := state["input"].(map[string]any)
				edits := writeTool(toolName(block))
				for _, file := range fileValues(input) {
					if edits {
						addChanged(session, root, file)
					} else {
						addRead(session, root, file)
					}
				}
			}
			if text != "" && !ignorable(text) {
				session.Did = clip(text, didLimit)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Message timestamps are stronger evidence than the session row's
	// time_updated, which also moves when an idle event or sidebar state changes.
	for id, session := range sessions {
		if at, ok := first[id]; ok {
			session.Started = at
		}
		if at, ok := last[id]; ok {
			session.Ended = at
		}
	}
	return nil
}

// freecodeParts reads the normalized parts table when the store has one. Older
// stores keep every part inside session_message.data.content.
func freecodeParts(db *sql.DB, ids []string) (map[string][]map[string]any, error) {
	parts := map[string][]map[string]any{}
	if !freecodeTable(db, "session_part") {
		return parts, nil
	}
	err := freecodeEach(db, `SELECT message_id, data FROM session_part
		WHERE session_id IN (%s) AND type IN ('text', 'tool')
		ORDER BY message_id, ordinal`, ids, func(rows *sql.Rows) error {
		var id, data sql.NullString
		if err := rows.Scan(&id, &data); err != nil {
			return err
		}
		if data.String == "" {
			return nil
		}
		var part map[string]any
		if json.Unmarshal([]byte(data.String), &part) != nil {
			return nil
		}
		parts[id.String] = append(parts[id.String], part)
		return nil
	})
	return parts, err
}

func freecodeTable(db *sql.DB, name string) bool {
	var found string
	return db.QueryRow(`SELECT name FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&found) == nil
}

// freecodeChunk bounds the session IDs in one IN clause; SQLite's default
// parameter limit is 999.
const freecodeChunk = 400

// freecodeEach runs a query once per chunk of session IDs, so a store shared by
// every project is only read for the sessions this project owns.
func freecodeEach(db *sql.DB, query string, ids []string, scan func(*sql.Rows) error) error {
	for start := 0; start < len(ids); start += freecodeChunk {
		end := min(start+freecodeChunk, len(ids))
		marks := strings.TrimSuffix(strings.Repeat("?,", end-start), ",")
		args := make([]any, 0, end-start)
		for _, id := range ids[start:end] {
			args = append(args, id)
		}
		rows, err := db.Query(fmt.Sprintf(query, marks), args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			if err := scan(rows); err != nil {
				rows.Close()
				return err
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
	}
	return nil
}
