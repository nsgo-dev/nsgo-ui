package carousel

import (
	"math"
	"slices"
	"sort"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// The engine moves the Content, a native scroll view along the axis that
// snaps to the pages, so a swipe, a fling, the wheel and the touchpad
// follow the platform's main thread. A carousel that loops seamlessly lays
// a runway as long as the slides before and after them and draws each
// slide in the period nearest the middle of the Content, a translation of
// its own that follows the offset natively; the offset moves back into
// the middle period once a scroll rests outside it.

const (
	// epsilon is how far apart two offsets may be and still be one snap
	// point.
	epsilon = 0.5
	// recenterAfter is how long after an animated scroll across the seam
	// the offset moves back into the middle period, when the platform
	// reported no rest before: longer than the platforms' animated
	// scrolls.
	recenterAfter = 600 * time.Millisecond
	// A slide's translation reads these while the loop is not seamless:
	// an offset and a period so large the nearest period is its own.
	stillShift  = 1.0e6
	stillPeriod = 1.0e7
	// supersededKept is how many replaced scrolls are remembered: a rest
	// reported for one is on its way for a frame or two only.
	supersededKept = 3
)

// slide is a slide of the Content, as it registered.
type slide struct {
	ref   *core.Ref
	label func() string
	// start and length are where it is laid out along the axis, once
	// placed.
	start, length float64
	placed        bool
	// shift is what its translation adds to the scroll offset while the
	// carousel loops.
	shift *core.AnimatedValue
	sent  float64
}

// track is where the slides rest, from their layout.
type track struct {
	// snaps are each slide's snap offset, in order along the axis; empty
	// until every slide is laid out.
	snaps []float64
	// period is a seamless loop's: from the first slide's start to the
	// last's end, and the gap after it; runway that less the gap. 0 while
	// it does not loop seamlessly.
	period, runway float64
	// origin is the first slide's rest offset in the middle period: past
	// the runway and whatever gap the content leaves after it.
	origin, viewport float64
}

func tracksEqual(a, b track) bool {
	return a.period == b.period && a.runway == b.runway && a.origin == b.origin && a.viewport == b.viewport && slices.Equal(a.snaps, b.snaps)
}

// ready says the slides are where their rests are: while the loop is
// seamless, once its runway is in the layout before the first slide.
func (t track) ready() bool { return t.period == 0 || t.origin+epsilon >= t.runway }

// rest is a slide's rest offset in the middle period.
func (t track) rest(i int) (float64, bool) {
	if i < 0 || i >= len(t.snaps) {
		return 0, false
	}
	return t.snaps[i] + t.origin, true
}

// firstAt is the first of the slides whose snap point is slide i's.
func firstAt(snaps []float64, i int) int {
	for j, s := range snaps {
		if math.Abs(s-snaps[i]) <= epsilon {
			return j
		}
	}
	return i
}

// nearest is the snap point nearest offset in any period: its slide, where
// it is, and its period around the middle one.
func (t track) nearest(offset float64) (index int, at float64, cycle int, ok bool) {
	cycles := []int{0}
	if t.period > 0 {
		cycles = []int{-1, 0, 1}
	}
	best := math.Inf(1)
	for _, k := range cycles {
		for i, s := range t.snaps {
			p := s + t.origin + t.period*float64(k)
			if d := math.Abs(p - offset); d < best {
				best, index, at, cycle, ok = d, i, p, k, true
			}
		}
	}
	if ok {
		index = firstAt(t.snaps, index)
	}
	return index, at, cycle, ok
}

// engineOptions are what the engine reads of the Root.
type engineOptions struct {
	horizontal, looping bool
	// perPage is how many slides a page moves, 0 for as many as fit.
	perPage    int
	align      Align
	free, skip bool
	// allows asks for a move to slide index for reason, reporting whether
	// it went through.
	allows   func(index int, reason behavior.Reason) bool
	disabled func() bool
}

// engine is what the parts of a carousel share of its scroll view.
type engine struct {
	cx   *core.Scope
	opts engineOptions
	// slides are in registration order; sorted gives the tree's.
	slides  []*slide
	changed *core.Signal[int]
	count   *core.Memo[int]
	track   *core.Memo[track]
	// max and viewport are what the layout reported, kept until the track
	// takes them whole, as a layout reports each slide's frame apart.
	max, viewport float64
	known         bool
	// runwayAt is where each runway is laid out along the axis.
	runwayAt [2]float64
	settled  *core.Signal[int]
	waiting  bool
	offset   *core.AnimatedValue
	period   *core.AnimatedValue
	shown    *core.Memo[int]
	scroller *core.Ref
	// at is the offset the engine last scrolled to or heard rest;
	// inFlight an animated scroll on its way and superseded those it
	// replaced.
	at           float64
	inFlight     *float64
	superseded   []float64
	placed       int
	placedPeriod float64
	wrap         int
	generation   int
	dragging     *core.Signal[bool]
	// scrolled is the content's offset and viewport as it last reported
	// them.
	scrolled *core.Signal[scrolled]
}

// scrolled is what the Content's scroll view last reported.
type scrolled struct {
	viewport, offset float64
}

func newEngine(cx *core.Scope, opts engineOptions) *engine {
	e := &engine{cx: cx, opts: opts, placed: -1, scroller: new(core.Ref)}
	e.changed = core.NewSignal(cx, 0)
	e.settled = core.NewSignal(cx, 0)
	e.dragging = core.NewSignal(cx, false)
	e.scrolled = core.NewSignal(cx, scrolled{})
	e.track = core.NewMemoFunc(cx, e.makeTrack, tracksEqual)
	e.count = core.NewMemo(cx, func() int { e.changed.Get(); return len(e.slides) })
	if opts.looping {
		e.offset = core.NewAnimatedValue(cx, 0)
		e.period = core.NewAnimatedValue(cx, stillPeriod)
		e.followTrack()
	}
	return e
}

// show has the engine show the slide index returns, the first of its page,
// which may read the engine's pages: call it once the Root holds e.
func (e *engine) show(index func() int) {
	e.shown = core.NewMemo(e.cx, func() int { return min(index(), max(e.count.Get()-1, 0)) })
}

func (e *engine) off() bool { return e.opts.disabled != nil && e.opts.disabled() }

// sorted returns the slides in tree order. Tracked.
func (e *engine) sorted() []*slide {
	e.changed.Get()
	slices.SortStableFunc(e.slides, func(a, b *slide) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return e.slides
}

func (e *engine) makeTrack() track {
	e.settled.Get()
	var frames [][2]float64
	for _, s := range e.slides {
		if s.placed {
			frames = append(frames, [2]float64{s.start, s.length})
		}
	}
	if len(frames) == 0 || len(frames) != len(e.slides) {
		return track{}
	}
	sort.Slice(frames, func(i, j int) bool { return frames[i][0] < frames[j][0] })
	first := frames[0][0]
	last := frames[len(frames)-1]
	gap := 0.0
	if len(frames) > 1 {
		gap = math.Max(frames[1][0]-first-frames[0][1], 0)
	}
	period := last[0] + last[1] - first + gap
	widest := 0.0
	for _, f := range frames {
		widest = math.Max(widest, f[1])
	}
	// A seamless loop shows each slide once: the slides span the viewport
	// and one more slide at least.
	seamless := e.opts.looping && len(frames) > 1 && e.known && period+epsilon >= e.viewport+widest
	t := track{viewport: e.viewport}
	// pad is the content's padding before the slides, which a slide at
	// the start keeps in view, and as much is kept after one at the end.
	pad := first
	if seamless {
		pad = min(e.runwayAt[0], e.runwayAt[1])
	}
	pageFirst, pageEnd := e.pages(frames, pad)
	for i := range frames {
		// A page's slides share the snap point of its first.
		from, to := frames[pageFirst[i]], frames[pageEnd[i]-1]
		length := to[0] + to[1] - from[0]
		s := from[0] - first
		switch e.opts.align {
		case AlignCenter:
			s -= (e.viewport - 2*pad - length) / 2
		case AlignEnd:
			s -= e.viewport - 2*pad - length
		}
		if !seamless {
			s = math.Max(s, 0)
			if e.known {
				s = math.Min(s, e.max)
			}
		}
		t.snaps = append(t.snaps, s)
	}
	if seamless {
		t.period, t.runway = period, period-gap
		// Past the content's padding, which the nearer runway starts at.
		t.origin = first - min(e.runwayAt[0], e.runwayAt[1])
	}
	return t
}

// pages groups frames, the slides in order along the axis, into pages:
// perPage at a time, or as many as fit the viewport, less pad each side.
// first is each slide's page's first, end past its last.
func (e *engine) pages(frames [][2]float64, pad float64) (first, end []int) {
	first, end = make([]int, len(frames)), make([]int, len(frames))
	room := e.viewport - 2*pad
	for i := 0; i < len(frames); {
		j := min(i+max(e.opts.perPage, 1), len(frames))
		if e.opts.perPage == 0 {
			j = i + 1
			for e.known && j < len(frames) && frames[j][0]+frames[j][1]-frames[i][0] <= room+epsilon {
				j++
			}
		}
		for k := i; k < j; k++ {
			first[k], end[k] = i, j
		}
		i = j
	}
	return first, end
}

// pageFirsts is each page's first slide, in order: the slides resting at
// one snap point make a page. Until the slides are laid out, every perPage
// slides make one. Tracked.
func (e *engine) pageFirsts() []int {
	count := e.count.Get()
	snaps := e.track.Get().snaps
	var out []int
	if len(snaps) == count {
		for i := range snaps {
			if firstAt(snaps, i) == i {
				out = append(out, i)
			}
		}
		return out
	}
	for i := 0; i < count; i += max(e.opts.perPage, 1) {
		out = append(out, i)
	}
	return out
}

// pageOf is the page slide index is on, an index into pageFirsts; -1 for
// none. Tracked.
func (e *engine) pageOf(index int) int {
	if index < 0 || index >= e.count.Get() {
		return -1
	}
	page, _ := slices.BinarySearch(e.pageFirsts(), index+1)
	return page - 1
}

// snapped says slide index rests where the slide shown does: a slide of
// its page. Tracked.
func (e *engine) snapped(index int) bool {
	shown := e.shown.Get()
	snaps := e.track.Get().snaps
	if index == shown {
		return true
	}
	if index < 0 || index >= len(snaps) || shown >= len(snaps) {
		return false
	}
	return math.Abs(snaps[index]-snaps[shown]) <= epsilon
}

// Offset is how far the content has scrolled from the first slide's rest,
// as it last reported; in a carousel that loops seamlessly, within one
// period. Tracked.
func (e *engine) Offset() float64 {
	at := e.scrolled.Get().offset
	t := e.track.Get()
	if t.period > 0 {
		return math.Mod(math.Mod(at-t.origin-t.snaps[0], t.period)+t.period, t.period)
	}
	if len(t.snaps) == 0 {
		return at
	}
	return at - t.snaps[0]
}

// Progress is Offset's share of the way from the first slide's rest to the
// last's, 0 to 1; in a carousel that loops seamlessly, of a period.
// Tracked.
func (e *engine) Progress() float64 {
	t := e.track.Get()
	span := t.period
	if span == 0 && len(t.snaps) > 0 {
		span = t.snaps[len(t.snaps)-1] - t.snaps[0]
	}
	if span <= 0 {
		return 0
	}
	return min(max(e.Offset()/span, 0), 1)
}

// settleLater makes the track from what the layout reported, once, after
// the commit's reports are all in.
func (e *engine) settleLater() {
	if e.waiting {
		return
	}
	e.waiting = true
	e.cx.Post(func() {
		e.waiting = false
		e.settled.Update(func(n int) int { return n + 1 })
	})
}

// followTrack keeps the slides' translations on the track.
func (e *engine) followTrack() {
	e.cx.Effect(func() {
		t := e.track.Get()
		e.cx.Untrack(func() {
			if t.period > 0 {
				e.period.Set(t.period)
			} else {
				e.period.Set(stillPeriod)
			}
			for _, s := range e.slides {
				if s.shift == nil || !s.placed {
					continue
				}
				to := float64(stillShift)
				if t.period > 0 {
					to = t.viewport/2 - (s.start + s.length/2) + t.period/2
				}
				if s.sent != to {
					s.sent = to
					s.shift.Set(to)
				}
			}
		})
	})
}

// register adds s until cx ends, returning its translation while the
// carousel loops.
func (e *engine) register(cx *core.Scope, s *slide) core.AnimatedNode {
	s.sent = stillShift
	var translation core.AnimatedNode
	if e.opts.looping {
		s.shift = core.NewAnimatedValue(cx, stillShift)
		// y - (y mod period): the whole periods between the slide and the
		// viewport's center.
		y := core.Add(e.offset, s.shift)
		translation = core.Sub(y, core.Mod(y, e.period))
	}
	e.slides = append(e.slides, s)
	cx.Untrack(func() { e.changed.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		e.slides = slices.DeleteFunc(e.slides, func(o *slide) bool { return o == s })
		cx.Untrack(func() { e.changed.Update(func(n int) int { return n + 1 }) })
		e.settleLater()
	})
	return translation
}

// place hears slide s laid out at frame.
func (e *engine) place(s *slide, frame core.Bounds) {
	start, length := e.along(frame)
	if s.placed && s.start == start && s.length == length {
		return
	}
	s.placed, s.start, s.length = true, start, length
	e.settleLater()
}

// placeRunway hears runway i laid out at frame.
func (e *engine) placeRunway(i int, frame core.Bounds) {
	if start, _ := e.along(frame); e.runwayAt[i] != start {
		e.runwayAt[i] = start
		e.settleLater()
	}
}

// along is where frame starts on the axis and how long it is.
func (e *engine) along(frame core.Bounds) (start, length float64) {
	if !e.opts.horizontal {
		return float64(frame.Origin.Y), float64(frame.Size.Height)
	}
	return float64(frame.Origin.X), float64(frame.Size.Width)
}

func (e *engine) measured(ev core.ScrollEvent) {
	content, viewport, offset := float64(ev.ContentSize.Width), float64(ev.Size.Width), float64(ev.Offset.X)
	if !e.opts.horizontal {
		content, viewport, offset = float64(ev.ContentSize.Height), float64(ev.Size.Height), float64(ev.Offset.Y)
	}
	e.scrolled.Set(scrolled{viewport: viewport, offset: offset})
	m := math.Max(content-viewport, 0)
	if e.known && e.max == m && e.viewport == viewport {
		return
	}
	e.known, e.max, e.viewport = true, m, viewport
	e.settleLater()
}

// step is the slide from moves to, with a snap point of its own, around
// the ends while looping, -1 at an end. Tracked.
func (e *engine) step(from int, forward bool) int {
	count := e.count.Get()
	if count == 0 {
		return -1
	}
	snaps := e.track.Get().snaps
	if len(snaps) != count {
		wrap := e.opts.looping && count > 1
		per := max(e.opts.perPage, 1)
		switch {
		case forward && from+per < count:
			return from + per
		case forward && wrap:
			return 0
		case !forward && from > 0:
			return max(from-per, 0)
		case !forward && wrap:
			return (count - 1) / per * per
		}
		return -1
	}
	at := snaps[min(from, count-1)]
	wrap := e.opts.looping && slices.ContainsFunc(snaps, func(s float64) bool { return math.Abs(s-snaps[0]) > epsilon })
	if forward {
		if i := slices.IndexFunc(snaps, func(s float64) bool { return s > at+epsilon }); i >= 0 {
			return i
		}
		if wrap {
			return 0
		}
		return -1
	}
	for i := count - 1; i >= 0; i-- {
		if snaps[i] < at-epsilon {
			return firstAt(snaps, i)
		}
	}
	if wrap {
		return firstAt(snaps, count-1)
	}
	return -1
}

// goTo asks for slide index for reason, reporting whether it moved.
func (e *engine) goTo(index int, reason behavior.Reason) bool {
	if index < 0 || index == e.shown.GetUntracked() || core.Untracked(e.cx, e.off) {
		return false
	}
	return e.opts.allows(index, reason)
}

// goStep steps back or on for reason, reporting whether it moved.
func (e *engine) goStep(forward bool, reason behavior.Reason) bool {
	from := e.shown.GetUntracked()
	to := core.Untracked(e.cx, func() int { return e.step(from, forward) })
	if to < 0 {
		return false
	}
	e.wrap = 0
	if forward && to <= from {
		e.wrap = 1
	} else if !forward && to >= from {
		e.wrap = -1
	}
	if !e.goTo(to, reason) {
		e.wrap = 0
		return false
	}
	return true
}

func (e *engine) dragStarted() {
	e.inFlight, e.superseded = nil, nil
	e.dragging.Set(true)
}

// supersededRest says a rest at offset is that of a scroll sent and then
// replaced: no slide of the user's. Any other rest ends the wait.
func (e *engine) supersededRest(offset float64) bool {
	near := func(at float64) bool { return math.Abs(at-offset) <= epsilon }
	arrived := e.inFlight != nil && near(*e.inFlight)
	if !arrived && slices.ContainsFunc(e.superseded, near) {
		return true
	}
	e.inFlight, e.superseded = nil, nil
	return false
}

// rested hears the scroll come to rest at offset: back in the middle
// period, on a slide, which the Root is asked to show; one it refuses
// sends the content back to the slide shown.
func (e *engine) rested(offset float64) {
	if e.supersededRest(offset) {
		return
	}
	e.at = offset
	e.dragging.Set(false)
	t := e.track.GetUntracked()
	index, target, cycle, ok := t.nearest(offset)
	if !ok {
		return
	}
	if shown := e.shown.GetUntracked(); index != shown && (core.Untracked(e.cx, e.off) || !e.opts.allows(index, behavior.ReasonDrag)) {
		// The slide shown stays: back to it.
		e.scrollToSlide(t, index, true, shown)
		e.placed = shown
		return
	}
	if e.opts.free {
		// A free drag rests where it ends, on the slide nearest.
		if cycle != 0 {
			e.recenter()
		}
	} else if math.Abs(target-offset) > epsilon {
		// A rest between snap points lands on the slide.
		e.scrollTo(target, !core.Untracked(e.cx, e.cx.Env().ReduceMotion))
		e.recenterLater()
	} else if cycle != 0 {
		e.recenter()
	}
	e.placed = index
}

func (e *engine) recenter() {
	t := e.track.GetUntracked()
	if t.period == 0 {
		return
	}
	if _, _, cycle, ok := t.nearest(e.at); ok && cycle != 0 {
		e.scrollTo(e.at-t.period*float64(cycle), false)
	}
}

func (e *engine) recenterLater() {
	generation := e.generation
	e.cx.AfterFunc(recenterAfter, func() {
		if e.generation == generation && !e.dragging.GetUntracked() {
			e.recenter()
		}
	})
}

func (e *engine) scrollTo(offset float64, animated bool) {
	if math.Abs(e.at-offset) <= epsilon {
		return
	}
	e.at = offset
	e.generation++
	replaced := e.inFlight
	e.inFlight = nil
	if animated {
		e.inFlight = &offset
	}
	if replaced != nil && math.Abs(*replaced-offset) > epsilon {
		e.superseded = append(e.superseded, *replaced)
		if len(e.superseded) > supersededKept {
			e.superseded = e.superseded[1:]
		}
	}
	to := core.Point{X: core.Points(offset)}
	if !e.opts.horizontal {
		to = core.Point{Y: core.Points(offset)}
	}
	e.scroller.ScrollTo(to, animated)
}

// scrollToSlide scrolls to a slide from the one placed before, across the
// seam to the next or the previous period as it goes around the ends.
func (e *engine) scrollToSlide(t track, from int, sameLoop bool, index int) {
	rest, ok := t.rest(index)
	if !ok {
		return
	}
	moved := from >= 0 && from != index
	if e.opts.free && !moved && from >= 0 {
		// Where a free drag rested stays, between snap points.
		return
	}
	animated := moved && !core.Untracked(e.cx, e.cx.Env().ReduceMotion)
	wrap := e.wrap
	e.wrap = 0
	if t.period == 0 {
		e.scrollTo(rest, animated)
		return
	}
	if !animated {
		d := math.Mod(math.Mod(e.at-rest, t.period)+t.period, t.period)
		there := d <= epsilon || t.period-d <= epsilon
		if !(sameLoop && !moved && from >= 0 && there) {
			e.scrollTo(rest, false)
		}
		return
	}
	if from < 0 {
		from = index
	}
	count := len(t.snaps)
	last := firstAt(t.snaps, count-1)
	turn := 0
	if from == last && index == 0 && (count > 2 || wrap > 0) {
		turn = 1
	} else if from == 0 && index == last && (count > 2 || wrap < 0) {
		turn = -1
	}
	_, _, cycle, _ := t.nearest(e.at)
	if cycle+turn > 1 || cycle+turn < -1 {
		e.recenter()
		cycle = 0
	}
	e.scrollTo(rest+t.period*float64(cycle+turn), true)
	if cycle+turn != 0 {
		e.recenterLater()
	}
}

// scroll returns sc as the Content's scroll view: along the axis, snapping
// to the pages, laid between the runways while it loops, scrolling to the
// slide shown as it changes, animated, and as the slides move, at once,
// so a resize keeps it in place.
func (e *engine) scroll(cx *core.Scope, sc core.Scroll) core.Scroll {
	if sc.Ref != nil {
		e.scroller = sc.Ref
	}
	sc.Ref = e.scroller
	sc.HideIndicator = true
	sc.Horizontal = e.opts.horizontal
	cx.WatchScroll(func() *core.Ref { return e.scroller }, e.measured)
	cx.Effect(func() {
		index := e.shown.Get()
		t := e.track.Get()
		if _, ok := t.rest(index); !ok || !t.ready() {
			return
		}
		cx.Untrack(func() {
			from := e.placed
			e.placed = index
			same := e.placedPeriod == t.period
			e.placedPeriod = t.period
			e.scrollToSlide(t, from, same, index)
		})
	})
	if e.opts.looping {
		// The slides' translations read the app's value when it has one.
		values := &sc.OffsetValues.X
		if !e.opts.horizontal {
			values = &sc.OffsetValues.Y
		}
		if *values != nil {
			e.offset = *values
		} else {
			*values = e.offset
		}
		sc.Children = append(append([]core.Node{e.runway(0)}, sc.Children...), e.runway(1))
	}
	sc.BehaviorFunc = func() core.ScrollBehavior {
		t := e.track.Get()
		cycles := 1
		if t.period > 0 {
			cycles = 3
		}
		var offsets []core.Points
		for k := range cycles {
			for _, s := range t.snaps {
				at := s + t.origin + t.period*float64(k-1)
				if len(offsets) == 0 || math.Abs(float64(offsets[len(offsets)-1])-at) > epsilon {
					offsets = append(offsets, core.Points(at))
				}
			}
		}
		noScroll := e.off()
		if e.opts.free {
			return core.ScrollBehavior{NoScroll: noScroll}
		}
		return core.ScrollBehavior{SnapToOffsets: offsets, DisableIntervalMomentum: !e.opts.skip, NoScroll: noScroll}
	}
	axisOf := func(ev core.ScrollEvent) float64 {
		if !e.opts.horizontal {
			return float64(ev.Offset.Y)
		}
		return float64(ev.Offset.X)
	}
	dragStart, end := sc.OnScrollDragStart, sc.OnScrollEnd
	sc.OnScrollDragStart = func(ev core.ScrollEvent) {
		e.dragStarted()
		if dragStart != nil {
			dragStart(ev)
		}
	}
	sc.OnScrollEnd = func(ev core.ScrollEvent) {
		e.rested(axisOf(ev))
		if end != nil {
			end(ev)
		}
	}
	return sc
}

// runway is runway i of the content, before or after the slides: as long
// as a period less the gap while the loop is seamless, else out of the
// layout.
func (e *engine) runway(i int) core.Node {
	return core.View{PointerEvents: core.PointerEventsNone, AccessibilityElementsHidden: func() bool { return true },
		OnLayout: func(b core.Bounds) { e.placeRunway(i, b) },
		StyleFunc: func() core.Style {
			s := core.Style{FlexGrow: 0, FlexShrink: core.NoShrink}
			r := e.track.Get().runway
			switch {
			case r <= 0:
				s.Display = core.DisplayNone
			case !e.opts.horizontal:
				s.Height = core.Pt(core.Points(r))
			default:
				s.Width = core.Pt(core.Points(r))
			}
			return s
		}}
}

// translate returns a slide's style with its translation over what the app
// animates, as a style's Animated replaces another; s itself without one.
func (e *engine) translate(s core.Style, translation core.AnimatedNode) core.Style {
	if translation == nil {
		return s
	}
	var out core.AnimatedStyle
	if s.Animated != nil {
		out = *s.Animated
	}
	if e.opts.horizontal {
		out.TranslateX = translation
	} else {
		out.TranslateY = translation
	}
	s.Animated = &out
	return s
}
