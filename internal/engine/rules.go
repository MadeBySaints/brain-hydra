package engine

import (
	"time"

	"brainhydra/internal/rules"
	"brainhydra/internal/store"
	"brainhydra/internal/transcripts"
)

// updateRules learns rules from the sessions a sync just read. Extraction is
// deterministic: a constraint sentence, a correction or the same instruction in
// two sessions becomes a candidate, and Merge keeps the evidence across syncs.
// A failure here never fails the sync: the memory files matter more.
func updateRules(root string, sessions []transcripts.Session, now time.Time) error {
	path := store.Path(root, store.RulesFile)
	existing, err := rules.Load(path)
	if err != nil {
		return err
	}
	var inputs []rules.Input
	for _, session := range sessions {
		for _, asked := range session.Asked {
			inputs = append(inputs, rules.Input{
				SessionID: session.ID,
				Agent:     session.Source,
				Text:      asked,
				At:        session.Ended,
			})
		}
	}
	if len(inputs) == 0 {
		return nil
	}
	fresh := rules.Extract(inputs)
	if len(fresh) == 0 {
		return nil
	}
	return rules.Save(path, rules.Merge(existing, fresh))
}
