// Package rules learns durable project rules from agent session text without
// a model or a network call.
//
// Extraction is deterministic: explicit "remember:"/"rule:" lines, constraint
// sentences, corrections and repeated sentences each contribute evidence.
// Evidence is merged by subject and polarity, scored with the confidence
// formula below, and given a status. Two rules that share a subject with
// opposite polarity are a conflict; they are never resolved automatically.
package rules

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode"

	"brainhydra/internal/fsutil"
)

// Rule is one learned instruction and the evidence behind it.
type Rule struct {
	ID         string    `json:"id"`
	Text       string    `json:"text"`
	Scope      string    `json:"scope"`
	Polarity   string    `json:"polarity"`
	Subject    string    `json:"subject"`
	Confidence float64   `json:"confidence"`
	Hits       int       `json:"hits"`
	Sources    []string  `json:"sources"`
	Agents     []string  `json:"agents"`
	Created    time.Time `json:"created"`
	LastSeen   time.Time `json:"lastSeen"`
	Status     string    `json:"status"`
}

// Input is one piece of session text to learn from.
type Input struct {
	SessionID string
	Agent     string
	Text      string
	At        time.Time
}

const (
	scopeProject = "project"

	polarityAlways = "always"
	polarityNever  = "never"

	statusCandidate = "candidate"
	statusActive    = "active"
	statusRetired   = "retired"
	statusConflict  = "conflict"

	rulesVersion    = 1
	activeThreshold = 0.50
	retireAfter     = 90 * 24 * time.Hour
)

// ruleID is the stable identifier for a rule: "r-" plus eight hex characters
// of the subject and polarity. Polarity is part of the hash so two rules that
// contradict each other keep distinct ids and can be retired one at a time.
func ruleID(subject, polarity string) string {
	sum := sha256.Sum256([]byte(polarity + "|" + subject))
	return "r-" + hex.EncodeToString(sum[:4])
}

// normalize lowercases text, drops apostrophes, turns other punctuation into
// spaces, collapses whitespace and removes a leading please/also/just.
func normalize(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		switch {
		case r == '\'' || r == '\u2019':
			// Drop apostrophes so "don't" normalizes to "dont".
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	s := strings.Join(strings.Fields(b.String()), " ")
	for {
		trimmed := false
		for _, lead := range []string{"please", "also", "just"} {
			if s == lead {
				s = ""
				trimmed = true
			} else if strings.HasPrefix(s, lead+" ") {
				s = strings.TrimSpace(s[len(lead)+1:])
				trimmed = true
			}
		}
		if !trimmed {
			break
		}
	}
	return s
}

var (
	negationTokens = map[string]bool{
		"never": true, "dont": true, "cannot": true, "cant": true, "not": true, "no": true,
	}
	polarityTokens = map[string]bool{
		"never": true, "always": true, "dont": true, "cannot": true, "cant": true, "not": true, "no": true,
	}
)

// polarityOf reports "never" when the normalized text contains a negation and
// "always" otherwise.
func polarityOf(normalized string) string {
	for _, token := range strings.Fields(normalized) {
		if negationTokens[token] {
			return polarityNever
		}
	}
	return polarityAlways
}

// subjectOf removes the polarity words and a leading correction marker from
// the normalized text. Opposite-polarity paraphrases therefore share a subject
// and become a conflict instead of two unrelated rules.
func subjectOf(normalized string) string {
	s := stripLeadingMarkers(normalized)
	s = removePolarity(s)
	s = stripLeadingMarkers(s)
	return strings.Join(strings.Fields(s), " ")
}

func stripLeadingMarkers(s string) string {
	for {
		changed := false
		for _, marker := range []string{"wrong", "instead"} {
			if s == marker {
				return ""
			}
			if strings.HasPrefix(s, marker+" ") {
				s = strings.TrimSpace(s[len(marker)+1:])
				changed = true
			}
		}
		if !changed {
			return s
		}
	}
}

func removePolarity(s string) string {
	if s == "do not" {
		return ""
	}
	s = strings.ReplaceAll(s, "do not ", " ")
	if strings.HasSuffix(s, " do not") {
		s = strings.TrimSuffix(s, " do not")
	}
	tokens := strings.Fields(s)
	out := tokens[:0]
	for _, token := range tokens {
		if polarityTokens[token] {
			continue
		}
		out = append(out, token)
	}
	return strings.Join(out, " ")
}

// confidence is the plan's formula. A missing LastSeen is treated as fresh.
func confidence(hits, agents int, explicitness float64, lastSeen, now time.Time) float64 {
	days := 0.0
	if !lastSeen.IsZero() {
		days = now.Sub(lastSeen).Hours() / 24
		if days < 0 {
			days = 0
		}
	}
	explicitness = math.Max(0, math.Min(1, explicitness))
	return 0.40*math.Min(1, float64(hits)/3) +
		0.30*math.Exp(-days/30) +
		0.20*explicitness +
		0.10*math.Min(1, float64(agents)/2)
}

// assignStatuses sets retired, conflict, active or candidate on every rule.
// A conflict wins over the other states because neither side may be injected.
func assignStatuses(rules []Rule, now time.Time) {
	polarities := make(map[string]map[string]bool, len(rules))
	for _, r := range rules {
		if r.Subject == "" {
			continue
		}
		if polarities[r.Subject] == nil {
			polarities[r.Subject] = map[string]bool{}
		}
		polarities[r.Subject][r.Polarity] = true
	}
	for i := range rules {
		r := &rules[i]
		switch {
		case r.Subject != "" && len(polarities[r.Subject]) > 1:
			r.Status = statusConflict
		case !r.LastSeen.IsZero() && now.Sub(r.LastSeen) > retireAfter:
			r.Status = statusRetired
		case r.Confidence >= activeThreshold:
			r.Status = statusActive
		default:
			r.Status = statusCandidate
		}
	}
}

// ensureRuleFields fills the derived fields on a rule built by hand or read
// from an older file.
func ensureRuleFields(r *Rule) {
	switch strings.ToLower(strings.TrimSpace(r.Polarity)) {
	case polarityNever:
		r.Polarity = polarityNever
	case polarityAlways:
		r.Polarity = polarityAlways
	default:
		r.Polarity = polarityOf(normalize(r.Text))
	}
	if r.Subject == "" {
		r.Subject = subjectOf(normalize(r.Text))
	}
	if r.Subject != "" {
		r.ID = ruleID(r.Subject, r.Polarity)
	}
	if r.Scope == "" {
		r.Scope = scopeProject
	}
}

func appendUnique(list []string, value string) []string {
	if value == "" {
		return list
	}
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func union(a, b []string) []string {
	out := make([]string, 0, len(a)+len(b))
	seen := make(map[string]bool, len(a)+len(b))
	for _, list := range [][]string{a, b} {
		for _, value := range list {
			if value == "" || seen[value] {
				continue
			}
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func cloneRules(rules []Rule) []Rule {
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = r
		out[i].Sources = append([]string(nil), r.Sources...)
		out[i].Agents = append([]string(nil), r.Agents...)
	}
	return out
}

// rulesFile is the on-disk envelope. The version lets a newer BrainHydra
// refuse a file it does not understand instead of overwriting it.
type rulesFile struct {
	Version int    `json:"version"`
	Rules   []Rule `json:"rules"`
}

// Load reads rules.json. A missing file is an empty rule set, not an error.
func Load(path string) ([]Rule, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("rules: read %s: %w", path, err)
	}
	var file rulesFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("rules: decode %s: %w", path, err)
	}
	if file.Version > rulesVersion {
		return nil, fmt.Errorf("rules: %s has version %d, newer than %d", path, file.Version, rulesVersion)
	}
	return file.Rules, nil
}

// Save writes rules.json atomically: a temporary file in the same directory is
// renamed over the target, so a crash never leaves a half-written rule set.
func Save(path string, rules []Rule) error {
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = r
		if out[i].Sources == nil {
			out[i].Sources = []string{}
		}
		if out[i].Agents == nil {
			out[i].Agents = []string{}
		}
	}
	raw, err := json.MarshalIndent(rulesFile{Version: rulesVersion, Rules: out}, "", "  ")
	if err != nil {
		return fmt.Errorf("rules: encode: %w", err)
	}
	raw = append(raw, '\n')
	if err := fsutil.Write(path, raw); err != nil {
		return fmt.Errorf("rules: write %s: %w", path, err)
	}
	return nil
}
