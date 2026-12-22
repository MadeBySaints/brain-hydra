// Package bank owns BrainHydra's memory bank: the project's AGENTS.md plus the
// generated wiki.md and index.md, which live in the hidden .brainhydra folder.
package bank

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"brainhydra/internal/fsutil"
	"brainhydra/internal/store"
)

const (
	// Dir is the hidden folder the shared layout keeps memory in. The default
	// layout writes nothing into the project; see Path.
	Dir = ".brainhydra"

	// AgentsFile is the project's agent-facing entry file, relative to the root.
	AgentsFile = "AGENTS.md"
	// WikiFile and IndexFile are the memory documents, named relative to the
	// project root. Path decides whether they live in the central store or in
	// the project's .brainhydra folder.
	WikiFile  = Dir + "/wiki.md"
	IndexFile = Dir + "/index.md"

	// JournalFile holds every session digest. It stays local, so wiki.md can
	// stay short.
	JournalFile = "journal.md"
	JournalRel  = Dir + "/journal.md"

	StartMarker = "<!-- brainhydra:start -->"
	EndMarker   = "<!-- brainhydra:end -->"
	// ManagedSignature lets a hand-edited generated block stay identifiable
	// without treating arbitrary marker-looking prose as BrainHydra's own.
	ManagedSignature = "<!-- brainhydra:managed -->"
)

// shared keeps the pre-2026-12 layout: memory files and the AGENTS.md block
// live in the project so a team can commit them. The default is zero
// footprint: every file lives in the central store and the project is never
// written to.
var shared bool

// SetShared switches between the committed layout (true) and the central store
// (false). The engine sets it from the project record before any write.
func SetShared(value bool) { shared = value }

// Shared reports the current layout.
func Shared() bool { return shared }

// SetSharedFrom reads the project record and applies its layout. A missing
// record means the default: zero footprint.
func SetSharedFrom(root string) {
	if os.Getenv("BRAINHYDRA_LAYOUT") == "shared" {
		shared = true
		return
	}
	if project, err := store.LoadProject(root); err == nil {
		shared = project.Shared
	}
}

// Rel is the display path for a memory file: relative in the shared layout,
// absolute in the central store.
func Rel(root, name string) string {
	if name == AgentsFile {
		return AgentsFile
	}
	if shared {
		return Dir + "/" + plain(name)
	}
	return store.Path(root, plain(name))
}

// Path resolves a memory file name to its absolute path. AGENTS.md always
// belongs to the project; the other files belong to the central store unless
// the shared layout is on. Both "wiki.md" and ".brainhydra/wiki.md" are
// accepted.
func Path(root, name string) string {
	name = strings.TrimPrefix(filepath.ToSlash(name), Dir+"/")
	if name == AgentsFile {
		return filepath.Join(root, AgentsFile)
	}
	if shared {
		return filepath.Join(root, Dir, filepath.FromSlash(name))
	}
	return store.Path(root, name)
}

// plain strips the .brainhydra/ prefix from a memory file name.
func plain(name string) string {
	return strings.TrimPrefix(filepath.ToSlash(name), Dir+"/")
}

// JournalPath is the local digest journal for a project.
func JournalPath(root string) string {
	return Path(root, JournalFile)
}

// LockPath is the sync lock for a project.
func LockPath(root string) string {
	if shared {
		return filepath.Join(root, Dir, "sync.lock")
	}
	return store.Path(root, "sync.lock")
}

// ConflictsDir is where preserved managed blocks are kept.
func ConflictsDir(root string) string {
	if shared {
		return filepath.Join(root, Dir, "conflicts")
	}
	return store.Path(root, store.ConflictsDir)
}

// Files is the order the memory bank is presented in.
var Files = []string{AgentsFile, WikiFile, IndexFile}

// Canonical maps a memory file name to its path relative to the project root.
// The short names "wiki.md" and "index.md" are accepted for callers (the
// dashboard) that label files by their base name. It reports false for any
// other name.
func Canonical(name string) (string, bool) {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	for _, candidate := range Files {
		if name == candidate || name == plain(candidate) {
			return candidate, true
		}
	}
	return "", false
}

// ShortName is the file's base name, used for conflict copies and labels.
func ShortName(name string) string { return path.Base(filepath.ToSlash(name)) }

var ErrNotDirectory = errors.New("project folder does not exist")

// Resolve cleans path and checks that it is an existing directory.
func Resolve(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", ErrNotDirectory
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", ErrNotDirectory
	}
	return filepath.Clean(abs), nil
}

// Name is the project's folder name.
func Name(root string) string {
	base := filepath.Base(filepath.Clean(root))
	if base == "." || base == string(filepath.Separator) || base == "" {
		return "project"
	}
	return base
}

// GeneratedHeading is the one-line heading Ensure gives a memory file it
// creates. A cleanup that finds only this heading outside the managed block
// knows the file held nothing of the user's.
func GeneratedHeading(root, name string) string {
	return generatedHeading(root, name)
}

// IsGeneratedHeading reports whether line is the generated heading for name,
// ignoring case so a folder that was renamed or re-cased since the file was
// created still counts. Surrounding whitespace is ignored.
func IsGeneratedHeading(root, name, line string) bool {
	return strings.EqualFold(strings.TrimSpace(line), generatedHeading(root, name))
}

func generatedHeading(root, name string) string {
	heading := "# " + Name(root)
	if name != AgentsFile {
		heading += " " + strings.TrimSuffix(ShortName(name), ".md")
	}
	return heading
}

// Ensure creates any missing memory bank file with a heading only. The
// generated section is added by SetBlock. In the default layout it creates the
// central store and never writes into the project.
func Ensure(root string) ([]string, error) {
	var created []string
	if !shared {
		if _, err := store.Ensure(root); err != nil {
			return created, err
		}
	}
	for _, name := range Files {
		if name == AgentsFile && !shared {
			continue
		}
		path := Path(root, name)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return created, err
		}
		if err := fsutil.WriteString(path, GeneratedHeading(root, name)+"\n"); err != nil {
			return created, err
		}
		created = append(created, name)
	}
	return created, nil
}

// SetBlock writes block between the brainhydra markers, preserving every byte
// outside them. A file without markers gets the block appended so the user's
// own text stays where it is.
func SetBlock(path, block string) (bool, error) {
	return setBlock(path, block, false, "", false)
}

// SetBlockExpected is SetBlock for a block BrainHydra already owns. expected is the
// hash recorded at the last write; choosing by hash means marker-looking prose
// earlier in the file is never mistaken for the generated section.
func SetBlockExpected(path, block, expected string) (bool, error) {
	return setBlock(path, block, true, expected, false)
}

// SetBlockExpectedAny is for a target file BrainHydra has already installed. If the
// managed body was replaced by a bare marker pair, there is no generated
// heading left to recognize; with only that pair it is safe to treat it as the
// block and preserve the old bytes as a conflict first.
func SetBlockExpectedAny(path, block, expected string) (bool, error) {
	return setBlock(path, block, true, expected, true)
}

// MarkManaged adds the signature that tells a generated block apart from
// marker-looking prose. It is idempotent.
func MarkManaged(block string) string {
	if strings.Contains(block, ManagedSignature) {
		return block
	}
	return strings.Replace(block, StartMarker, StartMarker+"\n"+ManagedSignature, 1)
}

func setBlock(path, block string, managed bool, expected string, replaceAny bool) (bool, error) {
	block = strings.TrimSpace(block)
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	text := string(raw)
	eol := DominantEOL(text)
	block = WithEOL(block, eol)
	var next string
	if managed {
		blockStart, blockEnd := -1, -1
		selector := SelectBlock
		if replaceAny {
			selector = SelectBlockAny
		}
		if _, start, end, ok := selector(text, expected); ok {
			blockStart, blockEnd = start, end
		}
		if blockStart >= 0 {
			next = text[:blockStart] + block + text[blockEnd:]
		} else if strings.Contains(text, StartMarker) || strings.Contains(text, EndMarker) {
			// A managed file with an unmatched marker is already malformed.
			// Appending another block would make the corruption worse.
			return false, fmt.Errorf("%s: managed block has an unmatched brainhydra marker", path)
		} else {
			next = appendBlock(text, block, eol)
		}
	} else if start, end, ok := blockBounds(text); ok {
		next = text[:start] + block + text[end:]
	} else if start := strings.Index(text, StartMarker); start >= 0 {
		// A start marker without a matching end marker is a malformed managed
		// block. Appending another copy would make the corruption worse, so
		// leave the file alone and let doctor report it.
		return false, fmt.Errorf("%s: managed block has a start marker but no end marker", path)
	} else {
		next = appendBlock(text, block, eol)
	}
	if next == text {
		return false, nil
	}
	return true, fsutil.WriteString(path, next)
}

func appendBlock(text, block, eol string) string {
	if strings.TrimSpace(text) == "" {
		return block + eol
	}
	return strings.TrimRight(text, "\r\n") + eol + eol + block + eol
}

// DominantEOL returns "\r\n" when most of the file's line breaks are CRLF and
// "\n" otherwise (including a file with no line break).
func DominantEOL(text string) string {
	crlf := strings.Count(text, "\r\n")
	if crlf > 0 && crlf*2 >= strings.Count(text, "\n") {
		return "\r\n"
	}
	return "\n"
}

// WithEOL rewrites every line break in s to eol.
func WithEOL(s, eol string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if eol == "\n" {
		return s
	}
	return strings.ReplaceAll(s, "\n", eol)
}

// RemoveBlock deletes a managed block a target no longer uses and keeps every
// byte outside it. It only selects a block by its recorded hash or BrainHydra's own
// generated signature, so marker-looking prose is never deleted. The removed
// block is returned for a conflict copy.
func RemoveBlock(path, expected string) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	text := string(raw)
	block, start, end, ok := SelectBlock(text, expected)
	if !ok {
		return "", false, nil
	}
	removeEnd := end
	if strings.HasPrefix(text[removeEnd:], "\r\n") {
		removeEnd += 2
	} else if strings.HasPrefix(text[removeEnd:], "\n") {
		removeEnd++
	}
	next := text[:start] + text[removeEnd:]
	if strings.TrimSpace(next) == "" {
		next = ""
	}
	if next == text {
		return "", false, nil
	}
	return block, true, fsutil.WriteString(path, next)
}

// ExtractBlock returns the text between the brainhydra markers, markers included.
func ExtractBlock(text string) (string, bool) {
	start, end, ok := blockBounds(text)
	if !ok {
		return "", false
	}
	return text[start:end], true
}

type markerPair struct {
	start, end int
	block      string
}

func markerPairs(text string) []markerPair {
	var pairs []markerPair
	start := -1
	for offset := 0; offset < len(text); {
		lineEnd := strings.IndexByte(text[offset:], '\n')
		if lineEnd < 0 {
			lineEnd = len(text) - offset
		} else {
			lineEnd++
		}
		line := strings.TrimRight(text[offset:offset+lineEnd], "\r\n")
		switch {
		case start < 0 && strings.TrimSpace(line) == StartMarker:
			start = offset
		case start >= 0 && strings.TrimSpace(line) == EndMarker:
			end := offset + len(line)
			pairs = append(pairs, markerPair{start: start, end: end, block: text[start:end]})
			start = -1
		}
		offset += lineEnd
	}
	return pairs
}

// SelectBlock returns the pair a strict managed write should replace. The
// recorded hash wins, then a block carrying BrainHydra's signature or generated
// heading. Arbitrary marker-looking prose is never selected.
func SelectBlock(text, expected string) (block string, start, end int, ok bool) {
	return selectBlock(text, expected, false)
}

// SelectBlockAny is for a target file BrainHydra owns and already installed. If its
// body was replaced by a bare marker pair, a single pair is the target block.
func SelectBlockAny(text, expected string) (block string, start, end int, ok bool) {
	return selectBlock(text, expected, true)
}

func selectBlock(text, expected string, allowSingle bool) (block string, start, end int, ok bool) {
	pairs := markerPairs(text)
	if expected != "" {
		for _, pair := range pairs {
			if Hash(pair.block) == expected {
				return pair.block, pair.start, pair.end, true
			}
		}
	}
	for _, pair := range pairs {
		if GeneratedBlock(pair.block) {
			return pair.block, pair.start, pair.end, true
		}
	}
	if allowSingle && len(pairs) == 1 {
		return pairs[0].block, pairs[0].start, pairs[0].end, true
	}
	return "", 0, 0, false
}

// GeneratedBlock distinguishes a BrainHydra-generated section from prose that
// happens to contain the markers.
func GeneratedBlock(block string) bool {
	if strings.Contains(block, ManagedSignature) {
		return true
	}
	for _, marker := range []string{
		"Project memory (BrainHydra)",
		"## Decisions and notes",
		"## Where we left off",
		"## Code map",
		"BrainHydra keeps this project's memory",
	} {
		if strings.Contains(block, marker) {
			return true
		}
	}
	return false
}

// blockBounds finds the marker lines, never a marker-looking substring inside
// ordinary prose. A note can quote the marker without changing where the
// managed block starts or ends.
func blockBounds(text string) (start, end int, ok bool) {
	if pairs := markerPairs(text); len(pairs) > 0 {
		return pairs[0].start, pairs[0].end, true
	}
	return 0, 0, false
}

// EscapeMarkers keeps dynamic text from being mistaken for a managed marker
// when it is written into wiki.md, index.md or a session-start block.
func EscapeMarkers(text string) string {
	text = strings.ReplaceAll(text, StartMarker, "&lt;!-- brainhydra:start --&gt;")
	return strings.ReplaceAll(text, EndMarker, "&lt;!-- brainhydra:end --&gt;")
}

// Hash identifies a managed block, so an edit made outside BrainHydra can be detected
// before the next sync replaces it.
func Hash(block string) string {
	// Git may check the same file out with CRLF on Windows and LF elsewhere.
	// The generated bytes are the same, so the conflict check compares a
	// newline-normalized block instead of reporting a phantom hand edit.
	block = strings.ReplaceAll(block, "\r\n", "\n")
	block = strings.ReplaceAll(block, "\r", "\n")
	sum := sha256.Sum256([]byte(strings.TrimSpace(block)))
	return hex.EncodeToString(sum[:])
}

// Read returns a memory bank file.
func Read(root, name string) (string, error) {
	raw, err := os.ReadFile(Path(root, name))
	return string(raw), err
}

// Exists reports whether a memory bank file is present.
func Exists(root, name string) bool {
	info, err := os.Stat(Path(root, name))
	return err == nil && !info.IsDir()
}
