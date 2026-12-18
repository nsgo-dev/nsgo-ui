package primitive

import (
	"encoding/json"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonStorageSync is a Preference following a choice made in another
// window, or another graph of the app, that shares its storage entry.
var ReasonStorageSync = behavior.NewReason("storageSync")

// PreferenceOptions configures a Preference.
type PreferenceOptions[T comparable] struct {
	// Values are the choices; a value outside them, set or stored, is
	// refused. Every value is allowed when empty.
	Values []T
	// Default is the choice before anything is stored, and after the
	// stored one is removed or does not read as one of Values.
	Default T
	// Key is the entry of the app's storage (Scope.Storage) that keeps
	// the choice, as JSON; "" keeps it in memory for the owner's life.
	// Preferences of one Key, in any window of the app, follow each other.
	Key string
	// OnValueChange runs before the value changes: for the reason Set is
	// given (ReasonImperative by default), ReasonRestore as the stored
	// choice is read at creation, ReasonStorageSync as another window
	// changes it, and ReasonReset. Details.Cancel keeps the current
	// value; a canceled restore or sync leaves the stored entry as it is.
	OnValueChange func(next T, details *Details)
}

// Preference is a choice the user makes once and the app keeps, as a
// theme, a density or whether a sidebar is open: one of Values, Default
// until something is stored, kept in the app's storage under Key and
// restored as the app starts again. Every Preference of the same Key
// follows the others, in other windows too. Changes go through a
// cancelable OnValueChange with their reason and source. Bind a control
// to it with Get and Change (a radio group's Value and OnValueChange).
type Preference[T comparable] struct {
	cx      *core.Scope
	opts    PreferenceOptions[T]
	value   *core.Signal[T]
	saveErr *core.Signal[error]
	store   core.Storage
}

// NewPreference creates a Preference owned by cx, restoring the stored
// choice (ReasonRestore) before it returns.
func NewPreference[T comparable](cx *core.Scope, opts PreferenceOptions[T]) *Preference[T] {
	p := &Preference[T]{
		cx:      cx,
		opts:    opts,
		value:   core.NewSignal(cx, opts.Default),
		saveErr: core.NewSignalFunc[error](cx, nil, func(a, b error) bool { return a == b }),
	}
	if opts.Key == "" {
		return p
	}
	p.store = cx.Storage()
	first := true
	cx.Effect(func() {
		stored := p.stored()
		reason := ReasonStorageSync
		if first {
			first, reason = false, behavior.ReasonRestore
		}
		cx.Untrack(func() {
			if stored != p.value.Get() {
				p.apply(stored, reason, false)
			}
		})
	})
	return p
}

// stored reads the choice the storage keeps, the default when it keeps
// none or one that is not a value. Tracked.
func (p *Preference[T]) stored() T {
	raw, ok := p.store.GetItem(p.opts.Key)
	if !ok {
		return p.opts.Default
	}
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil || !p.allowed(v) {
		return p.opts.Default
	}
	return v
}

func (p *Preference[T]) allowed(v T) bool {
	return len(p.opts.Values) == 0 || slices.Contains(p.opts.Values, v)
}

// Get returns the choice. Tracked.
func (p *Preference[T]) Get() T { return p.value.Get() }

// Peek returns the choice without tracking it.
func (p *Preference[T]) Peek() T { return p.value.GetUntracked() }

// Values returns the choices.
func (p *Preference[T]) Values() []T { return slices.Clone(p.opts.Values) }

// Default returns the choice before anything is stored.
func (p *Preference[T]) Default() T { return p.opts.Default }

// Is reports whether the choice is v. Tracked.
func (p *Preference[T]) Is(v T) bool { return p.Get() == v }

// Stored reports whether the storage keeps a choice, so the default is
// not just assumed. Tracked.
func (p *Preference[T]) Stored() bool {
	if p.opts.Key == "" {
		return false
	}
	_, ok := p.store.GetItem(p.opts.Key)
	return ok
}

// SaveErr returns why the last choice could not be stored, as a full
// storage, nil once one is. The choice still changes and is followed in
// this window; it is lost when the app quits. Tracked.
func (p *Preference[T]) SaveErr() error { return p.saveErr.Get() }

// Set changes the choice to v for reason (ReasonImperative when zero),
// through OnValueChange, and stores it. It reports whether it changed:
// not for a value outside Values, the current one, or a canceled change.
func (p *Preference[T]) Set(v T, reason behavior.Reason) bool {
	if reason == 0 {
		reason = behavior.ReasonImperative
	}
	return p.apply(v, reason, true)
}

// Change sets the choice as a component's change callback does: for
// d's reason, canceling d when the choice does not change to next. Pass
// it as a control's OnValueChange to bind the control to the preference.
func (p *Preference[T]) Change(next T, d *Details) {
	if d == nil {
		p.Set(next, 0)
		return
	}
	if next == p.Peek() {
		return
	}
	if !p.apply(next, d.Reason, true) {
		d.Cancel()
	}
}

// Reset puts the default back, for ReasonReset, and removes the stored
// entry, so the app starts at the default again. It reports whether the
// choice changed.
func (p *Preference[T]) Reset() bool {
	changed := p.apply(p.opts.Default, behavior.ReasonReset, false)
	if p.opts.Key != "" && (changed || p.Peek() == p.opts.Default) {
		p.store.RemoveItem(p.opts.Key)
		p.saveErr.Set(nil)
	}
	return changed
}

// apply changes the choice to v for reason through OnValueChange, saving
// it when save.
func (p *Preference[T]) apply(v T, reason behavior.Reason, save bool) bool {
	if !p.allowed(v) || v == p.Peek() {
		return false
	}
	if p.opts.OnValueChange != nil {
		d := NewDetails(p.cx, reason)
		p.opts.OnValueChange(v, d)
		if d.Canceled() {
			return false
		}
	}
	p.value.Set(v)
	if save && p.opts.Key != "" {
		p.save(v)
	}
	return true
}

func (p *Preference[T]) save(v T) {
	raw, err := json.Marshal(v)
	if err == nil {
		err = p.store.SetItem(p.opts.Key, string(raw))
	}
	p.saveErr.Set(err)
}
