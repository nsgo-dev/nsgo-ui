// Package resizable is a headless group of panels with handles between
// them that a person drags, or moves with the keyboard, to share the
// group's room, following the WAI-ARIA window splitter pattern.
//
//	resizable.Root{AutoSaveID: "editor", View: core.View{Label: "Editor", Style: ...,
//		Children: []core.Node{
//			resizable.Panel{ID: "files", DefaultSize: resizable.Percent(25),
//				MinSize: resizable.Points(160), Collapsible: true,
//				View: core.View{Label: "Files", Children: ...}},
//			resizable.Handle{View: core.View{Class: "bg-border"}},
//			resizable.Panel{ID: "code", MinSize: resizable.Percent(30), View: ...},
//		}}}
//
// The Root is a base.ResizablePanelGroup, each Panel a base.ResizablePanel
// and each Handle a base.ResizableHandle: base lays the panels out and
// takes the drags, the keys, the screen readers' steps and Escape, and
// nsgo-ui keeps the layout, asked of the app before each change.
//
// The layout is one size a panel, in percent of the group's size with the
// handles that take room left out, adding up to 100: controlled with
// Layout, or kept by Root from DefaultLayout or the panels' DefaultSize,
// the panels without one sharing what is left. OnLayoutChange can cancel
// each change and OnLayoutCommit reports the layout once an interaction
// ends: a drag as it lets go, every key at once. A panel's MinSize,
// MaxSize, DefaultSize and CollapsedSize are in Percent or in Points of
// the group.
//
// A Handle is base's band, an adjustable control (core.RoleAdjustable, as
// NSGo has no separator role) with a line in its middle that the Handle's
// class and style draw; it lies over the boundary taking no room unless
// TakesRoom. Its value is the size of the panel before it in percent, from
// the smallest to the largest size the layout lets it have. Dragging it
// moves the boundary, the panels after it giving way nearest first and a
// Collapsible panel collapsing once dragged past half its minimum; Escape
// during a drag puts the layout back. The arrow keys along the group (Left
// and Right mirrored in RTL, or Up and Down for a Vertical group) move it
// by Step points, Shift with them and Page Up / Page Down by LargeStep,
// stopping at a minimum before collapsing a panel; Home and End go to the
// ends, collapsing a panel that can; and Enter or a double press collapses
// the collapsible panel beside it, or brings it back to the size it had.
// Screen readers step it with their increment and decrement actions.
//
// With AutoSaveID the layout is kept in the app's storage as it is
// committed, in the format and under the key base.ResizablePanelGroup's
// AutoSave uses, and restored the next time a group of the same ID
// mounts. A layout an earlier nsgo-ui saved under AutoSaveID is read once
// and written again in that format.
//
// Every part shows its slot ("resizable", "resizable-panel",
// "resizable-handle") and the "orientation" data state; inside a Panel,
// primitive.Var reads the "resizable-panel-size" variable, its size in
// percent.
//
// Root registers a "resizable" component with the active agent.Bridge
// exposing its "layout", "orientation" and "collapsed" panel IDs, the panels
// as items, and the "setLayout", "resize" (a panel ID and a percent),
// "collapse" and "expand" actions. Root, panels and handles show the
// orientation as a data state, panels "collapsed" or "expanded", and handles
// and Root "dragging" while a handle is dragged, handles "disabled" while
// disabled.
package resizable

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/number"
)

// Root is the group of panels. Its View holds the Panels and Handles in
// order, lays them out along Orientation and names the group for agents
// with View.Label; View.Disabled stops resizing. Like
// base.ResizablePanelGroup it fills its container unless its style sizes
// it.
type Root struct {
	View core.View
	// Orientation is the direction the panels lie in: Horizontal side by
	// side, Vertical one above the other.
	Orientation primitive.Orientation
	// Layout makes the layout controlled: one size a panel, in percent.
	// A layout of another length is not used.
	Layout func() []float64
	// DefaultLayout is the layout before any change, over the panels'
	// DefaultSize.
	DefaultLayout []float64
	// OnLayoutChange runs for each change before it is applied, as a drag
	// moves too; Details.Cancel keeps the layout.
	OnLayoutChange func(layout []float64, d *primitive.Details)
	// OnLayoutCommit reports the layout once an interaction ends: as a
	// drag lets go, and after every other change.
	OnLayoutCommit func(layout []float64, d *primitive.Details)
	// AutoSaveID keeps the layout in the app's storage under this ID,
	// restoring it as the group mounts again.
	AutoSaveID string
	// Step is the points an arrow key moves a handle; 10 when 0.
	Step core.Points
	// LargeStep is the points Shift with an arrow key, Page Up and Page
	// Down move a handle; 4 steps when 0.
	LargeStep core.Points
	// Controller, when set, gets the group's API.
	Controller *Controller
}

type kind uint8

const (
	kindPanel kind = iota
	kindHandle
)

// entry is a panel or a handle the Root's children mounted.
type entry struct {
	kind  kind
	ref   *core.Ref
	panel Panel
	size  *core.Signal[float64] // the room a handle takes along the axis
}

func (e *entry) id(index int) string {
	if e.panel.ID != "" {
		return e.panel.ID
	}
	return strconv.Itoa(index + 1)
}

type rootCtx struct {
	cx          *core.Scope
	orientation primitive.Orientation
	state       *primitive.State[[]float64]
	comp        *primitive.Component
	entries     []*entry
	version     *core.Signal[int]
	groupSize   *core.Signal[float64]
	dragging    *core.Signal[*entry]
	defaults    []float64
	autoSave    string
	restore     map[string]float64
	// keyReason is the reason of the key a handle is handling, for the
	// change base asks about.
	keyReason behavior.Reason
	// asked says base asked about a change since it was last cleared.
	asked bool
	// step and large are the Root's Step and LargeStep.
	step, large core.Points
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/resizable.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("resizable." + part + " must be rendered inside resizable.Root")
	}
	return r
}

// add enrolls e until cx is cleaned up, keeping the entries in tree order.
func (r *rootCtx) add(cx *core.Scope, e *entry) {
	r.entries = append(r.entries, e)
	r.version.Set(r.version.GetUntracked() + 1)
	cx.Cleanup(func() {
		r.entries = slices.DeleteFunc(r.entries, func(x *entry) bool { return x == e })
		r.version.Set(r.version.GetUntracked() + 1)
	})
	// Parts mounted later than the first render sort into place once
	// they are on screen.
	cx.Post(func() {
		sorted := slices.Clone(r.entries)
		slices.SortStableFunc(sorted, func(a, b *entry) int {
			switch {
			case a.ref.Before(b.ref):
				return -1
			case b.ref.Before(a.ref):
				return 1
			}
			return 0
		})
		if !slices.Equal(sorted, r.entries) {
			r.entries = sorted
			r.version.Set(r.version.GetUntracked() + 1)
		}
	})
}

// panels returns the panel entries in order. Tracked.
func (r *rootCtx) panels() []*entry {
	r.version.Get()
	var out []*entry
	for _, e := range r.entries {
		if e.kind == kindPanel {
			out = append(out, e)
		}
	}
	return out
}

// indexOf returns e's place among the panels, or for a handle the index of
// the panel before it; -1 when there is none. Tracked.
func (r *rootCtx) indexOf(e *entry) int {
	r.version.Get()
	i := -1
	for _, x := range r.entries {
		if x.kind == kindPanel {
			i++
		}
		if x == e {
			return i
		}
	}
	return -1
}

// avail is the room the panels share, in points. Tracked.
func (r *rootCtx) avail() float64 {
	r.version.Get()
	size := r.groupSize.Get()
	for _, e := range r.entries {
		if e.kind == kindHandle {
			size -= e.size.Get()
		}
	}
	return size
}

// lims returns the panels' constraints in percent. Tracked.
func (r *rootCtx) lims() []limits {
	avail := r.avail()
	panels := r.panels()
	out := make([]limits, len(panels))
	for i, e := range panels {
		p := e.panel
		l := limits{
			min:         p.MinSize.percent(avail, 0),
			max:         p.MaxSize.percent(avail, 100),
			collapsible: p.Collapsible,
			collapsed:   p.CollapsedSize.percent(avail, 0),
		}
		if l.max < l.min {
			l.max = l.min
		}
		if l.collapsed > l.min {
			l.collapsed = l.min
		}
		out[i] = l
	}
	return out
}

func (r *rootCtx) ids() []string {
	panels := r.panels()
	out := make([]string, len(panels))
	for i, e := range panels {
		out[i] = e.id(i)
	}
	return out
}

// fallback is the layout before any change: the saved one, else
// DefaultLayout, else the panels' DefaultSize. Tracked.
func (r *rootCtx) fallback(lims []limits) []float64 {
	if saved := r.saved(lims); len(saved) == len(lims) {
		if out := normalize(saved, lims); out != nil {
			return out
		}
	}
	if out := normalize(r.defaults, lims); out != nil && len(r.defaults) == len(lims) {
		return out
	}
	panels := r.panels()
	if len(panels) == 0 {
		return nil
	}
	avail := r.avail()
	sizes := make([]float64, len(panels))
	left, unset := 100.0, 0
	for i, e := range panels {
		if s := e.panel.DefaultSize; s.IsSet() {
			sizes[i] = s.percent(avail, 0)
			left -= sizes[i]
		} else {
			sizes[i] = math.NaN()
			unset++
		}
	}
	for i := range sizes {
		if math.IsNaN(sizes[i]) {
			sizes[i] = math.Max(left, 0) / float64(unset)
		}
	}
	return normalize(sizes, lims)
}

// resolve returns raw as a layout fitting the panels, or the fallback when
// it has not one size a panel. Tracked.
func (r *rootCtx) resolve(raw []float64) []float64 {
	lims := r.lims()
	if len(raw) == len(lims) {
		if out := normalize(raw, lims); out != nil {
			return out
		}
	}
	return r.fallback(lims)
}

// layout returns the layout. Tracked.
func (r *rootCtx) layout() []float64 { return r.resolve(r.state.Get()) }

func (r *rootCtx) peek() []float64 { return core.Untracked(r.cx, r.layout) }

// savedLayout is what AutoSaveID keeps, as base.ResizablePanelGroup's
// AutoSave does: each panel's share in percent, negative for none, and
// whether it is collapsed, in the panels' order.
type savedLayout struct {
	Sizes     []float32 `json:"sizes"`
	Collapsed []bool    `json:"collapsed"`
}

// legacyLayout is what nsgo-ui kept under AutoSaveID before the group
// rendered base: the panel IDs and their sizes in percent, a JSON string
// of a primitive.Preference.
type legacyLayout struct {
	IDs    []string  `json:"ids"`
	Layout []float64 `json:"layout"`
}

// storageKey is the key base.ResizablePanelGroup keeps AutoSave id under.
func storageKey(id string) string { return "nsgo.resizable." + id }

// legacyKey is the key nsgo-ui kept AutoSaveID id under before.
func legacyKey(id string) string { return "nsgo-ui/resizable/" + id }

// saved returns the layout kept under AutoSaveID for panels with lims, or
// the one an earlier nsgo-ui kept until it is written again. Tracked.
func (r *rootCtx) saved(lims []limits) []float64 {
	if r.autoSave == "" {
		return nil
	}
	store := r.cx.Storage()
	if raw, ok := store.GetItem(storageKey(r.autoSave)); ok {
		return decodeSaved(raw, lims)
	}
	if raw, ok := store.GetItem(legacyKey(r.autoSave)); ok {
		return decodeLegacy(raw, r.ids())
	}
	return nil
}

// decodeSaved returns the layout raw keeps for panels with lims, nil when
// it keeps none for them.
func decodeSaved(raw string, lims []limits) []float64 {
	var s savedLayout
	if json.Unmarshal([]byte(raw), &s) != nil || len(s.Sizes) != len(lims) {
		return nil
	}
	out := make([]float64, len(lims))
	for i, v := range s.Sizes {
		switch {
		case i < len(s.Collapsed) && s.Collapsed[i] && lims[i].collapsible:
			out[i] = lims[i].collapsed
		case v < 0:
			return nil
		default:
			out[i] = float64(v)
		}
	}
	return out
}

// decodeLegacy returns the layout raw, kept by an earlier nsgo-ui, keeps
// for the panels ids, nil when it keeps none for them.
func decodeLegacy(raw string, ids []string) []float64 {
	var s legacyLayout
	var inner string
	if json.Unmarshal([]byte(raw), &inner) == nil {
		raw = inner
	}
	if json.Unmarshal([]byte(raw), &s) != nil || len(ids) == 0 || !slices.Equal(s.IDs, ids) {
		return nil
	}
	return s.Layout
}

// encode returns layout as what AutoSaveID keeps.
func encode(layout []float64, lims []limits) (string, error) {
	s := savedLayout{Sizes: make([]float32, len(layout)), Collapsed: make([]bool, len(layout))}
	for i, v := range layout {
		s.Sizes[i] = float32(v)
		s.Collapsed[i] = i < len(lims) && lims[i].isCollapsed(v)
	}
	data, err := json.Marshal(s)
	return string(data), err
}

func (r *rootCtx) save(layout []float64) {
	if r.autoSave == "" || len(layout) == 0 {
		return
	}
	if data, err := encode(layout, core.Untracked(r.cx, r.lims)); err == nil {
		_ = r.cx.Storage().SetItem(storageKey(r.autoSave), data)
	}
}

// migrate writes the layout an earlier nsgo-ui kept for the panels ids
// again as the group keeps it now, once, and forgets the old one.
func (r *rootCtx) migrate(ids []string, lims []limits) {
	store := r.cx.Storage()
	raw, ok := store.GetItem(legacyKey(r.autoSave))
	if !ok {
		return
	}
	if _, kept := store.GetItem(storageKey(r.autoSave)); kept {
		store.RemoveItem(legacyKey(r.autoSave))
		return
	}
	layout := normalize(decodeLegacy(raw, ids), lims)
	if layout == nil {
		// Not these panels, or not all of them yet.
		return
	}
	if data, err := encode(layout, lims); err == nil && store.SetItem(storageKey(r.autoSave), data) == nil {
		store.RemoveItem(legacyKey(r.autoSave))
	}
}

// apply requests next for reason and reports whether the layout changed.
func (r *rootCtx) apply(next []float64, reason behavior.Reason) bool {
	before := r.peek()
	if next == nil || sameLayout(before, next) {
		return false
	}
	if !r.state.Set(next, reason) {
		return false
	}
	r.collapsedChanges(before, r.peek(), reason)
	return true
}

// collapsedChanges remembers the size a panel collapsed from and reports
// panels that collapsed or expanded.
func (r *rootCtx) collapsedChanges(before, after []float64, reason behavior.Reason) {
	panels := core.Untracked(r.cx, r.panels)
	lims := core.Untracked(r.cx, r.lims)
	if len(before) != len(panels) || len(after) != len(panels) {
		return
	}
	for i, e := range panels {
		was, is := lims[i].isCollapsed(before[i]), lims[i].isCollapsed(after[i])
		if was == is {
			continue
		}
		if is {
			r.restore[e.id(i)] = before[i]
		}
		if fn := e.panel.OnCollapsedChange; fn != nil {
			d := primitive.NewDetails(r.cx, reason)
			fn(is, d)
		}
	}
}

// moveHandle moves the boundary after panel h by delta percent.
func (r *rootCtx) moveHandle(h int, delta float64, m mode, reason behavior.Reason) bool {
	lay := r.peek()
	return r.apply(resize(lay, core.Untracked(r.cx, r.lims), h, delta, m), reason)
}

// bounds returns the smallest and the largest size the panel before
// handle h can take. Tracked.
func (r *rootCtx) bounds(h int) (lo, hi float64) {
	lay, lims := r.layout(), r.lims()
	if h < 0 || h >= len(lay)-1 {
		return 0, 100
	}
	return resize(lay, lims, h, -200, modeBound)[h], resize(lay, lims, h, 200, modeBound)[h]
}

// setSize moves the boundary beside panel c so it is target percent.
func (r *rootCtx) setSize(c int, target float64, m mode, reason behavior.Reason) bool {
	lay := r.peek()
	if c < 0 || c >= len(lay) || len(lay) < 2 {
		return false
	}
	if c < len(lay)-1 {
		return r.moveHandle(c, target-lay[c], m, reason)
	}
	return r.moveHandle(c-1, lay[c]-target, m, reason)
}

// collapse collapses or expands panel c and reports whether it changed.
func (r *rootCtx) collapse(c int, collapse bool, reason behavior.Reason) bool {
	lims := core.Untracked(r.cx, r.lims)
	lay := r.peek()
	if c < 0 || c >= len(lims) || !lims[c].collapsible || lims[c].isCollapsed(lay[c]) == collapse {
		return false
	}
	if collapse {
		return r.setSize(c, lims[c].collapsed, modeBound, reason)
	}
	target := lims[c].min
	if s, ok := r.restore[core.Untracked(r.cx, r.ids)[c]]; ok && s > target {
		target = s
	}
	return r.setSize(c, target, modeStep, reason)
}

// toggle collapses or expands the collapsible panel beside handle h, the
// one before it first.
func (r *rootCtx) toggle(h int, reason behavior.Reason) bool {
	lims := core.Untracked(r.cx, r.lims)
	lay := r.peek()
	for _, c := range []int{h, h + 1} {
		if c >= 0 && c < len(lims) && lims[c].collapsible {
			return r.collapse(c, !lims[c].isCollapsed(lay[c]), reason)
		}
	}
	return false
}

func (r *rootCtx) find(id string) int {
	return slices.Index(core.Untracked(r.cx, r.ids), id)
}

func (r *rootCtx) disabled() bool { return r.state.Disabled() }

// orientationData returns the "orientation" data state.
func (r *rootCtx) orientationData() string {
	return primitive.DataValue(primitive.DataOrientation, r.orientation.String())
}

func (r *rootCtx) data() []string {
	out := []string{r.orientationData()}
	if r.dragging.Get() != nil {
		out = append(out, "dragging")
	}
	return out
}

func (r *rootCtx) axis() base.Axis {
	if r.orientation == primitive.Vertical {
		return base.Vertical
	}
	return base.Horizontal
}

// along returns b's length along the group.
func (r *rootCtx) along(b core.Bounds) float64 {
	if r.orientation == primitive.Vertical {
		return float64(b.Size.Height)
	}
	return float64(b.Size.Width)
}

// resizing hears a change base is about to make, a drag's, a key's, a
// screen reader's step or Escape putting a drag back, and asks the app
// about it; base makes it only when the layout took it.
func (r *rootCtx) resizing(ch base.ResizeChange) bool {
	r.asked = true
	lims := core.Untracked(r.cx, r.lims)
	var total core.Points
	for _, size := range ch.Sizes {
		total += size
	}
	if total <= 0 || len(ch.Sizes) != len(lims) {
		return true
	}
	// Shares of what the panels take together: base's Percents are of
	// the group's content box less its handles, the gaps between its
	// children left in.
	next := make([]float64, len(lims))
	for i, size := range ch.Sizes {
		next[i] = float64(size / total * 100)
		if i < len(ch.Collapsed) && ch.Collapsed[i] && lims[i].collapsible {
			next[i] = lims[i].collapsed
		}
	}
	next = normalize(next, lims)
	var reason behavior.Reason
	switch ch.Reason {
	case base.ResizeReasonDrag:
		reason = behavior.ReasonDrag
		r.state.Begin()
	case base.ResizeReasonKey:
		reason = r.keyReason
		if reason == 0 {
			reason = behavior.ReasonStepKey
		}
	case base.ResizeReasonCancel:
		reason = behavior.ReasonEscapeKey
	default:
		reason = behavior.ReasonStepKey
	}
	ok := sameLayout(r.peek(), next) || r.apply(next, reason)
	if ch.Reason == base.ResizeReasonCancel {
		r.dragging.Set(nil)
		r.state.Commit(reason)
	}
	return ok
}

// Render implements core.Node.
func (g Root) Render(cx *core.Scope) core.Node {
	v := g.View
	v.Ref = primitive.RefOr(v.Ref)
	r := &rootCtx{
		cx:          cx,
		orientation: g.Orientation,
		version:     core.NewSignal(cx, 0),
		groupSize:   core.NewSignal(cx, 0.0),
		dragging:    core.NewSignal[*entry](cx, nil),
		defaults:    g.DefaultLayout,
		autoSave:    g.AutoSaveID,
		step:        g.Step,
		large:       g.LargeStep,
		restore:     map[string]float64{},
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "resizable",
		Slot:      primitive.Slot("resizable", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
	})
	resolved := func(raw []float64) []float64 { return core.Untracked(cx, func() []float64 { return r.resolve(raw) }) }
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]float64]{
		Value:    g.Layout,
		Disabled: r.comp.Disabled,
		OnChange: g.OnLayoutChange,
		OnCommit: func(layout []float64, d *primitive.Details) {
			layout = resolved(layout)
			// Saved once the change is reported: the layout before the first
			// change is the saved one.
			cx.Post(func() { r.save(layout) })
			if g.OnLayoutCommit != nil {
				g.OnLayoutCommit(layout, d)
			}
		},
	}, func(a, b []float64) bool { return sameLayout(resolved(a), resolved(b)) })
	primitive.ExposeAs(r.comp, "layout", r.state, func(raw []float64) any { return resolved(raw) })
	r.comp.SetState(func() map[string]any {
		lay, lims, ids := r.layout(), r.lims(), r.ids()
		collapsed := []string{}
		for i := range lay {
			if i < len(lims) && lims[i].isCollapsed(lay[i]) {
				collapsed = append(collapsed, ids[i])
			}
		}
		return map[string]any{"orientation": r.orientation.String(), "collapsed": collapsed}
	})
	r.comp.SetItems(func() []agent.Item {
		var out []agent.Item
		for i, e := range r.panels() {
			id := e.id(i)
			out = append(out, agent.Item{Value: id, Label: primitive.LabelOf(e.panel.View, id)()})
		}
		return out
	})
	r.actions()
	g.Controller.attach(cx, r)
	if g.AutoSaveID != "" {
		cx.Effect(func() {
			ids, lims := r.ids(), r.lims()
			cx.Untrack(func() { r.migrate(ids, lims) })
		})
	}

	rootKey.Provide(cx, r)
	v = r.comp.Root(v)
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		// The panels share what is inside the group's padding and border,
		// as base measures it.
		cx.Untrack(func() {
			if box, ok := v.Ref.ContentBox(); ok {
				b = box
			}
		})
		r.groupSize.Set(r.along(b))
		if onLayout != nil {
			onLayout(b)
		}
	}
	group := primitive.Adopt(cx, base.ResizablePanelGroup{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Axis:       r.axis(),
		Children:   v.Children,
		OnResizing: r.resizing,
		// A drag's layout is reported as it lets go.
		OnResize:    func([]core.Points) { r.state.Commit(behavior.ReasonDrag) },
		Keyboard:    true,
		Step:        g.Step,
		LargeStep:   g.LargeStep,
		Disabled:    r.disabled,
		Class:       v.Class,
		Style:       v.Style,
		StyleFunc:   v.StyleFunc,
		HandleLabel: "Resize",
		TestID:      v.TestID,
		OnLayout:    v.OnLayout,
		Tooltip:     v.Tooltip,
	}, v)
	return primitive.Part{PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} }}.Bind(group)
}

func (r *rootCtx) blocked(reason behavior.Reason) error {
	return primitive.Blocked(r.comp, r.state, reason)
}

func (r *rootCtx) changed(ok bool, reason behavior.Reason) error {
	if ok {
		return nil
	}
	if err := r.blocked(reason); err != nil {
		return err
	}
	return nil
}

func (r *rootCtx) panelArg(args []any, action string) (int, error) {
	id, err := primitive.ArgString(args, action)
	if err != nil {
		return -1, err
	}
	c := r.find(id)
	if c < 0 {
		for i, e := range core.Untracked(r.cx, r.panels) {
			if primitive.LabelOf(e.panel.View, "")() == id {
				c = i
			}
		}
	}
	if c < 0 {
		return -1, fmt.Errorf("unknown resizable panel %q", id)
	}
	return c, nil
}

func (r *rootCtx) actions() {
	const reason = behavior.ReasonImperative
	r.comp.Action("setLayout", func(args []any) (any, error) {
		layout, err := floats(args, "setLayout")
		if err != nil {
			return nil, err
		}
		if err := r.setLayout(layout, reason); err != nil {
			return nil, err
		}
		return r.peek(), nil
	})
	r.comp.Action("resize", func(args []any) (any, error) {
		c, err := r.panelArg(args, "resize")
		if err != nil {
			return nil, err
		}
		size, err := primitive.ArgFloat(args[1:], "resize")
		if err != nil {
			return nil, err
		}
		if err := r.changed(r.setSize(c, size, modePointer, reason), reason); err != nil {
			return nil, err
		}
		return r.peek(), nil
	})
	for _, name := range []string{"collapse", "expand"} {
		r.comp.Action(name, func(args []any) (any, error) {
			c, err := r.panelArg(args, name)
			if err != nil {
				return nil, err
			}
			lims := core.Untracked(r.cx, r.lims)
			if !lims[c].collapsible {
				return nil, fmt.Errorf("resizable panel %q is not collapsible", core.Untracked(r.cx, r.ids)[c])
			}
			if err := r.changed(r.collapse(c, name == "collapse", reason), reason); err != nil {
				return nil, err
			}
			return r.peek(), nil
		})
	}
}

// setLayout applies layout, fitted to the panels, for reason.
func (r *rootCtx) setLayout(layout []float64, reason behavior.Reason) error {
	lims := core.Untracked(r.cx, r.lims)
	if len(layout) != len(lims) {
		return fmt.Errorf("resizable layout needs %d sizes, got %d", len(lims), len(layout))
	}
	next := normalize(layout, lims)
	if sameLayout(next, r.peek()) {
		return nil
	}
	if r.apply(next, reason) {
		return nil
	}
	if err := r.blocked(reason); err != nil {
		return err
	}
	return primitive.ErrCanceled
}

func floats(args []any, action string) ([]float64, error) {
	if len(args) == 1 {
		switch v := args[0].(type) {
		case []float64:
			return slices.Clone(v), nil
		case []any:
			args = v
		}
	}
	out := make([]float64, 0, len(args))
	for _, a := range args {
		f, err := primitive.ArgFloat([]any{a}, action)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// Panel is a panel of the group. Its View holds the panel's content and
// names it for agents.
type Panel struct {
	View core.View
	// ID tells the panel apart for agents and the Controller; its place,
	// from "1", when empty.
	ID string
	// DefaultSize is the panel's size before any change; the panels
	// without one share what the others leave.
	DefaultSize Size
	// MinSize and MaxSize bound the panel's size; 0 and 100 percent when
	// unset.
	MinSize, MaxSize Size
	// Collapsible lets the panel collapse to CollapsedSize (0 when unset)
	// below its MinSize.
	Collapsible   bool
	CollapsedSize Size
	// OnCollapsedChange runs after the panel collapsed or expanded.
	OnCollapsedChange func(collapsed bool, d *primitive.Details)
}

// PanelState is what a panel's content reads of it, each method tracked
// inside reactive computations.
type PanelState interface {
	// Size returns the panel's size in percent.
	Size() float64
	// Collapsed reports whether the panel is collapsed.
	Collapsed() bool
}

type panelCtx struct {
	r *rootCtx
	e *entry
}

func (p *panelCtx) Size() float64 {
	i, lay := p.r.indexOf(p.e), p.r.layout()
	if i < 0 || i >= len(lay) {
		return 0
	}
	return lay[i]
}

func (p *panelCtx) Collapsed() bool {
	i, lims := p.r.indexOf(p.e), p.r.lims()
	return i >= 0 && i < len(lims) && lims[i].isCollapsed(p.Size())
}

var panelKey = core.NewKey[*panelCtx]("nsgo-ui/resizable.Panel", nil)

// PanelOf returns the state of the panel cx renders in. Call it inside a
// Panel.
func PanelOf(cx *core.Scope) PanelState {
	p := panelKey.Use(cx)
	if p == nil {
		panic("resizable.PanelOf must be called inside resizable.Panel")
	}
	return p
}

// Render implements core.Node.
func (p Panel) Render(cx *core.Scope) core.Node {
	r := use(cx, "Panel")
	v := p.View
	v.Ref = primitive.RefOr(v.Ref)
	e := &entry{kind: kindPanel, ref: v.Ref, panel: p}
	r.add(cx, e)
	pc := &panelCtx{r: r, e: e}
	panelKey.Provide(cx, pc)
	primitive.ProvideVars(cx, primitive.Vars{"resizable-panel-size": pc.Size})
	// The layout is nsgo-ui's: base lays the panel out at its share, or
	// collapsed, and asks the Root before it changes either.
	bp := base.ResizablePanel{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		SizePercent: func() float32 { return float32(pc.Size()) },
		Collapsible: p.Collapsible,
		Collapsed:   pc.Collapsed,
		Class:       v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children,
		TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	bp.MinSize, bp.MinPercent = p.MinSize.lower()
	bp.MaxSize, bp.MaxPercent = p.MaxSize.upper()
	if s := p.CollapsedSize; s.IsSet() && s.Value > 0 {
		if s.Unit == UnitPoints {
			bp.CollapsedSize = core.Points(s.Value)
		} else {
			bp.CollapsedPercent = float32(min(s.Value, 100))
		}
	}
	return primitive.Part{
		Slot: primitive.Slot("resizable", "panel"),
		PartStates: func() core.PartStates {
			state := primitive.DataExpanded
			if pc.Collapsed() {
				state = "collapsed"
			}
			return core.PartStates{Data: []string{r.orientationData(), state}}
		},
	}.Bind(primitive.Adopt(cx, bp, v))
}

// Handle is the boundary between the panels before and after it, which a
// person drags or moves with the keyboard: base's band, its View's class
// and style drawing the line in its middle. It is labeled "Resize" unless
// its View says otherwise.
type Handle struct {
	View core.View
	// TakesRoom lays the band out between the panels, Thickness across,
	// rather than over their boundary taking none.
	TakesRoom bool
	// Thickness is the band's width across the group, which takes the
	// drag: 3 points when 0.
	Thickness core.Points
}

// Render implements core.Node.
func (hd Handle) Render(cx *core.Scope) core.Node {
	r := use(cx, "Handle")
	v := hd.View
	v.Ref = primitive.RefOr(v.Ref)
	e := &entry{kind: kindHandle, ref: v.Ref, size: core.NewSignal(cx, 0.0)}
	r.add(cx, e)
	label := v.Label
	if label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		label = "Resize"
	}
	h := func() int { return r.indexOf(e) }
	disabled := func() bool { return r.disabled() || v.Disabled != nil && v.Disabled() }
	hooks := primitive.Hooks(v)
	own := hooks.OnKeyDown
	// Runs before base's keys: the reason of the change base asks about.
	hooks.OnKeyDown = func(ev core.KeyEvent) bool {
		r.keyReason = behavior.ReasonStepKey
		if ev.Key == "enter" {
			r.keyReason = behavior.ReasonKeyboard
		}
		return own != nil && own(ev)
	}
	hooks.PartStates = primitive.MergeStates(primitive.SlotStates(primitive.Slot("resizable", "handle")), primitive.MergeStates(func() core.PartStates {
		data := []string{r.orientationData()}
		if r.dragging.Get() == e {
			data = append(data, primitive.DataDragging)
		}
		if disabled() {
			data = append(data, primitive.DataDisabled)
		}
		return core.PartStates{Data: data}
	}, hooks.PartStates))
	node := base.ResizableHandle{
		Ref: v.Ref, Hooks: hooks,
		TakesRoom: hd.TakesRoom, Thickness: hd.Thickness,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		Label: label, Children: v.Children, TestID: v.TestID,
		Disabled: disabled,
		OnDoublePress: func() {
			r.toggle(core.Untracked(cx, h), behavior.ReasonTriggerPress)
		},
	}.Render(cx)
	show, ok := node.(core.Show)
	if !ok || show.Then == nil {
		return node
	}
	// base shows the band while the handle has a panel either side;
	// nsgo-ui adds to the band's view what base.ResizableHandle takes no
	// field for.
	then := show.Then
	show.Then = func(cx *core.Scope) core.Node {
		band, ok := then(cx).(core.View)
		if !ok {
			return band
		}
		return r.handle(cx, e, hd, band, h)
	}
	return show
}

// handle returns band, the view base made for the Handle hd of entry e
// before panel h, with what base takes no field for: following a drag for
// its data state and a single commit, collapsing a panel with a further
// step at its minimum, its value's range and text, the View's label
// function, hint and description.
func (r *rootCtx) handle(cx *core.Scope, e *entry, hd Handle, band core.View, h func() int) core.View {
	v := hd.View
	if v.LabelFunc != nil || len(v.LabelledBy) > 0 {
		band.Label, band.LabelFunc, band.LabelledBy = "", v.LabelFunc, v.LabelledBy
	}
	band.Hint, band.HintFunc = v.Hint, v.HintFunc
	band.AccessibilityDescription, band.AccessibilityDescriptionFunc = v.AccessibilityDescription, v.AccessibilityDescriptionFunc
	// base's HandleValuePercent ranges over the panel's own limits; the
	// pattern wants the sizes the layout lets it reach, the other panels'
	// limits included.
	band.AccessibilityValue = func() core.AccessibilityValue {
		i, lay := h(), r.layout()
		if i < 0 || i >= len(lay)-1 {
			return core.AccessibilityValue{}
		}
		lo, hi := r.bounds(i)
		return core.AccessibilityValue{
			Min:  float32(lo),
			Max:  float32(hi),
			Now:  float32(lay[i]),
			Text: number.FormatNumber(math.Round(lay[i]), "", number.FormatOptions{}) + "%",
		}
	}
	if pan := band.OnPan; pan != nil {
		band.OnPan = func(ev core.PanEvent) {
			switch ev.Phase {
			case core.GestureBegan:
				if !core.Untracked(cx, band.Disabled) {
					r.dragging.Set(e)
					r.state.Begin()
				}
				pan(ev)
			case core.GestureEnded, core.GestureCancelled:
				pan(ev)
				if r.dragging.GetUntracked() == e {
					r.dragging.Set(nil)
				}
				r.state.Commit(behavior.ReasonDrag)
			default:
				pan(ev)
			}
		}
	}
	if key := band.OnKeyDown; key != nil {
		band.OnKeyDown = func(ev core.KeyEvent) bool {
			r.asked = false
			defer func() { r.keyReason = 0 }()
			if !key(ev) {
				return false
			}
			if d, ok := r.stepOf(ev); ok && !r.asked {
				// base stops a step at a panel's minimum; the next one
				// collapses it, as before.
				r.moveHandle(core.Untracked(cx, h), d, modeStep, behavior.ReasonStepKey)
			}
			return true
		}
	}
	if hd.TakesRoom {
		onLayout := band.OnLayout
		band.OnLayout = func(b core.Bounds) {
			e.size.Set(r.along(b))
			if onLayout != nil {
				onLayout(b)
			}
		}
	}
	return primitive.TrackInput(cx, band)
}

func (r *rootCtx) collapsibleBeside(h int) bool {
	lims := core.Untracked(r.cx, r.lims)
	return h >= 0 && h+1 < len(lims) && (lims[h].collapsible || lims[h+1].collapsible)
}

// stepOf returns how far, in percent, an arrow, Page Up or Page Down key
// moves a handle, as base steps it.
func (r *rootCtx) stepOf(ev core.KeyEvent) (float64, bool) {
	avail := core.Untracked(r.cx, r.avail)
	m := ev.Modifiers
	if avail <= 0 || m.Control || m.Alt || m.Platform {
		return 0, false
	}
	step, large := r.step, r.large
	if step <= 0 {
		step = 10
	}
	if large <= 0 {
		large = 4 * step
	}
	if m.Shift {
		step = large
	}
	back, on := "left", "right"
	if r.orientation == primitive.Vertical {
		back, on = "up", "down"
	} else if r.cx.Env().RTL() {
		back, on = on, back
	}
	var d core.Points
	switch ev.Key {
	case back:
		d = -step
	case on:
		d = step
	case "pageup":
		d = large
	case "pagedown":
		d = -large
	default:
		return 0, false
	}
	return float64(d) / avail * 100, true
}

// Controller is the API of a group for code outside it. Its calls go
// through OnLayoutChange for ReasonImperative.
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
	r, ok := c.root.API()
	if !ok {
		return nil, primitive.ErrNotMounted
	}
	return r, nil
}

// Layout returns the layout, tracked inside reactive computations; nil
// before the group mounts.
func (c *Controller) Layout() []float64 {
	r, err := c.get()
	if err != nil {
		return nil
	}
	return r.layout()
}

// SetLayout applies layout, one size a panel in percent, fitted to the
// panels' limits.
func (c *Controller) SetLayout(layout []float64) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	return r.setLayout(layout, behavior.ReasonImperative)
}

func (c *Controller) panel(id string) (*rootCtx, int, error) {
	r, err := c.get()
	if err != nil {
		return nil, -1, err
	}
	i := r.find(id)
	if i < 0 {
		return nil, -1, fmt.Errorf("unknown resizable panel %q", id)
	}
	return r, i, nil
}

// Resize moves the boundary beside panel id so it has size, as far as the
// panels' limits let it.
func (c *Controller) Resize(id string, size Size) error {
	r, i, err := c.panel(id)
	if err != nil {
		return err
	}
	r.setSize(i, size.percent(core.Untracked(r.cx, r.avail), 0), modePointer, behavior.ReasonImperative)
	return nil
}

// Collapse collapses the collapsible panel id.
func (c *Controller) Collapse(id string) error {
	r, i, err := c.panel(id)
	if err != nil {
		return err
	}
	r.collapse(i, true, behavior.ReasonImperative)
	return nil
}

// Expand brings the collapsed panel id back to the size it had, or its
// minimum.
func (c *Controller) Expand(id string) error {
	r, i, err := c.panel(id)
	if err != nil {
		return err
	}
	r.collapse(i, false, behavior.ReasonImperative)
	return nil
}

// Collapsed reports whether panel id is collapsed, tracked inside reactive
// computations.
func (c *Controller) Collapsed(id string) bool {
	r, err := c.get()
	if err != nil {
		return false
	}
	i := slices.Index(r.ids(), id)
	lay, lims := r.layout(), r.lims()
	return i >= 0 && i < len(lay) && lims[i].isCollapsed(lay[i])
}
