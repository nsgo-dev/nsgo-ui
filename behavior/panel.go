package behavior

import "github.com/nsgo-dev/nsgo/core"

// PanelSize is the size a Panel animates.
type PanelSize uint8

const (
	// PanelHeight animates the height, as a collapsible opens downward.
	PanelHeight PanelSize = iota
	// PanelWidth animates the width, as a side panel slides open.
	PanelWidth
	// PanelBoth animates the width and the height.
	PanelBoth
)

// PanelOptions configures a Panel.
type PanelOptions struct {
	// Open is the state the panel follows.
	Open func() bool
	// Trigger returns where the focus goes when the panel closes holding
	// it; the focus stays when it or the Ref it returns is nil.
	Trigger func() *core.Ref
	// FocusTrigger moves the focus to the trigger's Ref, as a roving
	// group's Focus does for a trigger that is not its Tab stop; Ref.Focus
	// when nil.
	FocusTrigger func(*core.Ref)
	// Size is the size Bind animates; PanelHeight when zero.
	Size PanelSize
	// OnOpenChangeComplete runs once the panel has opened or closed and
	// its transition has ended.
	OnOpenChangeComplete func(open bool)
}

// Panel is the content of a collapsible, an accordion item or a side
// panel, which grows open and shrinks closed. Its Height and Width are the
// sizes to give it: zero while closed or in its starting and ending
// phases, the content's measured size while it grows open, and auto once
// it has opened, so a layout transition on the bound view animates
// between them. It keeps the view mounted through its exit transition, as
// a Presence does, and hands the focus back to the Trigger when it closes
// holding it.
type Panel struct {
	cx       *core.Scope
	presence *Presence
	trigger  func() *core.Ref
	focus    func(*core.Ref)
	size     PanelSize
	ref      *core.Ref
	measured *core.Signal[core.Size]
}

// NewPanel creates a Panel owned by cx.
func NewPanel(cx *core.Scope, opts PanelOptions) *Panel {
	open := opts.Open
	if open == nil {
		open = func() bool { return false }
	}
	p := &Panel{
		cx:       cx,
		trigger:  opts.Trigger,
		focus:    opts.FocusTrigger,
		size:     opts.Size,
		ref:      new(core.Ref),
		measured: core.NewSignal(cx, core.Size{}),
	}
	p.presence = NewPresence(cx, PresenceOptions{Present: open, OnComplete: opts.OnOpenChangeComplete})
	was := core.Untracked(cx, open)
	cx.Effect(func() {
		now := open()
		if now == was {
			return
		}
		was = now
		if !now && p.trigger != nil && p.ref.HoldsFocus() {
			if t := p.trigger(); t != nil {
				if p.focus != nil {
					p.focus(t)
				} else {
					t.Focus()
				}
			}
		}
	})
	// The content is laid out at its own size in the starting phase, which
	// the panel grows to next.
	cx.Effect(func() {
		if p.presence.Phase() == MotionStarting {
			cx.Untrack(func() {
				p.ref.Measure(func(core.Bounds, core.Bounds, bool) { p.measure() })
			})
		}
	})
	return p
}

// measure records the size the content takes inside the panel, whatever
// size the panel has now.
func (p *Panel) measure() {
	frame, ok := p.ref.Frame()
	if !ok {
		return
	}
	box, _ := p.ref.ContentBox()
	page, _ := p.ref.Bounds()
	content, _ := p.ref.ContentBounds()
	edgeX, edgeY := frame.Size.Width-box.Size.Width, frame.Size.Height-box.Size.Height
	size := core.Size{
		Width:  edgeX + max(content.Origin.X+content.Size.Width-(page.Origin.X+box.Origin.X), 0),
		Height: edgeY + max(content.Origin.Y+content.Size.Height-(page.Origin.Y+box.Origin.Y), 0),
	}
	p.measured.Set(size)
}

// Open reports the state the panel follows, tracked.
func (p *Panel) Open() bool { return p.presence.Present() }

// Phase returns the motion phase, tracked.
func (p *Panel) Phase() MotionPhase { return p.presence.Phase() }

// Mounted reports whether the panel is shown: open, or closing through its
// exit transition. Tracked.
func (p *Panel) Mounted() bool { return p.presence.Mounted() }

// Settled reports whether the panel is at rest open, when open is true, or
// closed. Tracked.
func (p *Panel) Settled(open bool) bool { return p.presence.Settled(open) }

// Exited reports whether the panel is closed and its exit transition has
// ended, so its content can unmount. Tracked.
func (p *Panel) Exited() bool { return p.presence.Exited() }

// Measured returns the content's size as last measured: as the panel
// starts to open and after each layout while it is open at rest. Tracked.
func (p *Panel) Measured() core.Size { return p.measured.Get() }

// Done ends the motion phase in progress, for a panel animated by
// something other than a style transition.
func (p *Panel) Done() { p.presence.Done() }

// Height returns the height to give the panel: zero while closed or in
// its starting and ending phases, the measured height while it grows open
// and auto once open at rest. Tracked.
func (p *Panel) Height() core.Length {
	return p.length(func(s core.Size) core.Points { return s.Height })
}

// Width returns the width to give the panel, as Height does the height.
// Tracked.
func (p *Panel) Width() core.Length {
	return p.length(func(s core.Size) core.Points { return s.Width })
}

func (p *Panel) length(along func(core.Size) core.Points) core.Length {
	switch {
	case !p.presence.Mounted():
		return core.Pt(0)
	case p.presence.Phase() != MotionIdle:
		return core.Pt(0)
	case p.presence.Settled(true):
		return core.Length{}
	}
	return core.Pt(along(p.measured.Get()))
}

// EndingStyle returns the style the bound view closes to: zero along the
// Size it animates while it has a transition, none otherwise. A base
// panel taking it as its ending part stays shown until that transition
// ends, as the Panel does. Call it after Bind.
func (p *Panel) EndingStyle() core.Style {
	if !p.presence.animated {
		return core.Style{}
	}
	var s core.Style
	if p.size != PanelWidth {
		s.Height = core.Pt(0)
	}
	if p.size != PanelHeight {
		s.Width = core.Pt(0)
	}
	return s
}

// Ref returns the bound view's Ref.
func (p *Panel) Ref() *core.Ref { return p.ref }

// Bind makes v the panel. While its style or classes give it a transition,
// it takes the panel's Height or Width (as the options' Size says) and
// clips its content until it has opened; it is hidden from layout once it
// has closed and from assistive technology as soon as it closes, and it
// shows the motion phase as the "starting-style" and "ending-style" data states. Its
// OnTransitionEnd ends the phases. Bind adopts v.Ref when set.
func (p *Panel) Bind(cx *core.Scope, v core.View) core.View {
	if v.Ref != nil {
		p.ref = v.Ref
	} else {
		v.Ref = p.ref
	}
	v = p.presence.Bind(cx, v)
	animated := p.presence.animated

	prevHidden := v.AccessibilityElementsHidden
	v.AccessibilityElementsHidden = func() bool {
		return !p.presence.Present() || (prevHidden != nil && prevHidden())
	}
	prevStyle := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var s core.Style
		if prevStyle != nil {
			s = prevStyle()
		}
		if !p.presence.Mounted() {
			s.Display = core.DisplayNone
			return s
		}
		if !animated || p.presence.Settled(true) {
			return s
		}
		if p.size != PanelWidth {
			s.Height = p.Height()
		}
		if p.size != PanelHeight {
			s.Width = p.Width()
		}
		s.Overflow = core.Hidden
		return s
	}
	own := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		if core.Untracked(p.cx, func() bool { return p.presence.Settled(true) }) {
			p.measured.Set(b.Size)
		}
		if own != nil {
			own(b)
		}
	}
	return v
}
