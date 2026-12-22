package rules

import (
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// constraintPattern is the plan's constraint sentence detector.
var constraintPattern = regexp.MustCompile(`(?i)\b(always|never|don't|do not|must|should|make sure|from now on|use .* instead of|prefer)\b`)

// verbWords is a small lexicon used to require a verb in a constraint
// sentence. Suffix checks in hasVerb catch the regular forms the lexicon
// misses; the list only needs the verbs agents actually use in instructions.
var verbWords = map[string]bool{
	"add": true, "allow": true, "are": true, "avoid": true, "be": true, "build": true,
	"call": true, "can": true, "change": true, "check": true, "close": true, "commit": true,
	"compile": true, "configure": true, "consider": true, "could": true, "create": true,
	"decode": true, "delete": true, "deploy": true, "disable": true, "do": true, "enable": true,
	"encode": true, "ensure": true, "exclude": true, "execute": true, "fail": true, "fetch": true,
	"filter": true, "find": true, "fix": true, "follow": true, "format": true, "generate": true,
	"get": true, "give": true, "go": true, "grep": true, "had": true, "handle": true,
	"has": true, "have": true, "include": true, "init": true, "initialize": true, "install": true,
	"is": true, "join": true, "keep": true, "let": true, "lint": true, "load": true,
	"log": true, "make": true, "map": true, "marshal": true, "may": true, "merge": true,
	"might": true, "move": true, "must": true, "name": true, "need": true, "open": true,
	"parse": true, "pass": true, "prefer": true, "print": true, "publish": true, "pull": true,
	"push": true, "put": true, "read": true, "rebase": true, "release": true, "remove": true,
	"render": true, "replace": true, "require": true, "return": true, "run": true, "save": true,
	"send": true, "serialize": true, "set": true, "shall": true, "should": true, "show": true,
	"sort": true, "split": true, "start": true, "stash": true, "stop": true, "store": true,
	"support": true, "tag": true, "take": true, "tell": true, "test": true, "treat": true,
	"trim": true, "unmarshal": true, "update": true, "use": true, "validate": true, "verify": true,
	"want": true, "was": true, "were": true, "will": true, "wrap": true, "write": true,
	"would": true,
}

// evidence is one sentence that supports a rule.
type evidence struct {
	text         string
	normalized   string
	subject      string
	polarity     string
	explicitness float64
	at           time.Time
	source       string
	agent        string
	input        int
}

// Extract turns session text into rules. It is deterministic: the same inputs
// and the same clock produce the same rules.
func Extract(inputs []Input) []Rule {
	now := time.Now().UTC()
	var found []evidence
	for i, input := range inputs {
		at := input.At
		if at.IsZero() {
			at = now
		}
		at = at.UTC()
		agent := strings.ToLower(strings.TrimSpace(input.Agent))
		source := sourceOf(agent, input.SessionID)
		if text, ok := explicitText(input.Text); ok && text != "" {
			normalized := normalize(text)
			if normalized != "" {
				polarity := polarityOf(normalized)
				if isCorrection(text) {
					polarity = polarityNever
				}
				found = append(found, evidence{
					text:         text,
					normalized:   normalized,
					subject:      subjectOf(normalized),
					polarity:     polarity,
					explicitness: 1.0,
					at:           at,
					source:       source,
					agent:        agent,
					input:        i,
				})
			}
			continue
		}
		for _, sentence := range splitSentences(input.Text) {
			normalized := normalize(sentence)
			if normalized == "" {
				continue
			}
			explicitness := 0.2
			polarity := polarityOf(normalized)
			switch {
			case isConstraint(sentence):
				explicitness = 0.7
			case isCorrection(sentence):
				explicitness = 0.4
				polarity = polarityNever
			}
			found = append(found, evidence{
				text:         sentence,
				normalized:   normalized,
				subject:      subjectOf(normalized),
				polarity:     polarity,
				explicitness: explicitness,
				at:           at,
				source:       source,
				agent:        agent,
				input:        i,
			})
		}
	}

	// Repetition needs the same normalized sentence in two or more inputs.
	inputsByText := make(map[string]map[int]bool, len(found))
	for _, e := range found {
		if inputsByText[e.normalized] == nil {
			inputsByText[e.normalized] = map[int]bool{}
		}
		inputsByText[e.normalized][e.input] = true
	}

	type aggregate struct {
		rule         Rule
		explicitness float64
		text         string
	}
	bySubject := make(map[string]*aggregate, len(found))
	var order []string
	for _, e := range found {
		if e.explicitness <= 0.2 && len(inputsByText[e.normalized]) < 2 {
			continue
		}
		if e.subject == "" {
			continue
		}
		key := e.subject + "\x00" + e.polarity
		agg := bySubject[key]
		if agg == nil {
			agg = &aggregate{rule: Rule{
				ID:       ruleID(e.subject, e.polarity),
				Text:     e.text,
				Scope:    scopeProject,
				Polarity: e.polarity,
				Subject:  e.subject,
				Sources:  []string{},
				Agents:   []string{},
				Created:  e.at,
				LastSeen: e.at,
			}}
			bySubject[key] = agg
			order = append(order, key)
		}
		r := &agg.rule
		r.Hits++
		if r.Created.IsZero() || e.at.Before(r.Created) {
			r.Created = e.at
		}
		if r.LastSeen.IsZero() || e.at.After(r.LastSeen) {
			r.LastSeen = e.at
		}
		r.Sources = appendUnique(r.Sources, e.source)
		r.Agents = appendUnique(r.Agents, e.agent)
		if e.explicitness > agg.explicitness {
			agg.explicitness = e.explicitness
			agg.text = e.text
		}
	}

	rules := make([]Rule, 0, len(order))
	for _, key := range order {
		agg := bySubject[key]
		if agg.text != "" {
			agg.rule.Text = agg.text
		}
		agg.rule.Confidence = confidence(agg.rule.Hits, len(agg.rule.Agents), agg.explicitness, agg.rule.LastSeen, now)
		rules = append(rules, agg.rule)
	}
	assignStatuses(rules, now)
	sort.SliceStable(rules, func(i, j int) bool {
		if rules[i].Subject != rules[j].Subject {
			return rules[i].Subject < rules[j].Subject
		}
		return rules[i].Polarity < rules[j].Polarity
	})
	return rules
}

func sourceOf(agent, session string) string {
	session = strings.TrimSpace(session)
	switch {
	case agent != "" && session != "":
		return agent + ":" + session
	case agent != "":
		return agent
	default:
		return session
	}
}

// explicitText recognizes a "remember:" or "rule:" prefix and returns the
// instruction after it.
func explicitText(text string) (string, bool) {
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	for _, prefix := range []string{"remember:", "rule:"} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(trimmed[len(prefix):]), true
		}
	}
	return "", false
}

// splitSentences keeps the terminal punctuation so the rule text reads
// naturally, and splits on newlines as well.
func splitSentences(text string) []string {
	var out []string
	var b strings.Builder
	flush := func() {
		if s := strings.TrimSpace(b.String()); s != "" {
			out = append(out, s)
		}
		b.Reset()
	}
	for _, r := range text {
		switch r {
		case '\n', '\r':
			flush()
		case '.', '!', '?':
			b.WriteRune(r)
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

func isConstraint(sentence string) bool {
	if utf8.RuneCountInString(sentence) >= 200 {
		return false
	}
	if !constraintPattern.MatchString(sentence) {
		return false
	}
	return hasVerb(sentence)
}

func isCorrection(sentence string) bool {
	if utf8.RuneCountInString(sentence) >= 200 {
		return false
	}
	return startsWithAnyWord(sentence, "no", "not", "wrong", "don't", "dont", "instead")
}

func startsWithAnyWord(text string, words ...string) bool {
	s := strings.ToLower(strings.TrimSpace(text))
	for _, word := range words {
		if !strings.HasPrefix(s, word) {
			continue
		}
		rest := s[len(word):]
		if rest == "" {
			return true
		}
		r, _ := utf8.DecodeRuneInString(rest)
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// hasVerb is a deterministic approximation: a known verb, a participle, or a
// verb ending. It keeps noun-only "always tabs" sentences out of the rules.
func hasVerb(sentence string) bool {
	for _, word := range strings.Fields(normalize(sentence)) {
		if verbWords[word] {
			return true
		}
		if len(word) > 4 && (strings.HasSuffix(word, "ing") || strings.HasSuffix(word, "ed")) {
			return true
		}
		if len(word) > 5 && (strings.HasSuffix(word, "ize") || strings.HasSuffix(word, "ise")) {
			return true
		}
	}
	return false
}
