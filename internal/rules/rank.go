package rules

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Merge folds fresh rules into existing ones. Rules with the same subject and
// polarity become one record: hits are summed, sources and agents are unioned,
// the newest LastSeen wins, and the higher confidence is kept. Opposite
// polarities stay separate so Conflicts can report them.
func Merge(existing, fresh []Rule) []Rule {
	now := time.Now().UTC()
	merged := make([]Rule, 0, len(existing)+len(fresh))
	index := make(map[string]int, len(existing)+len(fresh))
	add := func(r Rule) {
		ensureRuleFields(&r)
		if r.Subject == "" {
			return
		}
		key := r.Subject + "\x00" + r.Polarity
		if i, ok := index[key]; ok {
			m := &merged[i]
			m.Hits += r.Hits
			if !r.Created.IsZero() && (m.Created.IsZero() || r.Created.Before(m.Created)) {
				m.Created = r.Created
			}
			if r.LastSeen.After(m.LastSeen) {
				m.LastSeen = r.LastSeen
			}
			if r.Confidence > m.Confidence {
				m.Confidence = r.Confidence
			}
			m.Sources = union(m.Sources, r.Sources)
			m.Agents = union(m.Agents, r.Agents)
			if m.Text == "" {
				m.Text = r.Text
			}
			return
		}
		if r.Sources == nil {
			r.Sources = []string{}
		}
		if r.Agents == nil {
			r.Agents = []string{}
		}
		index[key] = len(merged)
		merged = append(merged, r)
	}
	for _, r := range existing {
		add(r)
	}
	for _, r := range fresh {
		add(r)
	}
	assignStatuses(merged, now)
	return merged
}

// Rank orders rules for injection: active first, then confidence descending,
// then LastSeen descending. It returns a copy and leaves the input alone.
func Rank(rules []Rule) []Rule {
	out := cloneRules(rules)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if active(a) != active(b) {
			return active(a)
		}
		if a.Confidence != b.Confidence {
			return a.Confidence > b.Confidence
		}
		if !a.LastSeen.Equal(b.LastSeen) {
			return a.LastSeen.After(b.LastSeen)
		}
		return a.ID < b.ID
	})
	return out
}

func active(r Rule) bool {
	return r.Status == statusActive || r.Status == ""
}

// Conflicts returns every pair of rules that share a subject with opposite
// polarity. The "always" rule comes first in each pair.
func Conflicts(rules []Rule) [][2]Rule {
	sorted := cloneRules(rules)
	for i := range sorted {
		ensureRuleFields(&sorted[i])
	}
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Subject != sorted[j].Subject {
			return sorted[i].Subject < sorted[j].Subject
		}
		if sorted[i].Polarity != sorted[j].Polarity {
			return sorted[i].Polarity < sorted[j].Polarity
		}
		return sorted[i].ID < sorted[j].ID
	})
	var pairs [][2]Rule
	for i := 0; i < len(sorted); {
		j := i
		for j < len(sorted) && sorted[j].Subject == sorted[i].Subject {
			j++
		}
		if sorted[i].Subject == "" {
			i = j
			continue
		}
		var always, never []Rule
		for _, r := range sorted[i:j] {
			if r.Polarity == polarityNever {
				never = append(never, r)
			} else {
				always = append(always, r)
			}
		}
		for _, a := range always {
			for _, n := range never {
				pairs = append(pairs, [2]Rule{a, n})
			}
		}
		i = j
	}
	return pairs
}

const maxRenderedRules = 8

// Render returns the injection block for active rules, at most eight rules and
// maxBytes bytes. It returns "" when nothing fits or no rule is active.
func Render(rules []Rule, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	var lines []string
	for _, r := range Rank(rules) {
		if !active(r) {
			continue
		}
		text := strings.Join(strings.Fields(r.Text), " ")
		if text == "" {
			continue
		}
		line := "- " + text + " (" + strconv.Itoa(r.Hits) + "x"
		if len(r.Agents) > 0 {
			line += ", " + strings.Join(r.Agents, "+")
		}
		line += ")"
		lines = append(lines, line)
		if len(lines) == maxRenderedRules {
			break
		}
	}
	for n := len(lines); n > 0; n-- {
		header := "Rules (learned, " + strconv.Itoa(n) + "):"
		out := header + "\n" + strings.Join(lines[:n], "\n")
		if len(out) <= maxBytes {
			return out
		}
	}
	return ""
}
