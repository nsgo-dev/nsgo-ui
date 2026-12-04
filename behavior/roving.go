package behavior

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// pendingFocusWait is how long a focus asked for an item or cell not
// rendered yet waits for it.
const pendingFocusWait = time.Second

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
	// Remember keeps the Tab stop on the item focused last once the focus
	// has been in the group, as a toolbar does; Current and Preferred pick
	// the stop only before that. Without it the current item takes the
	// stop back whenever the focus leaves, as tabs do.
	Remember bool
	// RememberLast is the former name of Remember.
	//
	// Deprecated: use Remember.
	RememberLast bool
	// Manual moves focus without calling an item's Activate callback on arrow keys.
	Manual bool
	// EveryStop leaves every item a Tab stop of its own, as an accordion's
	// triggers are, the keys still moving between them: Bind leaves the
	// item's Focusable as it is.
	EveryStop bool
	// Preferred reports whether the item bound with ref takes the Tab stop
	// where an item's Current would: the selected tab, the checked radio.
	// It is read in a reactive computation; call Check after outside state
	// it reads untracked changes.
	Preferred func(ref *core.Ref) bool
	// Claims reports whether the item bound with ref may take the Tab stop
	// when no item is focused, remembered, current or preferred; nil lets
	// every item claim it. The first enabled item claiming it wins, then
	// the first disabled one (with FocusableWhenDisabled), then the first
	// item at all, so the group always has a stop while it has an item.
	Claims func(ref *core.Ref) bool
	// FocusableWhenDisabled keeps disabled items reachable with the arrow
	// keys, Home and End without activating them. Enabled items take the
	// Tab stop first; a group of disabled items still has one. Without it
	// disabled items are skipped and never a stop.
	FocusableWhenDisabled bool
	// Move replaces the built-in arrow keys, Home, End and wrapping: Keys
	// binds all four arrows, Home and End, and Move returns the item to
	// focus, or nil to ignore the key. The item may be one that is not
	// bound yet: the focus follows as it binds, unless the focus moved
	// meanwhile. SpatialMove returns one that moves by on-screen position.
	Move func(key RovingKey) *core.Ref
}

// RovingKey is a key RovingOptions.Move decides on.
type RovingKey struct {
	// Key is "left", "right", "up", "down", "home" or "end", as on screen:
	// Left is the left arrow in right-to-left layouts too.
	Key string
	// From is the focused item.
	From *core.Ref
	// Items are the items the focus may move to, in tree order.
	Items []*core.Ref
	// RTL reports a right-to-left layout.
	RTL bool
}

// RovingItem configures one item participating in a RovingFocus group.
type RovingItem struct {
	// Current reports whether this item is the selected or active item where Tab enters by default.
	Current func() bool
	// Disabled reports whether this item is disabled: skipped by keyboard
	// navigation and never a Tab stop, unless
	// RovingOptions.FocusableWhenDisabled keeps it reachable.
	Disabled func() bool
	// Skip reports whether the item is left out of the group while it stays
	// rendered, as the children of a collapsed branch: never focused by
	// the keys nor a Tab stop.
	Skip func() bool
	// Activate runs when arrow keys land on this item unless RovingOptions.Manual is set.
	Activate func()
}

type rovingEntry struct {
	ref      *core.Ref
	current  func() bool
	disabled func() bool
	skip     func() bool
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
	// pending is an item to focus as it binds, from where the focus was.
	pending     *core.Ref
	pendingFrom *core.Ref
}

// NewRovingFocus creates a roving focus group owned by cx.
func NewRovingFocus(cx *core.Scope, opts RovingOptions) *RovingFocus {
	if opts.RememberLast {
		opts.Remember = true
	}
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

// enabled reports an item that can be the stop first; reachable one the
// keys can focus.
func (g *RovingFocus) enabled(e *rovingEntry) bool { return !e.skip() && !e.disabled() }

func (g *RovingFocus) reachable(e *rovingEntry) bool {
	return !e.skip() && (g.opts.FocusableWhenDisabled || !e.disabled())
}

func (g *RovingFocus) first(ok func(*rovingEntry) bool) *rovingEntry {
	for _, e := range g.items {
		if ok(e) {
			return e
		}
	}
	return nil
}

func (g *RovingFocus) stop() *rovingEntry {
	g.changed.Get()
	g.sorted()
	if e := g.focus.Get(); e != nil && slices.Contains(g.items, e) && g.reachable(e) {
		return e
	}
	last := g.last.Get()
	if last != nil && !slices.Contains(g.items, last) {
		last = nil
	}
	if g.opts.Remember && last != nil && g.enabled(last) {
		return last
	}
	if !g.opts.Remember || last == nil {
		preferred := func(e *rovingEntry) bool {
			return g.enabled(e) && (e.current() || g.opts.Preferred != nil && g.opts.Preferred(e.ref))
		}
		if e := g.first(preferred); e != nil {
			return e
		}
	}
	claims := func(e *rovingEntry) bool { return g.opts.Claims == nil || g.opts.Claims(e.ref) }
	for _, ok := range []func(*rovingEntry) bool{
		func(e *rovingEntry) bool { return g.enabled(e) && claims(e) },
		func(e *rovingEntry) bool { return g.reachable(e) && claims(e) },
		g.enabled,
		g.reachable,
	} {
		if e := g.first(ok); e != nil {
			return e
		}
	}
	return nil
}

// Check finds the Tab stop again, after outside state that Preferred,
// Claims, Current, Disabled or Skip read untracked has changed.
func (g *RovingFocus) Check() {
	g.cx.Untrack(func() { g.changed.Update(func(n int) int { return n + 1 }) })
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

// Stop returns the Ref of the item that is the group's Tab stop, or nil
// while it has none. Tracked.
func (g *RovingFocus) Stop() *core.Ref {
	if e := g.stop(); e != nil {
		return e.ref
	}
	return nil
}

// Items returns the items the keys can focus, in tree order: enabled ones,
// and disabled ones with FocusableWhenDisabled. Tracked.
func (g *RovingFocus) Items() []*core.Ref {
	g.changed.Get()
	g.sorted()
	var out []*core.Ref
	for _, e := range g.items {
		if g.reachable(e) {
			out = append(out, e.ref)
		}
	}
	return out
}

// Bind enrolls v into the roving focus group for cx's lifetime, setting its
// Focusable getter (unless RovingOptions.EveryStop) and wrapping its
// OnFocus and OnBlur callbacks.
func (g *RovingFocus) Bind(cx *core.Scope, v core.View, item RovingItem) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	never := func() bool { return false }
	current := item.Current
	if current == nil {
		current = never
	}
	disabled := item.Disabled
	if disabled == nil {
		disabled = v.Disabled
	}
	if disabled == nil {
		disabled = never
	}
	skip := item.Skip
	if skip == nil {
		skip = never
	}
	entry := &rovingEntry{
		ref:      v.Ref,
		current:  current,
		disabled: disabled,
		skip:     skip,
		activate: item.Activate,
		stop:     core.NewSignal(cx, false),
	}
	g.items = append(g.items, entry)
	cx.Untrack(func() { g.changed.Update(func(n int) int { return n + 1 }) })
	if g.pending == entry.ref {
		from := g.pendingFrom
		g.pending, g.pendingFrom = nil, nil
		cx.Post(func() {
			if slices.Contains(g.items, entry) && focusStayed(g.cx, from) {
				g.focusEntry(entry, true)
			}
		})
	}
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

	if !g.opts.EveryStop {
		v.Focusable = entry.stop.Get
	}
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

// focusStayed reports whether the focus is still where from says it was:
// on from, or nowhere, as after the focused view left the tree.
func focusStayed(cx *core.Scope, from *core.Ref) bool {
	now := core.FocusedRef(cx)
	if now == nil || from != nil && from.HoldsFocus() {
		return true
	}
	// The platform may not have reported yet that a removed view lost it.
	_, placed := now.Bounds()
	return !placed
}

func (g *RovingFocus) reachableItems() []*rovingEntry {
	g.sorted()
	return slices.DeleteFunc(slices.Clone(g.items), func(e *rovingEntry) bool {
		return !core.Untracked(g.cx, func() bool { return g.reachable(e) })
	})
}

// Move moves keyboard focus within the group by step, skipping disabled items.
func (g *RovingFocus) Move(step RovingStep) bool {
	items := g.reachableItems()
	if len(items) == 0 {
		return false
	}
	from := slices.Index(items, g.focus.GetUntracked())
	to := 0
	switch step {
	case StepFirst:
		to = 0
	case StepLast:
		to = len(items) - 1
	case StepNext:
		if from < 0 {
			to = 0
		} else if from+1 < len(items) {
			to = from + 1
		} else if g.opts.NoWrap {
			return false
		} else {
			to = 0
		}
	case StepPrevious:
		if from < 0 {
			to = len(items) - 1
		} else if from-1 >= 0 {
			to = from - 1
		} else if g.opts.NoWrap {
			return false
		} else {
			to = len(items) - 1
		}
	}
	if to == from {
		return false
	}
	g.focusEntry(items[to], true)
	return true
}

// moveKey runs RovingOptions.Move for key.
func (g *RovingFocus) moveKey(key string, rtl bool) bool {
	items := g.reachableItems()
	refs := make([]*core.Ref, len(items))
	for i, e := range items {
		refs[i] = e.ref
	}
	var from *core.Ref
	if e := g.focus.GetUntracked(); e != nil {
		from = e.ref
	}
	to := g.opts.Move(RovingKey{Key: key, From: from, Items: refs, RTL: rtl})
	if to == nil || to == from {
		return false
	}
	for _, e := range items {
		if e.ref == to {
			g.focusEntry(e, true)
			return true
		}
	}
	g.await(to, from)
	return true
}

func (g *RovingFocus) focusEntry(e *rovingEntry, activate bool) {
	g.focus.Set(e)
	g.last.Set(e)
	e.ref.Focus()
	if activate && !g.opts.Manual && e.activate != nil && !core.Untracked(g.cx, e.disabled) {
		e.activate()
	}
}

// Focus moves keyboard focus to the item bound with ref, making it the
// group's Tab stop, as a typeahead match or a menu opening on its last
// item does. It reports false when ref is not an item the keys can focus
// (a disabled one counts with FocusableWhenDisabled). A ref no item is
// bound with yet takes the focus as its item binds, unless the focus has
// moved by then.
func (g *RovingFocus) Focus(ref *core.Ref) bool {
	for _, e := range g.items {
		if e.ref == ref {
			if !core.Untracked(g.cx, func() bool { return g.reachable(e) }) {
				return false
			}
			g.focusEntry(e, false)
			return true
		}
	}
	g.await(ref, core.FocusedRef(g.cx))
	return false
}

// await focuses the item bound with ref as it binds, within
// pendingFocusWait, while the focus stays on from.
func (g *RovingFocus) await(ref, from *core.Ref) {
	g.pending, g.pendingFrom = ref, from
	g.cx.AfterFunc(pendingFocusWait, func() {
		if g.pending == ref {
			g.pending, g.pendingFrom = nil, nil
		}
	})
}

// Remember makes the item bound with ref the remembered Tab stop without
// moving the focus, as after the app selects it. It needs
// RovingOptions.Remember and reports false for a ref that is not an
// enabled item.
func (g *RovingFocus) Remember(ref *core.Ref) bool {
	if !g.opts.Remember {
		return false
	}
	for _, e := range g.items {
		if e.ref == ref && core.Untracked(g.cx, func() bool { return g.enabled(e) }) {
			g.last.Set(e)
			return true
		}
	}
	return false
}

// KeyDown moves as Keys binds the key ev names, for an item's OnKeyDown,
// and reports whether it did: a key with modifiers, or off the group's
// axis, moves nothing. rtl mirrors Left and Right.
func (g *RovingFocus) KeyDown(ev core.KeyEvent, rtl bool) bool {
	if ev.Modifiers != (core.Modifiers{}) {
		return false
	}
	if g.opts.Move != nil {
		switch ev.Key {
		case "left", "right", "up", "down", "home", "end":
			return g.moveKey(ev.Key, rtl)
		}
		return false
	}
	horizontal := g.opts.Axis == AxisBoth || g.opts.Axis == AxisHorizontal
	vertical := g.opts.Axis == AxisBoth || g.opts.Axis == AxisVertical
	step, ok := RovingStep(0), false
	switch ev.Key {
	case "left":
		step, ok = StepPrevious, horizontal
		if rtl {
			step = StepNext
		}
	case "right":
		step, ok = StepNext, horizontal
		if rtl {
			step = StepPrevious
		}
	case "up":
		step, ok = StepPrevious, vertical
	case "down":
		step, ok = StepNext, vertical
	case "home":
		step, ok = StepFirst, g.opts.HomeKeys
	case "end":
		step, ok = StepLast, g.opts.HomeKeys
	}
	if !ok {
		return false
	}
	g.Move(step)
	return true
}

// Keys returns a node that binds arrow and Home/End keys only while an item in
// the group has keyboard focus, mirroring Left and Right in RTL layouts.
func (g *RovingFocus) Keys() core.Node {
	return core.Show{
		When: func() bool { return g.focus.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
			env := cx.Env()
			if g.opts.Move != nil {
				for _, key := range []string{"left", "right", "up", "down", "home", "end"} {
					cx.OnKeyWith(key, opts, func() { g.moveKey(key, core.Untracked(cx, env.RTL)) })
				}
				return nil
			}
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
