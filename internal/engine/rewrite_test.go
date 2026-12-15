package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brainhydra/internal/bank"
	"brainhydra/internal/render"
	"brainhydra/internal/state"
	"brainhydra/internal/transcripts"
)

func TestSyncCreatesAProjectShimAndAPortableAgentBlock(t *testing.T) {
	root := demoProject(t)
	if _, err := Sync(root, time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(render.ShimPath(root)); err != nil {
		t.Fatalf("project shim missing: %v", err)
	}
	agents := read(t, filepath.Join(root, bank.AgentsFile))
	if !strings.Contains(agents, ".brainhydra/bin/brainhydra") {
		t.Fatalf("AGENTS.md does not name the project launcher:\n%s", agents)
	}
	if strings.Contains(agents, `build\brainhydra.exe`) || strings.Contains(agents, `build/brainhydra.exe`) {
		t.Fatalf("AGENTS.md points at this checkout's build path:\n%s", agents)
	}
	if strings.Contains(agents, root) {
		t.Fatalf("AGENTS.md is not portable: it embeds %s:\n%s", root, agents)
	}
}

func TestHandoffIsPinnedAndInjectedAtSessionStart(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Handoff(root, state.Handoff{
		Summary: "The queue is wired, but the installer is untested.",
		Next:    []string{"Run the Windows installer"},
		Avoid:   []string{"Do not rewrite the dashboard"},
		Open:    []string{"Which port should the tray use?"},
		Source:  "codex",
		Author:  "codex",
		Card:    "https://boardhydra.com/app/board?card=abc",
	}, now); err != nil {
		t.Fatal(err)
	}
	wiki := read(t, filepath.Join(root, bank.WikiFile))
	for _, want := range []string{"Where we left off", "Run the Windows installer", "Do not rewrite the dashboard", "Which port", "Card: <https://boardhydra.com/app/board?card=abc>"} {
		if !strings.Contains(wiki, want) {
			t.Fatalf("wiki.md is missing %q:\n%s", want, wiki)
		}
	}
	if _, err := Handoff(root, state.Handoff{Summary: "A bad card link", Card: "http://boardhydra.com/card/1"}, now); err == nil {
		t.Fatal("a non-https card link was accepted")
	}
	agents := read(t, filepath.Join(root, bank.AgentsFile))
	if strings.Contains(agents, "Where we left off") || strings.Contains(agents, "Run the Windows installer") {
		t.Fatalf("the handoff must stay out of the committed agent block:\n%s", agents)
	}
	out, err := HandleHook(root, HookInput{HookEventName: "SessionStart"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Run the Windows installer") {
		t.Fatalf("session start did not inject the handoff:\n%s", out)
	}
}

func TestForgetSessionRemovesItAndLeavesATombstone(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	st, err := state.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	st.Sessions = append(st.Sessions, transcripts.Session{
		ID: "secret", Source: "codex", Title: "Pasted a token", Asked: []string{"record this"}, Ended: now,
	})
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(t, filepath.Join(root, bank.WikiFile)), "Pasted a token") {
		t.Fatal("fixture session did not reach the wiki")
	}
	result, removed, err := Forget(root, "codex", "secret", "", now)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 1 || result.Sessions != 0 {
		t.Fatalf("forget result = %d removed, %+v", removed, result)
	}
	if strings.Contains(read(t, filepath.Join(root, bank.WikiFile)), "Pasted a token") {
		t.Fatal("forgotten session is still rendered")
	}
	st, err = state.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sessions) != 0 || !st.ForgotSession("codex", "secret") {
		t.Fatalf("state = %+v", st)
	}
}

func TestSyncLeavesMarkerLookingProseAlone(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, bank.AgentsFile)
	prose := "These are my notes.\n\n" + bank.StartMarker + "\nThis is prose, not the managed block.\n" + bank.EndMarker + "\n\n"
	if err := os.WriteFile(path, []byte(prose+read(t, path)), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(root, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	text := read(t, path)
	if !strings.Contains(text, "This is prose, not the managed block.") {
		t.Fatalf("marker-looking prose was overwritten:\n%s", text)
	}
	if strings.Count(text, "## Project memory (BrainHydra)") != 1 {
		t.Fatalf("managed block was duplicated:\n%s", text)
	}
}

func TestSyncRecoversABareManagedBlockWithoutDuplicatingMarkers(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, bank.AgentsFile)
	bare := "# Notes\n\n" + bank.StartMarker + "\n" + bank.EndMarker + "\n"
	if err := os.WriteFile(path, []byte(bare), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Sync(root, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	text := read(t, path)
	if strings.Count(text, bank.StartMarker) != 1 || strings.Count(text, bank.EndMarker) != 1 {
		t.Fatalf("bare managed block was duplicated:\n%s", text)
	}
	if !strings.Contains(text, "## Project memory (BrainHydra)") {
		t.Fatalf("managed block was not restored:\n%s", text)
	}
	if len(result.Conflicts) == 0 {
		t.Fatal("the hand-edited bare block was not reported")
	}
	conflicts, _ := filepath.Glob(filepath.Join(root, ".brainhydra", "conflicts", "AGENTS.md.*.md"))
	if len(conflicts) != 1 {
		t.Fatalf("conflicts = %v", conflicts)
	}
}

func TestSyncDoesNotTreatCRLFAsAnExternalEdit(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, bank.WikiFile)
	raw := read(t, path)
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(raw, "\n", "\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Sync(root, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Issues) != 0 || len(result.Conflicts) != 0 {
		t.Fatalf("CRLF was reported as an external edit: issues=%+v conflicts=%+v", result.Issues, result.Conflicts)
	}
	if conflicts, _ := filepath.Glob(filepath.Join(root, ".brainhydra", "conflicts", "*.md")); len(conflicts) != 0 {
		t.Fatalf("CRLF created conflict copies: %v", conflicts)
	}
}

func TestDoctorReportsAMissingMemoryFileAndFixKeepsTheLayout(t *testing.T) {
	root := demoProject(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(root, exe); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(bank.WikiFile))); err != nil {
		t.Fatal(err)
	}
	report, err := Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	failed := false
	for _, check := range report.Checks {
		if check.Name == bank.WikiFile && check.Status == "fail" {
			failed = true
		}
		if strings.Contains(check.Name, "instruction target") {
			t.Fatalf("doctor still reports a removed target: %+v", check)
		}
	}
	if !failed {
		t.Fatalf("a missing wiki was not reported: %+v", report.Checks)
	}
	if _, err := Doctor(root, true); err != nil {
		t.Fatal(err)
	}
	for _, stray := range []string{"CLAUDE.md", "GEMINI.md", filepath.Join(".github", "copilot-instructions.md"), "wiki.md", "index.md"} {
		if _, err := os.Stat(filepath.Join(root, stray)); err == nil {
			t.Fatalf("doctor --fix created %s", stray)
		}
	}
}

func TestDoctorWarnsWhenGitIgnoresAMemoryFile(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := demoProject(t)
	if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
		t.Skipf("git init failed: %v %s", err, out)
	}
	exe, _ := os.Executable()
	if _, err := Install(root, exe); err != nil {
		t.Fatal(err)
	}
	healthy := func() bool {
		report, err := Doctor(root, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, check := range report.Checks {
			if strings.HasPrefix(check.Name, "tracked:") {
				return false
			}
		}
		return true
	}
	if !healthy() {
		t.Fatal("doctor warned about the managed layout")
	}
	// A rule the user wrote after BrainHydra's block ignores the whole folder again.
	path := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(path, []byte(read(t, path)+"\n.brainhydra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if healthy() {
		t.Fatal("doctor did not warn that .brainhydra/wiki.md is ignored")
	}
}

func TestMarkerTextInANoteDoesNotCorruptTheWiki(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	note := "A note may quote " + bank.EndMarker + " without ending the block."
	if _, _, err := Remember(root, note, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(root, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	text := read(t, filepath.Join(root, bank.WikiFile))
	if strings.Count(text, bank.StartMarker) != 1 || strings.Count(text, bank.EndMarker) != 1 {
		t.Fatalf("a note marker changed the managed block:\n%s", text)
	}
	if !strings.Contains(text, "&lt;!-- brainhydra:end --&gt;") {
		t.Fatalf("the note marker was not escaped:\n%s", text)
	}
}

func TestAnnotateBackfillsCommitSubjects(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := demoProject(t)
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(root, "queue.go"), []byte("package demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "queue.go")
	run("commit", "-qm", "Land the queue")
	hash := run("rev-parse", "--short=7", "HEAD")
	now := time.Now()
	st, err := state.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	st.Sessions = append(st.Sessions, transcripts.Session{
		ID: "linked", Source: "codex", Title: "Queue work", Asked: []string{"queue"},
		Ended: now, Commit: hash, Files: []string{"queue.go"},
	})
	if err := st.Save(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	st, err = state.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Sessions) != 1 || st.Sessions[0].CommitSubject != "Land the queue" {
		t.Fatalf("backfilled subject = %+v", st.Sessions)
	}
}

func TestSyncPreservesAnEditedManagedBlock(t *testing.T) {
	root := demoProject(t)
	now := time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)
	if _, err := Sync(root, now); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, bank.WikiFile)
	raw := read(t, path)
	edited := strings.Replace(raw, "## Decisions and notes", "## Notes I edited by hand", 1)
	if edited == raw {
		t.Fatal("fixture did not find the generated heading")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Sync(root, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(result.Conflicts, "\n"), "edited outside BrainHydra") {
		t.Fatalf("sync did not report the conflict: %+v", result.Conflicts)
	}
	conflicts, _ := filepath.Glob(filepath.Join(root, ".brainhydra", "conflicts", "*.md"))
	if len(conflicts) != 1 {
		t.Fatalf("conflict copies = %v", conflicts)
	}
	conflict := read(t, conflicts[0])
	if !strings.Contains(conflict, "## Notes I edited by hand") {
		t.Fatalf("conflict copy does not hold the hand edit:\n%s", conflict)
	}
	if strings.Contains(read(t, path), "## Notes I edited by hand") {
		t.Fatal("the hand edit was not replaced by the generated block")
	}
	status, err := Inspect(root)
	if err != nil {
		t.Fatal(err)
	}
	if status.ConflictCount != 1 {
		t.Fatalf("status conflict count = %d, want 1", status.ConflictCount)
	}
}

func TestDoctorMarkerCheckIgnoresProseMentions(t *testing.T) {
	text := "<!-- brainhydra:start -->\nmanaged\n<!-- brainhydra:end -->\n\nThe docs quote `<!-- brainhydra:start -->` and `<!-- brainhydra:end -->`."
	starts, ends, startLine, endLine := markerLines(text)
	if starts != 1 || ends != 1 || startLine != 0 || endLine != 2 {
		t.Fatalf("markers = %d/%d at %d/%d", starts, ends, startLine, endLine)
	}
}

func TestDoctorReportsAHealthyInstalledProject(t *testing.T) {
	root := demoProject(t)
	if _, err := Install(root, filepath.Join(t.TempDir(), "brainhydra.exe")); err != nil {
		t.Fatal(err)
	}
	// The fake executable path does not exist; use the test binary instead of
	// claiming the MCP command is healthy.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(root, exe); err != nil {
		t.Fatal(err)
	}
	report, err := Doctor(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		for _, check := range report.Checks {
			if check.Status == "fail" {
				t.Errorf("doctor fail: %s: %s", check.Name, check.Detail)
			}
		}
		t.Fatalf("doctor reported a healthy project as unhealthy: %+v", report)
	}
}

func TestUserGitignoreRuleIsReportedBySyncAndDoctor(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, rule := range []string{".brainhydra/", ".brainhydra", "/.brainhydra/", "/.brainhydra"} {
		for _, before := range []bool{true, false} {
			root := demoProject(t)
			if out, err := exec.Command("git", "-C", root, "init", "-q").CombinedOutput(); err != nil {
				t.Skipf("git init failed: %v %s", err, out)
			}
			path := filepath.Join(root, ".gitignore")
			if before {
				if err := os.WriteFile(path, []byte(rule+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			exe, _ := os.Executable()
			installed, err := Install(root, exe)
			if err != nil {
				t.Fatal(err)
			}
			if !before {
				if err := os.WriteFile(path, []byte(read(t, path)+rule+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Sync(root, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], rule[:0]+".brainhydra") {
				t.Fatalf("rule %q before=%v: sync warnings = %v", rule, before, result.Warnings)
			}
			if before && len(installed.Result.Warnings) != 1 {
				t.Fatalf("rule %q: init did not warn: %v", rule, installed.Result.Warnings)
			}
			report, err := Doctor(root, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, check := range report.Checks {
				if check.Name == "gitignore" && check.Status == "ok" {
					t.Fatalf("rule %q before=%v: doctor says the gitignore is fine: %+v", rule, before, check)
				}
			}
		}
	}
}
