package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("BRAINHYDRA_STORE_DIR", dir)
	return dir
}

func tempProject(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSlugIsStableAndPathSpecific(t *testing.T) {
	tempStore(t)
	a := tempProject(t, "Demo")
	b := tempProject(t, "Other")

	first := Slug(a)
	if first != Slug(a) {
		t.Fatalf("slug changed between calls: %q", first)
	}
	if !strings.HasPrefix(first, "demo-") {
		t.Fatalf("slug should start with the folder name: %q", first)
	}
	if len(first) != len("demo-")+8 {
		t.Fatalf("slug should end in eight hex characters: %q", first)
	}
	if first == Slug(b) {
		t.Fatalf("two projects share a slug: %q", first)
	}
}

func TestSlugIgnoresCase(t *testing.T) {
	tempStore(t)
	project := tempProject(t, "Demo")
	lower := strings.ToLower(project)
	if Slug(project) != Slug(lower) {
		t.Fatalf("case change moved the store: %q vs %q", Slug(project), Slug(lower))
	}
}

func TestEnsureCreatesStoreAndProjectFile(t *testing.T) {
	base := tempStore(t)
	project := tempProject(t, "Demo")

	root, err := Ensure(project)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root, filepath.Join(base, "projects")) {
		t.Fatalf("store root outside the base dir: %s", root)
	}
	for _, dir := range []string{root, filepath.Join(root, InboxDir), filepath.Join(root, ConflictsDir)} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("missing store directory %s", dir)
		}
	}
	loaded, err := LoadProject(project)
	if err != nil {
		t.Fatal(err)
	}
	want, err := Canonical(project)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Path != want {
		t.Fatalf("project path = %q, want %q", loaded.Path, want)
	}
	if loaded.Name != "Demo" {
		t.Fatalf("project name = %q", loaded.Name)
	}
	if loaded.Created.IsZero() || loaded.LastSeen.IsZero() {
		t.Fatalf("timestamps not set: %+v", loaded)
	}
}

func TestEnsureKeepsCreatedTime(t *testing.T) {
	tempStore(t)
	project := tempProject(t, "Demo")
	if _, err := Ensure(project); err != nil {
		t.Fatal(err)
	}
	first, _ := LoadProject(project)
	if _, err := Ensure(project); err != nil {
		t.Fatal(err)
	}
	second, _ := LoadProject(project)
	if !first.Created.Equal(second.Created) {
		t.Fatalf("Created moved: %v -> %v", first.Created, second.Created)
	}
}

func TestPathStaysInsideStore(t *testing.T) {
	tempStore(t)
	project := tempProject(t, "Demo")
	if _, err := Ensure(project); err != nil {
		t.Fatal(err)
	}
	path := Path(project, WikiFile)
	root, _ := Root(project)
	if filepath.Dir(path) != root {
		t.Fatalf("Path(%q) = %q, want inside %q", WikiFile, path, root)
	}
	if strings.HasPrefix(path, project) {
		t.Fatalf("store path leaked into the project: %s", path)
	}
}

func TestListReturnsProjectsNewestFirst(t *testing.T) {
	tempStore(t)
	first := tempProject(t, "First")
	second := tempProject(t, "Second")
	if _, err := Ensure(first); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(second); err != nil {
		t.Fatal(err)
	}
	projects, err := List()
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 2 {
		t.Fatalf("List returned %d projects, want 2", len(projects))
	}
	wantSecond, err := Canonical(second)
	if err != nil {
		t.Fatal(err)
	}
	if projects[0].Path != wantSecond {
		t.Fatalf("newest project first: got %q", projects[0].Path)
	}
}

func TestRemoveRefusesForeignPath(t *testing.T) {
	tempStore(t)
	project := tempProject(t, "Demo")
	if _, err := Ensure(project); err != nil {
		t.Fatal(err)
	}
	if err := Remove(project); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(Path(project, ProjectFile)); !os.IsNotExist(err) {
		t.Fatalf("store still present after Remove: %v", err)
	}
	if _, err := os.Stat(project); err != nil {
		t.Fatalf("Remove touched the project: %v", err)
	}
}

func TestCanonicalRejectsMissingFolder(t *testing.T) {
	tempStore(t)
	if _, err := Canonical(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("expected an error for a missing folder")
	}
}
