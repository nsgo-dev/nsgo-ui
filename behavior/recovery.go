package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// RecoveryOptions configures FocusRecovery.
type RecoveryOptions struct {
	// Fallback returns the Ref to focus when no sibling item remains enabled.
	Fallback func() *core.Ref
}

type recoveryEntry struct {
	ref      *core.Ref
	disabled func() bool
}

// FocusRecovery moves keyboard focus to a surviving enabled sibling (next, then
// previous, then Fallback) when the currently focused tracked item leaves the
// tree or becomes disabled.
type FocusRecovery struct {
	cx       *core.Scope
	fallback func() *core.Ref
	items    []*recoveryEntry
	focused  *recoveryEntry
}

// NewFocusRecovery creates a FocusRecovery controller owned by cx.
func NewFocusRecovery(cx *core.Scope, opts RecoveryOptions) *FocusRecovery {
	return &FocusRecovery{
		cx:       cx,
		fallback: opts.Fallback,
	}
}

func (r *FocusRecovery) sorted() {
	slices.SortStableFunc(r.items, func(a, b *recoveryEntry) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
}

// Bind tracks v for cx's lifetime and recovers focus if it is removed or
// disabled while focused.
func (r *FocusRecovery) Bind(cx *core.Scope, v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	disabled := v.Disabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	entry := &recoveryEntry{ref: v.Ref, disabled: disabled}
	r.items = append(r.items, entry)

	if v.Disabled != nil {
		cx.Effect(func() {
			if v.Disabled() && r.focused == entry {
				target := r.nextTarget(entry)
				r.focused = nil
				r.scheduleFocus(target)
			}
		})
	}

	cx.Cleanup(func() {
		wasFocused := r.focused == entry
		var target *core.Ref
		if wasFocused {
			target = r.nextTarget(entry)
			r.focused = nil
		}
		r.items = slices.DeleteFunc(r.items, func(e *recoveryEntry) bool { return e == entry })
		if wasFocused {
			r.scheduleFocus(target)
		}
	})

	onFocus, onBlur := v.OnFocus, v.OnBlur
	v.OnFocus = func() {
		r.focused = entry
		if onFocus != nil {
			onFocus()
		}
	}
	v.OnBlur = func() {
		if r.focused == entry {
			r.focused = nil
		}
		if onBlur != nil {
			onBlur()
		}
	}
	return v
}

func (r *FocusRecovery) nextTarget(leaving *recoveryEntry) *core.Ref {
	r.sorted()
	idx := slices.Index(r.items, leaving)
	isEnabled := func(e *recoveryEntry) bool {
		return e != leaving && !core.Untracked(r.cx, e.disabled)
	}
	if idx >= 0 {
		for i := idx + 1; i < len(r.items); i++ {
			if isEnabled(r.items[i]) {
				return r.items[i].ref
			}
		}
		for i := idx - 1; i >= 0; i-- {
			if isEnabled(r.items[i]) {
				return r.items[i].ref
			}
		}
	}
	if r.fallback != nil {
		return r.fallback()
	}
	return nil
}

func (r *FocusRecovery) scheduleFocus(target *core.Ref) {
	if target == nil {
		return
	}
	r.cx.Post(func() {
		target.Focus()
	})
}
