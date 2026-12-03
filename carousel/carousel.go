// Package carousel is a headless, unstyled carousel component: a Root
// holding page and autoplay state, a Content scrolling the slides, Item
// slides, Previous and Next buttons, an IndicatorGroup tablist of
// Indicator tabs, and a PlayToggle button.
//
//	carousel.Root{View: core.View{Label: "Featured"}, Autoplay: true, Loop: true,
//		Children: []core.Node{
//			carousel.Content{View: core.View{Class: "w-full h-48", Children: slides}},
//			carousel.Previous{View: core.View{Label: "Previous"}},
//			carousel.Next{View: core.View{Label: "Next"}},
//			carousel.PlayToggle{View: core.View{}},
//			carousel.IndicatorGroup{View: core.View{Label: "Slides"}, Children: indicators},
//		}}
//
// The Root is a base.Carousel and the Content its base.CarouselContent: a
// native scroll view along the axis that snaps to the pages, so a swipe,
// a fling, the wheel and the touchpad follow the platform. A Viewport
// around the Content is optional: it sizes and clips it, the Content
// filling it.
//
// SlidesPerPage moves that many slides a page (1 when 0), each sized to
// that share of the Content unless its style sizes it, or with
// SlidesPerPageAuto as many as fit the Content by their own sizes. Align
// rests a page at the start, center or end of the Content. Loop goes
// around the ends; SkipSnaps lets a fling carry past several pages;
// DragFree lets a drag and its momentum rest anywhere, the page nearest
// selected.
//
// Autoplay advances on AutoplayInterval (4s by default) and pauses while
// the pointer hovers the Root, keyboard focus is inside it, the user drags
// the Content, or the window is hidden or inactive. Autoplay never runs
// when the system requests reduced motion, and stops at the last page
// unless the carousel loops.
//
// Every Item is a RoleGroup labelled "N of M"; off-screen slides are inert
// (AccessibilityElementsHidden and PointerEventsNone). StateOf exposes
// reactive Progress, Page, PageCount, Offset, Playing, Paused and Dragging
// signals.
//
// Every Item renders base.CarouselItem and every button base.Button. Every
// part shows its slot ("carousel", "carousel-viewport", "carousel-content",
// "carousel-item", "carousel-previous", "carousel-next",
// "carousel-indicator-group", "carousel-indicator", "carousel-play-toggle")
// and the "orientation" data state; the Root shows "dragging", "playing",
// "paused", "can-previous" and "can-next", an Item "active" or "inert" and
// "selected", buttons "disabled", an Indicator "selected" and the
// PlayToggle "playing" and "paused". base's scroll view takes no class
// function, so the Content's View.ClassFunc is not used: style its states
// with its Class.
//
// Root registers a "carousel" component with the active agent.Bridge,
// exposing "page", "pageCount", "slideCount", "progress", "playing",
// "paused", "loop", "orientation", its slide Items, and "setPage", "next",
// "previous", "play", "pause" and "togglePlay" actions.
package carousel

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// ReasonAutoplay is a page change triggered by the autoplay timer.
var ReasonAutoplay = behavior.NewReason("autoplay")

// SlidesPerPageAuto makes each page as many slides as fit the Content by
// their own sizes.
const SlidesPerPageAuto = -1

const defaultAutoplayInterval = 4 * time.Second

// epsilon is how far apart two offsets may be and still be one snap
// point, as base.Carousel's.
const epsilon = 0.5

// Align positions the active slide within the Content.
type Align uint8

const (
	AlignStart Align = iota
	AlignCenter
	AlignEnd
)

// String returns "start", "center" or "end".
func (a Align) String() string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignEnd:
		return "end"
	default:
		return "start"
	}
}

// Root owns the carousel's page state, autoplay lifecycle and
// accessibility contracts.
type Root struct {
	View core.View
	// Orientation is the slide axis; primitive.Horizontal by default.
	Orientation primitive.Orientation
	// Page makes the 0-based page index controlled; OnPageChange must store it.
	Page func() int
	// DefaultPage is the initial 0-based page when Page is nil.
	DefaultPage int
	// OnPageChange runs before the page changes; Details.Cancel keeps the
	// current page, a drag's Content going back to it.
	OnPageChange func(page int, details *primitive.Details)
	// OnPageCommit runs after a page change is applied.
	OnPageCommit func(page int, details *primitive.Details)
	// Align places the active page at the start, center or end of the
	// Content. Read as the Root is made.
	Align Align
	// SlidesPerPage is how many slides a page moves: 1 when 0, or
	// SlidesPerPageAuto (-1) for as many as fit. Read as the Root is made.
	SlidesPerPage int
	// Loop wraps past the first and last pages. Read as the Root is made.
	Loop bool
	// SkipSnaps allows a fast fling to skip intermediate pages. Read as
	// the Root is made.
	SkipSnaps bool
	// DragFree lets a drag rest anywhere instead of on a page. Read as the
	// Root is made.
	DragFree bool
	// Autoplay starts playing: advancing a page every AutoplayInterval.
	Autoplay bool
	// AutoplayInterval is the delay between automatic advances; 4s when 0.
	AutoplayInterval time.Duration
	// Playing makes the autoplay toggle controlled; OnPlayingChange must
	// store it. When nil, defaults to Autoplay.
	Playing func() bool
	// OnPlayingChange runs before the playing state changes.
	OnPlayingChange func(playing bool, details *primitive.Details)
	// Disabled stops navigation, dragging and autoplay.
	Disabled func() bool
	// ReadOnly stops page changes while keeping controls focusable.
	ReadOnly func() bool
	// Controller, when set, exposes the carousel API outside the tree.
	Controller *Controller
}

// State is the reactive state of a carousel, read inside Root via StateOf.
type State interface {
	Page() int
	PageCount() int
	SlideCount() int
	// Progress returns the continuous scroll progress from 0 to 1.
	Progress() float64
	// Offset returns how far the Content has scrolled from the first
	// page's rest, in points along the main axis.
	Offset() core.Points
	CanPrevious() bool
	CanNext() bool
	// Playing reports whether autoplay is enabled by the user or config.
	Playing() bool
	// Paused reports whether autoplay is currently paused (hover, focus,
	// a drag, hidden/inactive window, or reduced motion).
	Paused() bool
	// Autoplaying reports whether the autoplay timer is actively running.
	Autoplaying() bool
	Dragging() bool
	// Settling reports whether the Content is still moving to the page
	// shown after the user let it go.
	Settling() bool
}

type slideRecord struct {
	ref    *core.Ref
	label  func() string
	origin float64
	length float64
	sized  bool
}

// scrolled is what the Content's scroll view last reported.
type scrolled struct {
	content, viewport, offset float64
	known                     bool
}

// track mirrors base.Carousel's: where the pages rest. base keeps it to
// itself, and nsgo-ui's pages are its distinct snap points.
type track struct {
	ready bool
	// snaps are each slide's snap offset; origin what the scroll offset
	// adds to them; period a seamless loop's, 0 otherwise.
	snaps          []float64
	origin, period float64
	// pages are each page's first slide; firstAt each slide's page's.
	pages, firstAt []int
}

func tracksEqual(a, b track) bool {
	return a.ready == b.ready && a.origin == b.origin && a.period == b.period &&
		slices.Equal(a.snaps, b.snaps) && slices.Equal(a.pages, b.pages) && slices.Equal(a.firstAt, b.firstAt)
}

type rootCtx struct {
	cx        *core.Scope
	opts      Root
	comp      *primitive.Component
	page      *primitive.State[int]
	playing   *primitive.State[bool]
	roving    *behavior.RovingFocus
	state     *base.CarouselState
	rootRef   *core.Ref
	slides    []*slideRecord
	changed   *core.Signal[int]
	layoutSeq *core.Signal[int]
	vpSize    *core.Signal[core.Size]
	scroll    *core.Signal[scrolled]
	track     *core.Memo[track]
	hovering  *core.Signal[bool]
	focused   *core.Signal[bool]
	// reason is what moves the carousel through its State, for the change
	// base asks about; 0 for base's own.
	reason behavior.Reason
	// moved says the last change base asked about went through.
	moved bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/carousel.Root", nil)

// viewportKey marks a Content inside a Viewport, which it fills.
var viewportKey = core.NewKey[bool]("nsgo-ui/carousel.Viewport", false)

func useRoot(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("carousel." + part + " must be rendered inside carousel.Root")
	}
	return r
}

// StateOf returns the reactive State of the carousel cx renders in.
func StateOf(cx *core.Scope) State { return useRoot(cx, "StateOf") }

// orientation returns the "orientation" data state.
func (r *rootCtx) orientation() string {
	return primitive.DataValue(primitive.DataOrientation, r.opts.Orientation.String())
}

// states returns part states showing the data states fn returns, after
// the orientation.
func (r *rootCtx) states(fn func() []string) func() core.PartStates {
	return primitive.DataStates(func() []string {
		data := []string{r.orientation()}
		if fn != nil {
			data = append(data, fn()...)
		}
		return data
	})
}

// button renders v, part's, as a base.Button with role.
func (r *rootCtx) button(cx *core.Scope, v core.View, part string, role core.Role) core.View {
	if v.Role == core.RoleNone {
		v.Role = role
	}
	v.PartStates = primitive.MergeStates(primitive.SlotStates(primitive.Slot("carousel", part)), v.PartStates)
	return primitive.Button(cx, v)
}

// disabledData returns DataDisabled while disabled is true.
func disabledData(disabled func() bool) func() []string {
	return func() []string {
		if disabled != nil && disabled() {
			return []string{primitive.DataDisabled}
		}
		return nil
	}
}

func (r *rootCtx) horizontal() bool { return r.opts.Orientation == primitive.Horizontal }

func (r *rootCtx) axisLen(sz core.Size) core.Points {
	if r.horizontal() {
		return sz.Width
	}
	return sz.Height
}

// perPage is how many slides a page moves, 0 for as many as fit.
func (r *rootCtx) perPage() int {
	if r.opts.SlidesPerPage == SlidesPerPageAuto {
		return 0
	}
	return max(r.opts.SlidesPerPage, 1)
}

func (r *rootCtx) sortedSlides() []*slideRecord {
	r.changed.Get()
	slices.SortStableFunc(r.slides, func(a, b *slideRecord) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return r.slides
}

func (r *rootCtx) addSlide(cx *core.Scope, rec *slideRecord) {
	r.slides = append(r.slides, rec)
	cx.Untrack(func() { r.changed.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		r.slides = slices.DeleteFunc(r.slides, func(s *slideRecord) bool { return s == rec })
		cx.Untrack(func() { r.changed.Update(func(n int) int { return n + 1 }) })
	})
}

func (r *rootCtx) slideIndex(ref *core.Ref) (int, int) {
	slides := r.sortedSlides()
	for i, s := range slides {
		if s.ref == ref {
			return i, len(slides)
		}
	}
	return -1, len(slides)
}

// makeTrack is where base.Carousel rests each slide, from the slides'
// layout and the Content's, as its own track does. Tracked.
func (r *rootCtx) makeTrack() track {
	r.layoutSeq.Get()
	slides := r.sortedSlides()
	n := len(slides)
	m := r.scroll.Get()
	var t track
	frames := make([][2]float64, 0, n)
	for _, s := range slides {
		if s.sized {
			frames = append(frames, [2]float64{s.origin, s.length})
		}
	}
	if n == 0 || len(frames) != n || !m.known {
		// Until it is laid out, base steps a slide at a time; the pages
		// group SlidesPerPage of them as they will once it is.
		per := max(r.perPage(), 1)
		t.firstAt = make([]int, n)
		for i := range n {
			t.firstAt[i] = i - i%per
			if i%per == 0 {
				t.pages = append(t.pages, i)
			}
		}
		return t
	}
	slices.SortStableFunc(frames, func(a, b [2]float64) int {
		switch {
		case a[0] < b[0]:
			return -1
		case a[0] > b[0]:
			return 1
		}
		return 0
	})
	first := frames[0][0]
	last := frames[n-1]
	gap := 0.0
	if n > 1 {
		gap = math.Max(frames[1][0]-first-frames[0][1], 0)
	}
	period := last[0] + last[1] - first + gap
	widest := 0.0
	for _, f := range frames {
		widest = math.Max(widest, f[1])
	}
	seamless := r.opts.Loop && n > 1 && period+epsilon >= m.viewport+widest
	// pad is the Content's padding before the slides: a seamless loop
	// lays a period less the gap, and the gap, out before them.
	pad := first
	if seamless {
		pad = first - period
	}
	pageFirst, pageEnd := r.groups(frames, m.viewport-2*pad)
	t.ready = true
	for i := range frames {
		from, to := frames[pageFirst[i]], frames[pageEnd[i]-1]
		length := to[0] + to[1] - from[0]
		s := from[0] - first
		switch r.opts.Align {
		case AlignCenter:
			s -= (m.viewport - 2*pad - length) / 2
		case AlignEnd:
			s -= m.viewport - 2*pad - length
		}
		if !seamless {
			s = math.Min(math.Max(s, 0), math.Max(m.content-m.viewport, 0))
		}
		t.snaps = append(t.snaps, s)
	}
	if seamless {
		t.period, t.origin = period, first-pad
	}
	t.firstAt = make([]int, n)
	for i, s := range t.snaps {
		t.firstAt[i] = slices.IndexFunc(t.snaps, func(o float64) bool { return math.Abs(o-s) <= epsilon })
		if t.firstAt[i] == i {
			t.pages = append(t.pages, i)
		}
	}
	return t
}

// groups groups frames into pages as base.Carousel does: SlidesPerPage at
// a time, or as many as fit room. first is each slide's page's first, end
// past its last.
func (r *rootCtx) groups(frames [][2]float64, room float64) (first, end []int) {
	first, end = make([]int, len(frames)), make([]int, len(frames))
	per := r.perPage()
	for i := 0; i < len(frames); {
		j := min(i+max(per, 1), len(frames))
		if per == 0 {
			j = i + 1
			for j < len(frames) && frames[j][0]+frames[j][1]-frames[i][0] <= room+epsilon {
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

// slideOf is page p's first slide. Tracked.
func (r *rootCtx) slideOf(p int) int {
	pages := r.track.Get().pages
	if len(pages) == 0 {
		return 0
	}
	return pages[min(max(p, 0), len(pages)-1)]
}

// pageOf is the page slide i is on. Tracked.
func (r *rootCtx) pageOf(i int) int {
	t := r.track.Get()
	if i < 0 || i >= len(t.firstAt) {
		return 0
	}
	return max(slices.Index(t.pages, t.firstAt[i]), 0)
}

func (r *rootCtx) Page() int {
	n := r.PageCount()
	if n == 0 {
		return 0
	}
	return min(max(r.page.Get(), 0), n-1)
}

func (r *rootCtx) PageCount() int { return len(r.track.Get().pages) }

func (r *rootCtx) SlideCount() int { return len(r.sortedSlides()) }

func (r *rootCtx) Offset() core.Points { return core.Points(r.state.Offset()) }

// at is where the Content has scrolled from the first page's rest, in
// one period of a seamless loop. Tracked.
func (r *rootCtx) at() float64 {
	t := r.track.Get()
	if !t.ready {
		return 0
	}
	off := r.scroll.Get().offset - t.origin
	if t.period > 0 {
		off = math.Mod(math.Mod(off, t.period)+t.period, t.period)
	}
	return off - t.snaps[0]
}

func (r *rootCtx) Progress() float64 {
	t := r.track.Get()
	if !t.ready || len(t.pages) < 2 {
		return 0
	}
	span := t.snaps[t.pages[len(t.pages)-1]] - t.snaps[0]
	if span <= 0 {
		return 0
	}
	return min(max(r.at()/span, 0), 1)
}

func (r *rootCtx) blocked() bool { return r.comp.Disabled() || r.comp.ReadOnly() }

func (r *rootCtx) CanPrevious() bool { return !r.blocked() && r.state.CanPrevious() }

func (r *rootCtx) CanNext() bool { return !r.blocked() && r.state.CanNext() }

func (r *rootCtx) Playing() bool  { return r.playing.Get() }
func (r *rootCtx) Dragging() bool { return r.state.Dragging() }

func (r *rootCtx) Settling() bool {
	t := r.track.Get()
	if r.opts.DragFree || r.Dragging() || !t.ready {
		return false
	}
	return math.Abs(r.at()-(t.snaps[r.slideOf(r.Page())]-t.snaps[0])) > epsilon
}

func (r *rootCtx) windowHidden() bool {
	if r.cx.Env().Lifecycle() != core.LifecycleActive {
		return true
	}
	if w := r.cx.CurrentWindow(); w != nil && !w.Visible() {
		return true
	}
	return false
}

func (r *rootCtx) Paused() bool {
	if r.cx.Env().ReduceMotion() || r.blocked() {
		return true
	}
	return r.hovering.Get() || r.focused.Get() || r.Dragging() || r.windowHidden()
}

func (r *rootCtx) Autoplaying() bool {
	return r.Playing() && !r.Paused() && r.PageCount() > 1
}

// changing hears a move to slide index base is about to make, with what
// makes it, and asks the page state, reporting whether it moved.
func (r *rootCtx) changing(index int, why base.CarouselReason) bool {
	reason := r.reason
	if reason == 0 {
		switch why {
		case base.CarouselReasonDrag:
			reason = behavior.ReasonDrag
		case base.CarouselReasonKey:
			reason = behavior.ReasonKeyboard
		case base.CarouselReasonAutoplay:
			reason = ReasonAutoplay
		default:
			reason = behavior.ReasonImperative
		}
	}
	r.moved = false
	if core.Untracked(r.cx, r.blocked) {
		return false
	}
	target := core.Untracked(r.cx, func() int { return r.pageOf(index) })
	n := core.Untracked(r.cx, r.PageCount)
	if reason == ReasonAutoplay && !r.opts.Loop && target == 0 && core.Untracked(r.cx, r.Page) == n-1 {
		// Without Loop, autoplay stops at the last page.
		r.playing.Set(false, ReasonAutoplay)
		return false
	}
	changed := r.page.Set(target, reason)
	if !changed && r.page.Peek() != target {
		return false
	}
	r.moved = true
	if changed && reason != ReasonAutoplay {
		behavior.Announce(r.cx, fmt.Sprintf("Slide %d of %d", target+1, n), behavior.Polite)
	}
	return true
}

// goTo moves to page target for reason, reporting whether it moved.
func (r *rootCtx) goTo(target int, reason behavior.Reason) bool {
	if r.blocked() {
		return false
	}
	n := core.Untracked(r.cx, r.PageCount)
	if n == 0 {
		return false
	}
	if r.opts.Loop {
		target = ((target % n) + n) % n
	} else {
		target = min(max(target, 0), n-1)
	}
	if target == r.page.Peek() {
		return false
	}
	return r.move(reason, func() { r.state.GoTo(core.Untracked(r.cx, func() int { return r.slideOf(target) })) })
}

// step moves a page back or on for reason, reporting whether it moved.
func (r *rootCtx) step(delta int, reason behavior.Reason) bool {
	if r.blocked() {
		return false
	}
	if delta < 0 {
		return r.move(reason, r.state.Previous)
	}
	return r.move(reason, r.state.Next)
}

// move makes base move through its State for reason.
func (r *rootCtx) move(reason behavior.Reason, fn func()) bool {
	r.reason, r.moved = reason, false
	defer func() { r.reason = 0 }()
	fn()
	return r.moved
}

// slideVisible reports whether slide idx shows in the Content: where it
// scrolled while the user drags it or after a free drag, else where the
// page shown rests. Tracked.
func (r *rootCtx) slideVisible(idx int, rec *slideRecord) bool {
	t := r.track.Get()
	m := r.scroll.Get()
	if !t.ready || m.viewport <= 0 || !rec.sized {
		return idx >= 0 && r.pageOf(idx) == r.Page()
	}
	off := m.offset
	if !r.opts.DragFree && !r.Dragging() {
		off = t.snaps[r.slideOf(r.Page())] + t.origin
	}
	shifts := []float64{0}
	if t.period > 0 {
		shifts = []float64{-t.period, 0, t.period}
	}
	for _, k := range shifts {
		start := rec.origin + k
		if math.Min(start+rec.length, off+m.viewport)-math.Max(start, off) > 1 {
			return true
		}
	}
	return false
}

// autoplay is the interval base.Carousel's Autoplay waits, 0 while
// nsgo-ui's rules pause it. Tracked.
func (r *rootCtx) autoplay() time.Duration {
	if r.cx.Env().ReduceMotion() || r.blocked() || r.focused.Get() || r.windowHidden() {
		return 0
	}
	if r.opts.AutoplayInterval > 0 {
		return r.opts.AutoplayInterval
	}
	return defaultAutoplayInterval
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	disabled := primitive.Any(c.Disabled, v.Disabled)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "carousel",
		Slot:      primitive.Slot("carousel", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  disabled,
		ReadOnly:  c.ReadOnly,
		Closed:    true,
	})

	pageState := primitive.NewState(cx, primitive.StateOptions[int]{
		Value:    c.Page,
		Default:  c.DefaultPage,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: c.OnPageChange,
		OnCommit: c.OnPageCommit,
	})
	playingState := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    c.Playing,
		Default:  c.Autoplay,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: c.OnPlayingChange,
	})

	r := &rootCtx{
		cx:        cx,
		opts:      c,
		comp:      comp,
		page:      pageState,
		playing:   playingState,
		state:     base.NewCarouselState(cx),
		rootRef:   v.Ref,
		changed:   core.NewSignal(cx, 0),
		layoutSeq: core.NewSignal(cx, 0),
		vpSize:    core.NewSignal(cx, core.Size{}),
		scroll:    core.NewSignal(cx, scrolled{}),
		hovering:  core.NewSignal(cx, false),
		focused:   core.NewSignal(cx, false),
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     c.Orientation.Axis(),
			HomeKeys: true,
			NoWrap:   !c.Loop,
		}),
	}
	r.track = core.NewMemoFunc(cx, r.makeTrack, tracksEqual)

	comp.SetState(func() map[string]any {
		return map[string]any{
			"page":        r.Page(),
			"pageCount":   r.PageCount(),
			"slideCount":  r.SlideCount(),
			"progress":    math.Round(r.Progress()*1000) / 1000,
			"playing":     r.Playing(),
			"paused":      r.Paused(),
			"loop":        c.Loop,
			"orientation": c.Orientation.String(),
		}
	})
	comp.SetItems(func() []agent.Item {
		slides := r.sortedSlides()
		out := make([]agent.Item, len(slides))
		for i, s := range slides {
			lbl := s.label()
			if lbl == "" {
				lbl = fmt.Sprintf("Slide %d", i+1)
			}
			out[i] = agent.Item{
				Value: fmt.Sprintf("%d", i),
				Label: lbl,
			}
		}
		return out
	})
	comp.Action("setPage", func(args []any) (any, error) {
		f, err := primitive.ArgFloat(args, "setPage")
		if err != nil {
			return nil, err
		}
		idx := int(math.Round(f))
		n := core.Untracked(cx, r.PageCount)
		if !c.Loop && (idx < 0 || idx >= n) {
			return nil, fmt.Errorf("page %d out of range [0, %d)", idx, n)
		}
		if err := primitive.Blocked(comp, pageState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if idx == r.page.Peek() {
			return nil, nil
		}
		if !r.goTo(idx, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("next", func([]any) (any, error) {
		if err := primitive.Blocked(comp, pageState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if !r.step(1, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("previous", func([]any) (any, error) {
		if err := primitive.Blocked(comp, pageState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if !r.step(-1, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("play", func([]any) (any, error) {
		if err := primitive.Blocked(comp, playingState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.playing.Set(true, behavior.ReasonImperative)
		return nil, nil
	})
	comp.Action("pause", func([]any) (any, error) {
		if err := primitive.Blocked(comp, playingState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.playing.Set(false, behavior.ReasonImperative)
		return nil, nil
	})
	comp.Action("togglePlay", func([]any) (any, error) {
		if err := primitive.Blocked(comp, playingState, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.playing.Set(!r.playing.Peek(), behavior.ReasonImperative)
		return nil, nil
	})
	comp.OnReveal(func(target string) bool {
		slides := core.Untracked(cx, r.sortedSlides)
		for i := range slides {
			if comp.Contains(fmt.Sprintf("%d", i), target) {
				r.goTo(core.Untracked(cx, func() int { return r.pageOf(i) }), behavior.ReasonImperative)
				return true
			}
		}
		return false
	})

	c.Controller.attach(cx, r)
	rootKey.Provide(cx, r)

	v = comp.Root(v)
	enter, leave := v.OnMouseEnter, v.OnMouseLeave
	v.OnMouseEnter = func(ev core.MouseEvent) {
		r.hovering.Set(true)
		if enter != nil {
			enter(ev)
		}
	}
	v.OnMouseLeave = func(ev core.MouseEvent) {
		r.hovering.Set(false)
		if leave != nil {
			leave(ev)
		}
	}
	v.OnFocusIn = primitive.Chain0(v.OnFocusIn, func() { r.focused.Set(true) })
	v.OnFocusOut = primitive.Chain0(v.OnFocusOut, func() { r.focused.Set(false) })
	axis := base.Horizontal
	if c.Orientation == primitive.Vertical {
		axis = base.Vertical
	}
	root := primitive.Adopt(cx, base.Carousel{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		// The page is nsgo-ui's, its first slide what base shows.
		Index:         func() int { return r.slideOf(r.Page()) },
		Axis:          axis,
		Looping:       c.Loop,
		SlidesPerPage: max(c.SlidesPerPage, 1),
		FitPages:      c.SlidesPerPage == SlidesPerPageAuto,
		Align:         base.CarouselAlign(c.Align),
		DragFree:      c.DragFree,
		SkipSnaps:     c.SkipSnaps,
		Autoplay:      r.autoplay,
		Playing:       r.playing.Get,
		State:         r.state,
		OnChanging:    r.changing,
		Class:         v.Class,
		Style:         v.Style,
		StyleFunc:     v.StyleFunc,
		Children:      v.Children,
		Label:         v.Label,
		TestID:        v.TestID,
		OnLayout:      v.OnLayout,
		Tooltip:       v.Tooltip,
	}, v)
	return primitive.Part{
		Role: core.RoleRegion,
		PartStates: func() core.PartStates {
			data := []string{r.orientation()}
			if r.Dragging() {
				data = append(data, "dragging")
			}
			if r.Playing() {
				data = append(data, "playing")
			}
			if r.Paused() {
				data = append(data, "paused")
			}
			if r.CanPrevious() {
				data = append(data, "can-previous")
			}
			if r.CanNext() {
				data = append(data, "can-next")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(root)
}

// Viewport sizes and clips the Content, which fills it. It is optional:
// the Content is the carousel's scroll view, sized by its own style
// without one.
type Viewport struct {
	View core.View
}

// Render implements core.Node.
func (vp Viewport) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Viewport")
	viewportKey.Provide(cx, true)
	v := vp.View
	ownStyle, ownStyleFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := ownStyle
		if ownStyleFunc != nil {
			s = s.Merge(ownStyleFunc())
		}
		if s.Overflow == 0 {
			s.Overflow = core.Hidden
		}
		return s
	}
	return primitive.Part{
		Slot:    primitive.Slot("carousel", "viewport"),
		NoFocus: true,
		PartStates: func() core.PartStates {
			data := []string{r.orientation()}
			if r.Dragging() {
				data = append(data, "dragging")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

// Content is the carousel's scroll view, base.CarouselContent: a native
// scroll view along Orientation with no scroll bar holding the Item
// slides, which snaps to the pages. Its class and style size it and lay
// the slides out: a gap between them, padding that shows a peek of the
// slides beside the page shown. Its View.ClassFunc is not used.
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Content")
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	fill := viewportKey.Use(cx)
	ownStyle, ownStyleFunc := v.Style, v.StyleFunc
	style := func() core.Style {
		s := ownStyle
		if ownStyleFunc != nil {
			s = s.Merge(ownStyleFunc())
		}
		if fill && s.FlexGrow == 0 {
			s.FlexGrow = 1
		}
		if r.blocked() {
			s.PointerEvents = core.PointerEventsNone
		}
		return s
	}
	onLayout := v.OnLayout
	node := base.CarouselContent{
		Ref: v.Ref, Class: v.Class, StyleFunc: style, Children: v.Children, TestID: v.TestID,
		OnLayout: func(b core.Bounds) {
			r.vpSize.Set(b.Size)
			if onLayout != nil {
				onLayout(b)
			}
		},
	}.Render(cx)
	scroll, ok := node.(core.Scroll)
	if !ok {
		return node
	}
	cx.WatchScroll(func() *core.Ref { return v.Ref }, func(e core.ScrollEvent) {
		m := scrolled{content: float64(e.ContentSize.Width), viewport: float64(e.Size.Width), offset: float64(e.Offset.X), known: true}
		if !r.horizontal() {
			m = scrolled{content: float64(e.ContentSize.Height), viewport: float64(e.Size.Height), offset: float64(e.Offset.Y), known: true}
		}
		r.scroll.Set(m)
	})
	scroll.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("carousel", "content")), func() core.PartStates {
		data := []string{r.orientation()}
		if r.Dragging() {
			data = append(data, "dragging")
		}
		return core.PartStates{Data: data}
	}), v.PartStates)
	return scroll
}

// Item is one slide inside Content. It has RoleGroup, identifies itself as
// "N of M" to assistive technology, and is inert (ElementsHidden and
// PointerEventsNone) while off-screen.
type Item struct {
	View core.View
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Item")
	v := it.View
	v.Ref = primitive.RefOr(v.Ref)
	customLabel := v.Label
	customLabelFunc := v.LabelFunc

	rec := &slideRecord{
		ref:   v.Ref,
		label: primitive.LabelOf(v, ""),
	}
	r.addSlide(cx, rec)

	indexOf := func() (int, int) { return r.slideIndex(v.Ref) }
	visible := func() bool {
		idx, _ := indexOf()
		if idx < 0 {
			return false
		}
		return r.slideVisible(idx, rec)
	}

	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		orig, length := float64(b.Origin.X), float64(b.Size.Width)
		if !r.horizontal() {
			orig, length = float64(b.Origin.Y), float64(b.Size.Height)
		}
		sized := length > 0
		if rec.origin != orig || rec.length != length || rec.sized != sized {
			rec.origin, rec.length, rec.sized = orig, length, sized
			r.layoutSeq.Update(func(n int) int { return n + 1 })
		}
		if onLayout != nil {
			onLayout(b)
		}
	}

	ownStyle, ownStyleFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := ownStyle
		if ownStyleFunc != nil {
			s = s.Merge(ownStyleFunc())
		}
		s.FlexShrink = core.NoShrink
		if per := r.perPage(); per > 0 {
			vp := r.axisLen(r.vpSize.Get())
			if vp > 0 {
				slot := core.Pt(vp / core.Points(per))
				if r.horizontal() && s.Width == (core.Length{}) {
					s.Width = slot
				} else if !r.horizontal() && s.Height == (core.Length{}) {
					s.Height = slot
				}
			}
		}
		if !visible() {
			s.PointerEvents = core.PointerEventsNone
		}
		return s
	}

	v.Label = ""
	v.LabelFunc = func() string {
		idx, total := indexOf()
		pos := fmt.Sprintf("%d of %d", idx+1, total)
		label := customLabel
		if customLabelFunc != nil {
			label = customLabelFunc()
		}
		if label != "" {
			return fmt.Sprintf("%s, %s", label, pos)
		}
		return pos
	}

	// Register this slide as a revealable region for agents.
	var idx int
	cx.Untrack(func() { idx, _ = indexOf() })
	if idx >= 0 {
		r.comp.Region(cx, fmt.Sprintf("%d", idx), visible)
	}

	v = primitive.Adopt(cx, base.CarouselItem{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		Label: v.Label, TestID: v.TestID, Tooltip: v.Tooltip,
	}, v)
	return primitive.Part{
		Slot:   primitive.Slot("carousel", "item"),
		Role:   core.RoleGroup,
		Hidden: func() bool { return !visible() },
		PartStates: func() core.PartStates {
			idx, _ := indexOf()
			selected := idx >= 0 && r.pageOf(idx) == r.Page()
			data := []string{r.orientation(), "inert"}
			if visible() {
				data[1] = "active"
			}
			if selected {
				data = append(data, primitive.DataSelected)
			}
			return core.PartStates{Selected: selected, Data: data}
		},
	}.Bind(v)
}

// Previous steps the carousel to the previous page.
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (p Previous) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Previous")
	v := p.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Previous slide"
	}
	disabled := primitive.Any(func() bool { return !r.CanPrevious() }, v.Disabled)
	return primitive.Part{
		Scope:      cx,
		Disabled:   disabled,
		PartStates: r.states(disabledData(disabled)),
		OnPress:    func(core.PressEvent) { r.step(-1, behavior.ReasonDecrementPress) },
	}.Bind(r.button(cx, v, "previous", core.RoleButton))
}

// Next steps the carousel to the next page.
type Next struct {
	View core.View
}

// Render implements core.Node.
func (n Next) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Next")
	v := n.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Next slide"
	}
	disabled := primitive.Any(func() bool { return !r.CanNext() }, v.Disabled)
	return primitive.Part{
		Scope:      cx,
		Disabled:   disabled,
		PartStates: r.states(disabledData(disabled)),
		OnPress:    func(core.PressEvent) { r.step(1, behavior.ReasonIncrementPress) },
	}.Bind(r.button(cx, v, "next", core.RoleButton))
}

// IndicatorGroup is a RoleTabList holding Indicator tabs, sharing a single
// Tab stop navigated with arrow keys, Home and End.
type IndicatorGroup struct {
	View core.View
}

// Render implements core.Node.
func (g IndicatorGroup) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "IndicatorGroup")
	v := g.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = func() string {
			if lbl := r.comp.Label(); lbl != "" {
				return lbl + " slides"
			}
			return "Slides"
		}
	}
	v = primitive.Part{Slot: primitive.Slot("carousel", "indicator-group"), Role: core.RoleTabList, PartStates: r.states(nil)}.Bind(v)
	v.Children = append(slices.Clone(v.Children), r.roving.Keys())
	return v
}

// Indicator is a RoleTab inside IndicatorGroup selecting Page (0-based).
type Indicator struct {
	View core.View
	Page int
}

// Render implements core.Node.
func (ind Indicator) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Indicator")
	selected := func() bool { return r.Page() == ind.Page }
	v := ind.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = func() string {
			return fmt.Sprintf("Slide %d of %d", ind.Page+1, max(r.PageCount(), 1))
		}
	}
	disabled := primitive.Any(r.comp.Disabled, v.Disabled)
	v = primitive.Part{
		Scope:    cx,
		Selected: selected,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		PartStates: r.states(func() []string {
			data := disabledData(disabled)()
			if selected() {
				data = append(data, primitive.DataSelected)
			}
			return data
		}),
		OnPress: func(core.PressEvent) { r.goTo(ind.Page, behavior.ReasonItemPress) },
	}.Bind(r.button(cx, v, "indicator", core.RoleTab))
	return r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: primitive.Any(r.comp.Disabled, v.Disabled),
		Activate: func() { r.goTo(ind.Page, behavior.ReasonListNavigation) },
	})
}

// PlayToggle is a toggle button starting or pausing autoplay.
type PlayToggle struct {
	View core.View
}

// Render implements core.Node.
func (p PlayToggle) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "PlayToggle")
	v := p.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = func() string {
			if r.Playing() {
				return "Pause slideshow"
			}
			return "Play slideshow"
		}
	}
	disabled := primitive.Any(r.comp.Disabled, v.Disabled)
	return primitive.Part{
		Scope:    cx,
		Pressed:  r.Playing,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		PartStates: r.states(func() []string {
			data := disabledData(disabled)()
			if r.Playing() {
				data = append(data, "playing")
			}
			if r.Paused() {
				data = append(data, "paused")
			}
			return data
		}),
		OnPress: func(core.PressEvent) {
			r.playing.Set(!r.playing.Peek(), behavior.ReasonTriggerPress)
		},
	}.Bind(r.button(cx, v, "play-toggle", core.RoleButton))
}

// Controller exposes a carousel to code outside its tree.
type Controller struct {
	root primitive.Controller[*rootCtx]
}

// NewController returns a Controller to pass in Root.Controller.
func NewController() *Controller { return &Controller{} }

func (c *Controller) attach(cx *core.Scope, r *rootCtx) {
	if c != nil {
		c.root.Attach(cx, r)
	}
}

func (c *Controller) get() (*rootCtx, error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	if r, ok := c.root.API(); ok {
		return r, nil
	}
	return nil, primitive.ErrNotMounted
}

// Page returns the current 0-based page.
func (c *Controller) Page() (int, error) {
	r, err := c.get()
	if err != nil {
		return 0, err
	}
	return core.Untracked(r.cx, r.Page), nil
}

// GoTo moves to page for ReasonImperative.
func (c *Controller) GoTo(page int) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if err := primitive.Blocked(r.comp, r.page, behavior.ReasonImperative); err != nil {
		return err
	}
	if !r.goTo(page, behavior.ReasonImperative) && r.page.Peek() != page {
		return primitive.ErrCanceled
	}
	return nil
}

// Next advances one page.
func (c *Controller) Next() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if err := primitive.Blocked(r.comp, r.page, behavior.ReasonImperative); err != nil {
		return err
	}
	r.step(1, behavior.ReasonImperative)
	return nil
}

// Previous moves back one page.
func (c *Controller) Previous() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if err := primitive.Blocked(r.comp, r.page, behavior.ReasonImperative); err != nil {
		return err
	}
	r.step(-1, behavior.ReasonImperative)
	return nil
}

// Play starts autoplay.
func (c *Controller) Play() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.playing.Set(true, behavior.ReasonImperative)
	return nil
}

// Pause stops autoplay.
func (c *Controller) Pause() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.playing.Set(false, behavior.ReasonImperative)
	return nil
}
