package agent

import (
	"context"
	"slices"
)

// StageChange is one value StageChanges tries on a control.
type StageChange struct {
	// Ref names the component as a step does: a ref, a label or a path.
	Ref string `json:"ref"`
	// Key is the state key to set; defaults to the component's main key:
	// "value", or "checked" for a checkbox or switch, "pressed" for a
	// toggle.
	Key   string `json:"key,omitempty"`
	Value any    `json:"value"`
}

// StagedValue is a change StageChanges made: the value it set and the one
// it replaced, nil and Redacted for a secret component.
type StagedValue struct {
	Ref      string `json:"ref"`
	Key      string `json:"key"`
	Before   any    `json:"before,omitempty"`
	Value    any    `json:"value,omitempty"`
	Redacted bool   `json:"redacted,omitempty"`
}

// Staged is the result of StageChanges.
type Staged struct {
	// Applied lists the changes made, in order.
	Applied []StagedValue
	b       *Bridge
	done    bool
}

// StageChanges tries each change on the real control, as a preview a
// person can keep or drop: it runs the component's set<Key> action as an
// Act step, so Options.Allow, change callbacks and controlled owners apply.
// A component that is missing, does not expose the key or has no set<Key>
// action, and a step that fails, are skipped and the rest still tried.
// Call Revert on the result to put the controls back.
func StageChanges(ctx context.Context, b *Bridge, changes []StageChange) *Staged {
	s := &Staged{b: b}
	for _, ch := range changes {
		rec, actErr := b.resolve(ch.Ref, true)
		if actErr != nil {
			continue
		}
		key := ch.Key
		if key == "" {
			key = "value"
			if k := primaryKey(rawState(rec)); k != "" {
				key = k
			}
		}
		before, ok := rawState(rec)[key]
		fn, name := setterOf(rec, key)
		if !ok || fn == nil {
			continue
		}
		if res := b.Act(ctx, []Step{{Ref: rec.entry.ID, Action: name, Args: []any{ch.Value}}}); !res.OK {
			continue
		}
		applied := StagedValue{Ref: rec.entry.ID, Key: key, Before: before, Value: ch.Value}
		if isSecret(rec) {
			applied.Before, applied.Value, applied.Redacted = nil, nil, true
		}
		s.Applied = append(s.Applied, applied)
	}
	return s
}

// Revert puts back what StageChanges replaced, newest first and through
// the same Act steps, even when a person edited a control since. It runs
// once; later calls do nothing. It returns the changes it could not put
// back, a secret component's among them, which keep the staged value.
func (s *Staged) Revert(ctx context.Context) []StagedValue {
	if s == nil || s.done {
		return nil
	}
	s.done = true
	var failed []StagedValue
	for _, v := range slices.Backward(s.Applied) {
		if v.Redacted {
			failed = append(failed, v)
			continue
		}
		rec := s.b.recordByID(v.Ref)
		if rec == nil {
			failed = append(failed, v)
			continue
		}
		_, name := setterOf(rec, v.Key)
		if res := s.b.Act(ctx, []Step{{Ref: v.Ref, Action: name, Args: []any{v.Before}}}); !res.OK {
			failed = append(failed, v)
		}
	}
	return failed
}
