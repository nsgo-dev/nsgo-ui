// Package resizable is a headless group of panels with handles between
// them that a person drags, or moves with the keyboard, to share the
// group's room, following the WAI-ARIA window splitter pattern.
//
//	resizable.Root{AutoSaveID: "editor", View: core.View{Label: "Editor", Style: ...,
//		Children: []core.Node{
//			resizable.Panel{ID: "files", DefaultSize: resizable.Percent(25),
//				MinSize: resizable.Points(160), Collapsible: true,
//				View: core.View{Label: "Files", Children: ...}},
//			resizable.Handle{View: core.View{Style: ...}},
//			resizable.Panel{ID: "code", MinSize: resizable.Percent(30), View: ...},
//		}}}
//
// The layout is one size a panel, in percent of the group's size with its
// handles left out, adding up to 100: controlled with Layout, or kept by
// Root from DefaultLayout or the panels' DefaultSize, the panels without one
// sharing what is left. OnLayoutChange can cancel each change and
// OnLayoutCommit reports the layout once an interaction ends: a drag as it
// lets go, every key at once. A panel's MinSize, MaxSize, DefaultSize and
// CollapsedSize are in Percent or in Points of the group.
//
// A Handle is an adjustable control (core.RoleAdjustable, as NSGo has no
// separator role) whose value is the size of the panel before it, from the
// smallest to the largest size the layout lets it have. Dragging it moves
// the boundary, the panels on the shrinking side giving way one after
// another and a Collapsible panel collapsing to its CollapsedSize once
// dragged past half the way below its minimum; Escape during a drag puts
// the layout back. The arrow keys along the group (Left and Right mirrored
// in RTL, or Up and Down for a Vertical group) step it by Step percent,
// Shift with them and Page Up / Page Down by LargeStep, stopping at a
// minimum before collapsing a panel; Home and End go to the ends,
// collapsing a panel that can; and Enter or a double press collapses the
// collapsible panel beside it, or brings it back to the size it had.
// Screen readers step it with their increment and decrement actions.
//
// With AutoSaveID the layout is kept in the app's storage (a
// primitive.Preference) as it is committed, and restored the next time a
// group of the same ID and panel IDs mounts.
//
// base.ResizablePanelGroup reports a layout only once a drag ends, with
// no reason and no way to cancel it, steps its handles by points only for
// screen readers, without arrow, Home, End or Enter keys, and cannot put a
// drag back with Escape, so the Root, Panel and Handle stay nsgo-ui's. Every part shows its slot ("resizable",
// "resizable-panel", "resizable-handle") and the "orientation" data state;
// inside a Panel, primitive.Var reads the "resizable-panel-size" variable,
// its size in percent.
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

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/number"
)

// Root is the group of panels. Its View holds the Panels and Handles in
// order, lays them out along Orientation and names the group for agents
// with View.Label; View.Disabled stops resizing.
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
	// AutoSaveID keeps the layout in the app's storage under this ID and
	// the panel IDs, restoring it as the group mounts again.
	AutoSaveID string
	// Step is the percent an arrow key moves a handle; 5 when 0.
	Step float64
	// LargeStep is the percent Shift with an arrow key, Page Up and Page
	// Down move a handle; 4 steps when 0.
	LargeStep float64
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
	size  *core.Signal[float64] // a handle's size along the axis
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
	drag        *behavior.Drag
	start       []float64
	defaults    []float64
	pref        *primitive.Preference[string]
	restore     map[string]float64
	step, large float64
	onCollapse  map[*entry]func(bool, *primitive.Details)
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
	if saved := r.saved(); len(saved) == len(lims) {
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

// saved returns the layout kept under AutoSaveID for these panels. Tracked.
func (r *rootCtx) saved() []float64 {
	if r.pref == nil {
		return nil
	}
	var s savedLayout
	if err := json.Unmarshal([]byte(r.pref.Get()), &s); err != nil || !slices.Equal(s.IDs, r.ids()) {
		return nil
	}
	return s.Layout
}

type savedLayout struct {
	IDs    []string  `json:"ids"`
	Layout []float64 `json:"layout"`
}

func (r *rootCtx) save(layout []float64, d *primitive.Details) {
	if r.pref == nil || len(layout) == 0 {
		return
	}
	data, err := json.Marshal(savedLayout{IDs: core.Untracked(r.cx, r.ids), Layout: layout})
	if err == nil {
		r.pref.Set(string(data), d.Reason)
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

// Render implements core.Node.
func (g Root) Render(cx *core.Scope) core.Node {
	v := g.View
	r := &rootCtx{
		cx:          cx,
		orientation: g.Orientation,
		version:     core.NewSignal(cx, 0),
		groupSize:   core.NewSignal(cx, 0.0),
		dragging:    core.NewSignal[*entry](cx, nil),
		defaults:    g.DefaultLayout,
		restore:     map[string]float64{},
		step:        g.Step,
		large:       g.LargeStep,
	}
	if r.step <= 0 {
		r.step = 5
	}
	if r.large <= 0 {
		r.large = 4 * r.step
	}
	if g.AutoSaveID != "" {
		r.pref = primitive.NewPreference(cx, primitive.PreferenceOptions[string]{Key: "nsgo-ui/resizable/" + g.AutoSaveID})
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
			cx.Post(func() { r.save(layout, d) })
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

	r.drag = behavior.NewDrag(cx, behavior.DragOptions{
		Disabled: r.disabled,
		OnStart: func(ev behavior.DragEvent) {
			e, _ := ev.Tag.(*entry)
			r.start = r.peek()
			r.dragging.Set(e)
			r.state.Begin()
		},
		OnMove: func(ev behavior.DragEvent) {
			e, _ := ev.Tag.(*entry)
			avail := core.Untracked(cx, r.avail)
			if e == nil || avail <= 0 {
				return
			}
			off := float64(ev.Offset.X)
			if r.orientation == primitive.Vertical {
				off = float64(ev.Offset.Y)
			} else if cx.Env().RTL() {
				off = -off
			}
			h := core.Untracked(cx, func() int { return r.indexOf(e) })
			next := resize(r.start, core.Untracked(cx, r.lims), h, off/avail*100, modePointer)
			r.apply(next, behavior.ReasonDrag)
		},
		OnEnd: func(behavior.DragEvent) {
			r.dragging.Set(nil)
			r.state.Commit(behavior.ReasonDrag)
		},
		OnCancel: func(ev behavior.DragEvent) {
			r.dragging.Set(nil)
			if r.start != nil {
				r.apply(r.start, ev.Reason)
			}
			r.state.Commit(ev.Reason)
		},
	})

	rootKey.Provide(cx, r)
	v = r.comp.Root(v)
	own, ownFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := own
		if ownFunc != nil {
			s = s.Merge(ownFunc())
		}
		s.Direction = core.Column
		if r.orientation == primitive.Horizontal {
			s.Direction = core.Row
		}
		return s
	}
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		if r.orientation == primitive.Vertical {
			r.groupSize.Set(float64(b.Size.Height))
		} else {
			r.groupSize.Set(float64(b.Size.Width))
		}
		if onLayout != nil {
			onLayout(b)
		}
	}
	v.Children = append(slices.Clone(v.Children), r.drag.Keys())
	return primitive.Part{PartStates: func() core.PartStates { return core.PartStates{Data: r.data()} }}.Bind(v)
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
	// ID tells the panel apart for AutoSaveID, agents and the Controller;
	// its place, from "1", when empty.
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
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	e := &entry{kind: kindPanel, ref: v.Ref, panel: p}
	r.add(cx, e)
	pc := &panelCtx{r: r, e: e}
	panelKey.Provide(cx, pc)
	primitive.ProvideVars(cx, primitive.Vars{"resizable-panel-size": pc.Size})
	own, ownFunc := v.Style, v.StyleFunc
	v.StyleFunc = func() core.Style {
		s := own
		if ownFunc != nil {
			s = s.Merge(ownFunc())
		}
		s.FlexGrow = float32(pc.Size())
		s.FlexShrink = core.Shrink(1)
		s.FlexBasis = core.Pt(0)
		if r.orientation == primitive.Vertical {
			s.MinHeight = core.Pt(0)
		} else {
			s.MinWidth = core.Pt(0)
		}
		return s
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
	}.Bind(v)
}

// Handle is the boundary between the panels before and after it, which a
// person drags or moves with the keyboard. It is labeled "Resize" unless
// its View says otherwise.
type Handle struct {
	View core.View
}

// Render implements core.Node.
func (hd Handle) Render(cx *core.Scope) core.Node {
	r := use(cx, "Handle")
	v := hd.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	e := &entry{kind: kindHandle, ref: v.Ref, size: core.NewSignal(cx, 0.0)}
	r.add(cx, e)
	h := func() int { return r.indexOf(e) }
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Resize"
	}
	disabled := func() bool {
		return r.disabled() || v.Disabled != nil && v.Disabled()
	}
	v.AccessibilityValue = func() core.AccessibilityValue {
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
	v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if !core.Untracked(cx, disabled) {
			switch name {
			case core.ActionIncrement:
				r.moveHandle(core.Untracked(cx, h), r.step, modeStep, behavior.ReasonStepKey)
			case core.ActionDecrement:
				r.moveHandle(core.Untracked(cx, h), -r.step, modeStep, behavior.ReasonStepKey)
			}
		}
		if action != nil {
			action(name)
		}
	}
	onLayout := v.OnLayout
	v.OnLayout = func(b core.Bounds) {
		if r.orientation == primitive.Vertical {
			e.size.Set(float64(b.Size.Height))
		} else {
			e.size.Set(float64(b.Size.Width))
		}
		if onLayout != nil {
			onLayout(b)
		}
	}
	v = primitive.Part{
		Slot:     primitive.Slot("resizable", "handle"),
		Scope:    cx,
		Role:     core.RoleAdjustable,
		Disabled: r.disabled,
		PartStates: func() core.PartStates {
			data := []string{r.orientationData()}
			if r.dragging.Get() == e {
				data = append(data, primitive.DataDragging)
			}
			if disabled() {
				data = append(data, primitive.DataDisabled)
			}
			return core.PartStates{Data: data}
		},
		OnPress: func(ev core.PressEvent) {
			if ev.Clicks >= 2 && !core.Untracked(cx, disabled) {
				r.toggle(core.Untracked(cx, h), behavior.ReasonTriggerPress)
			}
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			if core.Untracked(cx, disabled) {
				return false
			}
			return r.key(core.Untracked(cx, h), ev)
		},
	}.Bind(v)
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	return r.drag.Bind(v, e)
}

// key moves handle h for a key and reports whether it took the key.
func (r *rootCtx) key(h int, ev core.KeyEvent) bool {
	if h < 0 || h >= len(r.peek())-1 {
		return false
	}
	if ev.Key == "enter" && ev.Modifiers == (core.Modifiers{}) {
		return r.toggle(h, behavior.ReasonKeyboard) || r.collapsibleBeside(h)
	}
	opts := number.KeyOptions{Arrows: number.ArrowsHorizontal, RTL: r.cx.Env().RTL()}
	if r.orientation == primitive.Vertical {
		// Down moves the boundary down, growing the panel above.
		opts = number.KeyOptions{Arrows: number.ArrowsVertical}
		switch ev.Key {
		case "up":
			ev.Key = "down"
		case "down":
			ev.Key = "up"
		}
	}
	m, ok := number.StepFromKey(ev, opts)
	if !ok {
		return false
	}
	switch m.Bound {
	case number.BoundMin:
		r.moveHandle(h, -200, modeBound, behavior.ReasonStepKey)
		return true
	case number.BoundMax:
		r.moveHandle(h, 200, modeBound, behavior.ReasonStepKey)
		return true
	}
	cur := r.peek()[h]
	lo, hi := r.bounds(h)
	next := number.StepBy(cur, m, number.Range{Min: lo, Max: hi, Step: r.step, LargeStep: r.large}, number.StepOptions{})
	if math.Abs(next-cur) < epsilon {
		// On no grid step: move by the step itself.
		next = cur + float64(m.Steps)*r.step
	}
	r.moveHandle(h, next-cur, modeStep, behavior.ReasonStepKey)
	return true
}

func (r *rootCtx) collapsibleBeside(h int) bool {
	lims := core.Untracked(r.cx, r.lims)
	return h >= 0 && h+1 < len(lims) && (lims[h].collapsible || lims[h+1].collapsible)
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
