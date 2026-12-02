// Package scrollarea is a headless scroll view with scroll bars of the
// app's own: a Root around a Viewport, the native scroll view holding the
// Content, a Scrollbar for each axis with a Thumb inside it, a Corner where
// two scroll bars meet and a ScrollToEnd button.
//
//	scrollarea.Root{View: core.View{Label: "Messages", Style: ...,
//		Children: []core.Node{
//			scrollarea.Viewport{View: core.Scroll{Style: ...}, Children: []core.Node{
//				scrollarea.Content{View: core.View{Children: rows}},
//			}},
//			scrollarea.Scrollbar{View: core.View{Style: track},
//				Children: []core.Node{scrollarea.Thumb{View: core.View{Style: thumb}}}},
//		}}}
//
// The Viewport scrolls along one axis, vertical unless its View is
// Horizontal, or both with Both. Its native indicator is hidden, the
// platform still scrolling it with the wheel, a finger, the keyboard and
// assistive technology. A Scrollbar shows by Type: TypeHover while the
// pointer is over the area or it scrolls, TypeScroll while it scrolls,
// TypeAuto while the content overflows and TypeAlways always; the first two
// hide ScrollHideDelay after. A Thumb is as long as the share of the content
// the viewport shows and sits where it scrolls; dragging it scrolls, and a
// press on the track before or after it scrolls a page that way.
//
// StickToEnd keeps the area at the end of its content while content
// arrives there, as a chat or a log does, until the user scrolls away
// (behavior.StickToBottom); the ScrollToEnd button shows while the area is
// not at its end, scrolling there and following again. A Controller scrolls
// to the start or the end from outside.
//
// StateOf gives parts inside the Root the offset, the progress from 0 to 1
// along each axis, whether the content overflows and is at either edge,
// and whether it scrolls, is hovered or follows its end. Root shows the
// "overflow-x" / "overflow-y" data states while the content overflows,
// "overflow-x-start" / "-end" and "overflow-y-start" / "-end" while content
// is hidden before or after the viewport (for fading edges), "scrolling" and
// "hovering"; a Scrollbar and its Thumb show their orientation, Presence's
// "starting-style" and "ending-style", and the Thumb "dragging".
//
// The ScrollToEnd button renders base.Button. base.Scrollbar moves the
// thumb to a press on its track rather than scrolling a page, cannot
// cancel a drag with Escape and does not animate, so the Scrollbar and
// Thumb stay nsgo-ui's. Every part shows its slot ("scroll-area",
// "scroll-area-viewport", "scroll-area-content", "scroll-area-scrollbar",
// "scroll-area-thumb", "scroll-area-corner", "scroll-area-scroll-to-end");
// a Scrollbar and its Thumb show the "orientation" data state. Inside the
// Root, primitive.Var reads the "scroll-area-corner-width" and "-height"
// variables, the thickness of the vertical and the horizontal Scrollbar,
// and inside a Scrollbar "scroll-area-thumb-width" and "-height", its
// Thumb's size.
//
// Root registers a "scrollarea" component with the active agent.Bridge,
// named by its View.Label, exposing the "progress" along its main axis,
// "overflow", "atStart", "atEnd" and, with StickToEnd, "following", and the
// "scrollToStart", "scrollToEnd" and "scrollTo" (a progress from 0 to 1)
// actions.
package scrollarea

import (
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Type is when a Scrollbar shows.
type Type uint8

const (
	// TypeHover shows the scroll bars while the pointer is over the area
	// or it scrolls, and while the content overflows.
	TypeHover Type = iota
	// TypeScroll shows the scroll bars while the area scrolls.
	TypeScroll
	// TypeAuto shows the scroll bars while the content overflows.
	TypeAuto
	// TypeAlways always shows the scroll bars.
	TypeAlways
)

// String returns "hover", "scroll", "auto" or "always".
func (t Type) String() string {
	switch t {
	case TypeScroll:
		return "scroll"
	case TypeAuto:
		return "auto"
	case TypeAlways:
		return "always"
	}
	return "hover"
}

// defaultHideDelay is how long the scroll bars of TypeHover and TypeScroll
// stay after the pointer leaves or the scrolling stops.
const defaultHideDelay = 600 * time.Millisecond

// minThumb is the shortest a Thumb gets, in points.
const minThumb = 18

// edge is how near an edge, in points, counts as at it.
const edge = 1

// Root is the scroll area. Its View holds the Viewport, Scrollbars, Corner
// and ScrollToEnd, and names the area for agents with View.Label.
type Root struct {
	View core.View
	// Type is when the scroll bars show; TypeHover by default.
	Type Type
	// ScrollHideDelay is how long the scroll bars of TypeHover and
	// TypeScroll stay after the pointer leaves or the scrolling stops;
	// 600 ms when 0.
	ScrollHideDelay time.Duration
	// StickToEnd keeps the area at the end of its main axis while content
	// arrives there, until the user scrolls away.
	StickToEnd bool
	// Animated scrolls with an animation for ScrollToEnd, track presses,
	// the Controller and agents.
	Animated bool
	// Controller, when set, gets the area's API.
	Controller *Controller
}

// State is what an area's parts read of it, each method tracked inside
// reactive computations.
type State interface {
	// Offset returns how far the content is scrolled on each axis.
	Offset() core.Point
	// ViewportSize and ContentSize return the sizes of the viewport and
	// of the content in it.
	ViewportSize() core.Size
	ContentSize() core.Size
	// Progress returns how far along axis o the area is scrolled, from 0
	// at the start to 1 at the end; 0 on an axis that does not overflow.
	Progress(o primitive.Orientation) float64
	// Overflow reports whether the content is larger than the viewport
	// along o.
	Overflow(o primitive.Orientation) bool
	// AtStart and AtEnd report whether the area is at the start or the
	// end of axis o; both hold on an axis that does not overflow.
	AtStart(o primitive.Orientation) bool
	AtEnd(o primitive.Orientation) bool
	// Scrolling reports whether the area scrolled within the last
	// ScrollHideDelay.
	Scrolling() bool
	// Hovering reports whether the pointer is over the area.
	Hovering() bool
	// Following reports whether the area follows content arriving at its
	// end: with StickToEnd, until the user scrolls away.
	Following() bool
}

type rootCtx struct {
	cx        *core.Scope
	opts      Root
	offset    *core.Signal[core.Point]
	viewport  *core.Signal[core.Size]
	content   *core.Signal[core.Size]
	scrolling *core.Signal[bool]
	hovering  *core.Signal[bool]
	hoverShow *core.Signal[bool]
	thumbing  *core.Signal[int]
	axes      *core.Signal[axes]
	bars      *core.Signal[core.Size] // the vertical bar's width, the horizontal one's height
	vRef      *core.Ref
	hRef      *core.Ref
	stick     *behavior.StickToBottom
	stopHover func() bool
	stopIdle  func() bool
}

// axes is which axes the Viewport scrolls along.
type axes struct{ x, y bool }

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/scrollarea.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("scrollarea." + part + " must be rendered inside scrollarea.Root")
	}
	return r
}

// StateOf returns the state of the area cx renders in. Call it inside the
// Root.
func StateOf(cx *core.Scope) State { return use(cx, "StateOf") }

func (r *rootCtx) Offset() core.Point                       { return r.offset.Get() }
func (r *rootCtx) ViewportSize() core.Size                  { return r.viewport.Get() }
func (r *rootCtx) ContentSize() core.Size                   { return r.content.Get() }
func (r *rootCtx) Scrolling() bool                          { return r.scrolling.Get() }
func (r *rootCtx) Hovering() bool                           { return r.hovering.Get() }
func (r *rootCtx) Progress(o primitive.Orientation) float64 { return r.progress(o) }
func (r *rootCtx) Following() bool                          { return r.stick != nil && r.stick.Following() }
func (r *rootCtx) hideDelay() time.Duration                 { return r.opts.ScrollHideDelay }

// along returns the offset, viewport and content lengths along o.
func (r *rootCtx) along(o primitive.Orientation) (offset, view, content core.Points) {
	off, vp, ct := r.offset.Get(), r.viewport.Get(), r.content.Get()
	if o == primitive.Horizontal {
		return off.X, vp.Width, ct.Width
	}
	return off.Y, vp.Height, ct.Height
}

// scrolls reports whether the Viewport scrolls along o.
func (r *rootCtx) scrolls(o primitive.Orientation) bool {
	a := r.axes.Get()
	if o == primitive.Horizontal {
		return a.x
	}
	return a.y
}

// end returns how far the content scrolls along o.
func (r *rootCtx) end(o primitive.Orientation) core.Points {
	_, view, content := r.along(o)
	return max(content-view, 0)
}

func (r *rootCtx) Overflow(o primitive.Orientation) bool {
	return r.scrolls(o) && r.end(o) > edge
}

func (r *rootCtx) progress(o primitive.Orientation) float64 {
	if !r.Overflow(o) {
		return 0
	}
	off, _, _ := r.along(o)
	return math.Min(math.Max(float64(off)/float64(r.end(o)), 0), 1)
}

func (r *rootCtx) AtStart(o primitive.Orientation) bool {
	off, _, _ := r.along(o)
	return !r.Overflow(o) || off <= edge
}

func (r *rootCtx) AtEnd(o primitive.Orientation) bool {
	off, _, _ := r.along(o)
	return !r.Overflow(o) || off >= r.end(o)-edge
}

// main is the axis the area scrolls along first: vertical unless it only
// scrolls horizontally.
func (r *rootCtx) main() primitive.Orientation {
	if a := r.axes.Get(); a.x && !a.y {
		return primitive.Horizontal
	}
	return primitive.Vertical
}

// visible reports whether the Scrollbar along o shows.
func (r *rootCtx) visible(o primitive.Orientation) bool {
	if !r.scrolls(o) {
		return false
	}
	switch r.opts.Type {
	case TypeAlways:
		return true
	case TypeAuto:
		return r.Overflow(o)
	case TypeScroll:
		return r.Overflow(o) && (r.scrolling.Get() || r.thumbing.Get() != 0)
	}
	return r.Overflow(o) && (r.hoverShow.Get() || r.scrolling.Get() || r.thumbing.Get() != 0)
}

// scrolled follows a scroll event of the viewport along the axes it moves.
func (r *rootCtx) scrolled(ev core.ScrollEvent, x, y bool) {
	was := r.offset.GetUntracked()
	off := was
	if x {
		off.X = ev.Offset.X
	}
	if y {
		off.Y = ev.Offset.Y
	}
	r.offset.Set(off)
	if ev.Stale || off == was {
		return
	}
	r.scrolling.Set(true)
	if r.stopIdle != nil {
		r.stopIdle()
	}
	r.stopIdle = r.cx.AfterFunc(r.hideDelay(), func() { r.scrolling.Set(false) })
}

// scrollTo scrolls along o to at, clamped to the content.
func (r *rootCtx) scrollTo(o primitive.Orientation, at core.Points, animated bool) {
	end := core.Untracked(r.cx, func() core.Points { return r.end(o) })
	at = min(max(at, 0), end)
	if o == primitive.Horizontal {
		if r.hRef != nil {
			p := core.Point{X: at}
			if r.hRef == r.vRef {
				p.Y = r.offset.GetUntracked().Y
			}
			r.hRef.ScrollTo(p, animated)
		}
		return
	}
	if r.vRef != nil {
		r.vRef.ScrollTo(core.Point{Y: at}, animated)
	}
}

// toStart scrolls to the start of every axis.
func (r *rootCtx) toStart(animated bool) {
	a := r.axes.GetUntracked()
	if a.y {
		r.scrollTo(primitive.Vertical, 0, animated)
	}
	if a.x {
		r.scrollTo(primitive.Horizontal, 0, animated)
	}
}

// toEnd scrolls to the end of the main axis and follows the end again.
func (r *rootCtx) toEnd(animated bool) {
	if r.stick != nil {
		r.stick.ScrollToBottom()
		return
	}
	o := core.Untracked(r.cx, r.main)
	r.scrollTo(o, core.Untracked(r.cx, func() core.Points { return r.end(o) }), animated)
}

func (r *rootCtx) data() []string {
	var out []string
	for _, o := range []primitive.Orientation{primitive.Horizontal, primitive.Vertical} {
		axis := "x"
		if o == primitive.Vertical {
			axis = "y"
		}
		if !r.Overflow(o) {
			continue
		}
		out = append(out, "overflow-"+axis)
		if !r.AtStart(o) {
			out = append(out, "overflow-"+axis+"-start")
		}
		if !r.AtEnd(o) {
			out = append(out, "overflow-"+axis+"-end")
		}
	}
	if r.scrolling.Get() {
		out = append(out, "scrolling")
	}
	if r.hovering.Get() {
		out = append(out, "hovering")
	}
	return out
}

// Render implements core.Node.
func (a Root) Render(cx *core.Scope) core.Node {
	if a.ScrollHideDelay <= 0 {
		a.ScrollHideDelay = defaultHideDelay
	}
	r := &rootCtx{
		cx:        cx,
		opts:      a,
		offset:    core.NewSignal(cx, core.Point{}),
		viewport:  core.NewSignal(cx, core.Size{}),
		content:   core.NewSignal(cx, core.Size{}),
		scrolling: core.NewSignal(cx, false),
		hovering:  core.NewSignal(cx, false),
		hoverShow: core.NewSignal(cx, false),
		thumbing:  core.NewSignal(cx, 0),
		axes:      core.NewSignal(cx, axes{y: true}),
		bars:      core.NewSignal(cx, core.Size{}),
	}
	if a.StickToEnd {
		r.stick = behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{Animated: a.Animated})
	}
	v := a.View
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "scrollarea",
		Slot:      primitive.Slot("scroll-area", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
	})
	comp.SetState(func() map[string]any {
		o := r.main()
		state := map[string]any{
			"progress": math.Round(r.progress(o)*1000) / 1000,
			"overflow": r.Overflow(o),
			"atStart":  r.AtStart(o),
			"atEnd":    r.AtEnd(o),
		}
		if r.stick != nil {
			state["following"] = r.stick.Following()
		}
		return state
	})
	comp.Action("scrollToStart", func([]any) (any, error) { r.toStart(a.Animated); return nil, nil })
	comp.Action("scrollToEnd", func([]any) (any, error) { r.toEnd(a.Animated); return nil, nil })
	comp.Action("scrollTo", func(args []any) (any, error) {
		p, err := primitive.ArgFloat(args, "scrollTo")
		if err != nil {
			return nil, err
		}
		o := core.Untracked(cx, r.main)
		r.scrollTo(o, core.Points(math.Min(math.Max(p, 0), 1))*core.Untracked(cx, func() core.Points { return r.end(o) }), a.Animated)
		return nil, nil
	})
	a.Controller.attach(cx, r)
	rootKey.Provide(cx, r)
	primitive.ProvideVars(cx, primitive.Vars{
		"scroll-area-corner-width":  func() float64 { return float64(r.bars.Get().Width) },
		"scroll-area-corner-height": func() float64 { return float64(r.bars.Get().Height) },
	})

	v = comp.Root(v)
	enter, leave := v.OnMouseEnter, v.OnMouseLeave
	v.OnMouseEnter = func(ev core.MouseEvent) {
		r.hovering.Set(true)
		r.hoverShow.Set(true)
		if r.stopHover != nil {
			r.stopHover()
		}
		if enter != nil {
			enter(ev)
		}
	}
	v.OnMouseLeave = func(ev core.MouseEvent) {
		r.hovering.Set(false)
		if r.stopHover != nil {
			r.stopHover()
		}
		r.stopHover = cx.AfterFunc(a.ScrollHideDelay, func() { r.hoverShow.Set(false) })
		if leave != nil {
			leave(ev)
		}
	}
	return primitive.Part{PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} }}.Bind(v)
}

// Viewport is the native scroll view of the area. Its View is the
// core.Scroll the caller styles, whose Horizontal picks the axis it
// scrolls along; its indicator is hidden for the Scrollbars. Children are
// its content, usually one Content.
type Viewport struct {
	View core.Scroll
	// Both scrolls along both axes: the View scrolls vertically around a
	// horizontal scroll view holding the Children.
	Both     bool
	Children []core.Node
}

// Render implements core.Node.
func (vp Viewport) Render(cx *core.Scope) core.Node {
	r := use(cx, "Viewport")
	sc := vp.View
	if sc.Ref == nil {
		sc.Ref = new(core.Ref)
	}
	horizontal := sc.Horizontal && !vp.Both
	if vp.Both {
		sc.Horizontal = false
	}
	r.axes.Set(axes{x: horizontal || vp.Both, y: !horizontal})
	sc.HideIndicator = true
	sc.PartStates = primitive.MergeStates(primitive.MergeStates(primitive.SlotStates(primitive.Slot("scroll-area", "viewport")),
		func() core.PartStates { return core.PartStates{Data: r.data()} }), sc.PartStates)
	content := core.View{
		Style: core.Style{FlexShrink: core.NoShrink, AlignSelf: core.AlignStart},
		OnLayout: func(b core.Bounds) {
			r.content.Set(b.Size)
		},
		Children: vp.Children,
	}
	if horizontal || vp.Both {
		content.Style.Direction = core.Row
	}
	onScroll, onLayout := sc.OnScroll, sc.OnLayout
	sc.OnScroll = func(ev core.ScrollEvent) {
		r.scrolled(ev, horizontal, !horizontal)
		if onScroll != nil {
			onScroll(ev)
		}
	}
	sc.OnLayout = func(b core.Bounds) {
		r.viewport.Set(b.Size)
		if onLayout != nil {
			onLayout(b)
		}
	}
	if horizontal {
		r.hRef = sc.Ref
	} else {
		r.vRef = sc.Ref
	}
	if vp.Both {
		inner := core.Scroll{
			Horizontal:    true,
			HideIndicator: true,
			NoShrink:      true,
			Ref:           new(core.Ref),
			OnScroll:      func(ev core.ScrollEvent) { r.scrolled(ev, true, false) },
			// As tall as the content, so the outer view scrolls it.
			StyleFunc: func() core.Style {
				return core.Style{FlexShrink: core.NoShrink, Height: core.Pt(r.content.Get().Height)}
			},
			Children: []core.Node{content},
		}
		r.hRef = inner.Ref
		sc.Children = []core.Node{inner}
	} else {
		sc.Children = []core.Node{content}
	}
	if r.stick != nil {
		sc = r.stick.Scroll(sc)
	}
	cx.Cleanup(func() {
		if r.vRef == sc.Ref {
			r.vRef = nil
		}
		if r.hRef == sc.Ref {
			r.hRef = nil
		}
	})
	return sc
}

// Content is the content of the Viewport, styled by its View; it shows
// the Root's data states.
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	return primitive.Part{Slot: primitive.Slot("scroll-area", "content"), PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} }}.Bind(c.View)
}

// Scrollbar is the track of the scroll bar along Orientation, mounted
// while it shows (Root.Type). A press on it before or after its Thumb
// scrolls a page that way. It is hidden from assistive technology, which
// scrolls the Viewport itself.
type Scrollbar struct {
	View        core.View
	Orientation primitive.Orientation
	// ForceMount keeps the Scrollbar mounted while it is hidden, for
	// styles of the app's own; it shows the "hidden" data state then.
	ForceMount bool
}

type barCtx struct {
	r     *rootCtx
	o     primitive.Orientation
	track *core.Signal[core.Points]
}

var barKey = core.NewKey[*barCtx]("nsgo-ui/scrollarea.Scrollbar", nil)

// thumb returns the Thumb's position and length along the track. Tracked.
func (b *barCtx) thumb() (pos, length core.Points) {
	track := b.track.Get()
	off, view, content := b.r.along(b.o)
	if content <= 0 || track <= 0 {
		return 0, track
	}
	length = min(max(track*view/content, minThumb), track)
	end := b.r.end(b.o)
	if end <= 0 {
		return 0, length
	}
	return (track - length) * min(max(off/end, 0), 1), length
}

// thumbSize returns the Thumb's size: its length along the bar and the
// bar's thickness across. Tracked.
func (b *barCtx) thumbSize() core.Size {
	_, length := b.thumb()
	bars := b.r.bars.Get()
	if b.o == primitive.Horizontal {
		return core.Size{Width: length, Height: bars.Height}
	}
	return core.Size{Width: bars.Width, Height: length}
}

// orientation returns the "orientation" data state of o.
func orientation(o primitive.Orientation) string {
	return primitive.DataValue(primitive.DataOrientation, o.String())
}

// Render implements core.Node.
func (s Scrollbar) Render(cx *core.Scope) core.Node {
	r := use(cx, "Scrollbar")
	b := &barCtx{r: r, o: s.Orientation, track: core.NewSignal[core.Points](cx, 0)}
	visible := func() bool { return r.visible(s.Orientation) }
	presence := behavior.NewPresence(cx, behavior.PresenceOptions{Present: visible})
	return core.Show{
		When: func() bool { return s.ForceMount || presence.Mounted() },
		Then: func(cx *core.Scope) core.Node {
			barKey.Provide(cx, b)
			primitive.ProvideVars(cx, primitive.Vars{
				"scroll-area-thumb-width":  func() float64 { return float64(b.thumbSize().Width) },
				"scroll-area-thumb-height": func() float64 { return float64(b.thumbSize().Height) },
			})
			v := s.View
			onLayout := v.OnLayout
			v.OnLayout = func(bd core.Bounds) {
				bars := r.bars.GetUntracked()
				if s.Orientation == primitive.Horizontal {
					b.track.Set(bd.Size.Width)
					bars.Height = bd.Size.Height
				} else {
					b.track.Set(bd.Size.Height)
					bars.Width = bd.Size.Width
				}
				r.bars.Set(bars)
				if onLayout != nil {
					onLayout(bd)
				}
			}
			v = primitive.Part{
				Slot:    primitive.Slot("scroll-area", "scrollbar"),
				NoFocus: true,
				Hidden:  func() bool { return true },
				PartStates: func() core.PartStates {
					data := []string{orientation(s.Orientation)}
					if !visible() {
						data = append(data, "hidden")
					}
					return core.PartStates{Data: data}
				},
				OnPress: func(ev core.PressEvent) {
					at := ev.Position.Y
					if s.Orientation == primitive.Horizontal {
						at = ev.Position.X
					}
					var pos, length, off, view core.Points
					cx.Untrack(func() {
						pos, length = b.thumb()
						off, view, _ = r.along(s.Orientation)
					})
					switch {
					case at < pos:
						r.scrollTo(s.Orientation, off-view, r.opts.Animated)
					case at > pos+length:
						r.scrollTo(s.Orientation, off+view, r.opts.Animated)
					}
				},
			}.Bind(v)
			if !s.ForceMount {
				v = presence.Bind(cx, v)
			}
			return v
		},
	}
}

// Thumb is the part of a Scrollbar showing where the viewport is: as long
// as the share of the content it shows, at least 18 points, and placed
// along the track as far as the area is scrolled. Dragging it scrolls.
type Thumb struct {
	View core.View
}

// Render implements core.Node.
func (t Thumb) Render(cx *core.Scope) core.Node {
	b := barKey.Use(cx)
	if b == nil {
		panic("scrollarea.Thumb must be rendered inside scrollarea.Scrollbar")
	}
	r := b.r
	var start, ratio core.Points
	id := 1
	if b.o == primitive.Horizontal {
		id = 2
	}
	drag := behavior.NewDrag(cx, behavior.DragOptions{
		Threshold: 1,
		OnStart: func(behavior.DragEvent) {
			cx.Untrack(func() {
				start, _, _ = r.along(b.o)
				_, length := b.thumb()
				ratio = 0
				if room := b.track.Get() - length; room > 0 {
					ratio = r.end(b.o) / room
				}
			})
			r.thumbing.Set(id)
		},
		OnMove: func(ev behavior.DragEvent) {
			d := ev.Offset.Y
			if b.o == primitive.Horizontal {
				d = ev.Offset.X
			}
			r.scrollTo(b.o, start+d*ratio, false)
		},
		OnEnd:    func(behavior.DragEvent) { r.thumbing.Set(0) },
		OnCancel: func(behavior.DragEvent) { r.thumbing.Set(0); r.scrollTo(b.o, start, false) },
	})
	v := t.View
	own, ownFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := own
		if ownFunc != nil {
			s = s.Merge(ownFunc())
		}
		pos, length := b.thumb()
		s.Position = core.Absolute
		if b.o == primitive.Horizontal {
			s.Left, s.Width = core.Pt(pos), core.Pt(length)
		} else {
			s.Top, s.Height = core.Pt(pos), core.Pt(length)
		}
		return s
	}
	v = primitive.Part{
		Slot:    primitive.Slot("scroll-area", "thumb"),
		NoFocus: true,
		PartStates: func() core.PartStates {
			data := []string{orientation(b.o)}
			if r.thumbing.Get() == id {
				data = append(data, "dragging")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
	return core.Group{drag.Bind(v, id), drag.Keys()}
}

// Corner is the square where a vertical and a horizontal Scrollbar meet,
// mounted while both show and sized to their thickness, at the end of
// both.
type Corner struct {
	View core.View
}

// Render implements core.Node.
func (c Corner) Render(cx *core.Scope) core.Node {
	r := use(cx, "Corner")
	return core.Show{
		When: func() bool {
			return r.visible(primitive.Horizontal) && r.visible(primitive.Vertical)
		},
		Then: func(*core.Scope) core.Node {
			v := c.View
			own, ownFunc := v.Style, v.StyleFunc
			v.StyleFunc = func() core.Style {
				s := own
				if ownFunc != nil {
					s = s.Merge(ownFunc())
				}
				bars := r.bars.Get()
				s.Position, s.Right, s.Bottom = core.Absolute, core.Pt(0), core.Pt(0)
				s.Width, s.Height = core.Pt(bars.Width), core.Pt(bars.Height)
				return s
			}
			return primitive.Part{Slot: primitive.Slot("scroll-area", "corner"), NoFocus: true, Hidden: func() bool { return true }}.Bind(v)
		},
	}
}

// ScrollToEnd is a button shown while the area is not at the end of its
// main axis: pressing it scrolls there and, with StickToEnd, follows new
// content again. It is labeled "Scroll to end" unless its View says
// otherwise; StateOf's Following and Progress tell how far it is.
type ScrollToEnd struct {
	View core.View
}

// Render implements core.Node.
func (s ScrollToEnd) Render(cx *core.Scope) core.Node {
	r := use(cx, "ScrollToEnd")
	return core.Show{
		When: func() bool { return !r.AtEnd(r.main()) },
		Then: func(cx *core.Scope) core.Node {
			v := s.View
			if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
				v.Label = "Scroll to end"
			}
			return primitive.Part{
				Slot:    primitive.Slot("scroll-area", "scroll-to-end"),
				Scope:   cx,
				OnPress: func(core.PressEvent) { r.toEnd(r.opts.Animated) },
			}.Bind(primitive.Button(cx, v))
		},
	}
}

// Controller is the API of an area for code outside it.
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

// ScrollToStart scrolls to the start of every axis.
func (c *Controller) ScrollToStart() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.toStart(r.opts.Animated)
	return nil
}

// ScrollToEnd scrolls to the end of the main axis and, with StickToEnd,
// follows new content again.
func (c *Controller) ScrollToEnd() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	r.toEnd(r.opts.Animated)
	return nil
}

// ScrollTo scrolls the content to at, clamped to it.
func (c *Controller) ScrollTo(at core.Point) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	a := r.axes.GetUntracked()
	if a.y {
		r.scrollTo(primitive.Vertical, at.Y, r.opts.Animated)
	}
	if a.x {
		r.scrollTo(primitive.Horizontal, at.X, r.opts.Animated)
	}
	return nil
}

// State returns the area's state, nil before it mounts.
func (c *Controller) State() State {
	r, err := c.get()
	if err != nil {
		return nil
	}
	return r
}
