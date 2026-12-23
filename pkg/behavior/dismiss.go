package behavior

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

var (
	layerStackKey   = core.NewKey[*LayerStack]("nsgo-ui/behavior.layerStack", nil)
	currentLayerKey = core.NewKey[*Layer]("nsgo-ui/behavior.currentLayer", nil)
)

// LayerStack coordinates stacked dismissible overlays within a scope tree so
// Escape/Back targets only the topmost active layer, outside presses walk the
// stack with parent-child containment and modal shielding, and modal layers
// pause lower-layer shortcuts.
type LayerStack struct {
	owner         *core.Scope
	version       *core.Signal[int]
	layers        []*Layer
	nextOrder     int
	listenerScope *core.Scope
}

// NewLayerStack creates an isolated LayerStack owned by cx and provides it to
// cx's subtree.
func NewLayerStack(cx *core.Scope) *LayerStack {
	s := newLayerStack(cx)
	layerStackKey.Provide(cx, s)
	return s
}

// LayersOf returns the LayerStack active for cx's scope tree, lazily creating
// and providing one on the tree's root scope if none exists yet.
func LayersOf(cx *core.Scope) *LayerStack {
	if cx == nil {
		return nil
	}
	if s := layerStackKey.Use(cx); s != nil {
		return s
	}
	root, _, _ := core.FrameState(cx)
	if root == nil {
		root = cx
	}
	var s *LayerStack
	root.Run(func() {
		if existing := layerStackKey.Use(root); existing != nil {
			s = existing
			return
		}
		s = newLayerStack(root)
		layerStackKey.Provide(root, s)
	})
	return s
}

func newLayerStack(owner *core.Scope) *LayerStack {
	s := &LayerStack{
		owner:   owner,
		version: core.NewSignal(owner, 0),
	}
	owner.Effect(func() {
		s.version.Get()
		need := s.needsEscapeListener()
		if need && s.listenerScope == nil {
			s.owner.Run(func() {
				ls := s.owner.Child()
				ls.Run(func() {
					ls.OnKeyWith("escape", core.KeyOptions{
						When:        core.KeyAlways,
						OverModals:  true,
						AllSurfaces: true,
					}, func() {
						s.DismissEscape()
					})
				})
				s.listenerScope = ls
			})
		} else if !need && s.listenerScope != nil {
			ls := s.listenerScope
			s.listenerScope = nil
			ls.Dispose()
		}
	})
	owner.Cleanup(func() {
		if s.listenerScope != nil {
			ls := s.listenerScope
			s.listenerScope = nil
			ls.Dispose()
		}
		s.layers = nil
	})
	return s
}

func (s *LayerStack) bump() {
	if s == nil || s.owner == nil || s.owner.Disposed() {
		return
	}
	s.owner.Untrack(func() {
		s.version.Update(func(n int) int { return n + 1 })
	})
}

func (s *LayerStack) needsEscapeListener() bool {
	return s.topUntracked() != nil
}

func (s *LayerStack) activeOrderedUntracked() []*Layer {
	var out []*Layer
	for _, l := range s.layers {
		if !l.persistent && l.activeState {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b *Layer) int {
		if a.order < b.order {
			return -1
		}
		if a.order > b.order {
			return 1
		}
		return 0
	})
	return out
}

func (s *LayerStack) topUntracked() *Layer {
	active := s.activeOrderedUntracked()
	if len(active) == 0 {
		return nil
	}
	return active[len(active)-1]
}

// Active returns all currently active non-persistent layers ordered from
// bottom to top. Tracked inside reactive computations.
func (s *LayerStack) Active() []*Layer {
	if s == nil {
		return nil
	}
	s.version.Get()
	return s.activeOrderedUntracked()
}

// Len returns the number of currently active non-persistent layers. Tracked.
func (s *LayerStack) Len() int {
	if s == nil {
		return 0
	}
	s.version.Get()
	n := 0
	for _, l := range s.layers {
		if !l.persistent && l.activeState {
			n++
		}
	}
	return n
}

// Top returns the topmost active non-persistent layer, or nil when none is
// active. Tracked inside reactive computations.
func (s *LayerStack) Top() *Layer {
	if s == nil {
		return nil
	}
	s.version.Get()
	return s.topUntracked()
}

// IsTop reports whether l is currently the topmost active non-persistent layer.
// Tracked inside reactive computations.
func (s *LayerStack) IsTop(l *Layer) bool {
	if s == nil || l == nil {
		return false
	}
	return s.Top() == l
}

// HasBlocking reports whether any active modal or blocking layer is open.
// Tracked inside reactive computations.
func (s *LayerStack) HasBlocking() bool {
	_, ok := s.TopBlockingOrder()
	return ok
}

// TopBlockingOrder returns the stack order of the topmost active blocking
// layer, or (0, false) when no blocking layer is open. Tracked.
func (s *LayerStack) TopBlockingOrder() (int, bool) {
	if s == nil {
		return 0, false
	}
	s.version.Get()
	return s.topBlockingOrderUntracked()
}

func (s *LayerStack) topBlockingOrderUntracked() (int, bool) {
	topOrder := 0
	found := false
	for _, l := range s.layers {
		if !l.persistent && l.activeState && l.blocking {
			if !found || l.order > topOrder {
				topOrder = l.order
				found = true
			}
		}
	}
	return topOrder, found
}

func (s *LayerStack) hasActiveEscapeAboveUntracked(order int) bool {
	top := s.topUntracked()
	if top == nil || top.order <= order {
		return false
	}
	return top.onEscape != nil || top.modal || top.blocking
}

func (s *LayerStack) inPersistentPoint(pt core.Point) bool {
	for _, l := range s.layers {
		if l.persistent && l.activeState && l.containsOwnPoint(pt) {
			return true
		}
	}
	return false
}

func (s *LayerStack) persistentHoldsFocus() bool {
	if s == nil {
		return false
	}
	for _, l := range s.layers {
		if !l.persistent || !l.activeState {
			continue
		}
		for _, ref := range l.refs {
			if ref != nil && ref.HoldsFocus() {
				return true
			}
		}
	}
	return false
}

// DismissEscape routes an Escape/Back gesture to the topmost active layer only.
// It returns true if a layer handled or blocked the event.
func (s *LayerStack) DismissEscape() bool {
	if s == nil {
		return false
	}
	top := s.topUntracked()
	if top == nil {
		return false
	}
	if top.onEscape != nil {
		top.onEscape()
		return true
	}
	return top.modal || top.blocking
}

// DismissOutside routes an outside press at surface point pt from the topmost
// active layer downward. Presses inside a persistent layer are ignored. A press
// inside a layer or any of its active child layers stops propagation, and a
// modal or shielding layer prevents lower layers from being dismissed.
func (s *LayerStack) DismissOutside(pt core.Point) bool {
	if s == nil {
		return false
	}
	if s.inPersistentPoint(pt) {
		return false
	}
	active := s.activeOrderedUntracked()
	var targets []*Layer
	consumed := false
	for i := len(active) - 1; i >= 0; i-- {
		l := active[i]
		if l.ContainsPoint(pt) {
			break
		}
		if l.modal || l.shield {
			consumed = true
		}
		targets = append(targets, l)
		if l.modal || l.shield {
			break
		}
	}
	for _, l := range targets {
		if l.onOutsidePress != nil {
			l.onOutsidePress(pt)
		}
	}
	return consumed || len(targets) > 0
}

// LayerOptions configures a layer participating in a LayerStack.
type LayerOptions struct {
	// Stack overrides the scope tree's LayerStack when non-nil.
	Stack *LayerStack
	// Parent nests this layer under another layer so presses inside this layer
	// count as inside Parent. When nil, an enclosing Layer in cx's scope chain
	// is inherited automatically.
	Parent *Layer
	// Active reports whether this layer is currently open. When nil, the layer
	// stays active for cx's entire lifetime.
	Active func() bool
	// Modal marks this layer as modal: it enables Blocking and Shield by default.
	Modal bool
	// Blocking pauses lower-layer shortcuts while this layer is active.
	Blocking bool
	// Shield stops outside presses from propagating to layers beneath this one.
	Shield bool
	// Persistent marks a layer that lives above normal overlays (such as a
	// toast region): presses in it never dismiss other layers and its shortcuts
	// are never paused by modal layers.
	Persistent bool
	// Refs are element references considered inside this layer (e.g. panel and trigger).
	Refs []*core.Ref
	// Contains optionally extends inside-hit detection beyond Refs.
	Contains func(pt core.Point) bool
	// OnEscape runs when Escape/Back targets this topmost active layer.
	OnEscape func()
	// OnOutsidePress runs when an outside press targets this layer.
	OnOutsidePress func(pt core.Point)
}

// Layer represents one scope-owned overlay entry inside a LayerStack.
type Layer struct {
	cx             *core.Scope
	stack          *LayerStack
	parent         *Layer
	activeFn       func() bool
	activeState    bool
	order          int
	modal          bool
	blocking       bool
	shield         bool
	persistent     bool
	refs           []*core.Ref
	contains       func(core.Point) bool
	onEscape       func()
	onOutsidePress func(core.Point)
	disposed       bool
}

// NewLayer registers a layer on cx's LayerStack for cx's lifetime and provides
// it as the enclosing parent layer for cx's subtree.
func NewLayer(cx *core.Scope, opts LayerOptions) *Layer {
	stack := opts.Stack
	if stack == nil {
		stack = LayersOf(cx)
	}
	parent := opts.Parent
	if parent == nil && !opts.Persistent {
		if inherited := currentLayerKey.Use(cx); inherited != nil && inherited.stack == stack && !inherited.persistent {
			parent = inherited
		}
	}
	l := &Layer{
		cx:             cx,
		stack:          stack,
		parent:         parent,
		activeFn:       opts.Active,
		modal:          opts.Modal,
		blocking:       opts.Blocking || opts.Modal,
		shield:         opts.Shield || opts.Modal,
		persistent:     opts.Persistent,
		refs:           slices.Clone(opts.Refs),
		contains:       opts.Contains,
		onEscape:       opts.OnEscape,
		onOutsidePress: opts.OnOutsidePress,
	}
	if !l.persistent {
		currentLayerKey.Provide(cx, l)
	}
	stack.layers = append(stack.layers, l)

	setActive := func(on bool) {
		if l.disposed || l.activeState == on {
			return
		}
		l.activeState = on
		if on {
			if l.persistent {
				l.order = math.MaxInt
			} else {
				stack.nextOrder++
				l.order = stack.nextOrder
			}
		} else {
			l.order = 0
		}
		stack.bump()
	}

	cx.Effect(func() {
		on := opts.Active == nil || opts.Active()
		setActive(on)
		if on && !l.persistent {
			// Back handlers run newest first and rest while their owner's
			// views are hidden, so each open layer binds its own; the stack
			// still routes the gesture to the topmost layer.
			cx.OnBackPress(func() bool { return stack.DismissEscape() })
		}
	})

	cx.Cleanup(func() {
		l.disposed = true
		wasActive := l.activeState
		l.activeState = false
		l.order = 0
		stack.layers = slices.DeleteFunc(stack.layers, func(item *Layer) bool { return item == l })
		if wasActive {
			stack.bump()
		}
	})
	return l
}

// NewPersistentLayer registers a persistent layer (such as a toast region) on
// cx's LayerStack for cx's lifetime.
func NewPersistentLayer(cx *core.Scope, refs ...*core.Ref) *Layer {
	return NewLayer(cx, LayerOptions{
		Persistent: true,
		Refs:       refs,
	})
}

// Stack returns the LayerStack that owns this layer.
func (l *Layer) Stack() *LayerStack { return l.stack }

// Parent returns this layer's parent layer, or nil.
func (l *Layer) Parent() *Layer { return l.parent }

// Active reports whether this layer is currently active. Tracked.
func (l *Layer) Active() bool {
	if l == nil || l.stack == nil {
		return false
	}
	l.stack.version.Get()
	return l.activeState
}

// IsTop reports whether this layer is currently the topmost active layer. Tracked.
func (l *Layer) IsTop() bool {
	if l == nil || l.stack == nil {
		return false
	}
	return l.stack.IsTop(l)
}

func (l *Layer) isTopUntracked() bool {
	if l == nil || l.stack == nil || !l.activeState {
		return false
	}
	return l.stack.topUntracked() == l
}

// Order returns this layer's open-order rank (0 when inactive, math.MaxInt for
// active persistent layers). Tracked.
func (l *Layer) Order() int {
	if l == nil || l.stack == nil {
		return 0
	}
	l.stack.version.Get()
	return l.order
}

// Modal reports whether this layer was configured as modal.
func (l *Layer) Modal() bool { return l != nil && l.modal }

// Blocking reports whether this layer blocks lower-layer shortcuts while active.
func (l *Layer) Blocking() bool { return l != nil && l.blocking }

// Persistent reports whether this layer is a persistent layer.
func (l *Layer) Persistent() bool { return l != nil && l.persistent }

// AddRef appends ref to the set of element references considered inside this
// layer (ignoring nil and duplicates).
func (l *Layer) AddRef(ref *core.Ref) {
	if l == nil || ref == nil || slices.Contains(l.refs, ref) {
		return
	}
	l.refs = append(l.refs, ref)
}

func (l *Layer) containsOwnPoint(pt core.Point) bool {
	if l.contains != nil && l.contains(pt) {
		return true
	}
	for _, ref := range l.refs {
		if refContainsPoint(ref, pt) {
			return true
		}
	}
	return false
}

// ContainsPoint reports whether surface point pt falls inside this layer or any
// active layer nested under it.
func (l *Layer) ContainsPoint(pt core.Point) bool {
	if l == nil {
		return false
	}
	if l.containsOwnPoint(pt) {
		return true
	}
	if l.stack == nil {
		return false
	}
	for _, other := range l.stack.layers {
		if other != l && other.activeState && other.parent == l && other.ContainsPoint(pt) {
			return true
		}
	}
	return false
}

func (l *Layer) holdsFocusTree() bool {
	if l == nil {
		return false
	}
	for _, ref := range l.refs {
		if ref != nil && ref.HoldsFocus() {
			return true
		}
	}
	if l.stack == nil {
		return false
	}
	for _, other := range l.stack.layers {
		if other != l && other.activeState && other.parent == l && other.holdsFocusTree() {
			return true
		}
	}
	return false
}

func refContainsPoint(ref *core.Ref, pt core.Point) bool {
	if ref == nil {
		return false
	}
	if _, ok := ref.HitTest(pt); ok {
		return true
	}
	if b, ok := ref.Bounds(); ok {
		return pt.X >= b.Origin.X && pt.X <= b.Origin.X+b.Size.Width &&
			pt.Y >= b.Origin.Y && pt.Y <= b.Origin.Y+b.Size.Height
	}
	return false
}

// DismissOptions configures a scope-owned Dismiss controller for an overlay,
// dialog, popover, menu, or sheet.
type DismissOptions struct {
	// Stack overrides the scope tree's LayerStack when non-nil.
	Stack *LayerStack
	// Parent nests this layer under an existing Layer. When nil, an enclosing
	// Layer in cx's scope chain is inherited automatically.
	Parent *Layer
	// Popup integrates directly with a Popup controller: Open defaults to
	// Popup.Open, dismiss calls Popup.Cancel, and focus return coordinates
	// with the popup's open state.
	Popup *Popup
	// Open reports whether the layer is open when Popup is nil. When both Popup
	// and Open are nil, the layer is active for cx's lifetime.
	Open func() bool
	// OnDismiss runs when an allowed dismissal occurs.
	OnDismiss func(reason Reason)
	// Dismissible dynamically decides whether user dismissal (Escape, outside
	// press, backdrop) is allowed. Defaults to true when nil.
	Dismissible func() bool
	// OnDismissAttempt runs when a user dismissal attempt is refused by
	// Dismissible, NoCloseOnEscape, NoCloseOnOutsidePress or Allow.
	OnDismissAttempt func(reason Reason)
	// NoCloseOnEscape refuses Escape/Back dismissals.
	NoCloseOnEscape bool
	// NoCloseOnOutsidePress refuses outside-press and backdrop dismissals.
	NoCloseOnOutsidePress bool
	// Allow, when set, decides for each user dismissal whether it is
	// allowed, after NoCloseOnEscape, NoCloseOnOutsidePress and
	// Dismissible; a refused one runs OnDismissAttempt.
	Allow func(reason Reason) bool
	// Modal marks the layer as modal: blocks lower-layer shortcuts, shields
	// outside presses, and enables focus containment unless NoContainFocus is true.
	Modal bool
	// Shield stops outside presses from propagating to lower layers even when
	// Modal is false.
	Shield bool
	// ContainFocus keeps keyboard focus inside Panel while this layer is the
	// topmost active layer. Automatically enabled when Modal is true unless
	// NoContainFocus is true.
	ContainFocus bool
	// NoContainFocus disables automatic focus containment on Modal layers.
	NoContainFocus bool
	// InitialFocus optionally returns the Ref to focus when the layer opens.
	InitialFocus func() *core.Ref
	// ReturnFocus optionally overrides where focus returns on close (except for
	// ReasonOutsidePress and ReasonFocusOut). Defaults to Trigger, then the
	// element focused before opening.
	ReturnFocus func() *core.Ref
	// Trigger is the element that opened the layer; counted as inside the layer
	// for outside-press checks and used as the default focus-return target.
	Trigger *core.Ref
	// Panel is the layer's content container; counted as inside the layer and
	// used for focus containment and focus-return checks.
	Panel *core.Ref
	// Contains optionally extends inside-hit detection beyond Panel and Trigger.
	Contains func(pt core.Point) bool
}

// Dismiss coordinates a dismissible overlay layer's Escape/Back handling,
// outside-press dismissal, optional modal focus containment, and focus return.
type Dismiss struct {
	cx                    *core.Scope
	popup                 *Popup
	openFn                func() bool
	onDismiss             func(Reason)
	dismissible           func() bool
	onDismissAttempt      func(Reason)
	noCloseOnEscape       bool
	noCloseOnOutsidePress bool
	allow                 func(Reason) bool
	containFocus          bool
	initialFocus          func() *core.Ref
	returnFocus           func() *core.Ref
	trigger               *core.Ref
	panel                 *core.Ref
	layer                 *Layer
	lastReason            Reason
	returnPrev            *core.Ref
	panelFocused          bool
	lastInsideFocus       *core.Ref
	disposed              bool
}

// NewDismiss creates a Dismiss controller owned by cx and enrolls its layer
// into cx's LayerStack.
func NewDismiss(cx *core.Scope, opts DismissOptions) *Dismiss {
	openFn := opts.Open
	if openFn == nil && opts.Popup != nil {
		openFn = opts.Popup.Open
	}
	d := &Dismiss{
		cx:                    cx,
		popup:                 opts.Popup,
		openFn:                openFn,
		onDismiss:             opts.OnDismiss,
		dismissible:           opts.Dismissible,
		onDismissAttempt:      opts.OnDismissAttempt,
		noCloseOnEscape:       opts.NoCloseOnEscape,
		noCloseOnOutsidePress: opts.NoCloseOnOutsidePress,
		allow:                 opts.Allow,
		containFocus:          opts.ContainFocus || (opts.Modal && !opts.NoContainFocus),
		initialFocus:          opts.InitialFocus,
		returnFocus:           opts.ReturnFocus,
		trigger:               opts.Trigger,
		panel:                 opts.Panel,
	}

	var refs []*core.Ref
	if d.panel != nil {
		refs = append(refs, d.panel)
	}
	if d.trigger != nil {
		refs = append(refs, d.trigger)
	}

	d.layer = NewLayer(cx, LayerOptions{
		Stack:    opts.Stack,
		Parent:   opts.Parent,
		Active:   openFn,
		Modal:    opts.Modal,
		Shield:   opts.Shield,
		Refs:     refs,
		Contains: opts.Contains,
		OnEscape: func() {
			d.Dismiss(ReasonEscapeKey)
		},
		OnOutsidePress: func(core.Point) {
			d.Dismiss(ReasonOutsidePress)
		},
	})

	cx.Cleanup(func() {
		d.disposed = true
	})

	var was bool
	cx.Effect(func() {
		isOpen := true
		if d.openFn != nil {
			isOpen = d.openFn()
		}
		if !was && isOpen {
			d.lastReason = 0
			d.panelFocused = false
			d.lastInsideFocus = nil
			d.returnPrev = core.FocusedRef(cx)
			if d.initialFocus != nil {
				cx.Post(func() {
					if d.disposed || !d.openUntracked() || !d.layer.isTopUntracked() {
						return
					}
					if target := d.initialFocus(); target != nil {
						d.lastInsideFocus = target
						target.Focus()
					}
				})
			}
		} else if was && !isOpen {
			reason := d.lastReason
			d.lastReason = 0
			if reason == 0 && d.popup != nil {
				reason = d.popup.asked
			}
			shouldReturn := reason != ReasonOutsidePress && reason != ReasonFocusOut && d.shouldReturnFocus()
			target := d.pickReturnTarget()
			d.panelFocused = false
			d.lastInsideFocus = nil
			d.returnPrev = nil
			if shouldReturn && target != nil {
				target.Focus()
			}
		}
		was = isOpen
	})

	return d
}

// Layer returns the underlying Layer entry in the LayerStack.
func (d *Dismiss) Layer() *Layer { return d.layer }

// SetModal changes the layer's modality while it lives: modal blocks
// lower-layer shortcuts and shields outside presses, and containFocus keeps
// keyboard focus inside the panel, as DismissOptions' Modal and
// ContainFocus do.
func (d *Dismiss) SetModal(modal, containFocus bool) {
	if d == nil || d.layer == nil {
		return
	}
	l := d.layer
	d.containFocus = containFocus
	if l.modal == modal {
		return
	}
	l.modal, l.blocking, l.shield = modal, modal, modal
	l.stack.bump()
}

// Open reports whether the dismissible layer is currently open. Tracked.
func (d *Dismiss) Open() bool {
	if d == nil {
		return false
	}
	if d.openFn == nil {
		return !d.disposed
	}
	return d.openFn()
}

func (d *Dismiss) openUntracked() bool {
	if d == nil || d.disposed {
		return false
	}
	if d.openFn == nil {
		return true
	}
	return core.Untracked(d.cx, d.openFn)
}

// IsTop reports whether this layer is currently the topmost active layer. Tracked.
func (d *Dismiss) IsTop() bool {
	if d == nil || d.layer == nil {
		return false
	}
	return d.layer.IsTop()
}

func (d *Dismiss) allowed(reason Reason) bool {
	switch reason {
	case ReasonEscapeKey:
		if d.noCloseOnEscape {
			return false
		}
	case ReasonOutsidePress, ReasonBackdropPress:
		if d.noCloseOnOutsidePress {
			return false
		}
	}
	if d.dismissible != nil && !core.Untracked(d.cx, d.dismissible) {
		return false
	}
	return d.allow == nil || d.allow(reason)
}

// Dismiss attempts to close the layer for reason. If blocked by Dismissible or
// NoClose* options, it invokes OnDismissAttempt (and Popup.Cancel with
// keepOpen=true when integrated with Popup) and returns false.
func (d *Dismiss) Dismiss(reason Reason) bool {
	if d == nil || d.disposed || !d.openUntracked() {
		return false
	}
	if reason == 0 {
		reason = ReasonEscapeKey
	}
	if !d.allowed(reason) {
		if d.onDismissAttempt != nil {
			d.onDismissAttempt(reason)
		}
		if d.popup != nil {
			d.popup.Cancel(reason, true)
		}
		return false
	}
	d.lastReason = reason
	if d.popup != nil {
		d.popup.Cancel(reason, false)
	}
	if d.onDismiss != nil {
		d.onDismiss(reason)
	}
	return true
}

// HandleOutsidePress routes an outside press at surface point pt through this
// layer's LayerStack.
func (d *Dismiss) HandleOutsidePress(pt core.Point) bool {
	if d == nil || d.layer == nil || d.layer.stack == nil {
		return false
	}
	return d.layer.stack.DismissOutside(pt)
}

// BindOverlay wires a core.Overlay's Ref, OnCancel, and OnPressOutside to this
// Dismiss controller and its LayerStack.
func (d *Dismiss) BindOverlay(o core.Overlay) core.Overlay {
	if o.Ref == nil {
		if d.panel == nil {
			d.panel = new(core.Ref)
		}
		o.Ref = d.panel
	} else if d.panel == nil {
		d.panel = o.Ref
	}
	d.layer.AddRef(o.Ref)

	onCancel := o.OnCancel
	o.OnCancel = func() {
		d.layer.stack.DismissEscape()
		if onCancel != nil {
			onCancel()
		}
	}

	onOutside := o.OnPressOutside
	o.OnPressOutside = func(at core.Point) {
		d.layer.stack.DismissOutside(at)
		if onOutside != nil {
			onOutside(at)
		}
	}
	return o
}

// BindPanel registers v as the layer's content panel and, when focus
// containment is enabled, keeps keyboard focus inside the panel while this
// layer is the topmost active layer.
func (d *Dismiss) BindPanel(cx *core.Scope, v core.View) core.View {
	if v.Ref == nil {
		if d.panel == nil {
			d.panel = new(core.Ref)
		}
		v.Ref = d.panel
	} else if d.panel == nil {
		d.panel = v.Ref
	}
	d.layer.AddRef(v.Ref)

	onFocusIn, onFocusOut := v.OnFocusIn, v.OnFocusOut
	v.OnFocusIn = func() {
		d.panelFocused = true
		if f := core.FocusedRef(cx); f != nil {
			d.lastInsideFocus = f
		}
		if onFocusIn != nil {
			onFocusIn()
		}
	}
	v.OnFocusOut = func() {
		if onFocusOut != nil {
			onFocusOut()
		}
		if d.disposed || !d.openUntracked() {
			// Keep panelFocused intact while closing so the close effect can
			// restore focus to Trigger or the previously focused element.
			return
		}
		if !d.containFocus || !d.containsUntracked() {
			// Focus that leaves for no element, as a mouse press on a
			// button inside the panel takes it, still returns on close.
			d.cx.Post(func() {
				if core.FocusedRef(d.cx) != nil && !d.panelHoldsFocus() {
					d.panelFocused = false
				}
			})
			return
		}
		d.cx.Post(func() {
			if d.disposed || !d.openUntracked() || !d.containsUntracked() {
				return
			}
			if d.containsFocus() {
				d.panelFocused = true
				return
			}
			if target := d.pickContainTarget(); target != nil {
				d.panelFocused = true
				target.Focus()
			} else {
				d.panelFocused = false
			}
		})
	}
	return v
}

// BindBackdrop configures a backdrop view as non-focusable and routes its press
// to Dismiss(ReasonBackdropPress).
func (d *Dismiss) BindBackdrop(v core.View) core.View {
	v.NoFocus = true
	onPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		d.Dismiss(ReasonBackdropPress)
		if onPress != nil {
			onPress(ev)
		}
	}
	return v
}

// BindTrigger registers v as the trigger element for outside-press containment
// and default focus return.
func (d *Dismiss) BindTrigger(v core.View) core.View {
	if v.Ref == nil {
		if d.trigger == nil {
			d.trigger = new(core.Ref)
		}
		v.Ref = d.trigger
	} else if d.trigger == nil {
		d.trigger = v.Ref
	}
	d.layer.AddRef(v.Ref)
	return v
}

// containsUntracked reports whether d keeps the focus inside its panel: it
// is the topmost layer, or the topmost blocking one, which a non-blocking
// layer opened above it outside it, such as a tooltip whose trigger the
// focus just reached, does not take the focus from.
func (d *Dismiss) containsUntracked() bool {
	if d.layer.isTopUntracked() {
		return true
	}
	if !d.layer.blocking || !d.layer.activeState {
		return false
	}
	order, ok := d.layer.stack.topBlockingOrderUntracked()
	return ok && order == d.layer.order
}

// containsFocus reports whether focus stays inside the layer for focus
// containment: in its panel, another of its refs or a child layer, but not
// on its trigger, which sits outside the panel. Focus in a persistent layer
// (a toast region) above it counts too, so its shortcut can reach it.
func (d *Dismiss) containsFocus() bool {
	if d.trigger != nil && d.trigger.HoldsFocus() && !d.panelHoldsFocus() {
		return false
	}
	return d.panelHoldsFocus() || d.layer.holdsFocusTree() || d.layer.stack.persistentHoldsFocus()
}

func (d *Dismiss) panelHoldsFocus() bool {
	return d.panel != nil && d.panel.HoldsFocus()
}

func (d *Dismiss) shouldReturnFocus() bool {
	if d.panelHoldsFocus() || d.panelFocused {
		return true
	}
	return d.panel == nil && core.FocusedRef(d.cx) == nil
}

func (d *Dismiss) pickReturnTarget() *core.Ref {
	if d.returnFocus != nil {
		if ref := d.returnFocus(); ref != nil {
			return ref
		}
	}
	if d.trigger != nil {
		return d.trigger
	}
	return d.returnPrev
}

func (d *Dismiss) pickContainTarget() *core.Ref {
	if d.lastInsideFocus != nil {
		return d.lastInsideFocus
	}
	if d.initialFocus != nil {
		if ref := d.initialFocus(); ref != nil {
			return ref
		}
	}
	return d.panel
}
