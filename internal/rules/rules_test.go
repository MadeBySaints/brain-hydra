package rules

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func daysAgo(days float64) time.Time {
	return time.Now().UTC().Add(-time.Duration(days * 24 * float64(time.Hour)))
}

func findRule(t *testing.T, rules []Rule, subject string) Rule {
	t.Helper()
	for _, r := range rules {
		if r.Subject == subject {
			return r
		}
	}
	t.Fatalf("no rule with subject %q in %+v", subject, rules)
	return Rule{}
}

func closeTo(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Fatalf("confidence = %v, want %v", got, want)
	}
}

func TestExtractExplicit(t *testing.T) {
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "Claude", Text: "Remember: Always use tabs.", At: daysAgo(0),
	}})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	r := rules[0]
	if r.Text != "Always use tabs." {
		t.Fatalf("text = %q", r.Text)
	}
	if r.Polarity != polarityAlways {
		t.Fatalf("polarity = %q, want %q", r.Polarity, polarityAlways)
	}
	if r.Subject != "use tabs" {
		t.Fatalf("subject = %q, want %q", r.Subject, "use tabs")
	}
	if r.Hits != 1 {
		t.Fatalf("hits = %d, want 1", r.Hits)
	}
	if r.Status != statusActive {
		t.Fatalf("status = %q, want %q", r.Status, statusActive)
	}
	if r.ID != ruleID("use tabs", "always") {
		t.Fatalf("id = %q, want %q", r.ID, ruleID("use tabs", "always"))
	}
	if len(r.ID) != 10 || !strings.HasPrefix(r.ID, "r-") {
		t.Fatalf("id = %q, want r- plus eight hex characters", r.ID)
	}
	if !reflect.DeepEqual(r.Sources, []string{"claude:s1"}) {
		t.Fatalf("sources = %v", r.Sources)
	}
	if !reflect.DeepEqual(r.Agents, []string{"claude"}) {
		t.Fatalf("agents = %v", r.Agents)
	}
	closeTo(t, r.Confidence, 0.40/3+0.30+0.20+0.05)

	rule := Extract([]Input{{
		SessionID: "s2", Agent: "capy", Text: "rule: Never commit secrets.", At: daysAgo(0),
	}})
	if len(rule) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rule), rule)
	}
	if rule[0].Polarity != polarityNever || rule[0].Subject != "commit secrets" {
		t.Fatalf("rule: got polarity %q subject %q", rule[0].Polarity, rule[0].Subject)
	}
}

func TestExtractConstraint(t *testing.T) {
	rules := Extract([]Input{
		{SessionID: "s1", Agent: "claude", Text: "Always use tabs for indentation.", At: daysAgo(0)},
		{SessionID: "s2", Agent: "claude", Text: "Never put px inside a card.", At: daysAgo(0)},
		{SessionID: "s3", Agent: "claude", Text: "Use tabs instead of spaces.", At: daysAgo(0)},
	})
	if len(rules) != 3 {
		t.Fatalf("got %d rules, want 3: %+v", len(rules), rules)
	}
	tabs := findRule(t, rules, "use tabs for indentation")
	if tabs.Polarity != polarityAlways {
		t.Fatalf("tabs polarity = %q", tabs.Polarity)
	}
	closeTo(t, tabs.Confidence, 0.40/3+0.30+0.20*0.7+0.05)
	px := findRule(t, rules, "put px inside a card")
	if px.Polarity != polarityNever {
		t.Fatalf("px polarity = %q", px.Polarity)
	}
	instead := findRule(t, rules, "use tabs instead of spaces")
	if instead.Polarity != polarityAlways {
		t.Fatalf("instead polarity = %q", instead.Polarity)
	}
}

func TestExtractConstraintRejectsLongAndVerbless(t *testing.T) {
	long := "Always use " + strings.Repeat("a", 190) + "."
	if len(long) < 200 {
		t.Fatalf("long fixture is %d bytes", len(long))
	}
	rules := Extract([]Input{
		{SessionID: "s1", Agent: "claude", Text: long, At: daysAgo(0)},
		{SessionID: "s2", Agent: "claude", Text: "Always tabs.", At: daysAgo(0)},
	})
	if len(rules) != 0 {
		t.Fatalf("got %d rules, want 0: %+v", len(rules), rules)
	}
}

func TestExtractConstraintLengthBoundary(t *testing.T) {
	short := "Always use " + strings.Repeat("a", 180) + "."
	if len(short) >= 200 {
		t.Fatalf("short fixture is %d bytes", len(short))
	}
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "claude", Text: short, At: daysAgo(0),
	}})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	if want := "use " + strings.Repeat("a", 180); rules[0].Subject != want {
		t.Fatalf("subject = %q, want %q", rules[0].Subject, want)
	}
}

func TestExtractCorrection(t *testing.T) {
	rules := Extract([]Input{
		{SessionID: "s1", Agent: "claude", Text: "No, use tabs instead.", At: daysAgo(0)},
		{SessionID: "s2", Agent: "claude", Text: "Wrong, use spaces.", At: daysAgo(0)},
		{SessionID: "s3", Agent: "claude", Text: "Instead, use pnpm.", At: daysAgo(0)},
	})
	if len(rules) != 3 {
		t.Fatalf("got %d rules, want 3: %+v", len(rules), rules)
	}
	no := findRule(t, rules, "use tabs instead")
	if no.Polarity != polarityNever {
		t.Fatalf("no polarity = %q", no.Polarity)
	}
	closeTo(t, no.Confidence, 0.40/3+0.30+0.20*0.4+0.05)
	wrong := findRule(t, rules, "use spaces")
	if wrong.Polarity != polarityNever {
		t.Fatalf("wrong polarity = %q", wrong.Polarity)
	}
	instead := findRule(t, rules, "use pnpm")
	if instead.Polarity != polarityNever {
		t.Fatalf("instead polarity = %q", instead.Polarity)
	}
}

func TestExtractRepetition(t *testing.T) {
	text := "The build runs on windows."
	rules := Extract([]Input{
		{SessionID: "s1", Agent: "claude", Text: text, At: daysAgo(0)},
		{SessionID: "s2", Agent: "claude", Text: text, At: daysAgo(0)},
	})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	r := rules[0]
	if r.Hits != 2 {
		t.Fatalf("hits = %d, want 2", r.Hits)
	}
	if r.Subject != "the build runs on windows" {
		t.Fatalf("subject = %q", r.Subject)
	}
	closeTo(t, r.Confidence, 0.40*2/3+0.30+0.20*0.2+0.05)
	if r.Status != statusActive {
		t.Fatalf("status = %q, want %q", r.Status, statusActive)
	}

	single := Extract([]Input{{SessionID: "s1", Agent: "claude", Text: text, At: daysAgo(0)}})
	if len(single) != 0 {
		t.Fatalf("one occurrence produced %d rules: %+v", len(single), single)
	}
}

func TestExtractDedupBySubject(t *testing.T) {
	rules := Extract([]Input{
		{SessionID: "s1", Agent: "claude", Text: "Always use tabs.", At: daysAgo(0)},
		{SessionID: "s2", Agent: "capy", Text: "Never use tabs.", At: daysAgo(0)},
	})
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(rules), rules)
	}
	for _, r := range rules {
		if r.Subject != "use tabs" {
			t.Fatalf("subject = %q, want use tabs", r.Subject)
		}
		if r.Status != statusConflict {
			t.Fatalf("status = %q, want %q", r.Status, statusConflict)
		}
	}
	pairs := Conflicts(rules)
	if len(pairs) != 1 {
		t.Fatalf("got %d conflict pairs, want 1", len(pairs))
	}
	if pairs[0][0].Polarity != polarityAlways || pairs[0][1].Polarity != polarityNever {
		t.Fatalf("pair polarities = %q, %q", pairs[0][0].Polarity, pairs[0][1].Polarity)
	}
}

func TestMergeDedup(t *testing.T) {
	created := daysAgo(10)
	existing := []Rule{{
		ID: "r-old", Text: "Always use tabs.", Scope: scopeProject, Polarity: polarityAlways, Subject: "use tabs",
		Confidence: 0.6, Hits: 2, Sources: []string{"claude:a"}, Agents: []string{"claude"},
		Created: created, LastSeen: daysAgo(5), Status: statusActive,
	}}
	fresh := []Rule{{
		Text: "Always use tabs.", Polarity: polarityAlways, Subject: "use tabs",
		Confidence: 0.7, Hits: 1, Sources: []string{"capy:b"}, Agents: []string{"capy"},
		Created: daysAgo(2), LastSeen: daysAgo(0), Status: statusActive,
	}}
	merged := Merge(existing, fresh)
	if len(merged) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(merged), merged)
	}
	r := merged[0]
	if r.Hits != 3 {
		t.Fatalf("hits = %d, want 3", r.Hits)
	}
	if !reflect.DeepEqual(r.Sources, []string{"claude:a", "capy:b"}) {
		t.Fatalf("sources = %v", r.Sources)
	}
	if !reflect.DeepEqual(r.Agents, []string{"claude", "capy"}) {
		t.Fatalf("agents = %v", r.Agents)
	}
	if !r.LastSeen.Equal(fresh[0].LastSeen) {
		t.Fatalf("lastSeen = %v, want %v", r.LastSeen, fresh[0].LastSeen)
	}
	if !r.Created.Equal(created) {
		t.Fatalf("created = %v, want %v", r.Created, created)
	}
	if r.Confidence != 0.7 {
		t.Fatalf("confidence = %v, want 0.7", r.Confidence)
	}
	if r.ID != ruleID("use tabs", "always") {
		t.Fatalf("id = %q, want %q", r.ID, ruleID("use tabs", "always"))
	}
	if r.Status != statusActive {
		t.Fatalf("status = %q, want %q", r.Status, statusActive)
	}
	if existing[0].Hits != 2 {
		t.Fatalf("Merge mutated existing: hits = %d", existing[0].Hits)
	}
}

func TestMergeOppositePolarity(t *testing.T) {
	merged := Merge(
		[]Rule{{Text: "Always use tabs.", Polarity: polarityAlways, Subject: "use tabs", Confidence: 0.8, Hits: 2, LastSeen: daysAgo(0), Status: statusActive}},
		[]Rule{{Text: "Never use tabs.", Polarity: polarityNever, Subject: "use tabs", Confidence: 0.8, Hits: 2, LastSeen: daysAgo(0), Status: statusActive}},
	)
	if len(merged) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(merged), merged)
	}
	for _, r := range merged {
		if r.Status != statusConflict {
			t.Fatalf("status = %q, want %q", r.Status, statusConflict)
		}
	}
	if got := Render(merged, 1500); got != "" {
		t.Fatalf("Render injected a conflict: %q", got)
	}
}

func TestConfidenceOrderingAcrossAgents(t *testing.T) {
	rules := Extract([]Input{
		{SessionID: "a1", Agent: "claude", Text: "Always use tabs.", At: daysAgo(0)},
		{SessionID: "a2", Agent: "capy", Text: "Always use tabs.", At: daysAgo(0)},
		{SessionID: "b1", Agent: "claude", Text: "Always use spaces.", At: daysAgo(0)},
		{SessionID: "b2", Agent: "claude", Text: "Always use spaces.", At: daysAgo(0)},
	})
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(rules), rules)
	}
	tabs := findRule(t, rules, "use tabs")
	spaces := findRule(t, rules, "use spaces")
	if tabs.Confidence <= spaces.Confidence {
		t.Fatalf("two agents (%v) did not outrank one agent twice (%v)", tabs.Confidence, spaces.Confidence)
	}
	closeTo(t, tabs.Confidence-spaces.Confidence, 0.05)
	if ranked := Rank(rules); ranked[0].Subject != "use tabs" {
		t.Fatalf("Rank put %q first", ranked[0].Subject)
	}
}

func TestDecayToRetired(t *testing.T) {
	old := Extract([]Input{{SessionID: "s1", Agent: "claude", Text: "Always use tabs.", At: daysAgo(91)}})
	if len(old) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(old), old)
	}
	if old[0].Status != statusRetired {
		t.Fatalf("status = %q, want %q", old[0].Status, statusRetired)
	}
	fresh := Extract([]Input{{SessionID: "s2", Agent: "claude", Text: "Always use tabs.", At: daysAgo(0)}})
	revived := Merge(old, fresh)
	if len(revived) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(revived), revived)
	}
	if revived[0].Status != statusActive {
		t.Fatalf("revived status = %q, want %q", revived[0].Status, statusActive)
	}
	if revived[0].Hits != 2 {
		t.Fatalf("revived hits = %d, want 2", revived[0].Hits)
	}
	if !revived[0].LastSeen.Equal(fresh[0].LastSeen) {
		t.Fatalf("revived lastSeen = %v, want %v", revived[0].LastSeen, fresh[0].LastSeen)
	}
}

func TestMergeRefreshesRetired(t *testing.T) {
	rules := []Rule{{
		Text: "Always use tabs.", Polarity: polarityAlways, Subject: "use tabs",
		Confidence: 0.8, Hits: 3, LastSeen: daysAgo(91), Status: statusActive,
	}}
	merged := Merge(rules, nil)
	if len(merged) != 1 || merged[0].Status != statusRetired {
		t.Fatalf("merged = %+v, want one retired rule", merged)
	}
}

func TestRank(t *testing.T) {
	rules := []Rule{
		{ID: "r-a", Subject: "a", Status: statusActive, Confidence: 0.6, LastSeen: daysAgo(1)},
		{ID: "r-b", Subject: "b", Status: statusActive, Confidence: 0.9, LastSeen: daysAgo(2)},
		{ID: "r-c", Subject: "c", Status: statusCandidate, Confidence: 0.95, LastSeen: daysAgo(0)},
		{ID: "r-d", Subject: "d", Status: statusConflict, Confidence: 0.8, LastSeen: daysAgo(0)},
		{ID: "r-e", Subject: "e", Status: statusRetired, Confidence: 0.3, LastSeen: daysAgo(100)},
	}
	ranked := Rank(rules)
	want := []string{"r-b", "r-a", "r-c", "r-d", "r-e"}
	for i, id := range want {
		if ranked[i].ID != id {
			t.Fatalf("rank[%d] = %q, want %q (all: %+v)", i, ranked[i].ID, id, ranked)
		}
	}
	tie := []Rule{
		{ID: "r-old", Status: statusActive, Confidence: 0.7, LastSeen: daysAgo(5)},
		{ID: "r-new", Status: statusActive, Confidence: 0.7, LastSeen: daysAgo(1)},
	}
	if ranked := Rank(tie); ranked[0].ID != "r-new" {
		t.Fatalf("tie rank put %q first, want r-new", ranked[0].ID)
	}
}

func TestConflicts(t *testing.T) {
	rules := []Rule{
		{Text: "Always use tabs.", Polarity: polarityAlways, Subject: "use tabs", Confidence: 0.8, Hits: 3, LastSeen: daysAgo(0), Status: statusActive},
		{Text: "Never use tabs.", Polarity: polarityNever, Subject: "use tabs", Confidence: 0.8, Hits: 3, LastSeen: daysAgo(0), Status: statusActive},
		{Text: "Always run gofmt.", Polarity: polarityAlways, Subject: "run gofmt", Confidence: 0.8, Hits: 3, LastSeen: daysAgo(0), Status: statusActive},
	}
	pairs := Conflicts(rules)
	if len(pairs) != 1 {
		t.Fatalf("got %d pairs, want 1: %+v", len(pairs), pairs)
	}
	if pairs[0][0].Polarity != polarityAlways || pairs[0][1].Polarity != polarityNever {
		t.Fatalf("pair polarities = %q, %q", pairs[0][0].Polarity, pairs[0][1].Polarity)
	}
	if pairs[0][0].Subject != "use tabs" || pairs[0][1].Subject != "use tabs" {
		t.Fatalf("pair subjects = %q, %q", pairs[0][0].Subject, pairs[0][1].Subject)
	}

	merged := Merge(nil, rules)
	if len(merged) != 3 {
		t.Fatalf("merged %d rules, want 3", len(merged))
	}
	for _, r := range merged {
		if r.Subject == "use tabs" && r.Status != statusConflict {
			t.Fatalf("conflicting rule status = %q", r.Status)
		}
		if r.Subject == "run gofmt" && r.Status != statusActive {
			t.Fatalf("unrelated rule status = %q", r.Status)
		}
	}
	out := Render(merged, 1500)
	if strings.Contains(out, "use tabs") {
		t.Fatalf("Render injected a conflict: %q", out)
	}
	if !strings.Contains(out, "run gofmt") {
		t.Fatalf("Render dropped the active rule: %q", out)
	}
}

func TestRenderBudget(t *testing.T) {
	var rules []Rule
	for i := 0; i < 10; i++ {
		rules = append(rules, Rule{
			ID: "r-" + string(rune('a'+i)), Text: "Always use " + strings.Repeat("x", 80+i) + ".",
			Polarity: polarityAlways, Subject: "use " + strings.Repeat("x", 80+i),
			Confidence: 0.9 - float64(i)*0.01, Hits: 3,
			Agents: []string{"claude", "capy"}, LastSeen: daysAgo(float64(i)), Status: statusActive,
		})
	}
	out := Render(rules, 1500)
	if len(out) > 1500 {
		t.Fatalf("render is %d bytes, want at most 1500", len(out))
	}
	lines := strings.Split(out, "\n")
	if len(lines) != 9 {
		t.Fatalf("got %d lines, want header plus 8 rules: %q", len(lines), out)
	}
	if lines[0] != "Rules (learned, 8):" {
		t.Fatalf("header = %q", lines[0])
	}
	for _, line := range lines[1:] {
		if !strings.Contains(line, "(3x, claude+capy)") {
			t.Fatalf("line = %q", line)
		}
	}
	if got := Render(rules, 40); got != "" {
		t.Fatalf("tiny budget rendered %q", got)
	}
	if got := Render(rules, 140); !strings.HasPrefix(got, "Rules (learned, 1):\n") {
		t.Fatalf("one-line budget rendered %q", got)
	}
}

func TestRenderFormat(t *testing.T) {
	rules := []Rule{
		{ID: "r-1", Text: "Always use tabs.", Status: statusActive, Confidence: 0.9, Hits: 4, Agents: []string{"claude", "capy"}, LastSeen: daysAgo(0)},
		{ID: "r-2", Text: "Never commit secrets.", Status: statusActive, Confidence: 0.8, Hits: 2, Agents: []string{"claude"}, LastSeen: daysAgo(1)},
		{ID: "r-3", Text: "Candidate rule.", Status: statusCandidate, Confidence: 0.4, Hits: 1, LastSeen: daysAgo(0)},
	}
	want := "Rules (learned, 2):\n- Always use tabs. (4x, claude+capy)\n- Never commit secrets. (2x, claude)"
	if got := Render(rules, 1500); got != want {
		t.Fatalf("render = %q, want %q", got, want)
	}
}

func TestRenderNoAgents(t *testing.T) {
	rules := []Rule{{Text: "Always use tabs.", Status: statusActive, Confidence: 0.9, Hits: 3, LastSeen: daysAgo(0)}}
	want := "Rules (learned, 1):\n- Always use tabs. (3x)"
	if got := Render(rules, 1500); got != want {
		t.Fatalf("render = %q, want %q", got, want)
	}
}

func TestRenderEmpty(t *testing.T) {
	if got := Render(nil, 1500); got != "" {
		t.Fatalf("nil rules rendered %q", got)
	}
	if got := Render([]Rule{{Text: "Candidate rule.", Status: statusCandidate}}, 1500); got != "" {
		t.Fatalf("candidate rendered %q", got)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rules.json")
	want := []Rule{{
		ID: ruleID("use tabs", "always"), Text: "Always use tabs.", Scope: scopeProject,
		Polarity: polarityAlways, Subject: "use tabs", Confidence: 0.75, Hits: 3,
		Sources: []string{"claude:a", "capy:b"}, Agents: []string{"claude", "capy"},
		Created:  time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		LastSeen: time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC),
		Status:   statusActive,
	}}
	if err := Save(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope["version"] != float64(1) {
		t.Fatalf("version = %v, want 1", envelope["version"])
	}
	if _, ok := envelope["rules"]; !ok {
		t.Fatalf("file has no rules key: %s", raw)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "rules.json" {
		t.Fatalf("directory has leftovers: %v", entries)
	}
}

func TestLoadMissing(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got != nil {
		t.Fatalf("got %+v, want nil", got)
	}
}

func TestLoadRejectsNewerVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(path, []byte(`{"version":2,"rules":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load accepted a newer version")
	}
}

func TestNormalization(t *testing.T) {
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "claude", Text: "Remember: Please, ALSO just use TABS!!!", At: daysAgo(0),
	}})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	r := rules[0]
	if r.Subject != "use tabs" {
		t.Fatalf("subject = %q, want use tabs", r.Subject)
	}
	if r.Polarity != polarityAlways {
		t.Fatalf("polarity = %q", r.Polarity)
	}
	if r.Text != "Please, ALSO just use TABS!!!" {
		t.Fatalf("text = %q", r.Text)
	}
}

func TestApostropheNormalization(t *testing.T) {
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "claude", Text: "Remember: Don't use px.", At: daysAgo(0),
	}})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	if rules[0].Polarity != polarityNever || rules[0].Subject != "use px" {
		t.Fatalf("got polarity %q subject %q", rules[0].Polarity, rules[0].Subject)
	}
}

func TestRuleID(t *testing.T) {
	a := ruleID("use tabs", "always")
	if a != ruleID("use tabs", "always") {
		t.Fatal("ruleID is not deterministic")
	}
	if !strings.HasPrefix(a, "r-") || len(a) != 10 {
		t.Fatalf("id = %q, want r- plus eight hex characters", a)
	}
	if a == ruleID("use spaces", "always") {
		t.Fatal("different subjects share an id")
	}
}

func TestExtractEmpty(t *testing.T) {
	if got := Extract(nil); len(got) != 0 {
		t.Fatalf("nil inputs produced %+v", got)
	}
	if got := Extract([]Input{{Text: "", At: daysAgo(0)}}); len(got) != 0 {
		t.Fatalf("empty text produced %+v", got)
	}
	if got := Extract([]Input{{Text: "remember:", At: daysAgo(0)}}); len(got) != 0 {
		t.Fatalf("empty explicit produced %+v", got)
	}
}

func TestExtractSentenceSplitting(t *testing.T) {
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "claude", Text: "Always use tabs. Never use spaces.", At: daysAgo(0),
	}})
	if len(rules) != 2 {
		t.Fatalf("got %d rules, want 2: %+v", len(rules), rules)
	}
	if tabs := findRule(t, rules, "use tabs"); tabs.Text != "Always use tabs." {
		t.Fatalf("tabs text = %q", tabs.Text)
	}
	if spaces := findRule(t, rules, "use spaces"); spaces.Text != "Never use spaces." {
		t.Fatalf("spaces text = %q", spaces.Text)
	}
}

func TestExtractCandidate(t *testing.T) {
	rules := Extract([]Input{{
		SessionID: "s1", Agent: "claude", Text: "No, use tabs.", At: daysAgo(30),
	}})
	if len(rules) != 1 {
		t.Fatalf("got %d rules, want 1: %+v", len(rules), rules)
	}
	if rules[0].Status != statusCandidate {
		t.Fatalf("status = %q, want %q (confidence %v)", rules[0].Status, statusCandidate, rules[0].Confidence)
	}
}

func TestSaveEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.json")
	if err := Save(path, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"rules": []`) {
		t.Fatalf("empty save = %s", raw)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("loaded %+v, want no rules", got)
	}
}
