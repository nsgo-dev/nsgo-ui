package behavior

import (
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// RovingStep is a navigation target within a RovingFocus group.
type RovingStep uint8

const (
	StepPrevious RovingStep = iota
	StepNext
	StepFirst
	StepLast
)

// RovingOptions configures a RovingFocus group.
type RovingOptions struct {
	// Axis restricts which arrow keys move focus. Zero value (AxisBoth) handles all four.
	Axis Axis
	// HomeKeys enables Home and End to jump to the first and last enabled item.
	HomeKeys bool
	// NoWrap stops at the first and last items instead of wrapping around.
	NoWrap bool
	// RememberLast prefers the most recently focused item over the current item when Tab enters, as a toolbar does.
	RememberLast bool
	// Manual moves focus without calling an item's Activate callback on arrow keys.
	Manual bool
}

// RovingItem configures one item participating in a RovingFocus group.
type RovingItem struct {
	// Current reports whether this item is the selected or active item where Tab enters by default.
	Current func() bool
	// Disabled reports whether this item is skipped by keyboard navigation and cannot be a Tab stop.
	Disabled func() bool
	// Activate runs when arrow keys land on this item unless RovingOptions.Manual is set.
	Activate func()
}

type rovingEntry struct {
	ref      *core.Ref
	current  func() bool
	disabled func() bool
	activate func()
	stop     *core.Signal[bool]
}

// RovingFocus maintains a single keyboard Tab stop across a dynamic group of
// views ordered in tree order (Ref.Before), moving focus with arrow keys.
type RovingFocus struct {
	cx      *core.Scope
	opts    RovingOptions
	items   []*rovingEntry
	changed *core.Signal[int]
	focus   *core.Signal[*rovingEntry]
	last    *core.Signal[*rovingEntry]
}

// NewRovingFocus creates a roving focus group owned by cx.
func NewRovingFocus(cx *core.Scope, opts RovingOptions) *RovingFocus {
	g := &RovingFocus{
		cx:      cx,
		opts:    opts,
		changed: core.NewSignal(cx, 0),
		focus:   core.NewSignal[*rovingEntry](cx, nil),
		last:    core.NewSignal[*rovingEntry](cx, nil),
	}
	var shown *rovingEntry
	cx.Effect(func() {
		next := g.stop()
		if next == shown {
			return
		}
		if shown != nil {
			shown.stop.Set(false)
		}
		if next != nil {
			next.stop.Set(true)
		}
		shown = next
	})
	return g
}

func (g *RovingFocus) sorted() {
	slices.SortStableFunc(g.items, func(a, b *rovingEntry) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
}

func (g *RovingFocus) stop() *rovingEntry {
	g.changed.Get()
	g.sorted()
	enabled := func(e *rovingEntry) bool { return !e.disabled() }
	if e := g.focus.Get(); e != nil && slices.Contains(g.items, e) && enabled(e) {
		return e
	}
	if g.opts.RememberLast {
		if e := g.last.Get(); e != nil && slices.Contains(g.items, e) && enabled(e) {
			return e
		}
	}
	var first *rovingEntry
	for _, e := range g.items {
		if !enabled(e) {
			continue
		}
		if e.current() && !g.opts.RememberLast {
			return e
		}
		if first == nil {
			first = e
		}
	}
	return first
}

// Current returns the Ref of the first item whose Current callback is true.
// Tracked: callers inside a reactive computation rerun when items or current state change.
func (g *RovingFocus) Current() *core.Ref {
	g.changed.Get()
	g.sorted()
	for _, e := range g.items {
		if e.current() {
			return e.ref
		}
	}
	return nil
}

// Focused returns the Ref of the currently focused item in the group, or nil.
func (g *RovingFocus) Focused() *core.Ref {
	if e := g.focus.Get(); e != nil {
		return e.ref
	}
	return nil
}

// Bind enrolls v into the roving focus group for cx's lifetime, setting its
// Focusable getter and wrapping its OnFocus and OnBlur callbacks.
func (g *RovingFocus) Bind(cx *core.Scope, v core.View, item RovingItem) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	current := item.Current
	if current == nil {
		current = func() bool { return false }
	}
	disabled := item.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	if disabled == nil {
		disabled = func() bool { return false }
	}
	entry := &rovingEntry{
		ref:      v.Ref,
		current:  current,
		disabled: disabled,
		activate: item.Activate,
		stop:     core.NewSignal(cx, false),
	}
	g.items = append(g.items, entry)
	cx.Untrack(func() { g.changed.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		g.items = slices.DeleteFunc(g.items, func(e *rovingEntry) bool { return e == entry })
		cx.Untrack(func() {
			if g.focus.GetUntracked() == entry {
				g.focus.Set(nil)
			}
			if g.last.GetUntracked() == entry {
				g.last.Set(nil)
			}
			g.changed.Update(func(n int) int { return n + 1 })
		})
	})

	v.Focusable = entry.stop.Get
	onFocus, onBlur := v.OnFocus, v.OnBlur
	v.OnFocus = func() {
		g.focus.Set(entry)
		g.last.Set(entry)
		if onFocus != nil {
			onFocus()
		}
	}
	v.OnBlur = func() {
		if g.focus.GetUntracked() == entry {
			g.focus.Set(nil)
		}
		if onBlur != nil {
			onBlur()
		}
	}
	return v
}

// Move moves keyboard focus within the group by step, skipping disabled items.
func (g *RovingFocus) Move(step RovingStep) bool {
	g.sorted()
	enabled := slices.DeleteFunc(slices.Clone(g.items), func(e *rovingEntry) bool {
		return core.Untracked(g.cx, e.disabled)
	})
	if len(enabled) == 0 {
		return false
	}
	from := slices.Index(enabled, g.focus.GetUntracked())
	to := 0
	switch step {
	case StepFirst:
		to = 0
	case StepLast:
		to = len(enabled) - 1
	case StepNext:
		if from < 0 {
			to = 0
		} else if from+1 < len(enabled) {
			to = from + 1
		} else if g.opts.NoWrap {
			return false
		} else {
			to = 0
		}
	case StepPrevious:
		if from < 0 {
			to = len(enabled) - 1
		} else if from-1 >= 0 {
			to = from - 1
		} else if g.opts.NoWrap {
			return false
		} else {
			to = len(enabled) - 1
		}
	}
	if to == from {
		return false
	}
	target := enabled[to]
	g.focus.Set(target)
	g.last.Set(target)
	target.ref.Focus()
	if !g.opts.Manual && target.activate != nil {
		target.activate()
	}
	return true
}

// Focus moves keyboard focus to the enabled item bound with ref, making it
// the group's Tab stop, as a typeahead match or a menu opening on its last
// item does. It reports false when ref is not an enabled item of the group.
func (g *RovingFocus) Focus(ref *core.Ref) bool {
	for _, e := range g.items {
		if e.ref == ref && !core.Untracked(g.cx, e.disabled) {
			g.focus.Set(e)
			g.last.Set(e)
			e.ref.Focus()
			return true
		}
	}
	return false
}

// Keys returns a node that binds arrow and Home/End keys only while an item in
// the group has keyboard focus, mirroring Left and Right in RTL layouts.
func (g *RovingFocus) Keys() core.Node {
	return core.Show{
		When: func() bool { return g.focus.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			env := cx.Env()
			bind := func(key string, ltr, rtl RovingStep) {
				cx.OnKeyWith(key, opts, func() {
					step := ltr
					if core.Untracked(cx, env.RTL) {
						step = rtl
					}
					g.Move(step)
				})
			}
			if g.opts.Axis == AxisBoth || g.opts.Axis == AxisHorizontal {
				bind("left", StepPrevious, StepNext)
				bind("right", StepNext, StepPrevious)
			}
			if g.opts.Axis == AxisBoth || g.opts.Axis == AxisVertical {
				bind("up", StepPrevious, StepPrevious)
				bind("down", StepNext, StepNext)
			}
			if g.opts.HomeKeys {
				bind("home", StepFirst, StepFirst)
				bind("end", StepLast, StepLast)
			}
			return nil
		},
	}
}
