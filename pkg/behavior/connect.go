package behavior

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

const defaultConnectRadius = core.Points(28)

// ConnectDraft is a connection being drawn: from the port From toward the
// port To when HasTo, else toward At, the loose end, in the units Point
// gives. Keyboard is set while the keys draw it.
type ConnectDraft[K comparable] struct {
	From     K
	To       K
	HasTo    bool
	At       core.Point
	Keyboard bool
}

// ConnectRole is what a port is to the connection being drawn.
type ConnectRole uint8

const (
	// ConnectIdle is a port while nothing is drawn, or one that cannot
	// take the connection being drawn.
	ConnectIdle ConnectRole = iota
	// ConnectSource is the port the connection starts from.
	ConnectSource
	// ConnectTarget is the port the connection would end on now.
	ConnectTarget
	// ConnectCandidate is a port the connection could end on.
	ConnectCandidate
)

// ConnectMessageKind is the step of a connection a ConnectMessage
// announces.
type ConnectMessageKind uint8

const (
	// ConnectStarted is a connection started from From.
	ConnectStarted ConnectMessageKind = iota + 1
	// ConnectTargeted is To chosen as the end.
	ConnectTargeted
	// ConnectNoTarget is Enter pressed, or an arrow, with no port to
	// connect to there.
	ConnectNoTarget
	// ConnectConnected is From connected to To.
	ConnectConnected
	// ConnectRefused is the app's Connect refusing From to To.
	ConnectRefused
	// ConnectCanceled is the connection dropped.
	ConnectCanceled
)

// ConnectMessage is a step of a connection, for ConnectOptions.Message.
type ConnectMessage[K comparable] struct {
	Kind     ConnectMessageKind
	From, To K
}

// DefaultConnectMessage is the default announcement of a step: "Connecting
// from A. Choose a port with the arrow keys, then press Enter." for a
// keyboard start, "A to B", "No port to connect to", "Connected A to B",
// "Cannot connect A to B" and "Connection canceled".
func DefaultConnectMessage[K comparable](m ConnectMessage[K], label func(K) string, keyboard bool) string {
	switch m.Kind {
	case ConnectStarted:
		if keyboard {
			return "Connecting from " + label(m.From) + ". Choose a port with the arrow keys, then press Enter."
		}
		return "Connecting from " + label(m.From)
	case ConnectTargeted:
		return label(m.From) + " to " + label(m.To)
	case ConnectNoTarget:
		return "No port to connect to"
	case ConnectConnected:
		return "Connected " + label(m.From) + " to " + label(m.To)
	case ConnectRefused:
		return "Cannot connect " + label(m.From) + " to " + label(m.To)
	case ConnectCanceled:
		return "Connection canceled"
	}
	return ""
}

// ConnectOptions configures a Connect.
type ConnectOptions[K comparable] struct {
	// Connect makes the connection from from to to, for ReasonDrag, ReasonKeyboard
	// or the reason Commit is given, and reports whether it went through. The app decides what to keep:
	// a connection again may remove it.
	Connect func(from, to K, reason Reason) bool
	// CanConnect reports whether from can connect to to; any port to any
	// other when nil.
	CanConnect func(from, to K) bool
	// Point turns a point in the window (surface points) into the units
	// of ConnectDraft.At, as a canvas's Viewport.ToCanvas of the point in
	// its frame; window points when nil.
	Point func(p core.Point) core.Point
	// Radius is how near, in screen points, the pointer must come to a
	// port's middle to snap to it; 28 when nil. It is in screen points, so
	// it stays the same at any zoom.
	Radius func() core.Points
	// Label names a port for screen readers; fmt.Sprint of its key when
	// nil.
	Label func(K) string
	// Message is what screen readers hear at each step;
	// DefaultConnectMessage when nil.
	Message func(m ConnectMessage[K], label func(K) string, keyboard bool) string
	// Disabled blocks starting a connection while it returns true.
	Disabled func() bool
}

// Connect draws a connection from one port to another, as between the
// nodes of a canvas: a pointer drags from a port and snaps to the nearest
// port it may connect to within Radius, connecting as it lifts there; the
// keyboard starts one with Start (from a node's key or action), chooses a
// port with the arrows by on-screen position, connects with Enter or
// Space and drops it with Escape or Tab. Each step is announced. Render
// Draft as the line being drawn and Role on each port.
type Connect[K comparable] struct {
	cx    *core.Scope
	opts  ConnectOptions[K]
	ports map[K]*core.Ref
	order []K
	draft *core.Signal[*ConnectDraft[K]]
}

// NewConnect creates a Connect owned by cx.
func NewConnect[K comparable](cx *core.Scope, opts ConnectOptions[K]) *Connect[K] {
	return &Connect[K]{
		cx:    cx,
		opts:  opts,
		ports: map[K]*core.Ref{},
		draft: core.NewSignalFunc[*ConnectDraft[K]](cx, nil, func(a, b *ConnectDraft[K]) bool {
			return a == b || a != nil && b != nil && *a == *b
		}),
	}
}

// Draft returns the connection being drawn and whether there is one.
// Tracked.
func (c *Connect[K]) Draft() (ConnectDraft[K], bool) {
	d := c.draft.Get()
	if d == nil {
		return ConnectDraft[K]{}, false
	}
	return *d, true
}

// Active reports whether a connection is being drawn. Tracked.
func (c *Connect[K]) Active() bool { return c.draft.Get() != nil }

// Role returns what port is to the connection being drawn. Tracked.
func (c *Connect[K]) Role(port K) ConnectRole {
	d := c.draft.Get()
	switch {
	case d == nil:
		return ConnectIdle
	case d.From == port:
		return ConnectSource
	case d.HasTo && d.To == port:
		return ConnectTarget
	case c.can(d.From, port):
		return ConnectCandidate
	}
	return ConnectIdle
}

func (c *Connect[K]) can(from, to K) bool {
	if c.opts.CanConnect != nil {
		return c.opts.CanConnect(from, to)
	}
	return from != to
}

func (c *Connect[K]) label(k K) string {
	if c.opts.Label != nil {
		return c.opts.Label(k)
	}
	return fmt.Sprint(k)
}

func (c *Connect[K]) say(kind ConnectMessageKind, d ConnectDraft[K], politeness Politeness) {
	Announce(c.cx, c.message(kind, d), politeness)
}

func (c *Connect[K]) point(p core.Point) core.Point {
	if c.opts.Point != nil {
		return c.opts.Point(p)
	}
	return p
}

func (c *Connect[K]) radius() core.Points {
	if c.opts.Radius != nil {
		if r := core.Untracked(c.cx, c.opts.Radius); r > 0 {
			return r
		}
	}
	return defaultConnectRadius
}

func (c *Connect[K]) disabled() bool {
	return c.opts.Disabled != nil && core.Untracked(c.cx, c.opts.Disabled)
}

// placed returns the ports on screen with their boxes, in the order they
// were bound.
func (c *Connect[K]) placed() ([]K, []core.Bounds) {
	var keys []K
	var boxes []core.Bounds
	for _, k := range c.order {
		if b, ok := c.ports[k].Bounds(); ok {
			keys = append(keys, k)
			boxes = append(boxes, b)
		}
	}
	return keys, boxes
}

func middleOf(b core.Bounds) core.Point {
	return core.Point{X: b.Origin.X + b.Size.Width/2, Y: b.Origin.Y + b.Size.Height/2}
}

// BindPort makes v the port key: a pointer dragging from it draws a
// connection, and the connection being drawn can end on it. It keeps v's
// Ref and handlers.
func (c *Connect[K]) BindPort(v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	if _, ok := c.ports[key]; !ok {
		c.order = append(c.order, key)
	}
	c.ports[key] = v.Ref
	if v.PanActivation == (core.PanActivation{}) {
		v.PanActivation = core.PanActivation{ActiveOffsetX: 3, ActiveOffsetY: 3}
	}
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		c.pan(key, ev)
		if pan != nil {
			pan(ev)
		}
	}
	return v
}

// Forget drops a port that is no longer shown, as a removed node's.
func (c *Connect[K]) Forget(key K) {
	if _, ok := c.ports[key]; ok {
		delete(c.ports, key)
		c.order = slices.DeleteFunc(c.order, func(k K) bool { return k == key })
	}
}

func (c *Connect[K]) pan(key K, ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if c.draft.GetUntracked() != nil || c.disabled() {
			return
		}
		d := ConnectDraft[K]{From: key, At: c.point(ev.PagePosition)}
		c.draft.Set(&d)
		c.say(ConnectStarted, d, Polite)
		c.follow(ev.PagePosition)
	case core.GestureChanged:
		if d := c.draft.GetUntracked(); d != nil && !d.Keyboard && d.From == key {
			c.follow(ev.PagePosition)
		}
	case core.GestureEnded:
		d := c.draft.GetUntracked()
		if d == nil || d.Keyboard || d.From != key {
			return
		}
		c.follow(ev.PagePosition)
		if d := c.draft.GetUntracked(); d.HasTo {
			c.Commit(ReasonDrag)
		} else {
			c.Cancel()
		}
	case core.GestureCancelled:
		if d := c.draft.GetUntracked(); d != nil && !d.Keyboard && d.From == key {
			c.Cancel()
		}
	}
}

// follow moves the loose end to at, a point in the window, snapping to
// the nearest port within Radius that the connection can end on.
func (c *Connect[K]) follow(at core.Point) {
	d := *c.draft.GetUntracked()
	d.At = c.point(at)
	keys, boxes := c.placed()
	best, bestDist := -1, float64(c.radius())
	for i, k := range keys {
		if k == d.From || !c.can(d.From, k) {
			continue
		}
		m := middleOf(boxes[i])
		if dist := math.Hypot(float64(m.X-at.X), float64(m.Y-at.Y)); dist <= bestDist {
			best, bestDist = i, dist
		}
	}
	was := d
	if best >= 0 {
		d.To, d.HasTo = keys[best], true
	} else {
		var zero K
		d.To, d.HasTo = zero, false
	}
	c.draft.Set(&d)
	if d.HasTo && (!was.HasTo || was.To != d.To) {
		c.say(ConnectTargeted, d, Polite)
	}
}

// Start begins a connection from from for the keyboard, ending one being
// drawn first; the arrows then choose its end. It reports whether from is
// a bound port that can connect to any port shown.
func (c *Connect[K]) Start(from K) bool {
	if _, ok := c.ports[from]; !ok || c.disabled() {
		return false
	}
	keys, _ := c.placed()
	if !slices.ContainsFunc(keys, func(k K) bool { return k != from && c.can(from, k) }) {
		Announce(c.cx, c.message(ConnectNoTarget, ConnectDraft[K]{From: from, Keyboard: true}), Polite)
		return false
	}
	if c.draft.GetUntracked() != nil {
		c.draft.Set(nil)
	}
	d := ConnectDraft[K]{From: from, Keyboard: true}
	if r, ok := c.ports[from]; ok {
		if b, ok := r.Bounds(); ok {
			d.At = c.point(middleOf(b))
		}
	}
	c.draft.Set(&d)
	c.say(ConnectStarted, d, Polite)
	return true
}

func (c *Connect[K]) message(kind ConnectMessageKind, d ConnectDraft[K]) string {
	m := ConnectMessage[K]{Kind: kind, From: d.From, To: d.To}
	if c.opts.Message != nil {
		return c.opts.Message(m, c.label, d.Keyboard)
	}
	return DefaultConnectMessage(m, c.label, d.Keyboard)
}

// Target makes to, a bound port, the end of the connection being drawn.
// It reports whether the connection can end there.
func (c *Connect[K]) Target(to K) bool {
	cur := c.draft.GetUntracked()
	if _, ok := c.ports[to]; !ok || cur == nil || to == cur.From || !c.can(cur.From, to) {
		return false
	}
	d := *cur
	d.To, d.HasTo = to, true
	if r, ok := c.ports[to]; ok {
		if b, ok := r.Bounds(); ok {
			d.At = c.point(middleOf(b))
		}
	}
	c.draft.Set(&d)
	if !cur.HasTo || cur.To != to {
		c.say(ConnectTargeted, d, Polite)
	}
	return true
}

// Commit connects the connection being drawn to its end through Connect,
// for reason (ReasonImperative when zero), and announces the result. It
// reports whether it connected; with no end chosen it announces so and
// keeps drawing.
func (c *Connect[K]) Commit(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	cur := c.draft.GetUntracked()
	if cur == nil {
		return false
	}
	d := *cur
	if !d.HasTo {
		c.say(ConnectNoTarget, d, Assertive)
		return false
	}
	c.draft.Set(nil)
	ok := c.opts.Connect != nil && c.opts.Connect(d.From, d.To, reason)
	if ok {
		c.say(ConnectConnected, d, Assertive)
	} else {
		c.say(ConnectRefused, d, Assertive)
	}
	return ok
}

// Cancel drops the connection being drawn and announces it. It reports
// whether one was.
func (c *Connect[K]) Cancel() bool {
	cur := c.draft.GetUntracked()
	if cur == nil {
		return false
	}
	c.draft.Set(nil)
	c.say(ConnectCanceled, *cur, Polite)
	return true
}

// Keys returns a node that binds Escape to drop the connection being
// drawn and, while the keyboard draws it, the arrows to choose its end
// by on-screen position, Enter and Space to connect, and Tab to drop it.
// Render it once near the ports.
func (c *Connect[K]) Keys() core.Node {
	always := core.KeyOptions{When: core.KeyAlways}
	return core.Show{
		When: func() bool { return c.draft.Get() != nil },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", always, func() { c.Cancel() })
			return core.Show{
				When: func() bool {
					d := c.draft.Get()
					return d != nil && d.Keyboard
				},
				Then: func(cx *core.Scope) core.Node {
					for key, dir := range map[string]Direction{"left": DirectionLeft, "right": DirectionRight, "up": DirectionUp, "down": DirectionDown} {
						cx.OnKeyWith(key, always, func() { c.arrow(dir) })
					}
					for _, key := range []string{"enter", "space"} {
						cx.OnKeyWith(key, always, func() { c.Commit(ReasonKeyboard) })
					}
					for _, key := range []string{"tab", "shift+tab"} {
						cx.OnKeyWith(key, always, func() { c.Cancel() })
					}
					return nil
				},
			}
		},
	}
}

// arrow chooses the nearest port in dir from the current end, or from
// the source before one is chosen.
func (c *Connect[K]) arrow(dir Direction) {
	cur := c.draft.GetUntracked()
	if cur == nil {
		return
	}
	from := cur.From
	if cur.HasTo {
		from = cur.To
	}
	ref, ok := c.ports[from]
	if !ok {
		return
	}
	at, ok := ref.Bounds()
	if !ok {
		return
	}
	keys, boxes := c.placed()
	var cands []K
	var cboxes []core.Bounds
	for i, k := range keys {
		if k != cur.From && k != from && c.can(cur.From, k) {
			cands = append(cands, k)
			cboxes = append(cboxes, boxes[i])
		}
	}
	if i := NearestInDirection(at, cboxes, dir); i >= 0 {
		c.Target(cands[i])
		return
	}
	c.say(ConnectNoTarget, *cur, Polite)
}
