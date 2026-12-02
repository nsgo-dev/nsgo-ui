// Package carousel is a headless, unstyled carousel component: a Root
// holding page and autoplay state, a Viewport clipping and handling drag and
// fling gestures, a Content track translating along the axis, Item slides,
// Previous and Next buttons, an IndicatorGroup tablist of Indicator tabs,
// and a PlayToggle button.
//
//	carousel.Root{View: core.View{Label: "Featured"}, Autoplay: true, Loop: true,
//		Children: []core.Node{
//			carousel.Viewport{View: core.View{Class: "w-full h-48"}, Children: []core.Node{
//				carousel.Content{View: core.View{Children: slides}},
//			}},
//			carousel.Previous{View: core.View{Label: "Previous"}},
//			carousel.Next{View: core.View{Label: "Next"}},
//			carousel.PlayToggle{View: core.View{}},
//			carousel.IndicatorGroup{View: core.View{Label: "Slides"}, Children: indicators},
//		}}
//
// SlidesPerPage controls how many slides fit in the viewport (1 when 0, or
// SlidesPerPageAuto to measure each slide's own size). Align places the
// active slide at the start, center or end of the viewport. Loop wraps past
// the first and last pages; SkipSnaps lets a fast fling skip intermediate
// snap points; DragFree coasts freely with inertia without snapping.
//
// Autoplay advances on AutoplayInterval (4s by default) and automatically
// pauses while the pointer hovers the Root, keyboard focus is inside it, a
// finger or pointer is down on the viewport, or the window is hidden or
// inactive. Autoplay never runs when the system requests reduced motion.
//
// Every Item is a RoleGroup labelled "N of M"; off-screen slides are inert
// (AccessibilityElementsHidden and PointerEventsNone). StateOf exposes
// reactive Progress, Page, PageCount, Offset, Playing, Paused and Dragging
// signals.
//
// Every Item renders base.CarouselItem and every button base.Button, which
// give them their roles, labels and hooks; the Root, Viewport and Content
// keep nsgo-ui's track and gestures: base.Carousel reports a change with
// neither its reason nor a way to cancel it while it is made, gives no
// offset or progress, cannot measure each slide for its pages, and its
// autoplay is not a state the app controls. Every part shows its slot ("carousel", "carousel-viewport",
// "carousel-content", "carousel-item", "carousel-previous",
// "carousel-next", "carousel-indicator-group", "carousel-indicator",
// "carousel-play-toggle") and the "orientation" data state; the Root shows
// "dragging", "playing", "paused", "can-previous" and "can-next", an Item
// "active" or "inert" and "selected", buttons "disabled", an Indicator
// "selected" and the PlayToggle "playing" and "paused".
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

// SlidesPerPageAuto measures each slide's own size to determine pages and
// snap positions.
const SlidesPerPageAuto = -1

const defaultAutoplayInterval = 4 * time.Second

// Align positions the active slide within the Viewport.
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

// Root owns the carousel's page state, autoplay lifecycle, gesture physics
// and accessibility contracts.
type Root struct {
	View core.View
	// Orientation is the slide axis; primitive.Horizontal by default.
	Orientation primitive.Orientation
	// Page makes the 0-based page index controlled; OnPageChange must store it.
	Page func() int
	// DefaultPage is the initial 0-based page when Page is nil.
	DefaultPage int
	// OnPageChange runs before the page changes; Details.Cancel keeps the
	// current page.
	OnPageChange func(page int, details *primitive.Details)
	// OnPageCommit runs after a page change is applied.
	OnPageCommit func(page int, details *primitive.Details)
	// Align places the active slide at the start, center or end of the
	// viewport.
	Align Align
	// SlidesPerPage is how many slides show per page: 1 when 0, or
	// SlidesPerPageAuto (-1) to use each slide's measured size.
	SlidesPerPage int
	// Loop wraps past the first and last pages.
	Loop bool
	// SkipSnaps allows a fast fling to skip intermediate snap points.
	SkipSnaps bool
	// DragFree lets the viewport coast freely with inertia instead of
	// snapping to a page boundary.
	DragFree bool
	// Autoplay enables automatic page advancement on AutoplayInterval.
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
	// Offset returns the current track offset in points along the main axis.
	Offset() core.Points
	CanPrevious() bool
	CanNext() bool
	// Playing reports whether autoplay is enabled by the user or config.
	Playing() bool
	// Paused reports whether autoplay is currently paused (hover, focus,
	// touch/pointer down, hidden/inactive window, or reduced motion).
	Paused() bool
	// Autoplaying reports whether the autoplay timer is actively running.
	Autoplaying() bool
	Dragging() bool
	Settling() bool
}

type slideRecord struct {
	ref    *core.Ref
	label  func() string
	origin core.Points
	length core.Points
	sized  bool
}

type rootCtx struct {
	cx        *core.Scope
	opts      Root
	comp      *primitive.Component
	page      *primitive.State[int]
	playing   *primitive.State[bool]
	roving    *behavior.RovingFocus
	rootRef   *core.Ref
	slides    []*slideRecord
	changed   *core.Signal[int]
	layoutSeq *core.Signal[int]
	vpSize    *core.Signal[core.Size]
	ctSize    *core.Signal[core.Size]
	offset    *core.Signal[core.Points]
	dragging  *core.Signal[bool]
	settling  *core.Signal[bool]
	hovering  *core.Signal[bool]
	focused   *core.Signal[bool]
	pressed   *core.Signal[bool]
	stopAnim  func()
	// dragActive suppresses syncing offset back to snap while dragging or
	// free-coasting.
	dragFreeAt bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/carousel.Root", nil)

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

func (r *rootCtx) perPage() int {
	if r.opts.SlidesPerPage == SlidesPerPageAuto {
		return 0
	}
	if r.opts.SlidesPerPage <= 0 {
		return 1
	}
	return r.opts.SlidesPerPage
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

// totalLen returns the total content length along the main axis, using the
// largest of measured Content size, measured slide extents, and fixed slide
// sizes so a viewport-constrained Content still computes accurate snaps.
func (r *rootCtx) totalLen(slides []*slideRecord, vp core.Points) core.Points {
	r.layoutSeq.Get()
	total := r.axisLen(r.ctSize.Get())
	for _, s := range slides {
		if s.sized {
			if end := s.origin + s.length; end > total {
				total = end
			}
		}
	}
	if per := r.perPage(); per > 0 && vp > 0 {
		if est := vp / core.Points(per) * core.Points(len(slides)); est > total {
			total = est
		}
	}
	return total
}

// snaps returns the track offset for each page. Tracked.
func (r *rootCtx) snaps() []core.Points {
	slides := r.sortedSlides()
	n := len(slides)
	if n == 0 {
		return nil
	}
	vp := r.axisLen(r.vpSize.Get())
	ct := r.totalLen(slides, vp)
	maxOff := max(ct-vp, 0)

	if per := r.perPage(); per > 0 {
		pages := max(n-per+1, 1)
		out := make([]core.Points, pages)
		if vp <= 0 {
			return out
		}
		slideLen := vp / core.Points(per)
		for i := range pages {
			start := core.Points(i) * slideLen
			if i < n && slides[i].sized {
				start = slides[i].origin
			}
			out[i] = r.alignOffset(start, slideLen, vp, maxOff)
		}
		return out
	}

	// SlidesPerPageAuto: build snaps from measured slide origins.
	if vp <= 0 {
		return make([]core.Points, n)
	}
	var out []core.Points
	for _, s := range slides {
		if !s.sized {
			out = append(out, 0)
			continue
		}
		off := r.alignOffset(s.origin, s.length, vp, maxOff)
		if len(out) > 0 && math.Abs(float64(off-out[len(out)-1])) < 0.5 {
			continue
		}
		out = append(out, off)
	}
	if len(out) == 0 {
		return []core.Points{0}
	}
	return out
}

func (r *rootCtx) alignOffset(origin, length, vp, maxOff core.Points) core.Points {
	var off core.Points
	switch r.opts.Align {
	case AlignCenter:
		off = origin - (vp-length)/2
	case AlignEnd:
		off = origin - (vp - length)
	default:
		off = origin
	}
	return min(max(off, 0), maxOff)
}

func (r *rootCtx) maxOffset() core.Points {
	vp := r.axisLen(r.vpSize.Get())
	ct := r.totalLen(r.sortedSlides(), vp)
	if ct > vp {
		return ct - vp
	}
	snaps := r.snaps()
	if len(snaps) == 0 {
		return 0
	}
	return snaps[len(snaps)-1]
}

func (r *rootCtx) Page() int {
	n := r.PageCount()
	if n == 0 {
		return 0
	}
	p := r.page.Get()
	if p < 0 {
		return 0
	}
	if p >= n {
		return n - 1
	}
	return p
}

func (r *rootCtx) PageCount() int {
	return len(r.snaps())
}

func (r *rootCtx) SlideCount() int {
	return len(r.sortedSlides())
}

func (r *rootCtx) Offset() core.Points { return r.offset.Get() }

func (r *rootCtx) Progress() float64 {
	maxOff := r.maxOffset()
	if maxOff > 0 {
		return min(max(float64(r.offset.Get())/float64(maxOff), 0), 1)
	}
	n := r.PageCount()
	if n <= 1 {
		return 0
	}
	return min(max(float64(r.Page())/float64(n-1), 0), 1)
}

func (r *rootCtx) CanPrevious() bool {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return false
	}
	n := r.PageCount()
	if n <= 1 {
		return false
	}
	return r.opts.Loop || r.Page() > 0
}

func (r *rootCtx) CanNext() bool {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return false
	}
	n := r.PageCount()
	if n <= 1 {
		return false
	}
	return r.opts.Loop || r.Page() < n-1
}

func (r *rootCtx) Playing() bool  { return r.playing.Get() }
func (r *rootCtx) Dragging() bool { return r.dragging.Get() }
func (r *rootCtx) Settling() bool { return r.settling.Get() }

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
	if r.cx.Env().ReduceMotion() {
		return true
	}
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return true
	}
	return r.hovering.Get() || r.focused.Get() || r.pressed.Get() || r.dragging.Get() || r.windowHidden()
}

func (r *rootCtx) Autoplaying() bool {
	return r.Playing() && !r.Paused() && r.PageCount() > 1
}

func (r *rootCtx) goTo(target int, reason behavior.Reason, animate bool) bool {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return false
	}
	snaps := core.Untracked(r.cx, r.snaps)
	n := len(snaps)
	if n == 0 {
		return false
	}
	if r.opts.Loop {
		target = ((target % n) + n) % n
	} else {
		target = min(max(target, 0), n-1)
	}
	r.dragFreeAt = false
	changed := r.page.Set(target, reason)
	if !changed && r.page.Peek() != target {
		return false
	}
	if animate {
		r.springTo(snaps[target], 0)
	} else {
		r.stopAnimation()
		r.offset.Set(snaps[target])
	}
	if changed && reason != ReasonAutoplay {
		behavior.Announce(r.cx, fmt.Sprintf("Slide %d of %d", target+1, n), behavior.Polite)
	}
	return changed
}

func (r *rootCtx) step(delta int, reason behavior.Reason) bool {
	cur := core.Untracked(r.cx, r.Page)
	n := core.Untracked(r.cx, r.PageCount)
	if n <= 1 {
		return false
	}
	next := cur + delta
	if r.opts.Loop {
		next = ((next % n) + n) % n
	} else if next < 0 || next >= n {
		return false
	}
	return r.goTo(next, reason, true)
}

func (r *rootCtx) slideVisible(idx int, rec *slideRecord) bool {
	r.layoutSeq.Get()
	vp := r.axisLen(r.vpSize.Get())
	if vp > 0 && rec.sized && rec.length > 0 {
		off := r.offset.Get()
		if !r.dragging.Get() && !r.dragFreeAt {
			snaps := r.snaps()
			if p := r.Page(); p >= 0 && p < len(snaps) {
				off = snaps[p]
			}
		}
		start := rec.origin
		end := rec.origin + rec.length
		overlap := min(end, off+vp) - max(start, off)
		return overlap > 1
	}
	page := r.Page()
	per := r.perPage()
	if per <= 0 {
		per = 1
	}
	return idx >= page && idx < page+per
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	if c.AutoplayInterval <= 0 {
		c.AutoplayInterval = defaultAutoplayInterval
	}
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
		rootRef:   v.Ref,
		changed:   core.NewSignal(cx, 0),
		layoutSeq: core.NewSignal(cx, 0),
		vpSize:    core.NewSignal(cx, core.Size{}),
		ctSize:    core.NewSignal(cx, core.Size{}),
		offset:    core.NewSignal[core.Points](cx, 0),
		dragging:  core.NewSignal(cx, false),
		settling:  core.NewSignal(cx, false),
		hovering:  core.NewSignal(cx, false),
		focused:   core.NewSignal(cx, false),
		pressed:   core.NewSignal(cx, false),
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:     c.Orientation.Axis(),
			HomeKeys: true,
			NoWrap:   !c.Loop,
		}),
	}

	// Keep track offset aligned with controlled/external page changes and layout resizes.
	cx.Effect(func() {
		snaps := r.snaps()
		p := r.Page()
		cx.Untrack(func() {
			if r.dragging.GetUntracked() || r.settling.GetUntracked() || r.dragFreeAt {
				return
			}
			if p >= 0 && p < len(snaps) {
				r.offset.Set(snaps[p])
			}
		})
	})

	// Autoplay timer: runs only while Autoplaying() is true; automatically
	// stops and restarts on pause/resume, window visibility or reduced motion.
	cx.Effect(func() {
		if !r.Autoplaying() {
			return
		}
		// Re-arm after each page change so manual navigation resets the interval.
		r.Page()
		stop := cx.AfterFunc(c.AutoplayInterval, func() {
			if !core.Untracked(cx, r.Autoplaying) {
				return
			}
			n := core.Untracked(cx, r.PageCount)
			cur := core.Untracked(cx, r.Page)
			next := cur + 1
			if next >= n {
				if c.Loop {
					next = 0
				} else {
					r.playing.Set(false, ReasonAutoplay)
					return
				}
			}
			r.goTo(next, ReasonAutoplay, true)
		})
		cx.Cleanup(func() { stop() })
	})

	cx.Cleanup(func() { r.stopAnimation() })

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
		if !r.goTo(idx, behavior.ReasonImperative, false) {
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
				r.goTo(i, behavior.ReasonImperative, false)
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
	}.Bind(v)
}

// Viewport clips the slides and handles pointer/touch drag and fling
// gestures along the carousel's Orientation.
type Viewport struct {
	View core.View
}

// Render implements core.Node.
func (vp Viewport) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Viewport")
	v := vp.View
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		r.vpSize.Set(b.Size)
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
		if s.Overflow == 0 {
			s.Overflow = core.Hidden
		}
		return s
	}

	onDown, onUp := v.OnPressDown, v.OnPressUp
	v.OnPressDown = func(ev core.PressEvent) {
		r.pressed.Set(true)
		if onDown != nil {
			onDown(ev)
		}
	}
	v.OnPressUp = func(ev core.PressEvent) {
		r.pressed.Set(false)
		if onUp != nil {
			onUp(ev)
		}
	}
	onTouch := v.OnTouch
	v.OnTouch = func(ev core.TouchEvent) {
		switch ev.Phase {
		case core.TouchStart:
			r.pressed.Set(true)
		case core.TouchEnd, core.TouchCancel:
			if len(ev.Touches) <= 1 {
				r.pressed.Set(false)
			}
		}
		if onTouch != nil {
			onTouch(ev)
		}
	}

	g := newGesture(cx, r)
	v = g.bind(v)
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

// Content is the track inside Viewport holding the Item slides. It lays
// slides along Orientation and translates by the carousel's Offset.
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Content")
	env := cx.Env()
	v := c.View
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		r.ctSize.Set(b.Size)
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
		if r.horizontal() {
			if s.Direction == 0 {
				s.Direction = core.Row
			}
			off := r.offset.Get()
			if env.RTL() {
				s.Transform.TranslateX += off
			} else {
				s.Transform.TranslateX -= off
			}
		} else {
			s.Transform.TranslateY -= r.offset.Get()
		}
		return s
	}
	return primitive.Part{
		Slot:    primitive.Slot("carousel", "content"),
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
		var orig, length core.Points
		if r.horizontal() {
			orig, length = b.Origin.X, b.Size.Width
		} else {
			orig, length = b.Origin.Y, b.Size.Height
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
		base := customLabel
		if customLabelFunc != nil {
			base = customLabelFunc()
		}
		if base != "" {
			return fmt.Sprintf("%s, %s", base, pos)
		}
		return pos
	}

	// Register this slide as a revealable region for agents.
	var idx int
	cx.Untrack(func() { idx, _ = indexOf() })
	if idx >= 0 {
		r.comp.Region(cx, fmt.Sprintf("%d", idx), visible)
	}

	// Outside a base.Carousel, whose slide state nsgo-ui's track does not
	// use, base.CarouselItem is the slide's group.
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
			selected := idx == r.Page()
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
		OnPress: func(core.PressEvent) { r.goTo(ind.Page, behavior.ReasonItemPress, true) },
	}.Bind(r.button(cx, v, "indicator", core.RoleTab))
	return r.roving.Bind(cx, v, behavior.RovingItem{
		Current:  selected,
		Disabled: primitive.Any(r.comp.Disabled, v.Disabled),
		Activate: func() { r.goTo(ind.Page, behavior.ReasonListNavigation, true) },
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
	if !r.goTo(page, behavior.ReasonImperative, true) && r.page.Peek() != page {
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
