package behavior

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// Span is a range on a track, as a booking of a room or a task on a
// timeline: from Start to End, in the units of the track.
type Span[K comparable] struct {
	Key        K
	Track      string
	Start, End float64
}

// SpanAction is what a change of Spans does to a span.
type SpanAction uint8

const (
	SpanCreate SpanAction = iota + 1
	SpanMove
	SpanResize
	SpanRemove
	// SpanUpdate is a span changed through Update.
	SpanUpdate
)

func (a SpanAction) String() string {
	switch a {
	case SpanCreate:
		return "create"
	case SpanMove:
		return "move"
	case SpanResize:
		return "resize"
	case SpanRemove:
		return "remove"
	case SpanUpdate:
		return "update"
	}
	return ""
}

// SpanEdge is an end of a span a handle resizes.
type SpanEdge uint8

const (
	SpanEdgeStart SpanEdge = iota + 1
	SpanEdgeEnd
)

// SpansChange is a committed change of Spans: Span (as it is now, or as it
// was for SpanRemove) went through Action, leaving Spans, for Reason
// (ReasonDrag, ReasonTrackPress, ReasonMoveKey, ReasonResizeKey,
// ReasonKeyboard for Delete, or ReasonImperative).
type SpansChange[K comparable] struct {
	Spans  []Span[K]
	Span   Span[K]
	Action SpanAction
	Reason Reason
}

// SpansStep describes a change of Spans for the text screen readers hear.
type SpansStep[K comparable] struct {
	Action SpanAction
	Span   Span[K]
	// Label names the span: SpansOptions.Label, or its key, range and
	// track.
	Label string
	// Canceled is a pointer drag put back by Escape or the platform.
	Canceled bool
}

// SpansMessage is the English text Spans announces for m unless
// SpansOptions.Message is set.
func SpansMessage[K comparable](m SpansStep[K]) string {
	if m.Canceled {
		return fmt.Sprintf("Put %s back.", m.Label)
	}
	switch m.Action {
	case SpanCreate:
		return fmt.Sprintf("Added %s.", m.Label)
	case SpanMove:
		return fmt.Sprintf("Moved %s.", m.Label)
	case SpanResize:
		return fmt.Sprintf("Resized %s.", m.Label)
	case SpanRemove:
		return fmt.Sprintf("Removed %s.", m.Label)
	case SpanUpdate:
		return fmt.Sprintf("Changed %s.", m.Label)
	}
	return ""
}

// IsSpanFree reports whether proposed overlaps no span of spans on its
// track other than one with its key. Spans that only touch, one ending
// where the other starts, do not overlap.
func IsSpanFree[K comparable](spans []Span[K], proposed Span[K]) bool {
	for _, s := range spans {
		if s.Key != proposed.Key && s.Track == proposed.Track && s.Start < proposed.End && proposed.Start < s.End {
			return false
		}
	}
	return true
}

// SpanLane is where StackSpans puts a span: in Lane, from 0, of the Lanes
// its group of overlapping spans takes, so they share the track's width.
type SpanLane struct {
	Lane, Lanes int
}

// StackSpans lays the spans of one track side by side where they overlap:
// each goes in the first lane free at its start, earlier spans first, and
// spans that overlap one another, directly or through others, share a
// count of lanes.
func StackSpans[K comparable](spans []Span[K]) map[K]SpanLane {
	sorted := slices.Clone(spans)
	slices.SortStableFunc(sorted, func(a, b Span[K]) int {
		if c := cmp.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return cmp.Compare(a.End, b.End)
	})
	out := make(map[K]SpanLane, len(sorted))
	var group []K
	var ends []float64
	groupEnd := math.Inf(-1)
	flush := func() {
		for _, k := range group {
			l := out[k]
			l.Lanes = len(ends)
			out[k] = l
		}
		group, ends = group[:0], ends[:0]
	}
	for _, s := range sorted {
		if s.Start >= groupEnd {
			flush()
		}
		lane := -1
		for i, e := range ends {
			if e <= s.Start {
				lane = i
				break
			}
		}
		if lane < 0 {
			lane = len(ends)
			ends = append(ends, s.End)
		} else {
			ends[lane] = s.End
		}
		out[s.Key] = SpanLane{Lane: lane}
		group = append(group, s.Key)
		groupEnd = max(groupEnd, s.End)
	}
	flush()
	return out
}

// SpansOptions configures Spans.
type SpansOptions[K comparable] struct {
	// Value makes the spans controlled, which OnChange must store; after a
	// drop the dropped spans show until Value takes them, at most Settle.
	Value func() []Span[K]
	// Default is the initial spans when Value is nil.
	Default []Span[K]
	// OnChange runs for each committed change.
	OnChange func(SpansChange[K])
	// Settle is how long dropped spans wait for a controlled Value; one
	// second when zero.
	Settle time.Duration
	// Axis is the way the tracks run: AxisVertical (zero, as a day's
	// columns) or AxisHorizontal (as a timeline's rows, from the right in
	// RTL).
	Axis Axis
	// Min and Max are where the tracks start and end, in units.
	Min, Max float64
	// Step is the grid starts and ends land on and how far the arrow keys
	// move; a hundredth of the tracks when zero.
	Step float64
	// MinSize and MaxSize limit a span's length; MinSize is one Step when
	// zero, and a zero MaxSize has no limit.
	MinSize, MaxSize float64
	// Overlap lets spans on one track overlap; without it a span stops
	// where it would.
	Overlap bool
	// Create turns a span a pointer starts on an empty stretch of a track
	// into one of yours, giving it its key, or refuses it. Without it,
	// nothing is drawn.
	Create func(Span[K]) (Span[K], bool)
	// Size is how long a span a press on an empty stretch creates; a press
	// creates none when zero.
	Size float64
	// Tracks is the order the keys move a span between tracks in; the
	// bound tracks in the order they are laid out when nil.
	Tracks func() []string
	// Disabled keeps a span from moving, resizing and being removed by
	// pointer and keyboard.
	Disabled func(Span[K]) bool
	// Label names a span for announcements; its key, range and track when
	// nil.
	Label func(Span[K]) string
	// Format writes a value of the tracks for the default Label; up to two
	// decimals when nil.
	Format func(float64) string
	// Message is the text screen readers hear after a change;
	// SpansMessage when nil, nothing when it returns "".
	Message func(SpansStep[K]) string
	// Threshold is how far a pointer moves before a drag starts; 3 points
	// when zero.
	Threshold core.Points
	// Scroll is the scroll view holding the tracks, which a pointer
	// dragging near its edges scrolls; Edge is that band, 32 points when
	// zero.
	Scroll *core.Ref
	Edge   core.Points
}

type spanTag[K comparable] struct {
	key  K
	edge SpanEdge
}

type trackTag string

type spansSession[K comparable] struct {
	action SpanAction
	origin Span[K]
	edge   SpanEdge
	// anchor is where a drawn span started; grab how far into a moved
	// span the pointer took it.
	anchor, grab float64
	before       []Span[K]
}

type spanTrack struct {
	name string
	ref  *core.Ref
}

// Spans draws, moves and resizes ranges on tracks, as a calendar's events
// on its days or a timeline's bars on its rows. A pointer dragging an
// empty stretch of a track draws a span (Create), a press there creates
// one Size long, dragging a span moves it, to another track too, and
// dragging an edge handle resizes it; starts and ends land on the Step
// grid, within Min and Max, MinSize and MaxSize, and without Overlap stop
// where they would overlap another span. Escape puts a drag back. On a
// focused span the arrows along the tracks move it a Step, Shift with them
// moves its end, the arrows across change its track, and Delete or
// Backspace removes it, each committed and announced.
//
// Render each track's spans from On, keyed by their keys, placed at
// Extent and moved by Offset; bind each track with BindTrack, each span
// with BindSpan and its edge handles with BindEdge. Bound spans show the "dragging" data state
// while dragged.
type Spans[K comparable] struct {
	cx      *core.Scope
	opts    SpansOptions[K]
	own     *core.Signal[[]Span[K]]
	settle  *SettleDraft[[]Span[K]]
	session *core.Signal[*spansSession[K]]
	draft   *core.Signal[Span[K]]
	drag    *Drag
	scroll  *AutoScroll
	tracks  []*spanTrack
	refs    map[K]*core.Ref
	last    DragEvent
}

// NewSpans creates Spans owned by cx.
func NewSpans[K comparable](cx *core.Scope, opts SpansOptions[K]) *Spans[K] {
	if !(opts.Max > opts.Min) {
		opts.Max = opts.Min + 1
	}
	if opts.Step <= 0 || math.IsInf(opts.Step, 0) {
		opts.Step = 0
	}
	if opts.MinSize <= 0 {
		opts.MinSize = opts.Step
		if opts.MinSize <= 0 {
			opts.MinSize = (opts.Max - opts.Min) / 100
		}
	}
	if opts.Format == nil {
		opts.Format = formatValue
	}
	if opts.Label == nil {
		opts.Label = func(s Span[K]) string {
			return fmt.Sprintf("%v, %s to %s, %s", s.Key, opts.Format(s.Start), opts.Format(s.End), s.Track)
		}
	}
	if opts.Message == nil {
		opts.Message = SpansMessage[K]
	}
	equal := slices.Equal[[]Span[K]]
	s := &Spans[K]{
		cx:      cx,
		opts:    opts,
		session: core.NewSignal[*spansSession[K]](cx, nil),
		draft:   core.NewSignal(cx, Span[K]{}),
		refs:    map[K]*core.Ref{},
	}
	value := opts.Value
	if value == nil {
		s.own = core.NewSignalFunc(cx, slices.Clone(opts.Default), equal)
		value = s.own.Get
	}
	s.settle = NewSettleDraft(cx, SettleDraftOptions[[]Span[K]]{Value: value, Equal: equal, Timeout: opts.Settle})
	axis := AxisVertical
	if opts.Axis == AxisHorizontal {
		axis = AxisHorizontal
	}
	s.scroll = NewAutoScroll(cx, AutoScrollOptions{Scroll: opts.Scroll, Axis: axis, Edge: opts.Edge, OnScroll: func() { s.follow(s.last) }})
	s.drag = NewDrag(cx, DragOptions{
		Threshold: opts.Threshold,
		CanStart:  s.canStart,
		OnStart:   s.start,
		OnMove: func(ev DragEvent) {
			s.follow(ev)
			s.scroll.Follow(ev.At)
		},
		OnEnd: func(ev DragEvent) {
			s.follow(ev)
			s.drop()
		},
		OnCancel: func(DragEvent) { s.cancel() },
	})
	return s
}

// All returns the spans, as a drag shows them. Tracked.
func (s *Spans[K]) All() []Span[K] {
	spans := slices.Clone(s.settle.Get())
	ses := s.session.Get()
	if ses == nil {
		return spans
	}
	d := s.draft.Get()
	if ses.action == SpanCreate {
		return append(spans, d)
	}
	for i, x := range spans {
		if x.Key == d.Key {
			spans[i] = d
		}
	}
	return spans
}

// On returns the spans on track, as a drag shows them, in the order they
// start. A span a pointer drags to another track stays on its own track
// until it drops, so its view, and the drag, go on: Offset moves it over
// the other. Tracked.
func (s *Spans[K]) On(track string) []Span[K] {
	ses := s.session.Get()
	var moving K
	if ses != nil && ses.action == SpanMove {
		moving = ses.origin.Key
	}
	var out []Span[K]
	for _, x := range s.All() {
		t := x.Track
		if ses != nil && ses.action == SpanMove && x.Key == moving {
			t = ses.origin.Track
		}
		if t == track {
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b Span[K]) int { return cmp.Compare(a.Start, b.Start) })
	return out
}

// Offset returns how far across the tracks to move the view of key while
// a pointer drags it over another track than its own, as a translation in
// points; zero otherwise. Tracked.
func (s *Spans[K]) Offset(key K) core.Point {
	ses := s.session.Get()
	if ses == nil || ses.action != SpanMove || ses.origin.Key != key {
		return core.Point{}
	}
	d := s.draft.Get()
	if d.Track == ses.origin.Track {
		return core.Point{}
	}
	from, to := s.track(ses.origin.Track), s.track(d.Track)
	if from == nil || to == nil {
		return core.Point{}
	}
	a, ok1 := from.ref.Bounds()
	b, ok2 := to.ref.Bounds()
	if !ok1 || !ok2 {
		return core.Point{}
	}
	if s.opts.Axis == AxisHorizontal {
		return core.Point{Y: b.Origin.Y - a.Origin.Y}
	}
	return core.Point{X: b.Origin.X - a.Origin.X}
}

// Span returns the span key, as a drag shows it, and whether there is
// one. Tracked.
func (s *Spans[K]) Span(key K) (Span[K], bool) {
	for _, x := range s.All() {
		if x.Key == key {
			return x, true
		}
	}
	return Span[K]{}, false
}

// Action returns what a pointer is doing to the span key, 0 when nothing.
// Tracked.
func (s *Spans[K]) Action(key K) SpanAction {
	ses := s.session.Get()
	if ses == nil || s.draft.Get().Key != key {
		return 0
	}
	return ses.action
}

// Extent returns where span lies along its track as fractions of the
// track's length from its top (or left, its right in RTL for horizontal
// tracks), and its length. Tracked for the layout direction.
func (s *Spans[K]) Extent(span Span[K]) (at, size float64) {
	n := s.opts.Max - s.opts.Min
	at = (span.Start - s.opts.Min) / n
	size = (span.End - span.Start) / n
	if s.opts.Axis == AxisHorizontal && s.cx.Env().RTL() {
		at = 1 - at - size
	}
	return at, size
}

// ValueAt returns the value of track under page, a point in surface
// points, and whether track is laid out.
func (s *Spans[K]) ValueAt(track string, page core.Point) (float64, bool) {
	t := s.track(track)
	if t == nil {
		return 0, false
	}
	b, ok := t.ref.Bounds()
	if !ok {
		return 0, false
	}
	var f float64
	if s.opts.Axis == AxisHorizontal {
		if b.Size.Width <= 0 {
			return 0, false
		}
		f = float64((page.X - b.Origin.X) / b.Size.Width)
		if core.Untracked(s.cx, s.cx.Env().RTL) {
			f = 1 - f
		}
	} else {
		if b.Size.Height <= 0 {
			return 0, false
		}
		f = float64((page.Y - b.Origin.Y) / b.Size.Height)
	}
	return s.opts.Min + f*(s.opts.Max-s.opts.Min), true
}

// Drag returns the Drag following the pointer.
func (s *Spans[K]) Drag() *Drag { return s.drag }

// Keys returns a node that binds Escape to put a pointer drag back
// wherever the focus is. Render it once near the tracks.
func (s *Spans[K]) Keys() core.Node { return s.drag.Keys() }

// Cancel puts a pointer drag back, for reason (ReasonImperative when
// zero). It reports whether one was in progress.
func (s *Spans[K]) Cancel(reason Reason) bool { return s.drag.Cancel(reason) }

// Update changes the span patch.Key to patch, within the tracks' range,
// the size limits and, without Overlap, clear of other spans, for
// ReasonImperative. It reports whether it changed; one that would overlap
// is refused.
func (s *Spans[K]) Update(patch Span[K]) bool {
	if s.session.GetUntracked() != nil {
		return false
	}
	spans := core.Untracked(s.cx, s.settle.Get)
	i := slices.IndexFunc(spans, func(x Span[K]) bool { return x.Key == patch.Key })
	if i < 0 {
		return false
	}
	next, ok := s.fitWhole(spans, s.bound(patch))
	if !ok || next == spans[i] {
		return false
	}
	return s.commit(spans, next, SpanUpdate, ReasonImperative, false)
}

// Remove removes the span key, for ReasonImperative. It reports whether
// there was one.
func (s *Spans[K]) Remove(key K) bool {
	if s.session.GetUntracked() != nil {
		return false
	}
	spans := core.Untracked(s.cx, s.settle.Get)
	i := slices.IndexFunc(spans, func(x Span[K]) bool { return x.Key == key })
	if i < 0 {
		return false
	}
	return s.commit(spans, spans[i], SpanRemove, ReasonImperative, false)
}

// BindTrack makes v the track named track: a pointer dragging an empty
// stretch of it draws a span, a press there creates one, and spans move
// onto it.
func (s *Spans[K]) BindTrack(cx *core.Scope, v core.View, track string) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	t := &spanTrack{name: track, ref: v.Ref}
	s.tracks = append(s.tracks, t)
	cx.Cleanup(func() { s.tracks = slices.DeleteFunc(s.tracks, func(x *spanTrack) bool { return x == t }) })
	v = s.drag.Bind(v, trackTag(track))
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !ev.Keyboard {
			s.press(track, ev.PagePosition)
		}
		if press != nil {
			press(ev)
		}
	}
	if v.Focusable == nil {
		v.NoFocus = true
	}
	return v
}

// BindSpan makes v the span key: a pointer dragging it moves it, and the
// keys while it has the focus. v becomes a focus stop unless it sets
// Focusable. Other handlers of v still run.
func (s *Spans[K]) BindSpan(cx *core.Scope, v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	ref := v.Ref
	s.refs[key] = ref
	cx.Cleanup(func() {
		if s.refs[key] == ref {
			delete(s.refs, key)
		}
	})
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	v = s.drag.Bind(v, spanTag[K]{key: key})
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if s.key(key, ev) {
			return true
		}
		return own != nil && own(ev)
	}
	return sortStates(v, func() bool { return s.Action(key) != 0 })
}

// BindEdge makes v a handle resizing edge of the span key.
func (s *Spans[K]) BindEdge(v core.View, key K, edge SpanEdge) core.View {
	return s.drag.Bind(v, spanTag[K]{key: key, edge: edge})
}

func (s *Spans[K]) track(name string) *spanTrack {
	for _, t := range s.tracks {
		if t.name == name {
			return t
		}
	}
	return nil
}

// trackOrder is the order the keys move spans between tracks in.
func (s *Spans[K]) trackOrder() []string {
	if s.opts.Tracks != nil {
		return core.Untracked(s.cx, s.opts.Tracks)
	}
	ts := slices.Clone(s.tracks)
	slices.SortStableFunc(ts, func(a, b *spanTrack) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	out := make([]string, 0, len(ts))
	for _, t := range ts {
		if !slices.Contains(out, t.name) {
			out = append(out, t.name)
		}
	}
	return out
}

// trackAt is the track under page across the tracks, else "".
func (s *Spans[K]) trackAt(page core.Point) string {
	for _, t := range s.tracks {
		b, ok := t.ref.Bounds()
		if !ok {
			continue
		}
		if s.opts.Axis == AxisHorizontal {
			if page.Y >= b.Origin.Y && page.Y < b.Origin.Y+b.Size.Height {
				return t.name
			}
		} else if page.X >= b.Origin.X && page.X < b.Origin.X+b.Size.Width {
			return t.name
		}
	}
	return ""
}

func (s *Spans[K]) disabled(x Span[K]) bool { return s.opts.Disabled != nil && s.opts.Disabled(x) }

// snap puts v on the grid.
func (s *Spans[K]) snap(v float64) float64 {
	if s.opts.Step <= 0 {
		return v
	}
	n := math.Round((v - s.opts.Min) / s.opts.Step)
	return number.RoundTo(s.opts.Min+n*s.opts.Step, max(number.DecimalsOf(s.opts.Step), number.DecimalsOf(s.opts.Min)))
}

func (s *Spans[K]) keyStep() float64 {
	if s.opts.Step > 0 {
		return s.opts.Step
	}
	return (s.opts.Max - s.opts.Min) / 100
}

// bound keeps x's length within the size limits and x within the tracks.
func (s *Spans[K]) bound(x Span[K]) Span[K] {
	n := x.End - x.Start
	n = max(n, s.opts.MinSize)
	if s.opts.MaxSize > 0 {
		n = min(n, s.opts.MaxSize)
	}
	n = min(n, s.opts.Max-s.opts.Min)
	x.Start = number.Clamp(x.Start, s.opts.Min, s.opts.Max-n)
	x.End = x.Start + n
	return x
}

// others returns the spans on x's track other than x.
func (s *Spans[K]) others(spans []Span[K], x Span[K]) []Span[K] {
	var out []Span[K]
	for _, o := range spans {
		if o.Key != x.Key && o.Track == x.Track {
			out = append(out, o)
		}
	}
	return out
}

// fitWhole returns x, moved clear of the spans it would overlap toward
// where it came from when Overlap is off, and whether it fits.
func (s *Spans[K]) fitWhole(spans []Span[K], x Span[K]) (Span[K], bool) {
	if s.opts.Overlap || IsSpanFree(spans, x) {
		return x, true
	}
	return x, false
}

// slide moves x, a span moved from prev, back to where it first meets
// another span on its way, when it would overlap one.
func (s *Spans[K]) slide(spans []Span[K], prev, x Span[K]) (Span[K], bool) {
	if s.opts.Overlap || IsSpanFree(spans, x) {
		return x, true
	}
	n := x.End - x.Start
	forward := x.Start > prev.Start || x.Track != prev.Track && x.Start >= prev.Start
	var best Span[K]
	found := false
	for _, o := range s.others(spans, x) {
		if !(o.Start < x.End && x.Start < o.End) {
			continue
		}
		c := x
		if forward {
			c.End = o.Start
			c.Start = c.End - n
		} else {
			c.Start = o.End
			c.End = c.Start + n
		}
		if c.Start < s.opts.Min-1e-9 || c.End > s.opts.Max+1e-9 || !IsSpanFree(spans, c) {
			continue
		}
		if !found || math.Abs(c.Start-x.Start) < math.Abs(best.Start-x.Start) {
			best, found = c, true
		}
	}
	return best, found
}

// edgeLimits returns how far an edge of x may go without overlapping:
// the end of the span before its start and the start of the span after
// its end.
func (s *Spans[K]) edgeLimits(spans []Span[K], x Span[K]) (lo, hi float64) {
	lo, hi = s.opts.Min, s.opts.Max
	if s.opts.Overlap {
		return lo, hi
	}
	for _, o := range s.others(spans, x) {
		if o.End <= x.Start {
			lo = max(lo, o.End)
		}
		if o.Start >= x.End {
			hi = min(hi, o.Start)
		}
	}
	return lo, hi
}

// resize returns x with edge moved to v, within its limits.
func (s *Spans[K]) resize(spans []Span[K], x Span[K], edge SpanEdge, v float64) Span[K] {
	lo, hi := s.edgeLimits(spans, x)
	if edge == SpanEdgeStart {
		low := max(lo, s.opts.Min)
		if s.opts.MaxSize > 0 {
			low = max(low, x.End-s.opts.MaxSize)
		}
		x.Start = number.Clamp(v, low, x.End-s.opts.MinSize)
	} else {
		high := min(hi, s.opts.Max)
		if s.opts.MaxSize > 0 {
			high = min(high, x.Start+s.opts.MaxSize)
		}
		x.End = number.Clamp(v, x.Start+s.opts.MinSize, high)
	}
	return x
}

func (s *Spans[K]) canStart(tag any) bool {
	if s.session.GetUntracked() != nil {
		return false
	}
	switch t := tag.(type) {
	case trackTag:
		return s.opts.Create != nil
	case spanTag[K]:
		spans := core.Untracked(s.cx, s.settle.Get)
		i := slices.IndexFunc(spans, func(x Span[K]) bool { return x.Key == t.key })
		return i >= 0 && !s.disabled(spans[i])
	}
	return false
}

func (s *Spans[K]) start(ev DragEvent) {
	spans := core.Untracked(s.cx, s.settle.Get)
	s.settle.Clear()
	ses := &spansSession[K]{before: spans}
	switch t := ev.Tag.(type) {
	case trackTag:
		v, ok := s.ValueAt(string(t), ev.Start)
		if !ok {
			s.drag.reset()
			return
		}
		v = s.snap(v)
		x := s.bound(Span[K]{Track: string(t), Start: v, End: v + s.opts.MinSize})
		x, ok = s.opts.Create(x)
		if !ok {
			s.drag.reset()
			return
		}
		ses.action, ses.anchor, ses.origin = SpanCreate, v, x
	case spanTag[K]:
		i := slices.IndexFunc(spans, func(x Span[K]) bool { return x.Key == t.key })
		x := spans[i]
		ses.origin, ses.edge = x, t.edge
		if t.edge != 0 {
			ses.action = SpanResize
		} else {
			ses.action = SpanMove
			v, _ := s.ValueAt(x.Track, ev.Start)
			ses.grab = v - x.Start
		}
	}
	s.draft.Set(ses.origin)
	s.session.Set(ses)
	s.follow(ev)
	s.scroll.Follow(ev.At)
}

// follow shapes the dragged span after ev.
func (s *Spans[K]) follow(ev DragEvent) {
	s.last = ev
	ses := s.session.GetUntracked()
	if ses == nil {
		return
	}
	spans := ses.before
	cur := s.draft.GetUntracked()
	switch ses.action {
	case SpanCreate:
		v, ok := s.ValueAt(cur.Track, ev.At)
		if !ok {
			return
		}
		v = s.snap(v)
		x := ses.origin
		if v >= ses.anchor {
			x.Start, x.End = ses.anchor, ses.anchor
			x = s.resize(spans, x, SpanEdgeEnd, max(v, ses.anchor+s.opts.MinSize))
		} else {
			x.Start, x.End = ses.anchor, ses.anchor
			x = s.resize(spans, x, SpanEdgeStart, v)
		}
		if s.opts.Overlap || IsSpanFree(spans, x) {
			s.draft.Set(x)
		}
	case SpanResize:
		v, ok := s.ValueAt(cur.Track, ev.At)
		if !ok {
			return
		}
		s.draft.Set(s.resize(spans, ses.origin, ses.edge, s.snap(v)))
	case SpanMove:
		x := cur
		if t := s.trackAt(ev.At); t != "" {
			x.Track = t
		}
		v, ok := s.ValueAt(x.Track, ev.At)
		if !ok {
			return
		}
		n := ses.origin.End - ses.origin.Start
		x.Start = s.snap(v - ses.grab)
		x.End = x.Start + n
		x = s.bound(x)
		if fit, ok := s.slide(spans, cur, x); ok {
			s.draft.Set(fit)
		}
	}
}

func (s *Spans[K]) end() {
	s.scroll.Stop()
	s.session.Set(nil)
	s.draft.Set(Span[K]{})
}

func (s *Spans[K]) drop() {
	ses := s.session.GetUntracked()
	if ses == nil {
		return
	}
	x := s.draft.GetUntracked()
	s.end()
	if ses.action != SpanCreate && x == ses.origin {
		return
	}
	s.commit(ses.before, x, ses.action, ReasonDrag, true)
}

func (s *Spans[K]) cancel() {
	ses := s.session.GetUntracked()
	if ses == nil {
		return
	}
	s.end()
	if ses.action != SpanCreate {
		Announce(s.cx, s.opts.Message(SpansStep[K]{Action: ses.action, Span: ses.origin, Label: s.opts.Label(ses.origin), Canceled: true}), Assertive)
	}
}

// press creates a span Size long where a press lands on a track.
func (s *Spans[K]) press(track string, page core.Point) {
	if s.opts.Create == nil || s.opts.Size <= 0 || s.session.GetUntracked() != nil {
		return
	}
	v, ok := s.ValueAt(track, page)
	if !ok {
		return
	}
	spans := core.Untracked(s.cx, s.settle.Get)
	x := s.bound(Span[K]{Track: track, Start: s.snap(v), End: s.snap(v) + s.opts.Size})
	if !s.opts.Overlap && !IsSpanFree(spans, x) {
		return
	}
	if x, ok = s.opts.Create(x); ok {
		s.commit(spans, x, SpanCreate, ReasonTrackPress, true)
	}
}

// commit applies x through action to spans and reports it.
func (s *Spans[K]) commit(spans []Span[K], x Span[K], action SpanAction, reason Reason, announce bool) bool {
	after := slices.Clone(spans)
	i := slices.IndexFunc(after, func(o Span[K]) bool { return o.Key == x.Key })
	switch {
	case action == SpanRemove:
		after = slices.Delete(after, i, i+1)
	case action == SpanCreate || i < 0:
		after = append(after, x)
	default:
		after[i] = x
	}
	if s.own != nil {
		s.own.Set(after)
	} else {
		s.settle.Set(after)
	}
	if announce {
		Announce(s.cx, s.opts.Message(SpansStep[K]{Action: action, Span: x, Label: s.opts.Label(x)}), Assertive)
	}
	if s.opts.OnChange != nil {
		s.opts.OnChange(SpansChange[K]{Spans: slices.Clone(after), Span: x, Action: action, Reason: reason})
	}
	return true
}

// keepFocus keeps the focus on key's span as a change rebuilds it.
func (s *Spans[K]) keepFocus(key K) {
	KeepFocus(s.cx, func() *core.Ref { return s.refs[key] })
}

// key edits the focused span key.
func (s *Spans[K]) key(key K, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform || s.session.GetUntracked() != nil {
		return false
	}
	spans := core.Untracked(s.cx, s.settle.Get)
	i := slices.IndexFunc(spans, func(x Span[K]) bool { return x.Key == key })
	if i < 0 || s.disabled(spans[i]) {
		return false
	}
	x := spans[i]
	if ev.Key == "delete" || ev.Key == "backspace" {
		s.removeFocused(spans, x)
		return true
	}
	along, across := s.direction(ev.Key)
	switch {
	case along != 0 && m.Shift:
		next := s.resize(spans, x, SpanEdgeEnd, x.End+float64(along)*s.keyStep())
		if next != x {
			s.commit(spans, next, SpanResize, ReasonResizeKey, true)
		}
	case along != 0:
		next := x
		next.Start += float64(along) * s.keyStep()
		next.End = next.Start + (x.End - x.Start)
		next = s.bound(next)
		if fit, ok := s.slide(spans, x, next); ok && fit != x {
			s.commit(spans, fit, SpanMove, ReasonMoveKey, true)
		}
	case across != 0 && !m.Shift:
		order := s.trackOrder()
		j := slices.Index(order, x.Track) + across
		if j < 0 || j >= len(order) || slices.Index(order, x.Track) < 0 {
			return true
		}
		next := x
		next.Track = order[j]
		if s.opts.Overlap || IsSpanFree(spans, next) {
			s.keepFocus(key)
			s.commit(spans, next, SpanMove, ReasonMoveKey, true)
		}
	default:
		return false
	}
	return true
}

// direction maps an arrow key to a step along the tracks or across them.
func (s *Spans[K]) direction(k string) (along, across int) {
	rtl := s.opts.Axis == AxisHorizontal && core.Untracked(s.cx, s.cx.Env().RTL)
	right := 1
	if rtl {
		right = -1
	}
	if s.opts.Axis == AxisHorizontal {
		switch k {
		case "left":
			return -right, 0
		case "right":
			return right, 0
		case "up":
			return 0, -1
		case "down":
			return 0, 1
		}
		return 0, 0
	}
	switch k {
	case "up":
		return -1, 0
	case "down":
		return 1, 0
	case "left":
		if core.Untracked(s.cx, s.cx.Env().RTL) {
			return 0, 1
		}
		return 0, -1
	case "right":
		if core.Untracked(s.cx, s.cx.Env().RTL) {
			return 0, -1
		}
		return 0, 1
	}
	return 0, 0
}

// removeFocused removes x, moving the focus to the next span on its
// track, or the one before.
func (s *Spans[K]) removeFocused(spans []Span[K], x Span[K]) {
	var next *Span[K]
	on := s.others(spans, x)
	slices.SortStableFunc(on, func(a, b Span[K]) int { return cmp.Compare(a.Start, b.Start) })
	for i := range on {
		if on[i].Start >= x.Start {
			next = &on[i]
			break
		}
	}
	if next == nil && len(on) > 0 {
		next = &on[len(on)-1]
	}
	s.commit(spans, x, SpanRemove, ReasonKeyboard, true)
	if next != nil {
		k := next.Key
		s.cx.Post(func() {
			if r := s.refs[k]; r != nil {
				r.Focus()
			}
		})
	}
}
