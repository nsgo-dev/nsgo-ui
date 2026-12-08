package behavior

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const defaultMoveItemsStep core.Points = 1

// MoveChange is a committed move of MoveItems: Keys moved by Delta,
// leaving the items at Positions, for Reason (ReasonDrag, ReasonMoveKey or
// ReasonImperative).
type MoveChange[K comparable] struct {
	Positions map[K]core.Point
	Keys      []K
	Delta     core.Point
	Reason    Reason
}

// MoveStep describes a move of MoveItems for the text screen readers hear.
type MoveStep[K comparable] struct {
	// Keys are the moved items and Label their name: the item's, or "3
	// items".
	Keys  []K
	Label string
	// At is where the first item is now.
	At core.Point
	// Canceled is a pointer move put back by Escape or the platform.
	Canceled bool
}

// MoveMessage is the English text MoveItems announces for m unless
// MoveItemsOptions.Message is set.
func MoveMessage[K comparable](m MoveStep[K]) string {
	at := formatPoints(m.At.X) + ", " + formatPoints(m.At.Y)
	if m.Canceled {
		return fmt.Sprintf("Moved %s back to %s.", m.Label, at)
	}
	return fmt.Sprintf("Moved %s to %s.", m.Label, at)
}

// MoveItemsOptions configures MoveItems.
type MoveItemsOptions[K comparable] struct {
	// Value makes the positions controlled: each item's position (its
	// top-left corner, in the units of its space), which OnChange must
	// store. After a drop the dropped positions show until Value takes
	// them (SettleDraft), at most Settle.
	Value func() map[K]core.Point
	// Default is the initial positions when Value is nil.
	Default map[K]core.Point
	// OnChange runs for each committed move.
	OnChange func(MoveChange[K])
	// Settle is how long dropped positions wait for a controlled Value to
	// take them; one second when zero.
	Settle time.Duration
	// Group returns the keys that move with key, as the selected items do;
	// key alone when nil or when key is not among them. Disabled items stay.
	Group func(key K) []K
	// Step is the grid a dropped item lands on and how far Alt with an
	// arrow key moves it; 1 when zero.
	Step core.Points
	// LargeStep is how far Alt and Shift with an arrow key move it; ten
	// Steps when zero.
	LargeStep core.Points
	// Scale is how many points on screen a unit takes, as a canvas's zoom:
	// a pointer's movement is divided by it. 1 when nil or not positive.
	Scale func() float64
	// Bounds returns the box an item's position must stay in (the
	// position, not the item's far corner); anywhere when it reports false.
	// A pointer may take items past it while dragging; the drop lands
	// inside.
	Bounds func(key K) (core.Bounds, bool)
	// Disabled keeps an item from moving, alone or in a group.
	Disabled func(key K) bool
	// Label names an item for announcements; fmt.Sprint when nil.
	Label func(K) string
	// Message is the text screen readers hear after a move; MoveMessage
	// when nil, nothing when it returns "".
	Message func(MoveStep[K]) string
	// Threshold is how far a pointer moves before a drag starts; 3 points
	// when zero.
	Threshold core.Points
	// OnDragStart runs as a pointer picks items up, OnCancel as a drag
	// ends without a drop, for ReasonEscapeKey, ReasonDrag (the platform
	// took the pointer) or ReasonImperative (Cancel).
	OnDragStart func(keys []K)
	OnCancel    func(keys []K, reason Reason)
}

type moveSession[K comparable] struct {
	key    K
	keys   []K
	origin map[K]core.Point
}

// MoveItems holds the positions of keyed items on a surface, such as the
// notes of a board or the nodes of a canvas, and moves them by pointer and
// keyboard: a pointer drags an item (with its Group) past Threshold, the
// item following it divided by Scale, and drops it on the Step grid within
// Bounds; Escape puts it back. On a focused item Alt with an arrow key
// moves it a Step, with Shift a LargeStep; the plain arrows stay with the
// focus. Each move is announced. Render each item at Position, and bind
// it with Bind. Bound views carry the "dragging" data state while dragged.
type MoveItems[K comparable] struct {
	cx      *core.Scope
	opts    MoveItemsOptions[K]
	own     *core.Signal[map[K]core.Point]
	settle  *SettleDraft[map[K]core.Point]
	session *core.Signal[*moveSession[K]]
	offset  *core.Signal[core.Point]
	drag    *Drag
}

// NewMoveItems creates MoveItems owned by cx.
func NewMoveItems[K comparable](cx *core.Scope, opts MoveItemsOptions[K]) *MoveItems[K] {
	if opts.Step <= 0 {
		opts.Step = defaultMoveItemsStep
	}
	if opts.LargeStep <= 0 {
		opts.LargeStep = opts.Step * 10
	}
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = MoveMessage[K]
	}
	m := &MoveItems[K]{
		cx:      cx,
		opts:    opts,
		session: core.NewSignal[*moveSession[K]](cx, nil),
		offset:  core.NewSignal(cx, core.Point{}),
	}
	value := opts.Value
	if value == nil {
		m.own = core.NewSignalFunc(cx, maps.Clone(opts.Default), maps.Equal[map[K]core.Point, map[K]core.Point])
		value = m.own.Get
	}
	m.settle = NewSettleDraft(cx, SettleDraftOptions[map[K]core.Point]{Value: value, Equal: maps.Equal[map[K]core.Point, map[K]core.Point], Timeout: opts.Settle})
	m.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart: func(tag any) bool {
			k, ok := tag.(K)
			return ok && m.session.GetUntracked() == nil && !m.disabled(k)
		},
		OnStart: func(ev DragEvent) {
			k := ev.Tag.(K)
			positions := core.Untracked(cx, m.settle.Get)
			m.settle.Clear()
			s := &moveSession[K]{key: k, keys: m.groupOf(k), origin: positions}
			m.session.Set(s)
			m.offset.Set(m.scaled(ev.Offset))
			if opts.OnDragStart != nil {
				opts.OnDragStart(slices.Clone(s.keys))
			}
		},
		OnMove: func(ev DragEvent) { m.offset.Set(m.scaled(ev.Offset)) },
		OnEnd: func(ev DragEvent) {
			s := m.session.GetUntracked()
			if s == nil {
				return
			}
			off := m.scaled(ev.Offset)
			at := s.origin[s.key]
			target := core.Point{X: snapTo(at.X+off.X, opts.Step), Y: snapTo(at.Y+off.Y, opts.Step)}
			d := m.limit(s.origin, s.keys, core.Point{X: target.X - at.X, Y: target.Y - at.Y})
			m.end()
			m.apply(s.origin, s.keys, d, ReasonDrag, true)
		},
		OnCancel: func(ev DragEvent) {
			s := m.session.GetUntracked()
			if s == nil {
				return
			}
			m.end()
			m.announce(s.keys, s.origin, true)
			if opts.OnCancel != nil {
				opts.OnCancel(slices.Clone(s.keys), ev.Reason)
			}
		},
	})
	return m
}

// Positions returns every item's position, as a drag shows it. Tracked.
func (m *MoveItems[K]) Positions() map[K]core.Point {
	out := maps.Clone(m.settle.Get())
	if out == nil {
		out = map[K]core.Point{}
	}
	if s := m.session.Get(); s != nil {
		off := m.offset.Get()
		for _, k := range s.keys {
			p := s.origin[k]
			out[k] = core.Point{X: p.X + off.X, Y: p.Y + off.Y}
		}
	}
	return out
}

// Position returns key's position, as a drag shows it. Tracked.
func (m *MoveItems[K]) Position(key K) core.Point {
	if s := m.session.Get(); s != nil && slices.Contains(s.keys, key) {
		off := m.offset.Get()
		p := s.origin[key]
		return core.Point{X: p.X + off.X, Y: p.Y + off.Y}
	}
	return m.settle.Get()[key]
}

// Dragging returns the keys a pointer is moving and whether it is. Tracked.
func (m *MoveItems[K]) Dragging() ([]K, bool) {
	if s := m.session.Get(); s != nil {
		return slices.Clone(s.keys), true
	}
	return nil, false
}

// IsDragging reports whether a pointer is moving key. Tracked.
func (m *MoveItems[K]) IsDragging(key K) bool {
	s := m.session.Get()
	return s != nil && slices.Contains(s.keys, key)
}

// Drag returns the Drag following the pointer, for a DragPreview.
func (m *MoveItems[K]) Drag() *Drag { return m.drag }

// Keys returns a node that binds Escape to put a pointer move back
// wherever the focus is. Render it once near the items.
func (m *MoveItems[K]) Keys() core.Node { return m.drag.Keys() }

// Cancel puts the items of a pointer move back, for reason
// (ReasonImperative when zero). It reports whether one was moving.
func (m *MoveItems[K]) Cancel(reason Reason) bool { return m.drag.Cancel(reason) }

// MoveTo moves key to p within its Bounds, for ReasonImperative; it does
// not snap to the grid nor check Disabled. It reports whether it moved.
func (m *MoveItems[K]) MoveTo(key K, p core.Point) bool {
	positions := core.Untracked(m.cx, m.settle.Get)
	at := positions[key]
	return m.MoveBy([]K{key}, core.Point{X: p.X - at.X, Y: p.Y - at.Y})
}

// MoveBy moves keys by d, as far as their Bounds let them, for
// ReasonImperative; it does not snap to the grid nor check Disabled. It
// reports whether they moved.
func (m *MoveItems[K]) MoveBy(keys []K, d core.Point) bool {
	if m.session.GetUntracked() != nil || len(keys) == 0 {
		return false
	}
	positions := core.Untracked(m.cx, m.settle.Get)
	return m.apply(positions, keys, m.limit(positions, keys, d), ReasonImperative, false)
}

// Bind makes v the item key: a pointer dragging it moves it (and its
// Group), and Alt with the arrow keys while it has the focus. v becomes a
// focus stop unless it sets Focusable. Other handlers of v still run.
func (m *MoveItems[K]) Bind(v core.View, key K) core.View {
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	v = m.drag.Bind(v, key)
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if m.key(key, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	return sortStates(v, func() bool { return m.IsDragging(key) })
}

func (m *MoveItems[K]) disabled(key K) bool {
	return m.opts.Disabled != nil && m.opts.Disabled(key)
}

func (m *MoveItems[K]) scaled(p core.Point) core.Point {
	return scalePoint(p, scaleOf(m.cx, m.opts.Scale))
}

// groupOf returns the enabled keys moving with key, key first.
func (m *MoveItems[K]) groupOf(key K) []K {
	out := []K{key}
	if m.opts.Group == nil {
		return out
	}
	group := m.opts.Group(key)
	if !slices.Contains(group, key) {
		return out
	}
	for _, k := range group {
		if k != key && !m.disabled(k) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// limit returns d cut short so every key stays in its Bounds.
func (m *MoveItems[K]) limit(positions map[K]core.Point, keys []K, d core.Point) core.Point {
	if m.opts.Bounds == nil {
		return d
	}
	for _, k := range keys {
		b, ok := m.opts.Bounds(k)
		if !ok {
			continue
		}
		p := positions[k]
		d.X = clampPoints(d.X, b.Origin.X-p.X, b.Origin.X+b.Size.Width-p.X)
		d.Y = clampPoints(d.Y, b.Origin.Y-p.Y, b.Origin.Y+b.Size.Height-p.Y)
	}
	return d
}

// apply moves keys from positions by d and commits it.
func (m *MoveItems[K]) apply(positions map[K]core.Point, keys []K, d core.Point, reason Reason, announce bool) bool {
	if d == (core.Point{}) {
		if announce {
			m.announce(keys, positions, false)
		}
		return false
	}
	after := maps.Clone(positions)
	if after == nil {
		after = map[K]core.Point{}
	}
	for _, k := range keys {
		p := positions[k]
		after[k] = core.Point{X: p.X + d.X, Y: p.Y + d.Y}
	}
	if m.own != nil {
		m.own.Set(after)
	} else {
		m.settle.Set(after)
	}
	if announce {
		m.announce(keys, after, false)
	}
	if m.opts.OnChange != nil {
		m.opts.OnChange(MoveChange[K]{Positions: maps.Clone(after), Keys: slices.Clone(keys), Delta: d, Reason: reason})
	}
	return true
}

func (m *MoveItems[K]) announce(keys []K, positions map[K]core.Point, canceled bool) {
	Announce(m.cx, m.opts.Message(MoveStep[K]{
		Keys:     slices.Clone(keys),
		Label:    groupLabel(keys, m.opts.Label),
		At:       positions[keys[0]],
		Canceled: canceled,
	}), Assertive)
}

func (m *MoveItems[K]) end() {
	m.session.Set(nil)
	m.offset.Set(core.Point{})
}

// key moves key's group for Alt with an arrow key.
func (m *MoveItems[K]) key(key K, ev core.KeyEvent) bool {
	mods := ev.Modifiers
	if !mods.Alt || mods.Control || mods.Platform || m.session.GetUntracked() != nil || m.disabled(key) {
		return false
	}
	step := m.opts.Step
	if mods.Shift {
		step = m.opts.LargeStep
	}
	var d core.Point
	switch ev.Key {
	case "left":
		d.X = -step
	case "right":
		d.X = step
	case "up":
		d.Y = -step
	case "down":
		d.Y = step
	default:
		return false
	}
	positions := core.Untracked(m.cx, m.settle.Get)
	keys := m.groupOf(key)
	m.apply(positions, keys, m.limit(positions, keys, d), ReasonMoveKey, true)
	return true
}
