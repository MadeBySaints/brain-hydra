// Package store owns BrainHydra's per-project memory outside the project.
//
// Every file BrainHydra writes for a project lives under one central folder,
// %APPDATA%\BrainHydra\projects\<name>-<hash>\, so attaching a project never
// changes a single byte inside it. The folder is keyed by the project's
// canonical absolute path; project.json records the path, name and remote so
// the dashboard and `brainhydra projects` can show what a store belongs to.
package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"brainhydra/internal/fsutil"
)

// File names inside a project store.
const (
	WikiFile     = "wiki.md"
	IndexFile    = "index.md"
	JournalFile  = "journal.md"
	StateFile    = "state.json"
	RulesFile    = "rules.json"
	RulesDoc     = "rules.md"
	ProjectFile  = "project.json"
	InboxDir     = "inbox"
	ConflictsDir = "conflicts"
	LockFile     = "sync.lock"
)

// ErrNoProject reports a project path that is empty or not a directory.
var ErrNoProject = errors.New("project folder does not exist")

// BaseDir is the per-user root that holds every project store. It is the same
// folder as the config file, so one directory names this machine's BrainHydra.
func BaseDir() string {
	if dir := os.Getenv("BRAINHYDRA_STORE_DIR"); dir != "" {
		return dir
	}
	if dir := os.Getenv("APPDATA"); dir != "" {
		return filepath.Join(dir, "BrainHydra")
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "brainhydra")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "brainhydra")
}

// Canonical returns the absolute, symlink-resolved, case-folded form of a
// project path. Windows paths are compared without case, so a project keeps one
// store when the user types the folder name differently.
func Canonical(projectPath string) (string, error) {
	path := strings.TrimSpace(projectPath)
	if path == "" {
		return "", ErrNoProject
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", ErrNoProject
	}
	return abs, nil
}

// Slug is the folder name for a project: its base name plus eight hex
// characters of the canonical path's hash. The hash keeps two folders with the
// same name apart; the name keeps the store readable.
func Slug(projectPath string) string {
	abs, err := Canonical(projectPath)
	if err != nil {
		abs = filepath.Clean(projectPath)
	}
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.ToSlash(abs))))
	name := strings.ToLower(sanitize(filepath.Base(abs)))
	if name == "" || name == "." || name == string(filepath.Separator) {
		name = "project"
	}
	return name + "-" + hex.EncodeToString(sum[:4])
}

func sanitize(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// Root returns the store directory for a project. It does not create it.
func Root(projectPath string) (string, error) {
	abs, err := Canonical(projectPath)
	if err != nil {
		return "", err
	}
	return filepath.Join(BaseDir(), "projects", Slug(abs)), nil
}

// Path returns a file inside a project's store. name is slash-separated.
func Path(projectPath, name string) string {
	root, err := Root(projectPath)
	if err != nil {
		return ""
	}
	return filepath.Join(root, filepath.FromSlash(name))
}

// Project is the identity record kept beside the memory files.
type Project struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Remote string `json:"remote,omitempty"`
	// Shared keeps the committed layout for this project: the two memory
	// documents and the AGENTS.md block stay in the repo. Default is false.
	Shared   bool      `json:"shared,omitempty"`
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"lastSeen"`
}

// Ensure creates the store directory and project.json when missing, and
// refreshes LastSeen. It returns the store root.
func Ensure(projectPath string) (string, error) {
	root, err := Root(projectPath)
	if err != nil {
		return "", err
	}
	for _, dir := range []string{root, filepath.Join(root, InboxDir), filepath.Join(root, ConflictsDir)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	project, err := LoadProject(projectPath)
	if err != nil {
		return "", err
	}
	if project.Created.IsZero() {
		project.Created = time.Now().UTC()
	}
	project.LastSeen = time.Now().UTC()
	if err := SaveProject(projectPath, project); err != nil {
		return "", err
	}
	return root, nil
}

// LoadProject reads project.json, returning a record built from the path when
// the file is missing or unreadable.
func LoadProject(projectPath string) (*Project, error) {
	abs, err := Canonical(projectPath)
	if err != nil {
		return nil, err
	}
	project := &Project{Path: abs, Name: filepath.Base(abs)}
	raw, err := os.ReadFile(filepath.Join(BaseDir(), "projects", Slug(abs), ProjectFile))
	if err != nil {
		return project, nil
	}
	if json.Unmarshal(raw, project) != nil {
		return &Project{Path: abs, Name: filepath.Base(abs)}, nil
	}
	project.Path = abs
	if project.Name == "" {
		project.Name = filepath.Base(abs)
	}
	return project, nil
}

// SaveProject writes project.json atomically.
func SaveProject(projectPath string, project *Project) error {
	root, err := Root(projectPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(project, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.Write(filepath.Join(root, ProjectFile), append(out, '\n'))
}

// List returns every store under BaseDir, newest LastSeen first.
func List() ([]Project, error) {
	entries, err := os.ReadDir(filepath.Join(BaseDir(), "projects"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]Project, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(BaseDir(), "projects", entry.Name(), ProjectFile))
		if err != nil {
			continue
		}
		var project Project
		if json.Unmarshal(raw, &project) != nil || project.Path == "" {
			continue
		}
		out = append(out, project)
	}
	sortProjects(out)
	return out, nil
}

func sortProjects(projects []Project) {
	for i := 1; i < len(projects); i++ {
		for j := i; j > 0 && projects[j].LastSeen.After(projects[j-1].LastSeen); j-- {
			projects[j], projects[j-1] = projects[j-1], projects[j]
		}
	}
}

// Remove deletes a project's store. It refuses a path that is not a store
// directory, so a bad slug can never delete something else.
func Remove(projectPath string) error {
	root, err := Root(projectPath)
	if err != nil {
		return err
	}
	if filepath.Base(root) == "projects" || filepath.Dir(root) != filepath.Join(BaseDir(), "projects") {
		return errors.New("refusing to remove a path that is not a project store")
	}
	return os.RemoveAll(root)
}
