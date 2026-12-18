// Package timeline is a headless, unstyled timeline and feed component:
// a Root holding ordered Item entries, each with Marker, Connector, Title,
// Time and Description parts.
//
//	timeline.Root{View: core.View{Label: "Activity"}, Feed: true, Children: []core.Node{
//		timeline.Item{Value: "deploy", Status: timeline.StatusComplete, View: core.View{Children: []core.Node{
//			timeline.Marker{View: core.View{Class: "..."}},
//			timeline.Connector{View: core.View{Class: "..."}},
//			timeline.Title{View: core.View{Children: []core.Node{core.Text{Content: "Deployed"}}}},
//			timeline.Time{View: core.View{Children: []core.Node{core.Text{Content: "2m ago"}}}},
//			timeline.Description{View: core.View{Children: []core.Node{core.Text{Content: "v0.7.0 live"}}}},
//		}}},
//	}}
//
// Every Item carries a Status: StatusComplete, StatusCurrent or
// StatusUpcoming. When left as StatusAuto, items before the Root's active
// Value are complete, the active Value is current, and those after are
// upcoming (or upcoming when no Value is set).
//
// Items share a single Tab stop through behavior.RovingFocus along
// Root.Orientation (Vertical by default; Left and Right mirrored in RTL),
// with Home and End jumping to the first and last enabled item. With Feed
// set, PageDown and PageUp jump by PageSize items (5 by default) and
// Root.Busy marks the region busy while more items load.
//
// Every part shows its slot as data-slot: "timeline", "timeline-item",
// "timeline-marker", "timeline-connector", "timeline-title", "timeline-time"
// and "timeline-description". The Root shows "orientation=vertical" or
// "orientation=horizontal", "feed" and "loading" while Busy; the Connector
// shows the orientation too. Every part of an Item shows its status as
// "complete", "current" or "upcoming"; the Item also shows "first", "last",
// "selected" and "disabled", the Marker "selected" and "disabled", and the
// Connector "last" and "disabled". The views inside an Item read its
// position from the variables "timeline-index" and "timeline-count"
// (primitive.Var).
//
// Root registers a "timeline" component with the active agent.Bridge,
// exposing "orientation", "feed", "busy", "count", "value", its Items, and
// "setValue", "focusItem", "pageDown" and "pageUp" actions.
package timeline

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Status is where a timeline item sits in the sequence.
type Status uint8

const (
	// StatusAuto derives the status from the Root's active Value when set
	// (complete before it, current on it, upcoming after it), or defaults
	// to StatusUpcoming otherwise.
	StatusAuto Status = iota
	// StatusUpcoming is an event that has not happened yet.
	StatusUpcoming
	// StatusCurrent is the event happening now.
	StatusCurrent
	// StatusComplete is an event that has finished.
	StatusComplete
)

// String returns "upcoming", "current" or "complete".
func (s Status) String() string {
	switch s {
	case StatusCurrent:
		return "current"
	case StatusComplete:
		return "complete"
	default:
		return "upcoming"
	}
}

const defaultPageSize = 5

// Orientation is the direction a timeline lays out its items and moves focus.
type Orientation uint8

const (
	// Vertical lays items top-to-bottom and moves focus with Up and Down.
	Vertical Orientation = iota
	// Horizontal lays items start-to-end and moves focus with Left and Right
	// (mirrored in RTL).
	Horizontal
)

// String returns "vertical" or "horizontal".
func (o Orientation) String() string {
	if o == Horizontal {
		return "horizontal"
	}
	return "vertical"
}

// Axis returns the matching behavior.Axis.
func (o Orientation) Axis() behavior.Axis {
	if o == Horizontal {
		return behavior.AxisHorizontal
	}
	return behavior.AxisVertical
}

// Root owns the timeline's roving focus, orientation, feed pagination and
// optional active value.
type Root struct {
	View core.View
	// Orientation is the layout and arrow-key axis; Vertical by default.
	Orientation Orientation
	// Feed enables feed mode: PageDown and PageUp move focus by PageSize
	// items, and Busy marks the region as loading.
	Feed bool
	// PageSize is how many items PageDown and PageUp jump in Feed mode;
	// 5 when zero or negative.
	PageSize int
	// Busy reports whether the timeline or feed is loading more items.
	Busy func() bool
	// Value makes the active item controlled; OnValueChange must store it.
	Value func() string
	// DefaultValue is the initial active item when Value is nil.
	DefaultValue string
	// OnValueChange runs before the active item changes; Details.Cancel
	// keeps the current value.
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit runs after an active item change is applied.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the active value from outside.
	Controller *primitive.StateController[string]
	// ReadOnly keeps items focusable while stopping selection changes.
	ReadOnly func() bool
	// FocusableWhenDisabled keeps disabled items reachable with the arrow
	// keys without activating them.
	FocusableWhenDisabled bool
	// NoWrap stops arrow keys at the first and last items instead of
	// wrapping around.
	NoWrap bool
}

// ItemState is the reactive state of one Item, read by its child parts via
// ItemStateOf.
type ItemState interface {
	Value() string
	Status() Status
	Index() int
	Count() int
	First() bool
	Last() bool
	Selected() bool
	Disabled() bool
}

type itemRecord struct {
	ref      *core.Ref
	value    string
	label    func() string
	disabled func() bool
}

type rootCtx struct {
	cx          *core.Scope
	comp        *primitive.Component
	state       *primitive.State[string]
	roving      *behavior.RovingFocus
	orientation Orientation
	feed        bool
	pageSize    int
	busy        func() bool
	records     []*itemRecord
	changed     *core.Signal[int]
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/timeline.Root", nil)

func useRoot(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("timeline." + part + " must be rendered inside timeline.Root")
	}
	return r
}

func (r *rootCtx) sortedRecords() []*itemRecord {
	r.changed.Get()
	slices.SortStableFunc(r.records, func(a, b *itemRecord) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return r.records
}

func (r *rootCtx) addRecord(cx *core.Scope, rec *itemRecord) {
	r.records = append(r.records, rec)
	cx.Untrack(func() { r.changed.Update(func(n int) int { return n + 1 }) })
	cx.Cleanup(func() {
		r.records = slices.DeleteFunc(r.records, func(it *itemRecord) bool { return it == rec })
		cx.Untrack(func() { r.changed.Update(func(n int) int { return n + 1 }) })
	})
}

func (r *rootCtx) indexOf(ref *core.Ref) (idx, total int) {
	recs := r.sortedRecords()
	for i, rec := range recs {
		if rec.ref == ref {
			return i, len(recs)
		}
	}
	return -1, len(recs)
}

func (r *rootCtx) deriveStatus(ref *core.Ref, value string) Status {
	cur := r.state.Get()
	if cur == "" {
		return StatusUpcoming
	}
	if value != "" && value == cur {
		return StatusCurrent
	}
	recs := r.sortedRecords()
	curIdx, myIdx := -1, -1
	for i, rec := range recs {
		if rec.value != "" && rec.value == cur {
			curIdx = i
		}
		if rec.ref == ref {
			myIdx = i
		}
	}
	if curIdx < 0 || myIdx < 0 {
		return StatusUpcoming
	}
	if myIdx < curIdx {
		return StatusComplete
	}
	if myIdx == curIdx {
		return StatusCurrent
	}
	return StatusUpcoming
}

func (r *rootCtx) page(delta int) bool {
	items := core.Untracked(r.cx, r.roving.Items)
	if len(items) == 0 {
		return false
	}
	focused := core.Untracked(r.cx, r.roving.Focused)
	from := slices.Index(items, focused)
	if from < 0 {
		if delta > 0 {
			return r.roving.Focus(items[0])
		}
		return r.roving.Focus(items[len(items)-1])
	}
	to := from + delta
	if to < 0 {
		to = 0
	}
	if to >= len(items) {
		to = len(items) - 1
	}
	if to == from {
		return false
	}
	return r.roving.Focus(items[to])
}

func (r *rootCtx) selectValue(value string, reason behavior.Reason) error {
	if value == "" {
		return fmt.Errorf("timeline item has no value")
	}
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	if r.state.Peek() == value {
		return nil
	}
	if !r.state.Set(value, reason) {
		return primitive.ErrCanceled
	}
	return nil
}

// Render implements core.Node.
func (t Root) Render(cx *core.Scope) core.Node {
	orient := t.Orientation
	pageSize := t.PageSize
	if pageSize <= 0 {
		pageSize = defaultPageSize
	}

	v := t.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:                  "timeline",
		Slot:                  primitive.Slot("timeline", ""),
		Label:                 v.Label,
		LabelFunc:             v.LabelFunc,
		Ref:                   v.Ref,
		Disabled:              v.Disabled,
		ReadOnly:              t.ReadOnly,
		FocusableWhenDisabled: t.FocusableWhenDisabled,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    t.Value,
		Default:  t.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: t.OnValueChange,
		OnCommit: t.OnValueCommit,
	})
	t.Controller.Attach(cx, state)

	r := &rootCtx{
		cx:          cx,
		comp:        comp,
		state:       state,
		orientation: orient,
		feed:        t.Feed,
		pageSize:    pageSize,
		busy:        t.Busy,
		changed:     core.NewSignal(cx, 0),
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:                  orient.Axis(),
			HomeKeys:              true,
			Manual:                true,
			NoWrap:                t.NoWrap,
			Remember:              true,
			FocusableWhenDisabled: t.FocusableWhenDisabled,
		}),
	}

	comp.SetState(func() map[string]any {
		m := map[string]any{
			"orientation": orient.String(),
			"feed":        t.Feed,
			"busy":        t.Busy != nil && t.Busy(),
			"count":       len(r.sortedRecords()),
		}
		if cur := state.Get(); cur != "" {
			m["value"] = cur
		}
		return m
	})
	comp.SetItems(func() []agent.Item {
		recs := r.sortedRecords()
		out := make([]agent.Item, len(recs))
		for i, rec := range recs {
			lbl := rec.label()
			val := rec.value
			if val == "" {
				val = lbl
			}
			out[i] = agent.Item{
				Value:    val,
				Label:    lbl,
				Disabled: rec.disabled != nil && rec.disabled(),
			}
		}
		return out
	})
	comp.Action("setValue", func(args []any) (any, error) {
		val, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		return nil, r.selectValue(val, behavior.ReasonImperative)
	})
	comp.Action("focusItem", func(args []any) (any, error) {
		val, err := primitive.ArgString(args, "focusItem")
		if err != nil {
			return nil, err
		}
		for _, rec := range core.Untracked(cx, r.sortedRecords) {
			if rec.value == val || rec.label() == val {
				if r.roving.Focus(rec.ref) {
					return nil, nil
				}
				return nil, fmt.Errorf("timeline item %q is disabled", val)
			}
		}
		return nil, fmt.Errorf("timeline has no item %q", val)
	})
	if t.Feed {
		comp.Action("pageDown", func([]any) (any, error) {
			r.page(r.pageSize)
			return nil, nil
		})
		comp.Action("pageUp", func([]any) (any, error) {
			r.page(-r.pageSize)
			return nil, nil
		})
	}

	rootKey.Provide(cx, r)

	role := core.RoleGroup
	if t.Feed || v.Label != "" || v.LabelFunc != nil {
		role = core.RoleRegion
	}
	v = comp.Root(v)
	v = primitive.Part{
		Role: role,
		PartStates: func() core.PartStates {
			data := []string{primitive.DataValue(primitive.DataOrientation, orient.String())}
			if t.Feed {
				data = append(data, "feed")
			}
			if t.Busy != nil && t.Busy() {
				data = append(data, primitive.DataLoading)
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
	if t.Busy != nil {
		prevBusy := v.Busy
		v.Busy = primitive.Any(t.Busy, prevBusy)
	}

	children := append(slices.Clone(v.Children), r.roving.Keys())
	if t.Feed {
		children = append(children, core.Show{
			When: func() bool { return r.roving.Focused() != nil },
			Then: func(cx *core.Scope) core.Node {
				opts := core.KeyOptions{When: core.KeyNotEditing, Repeat: true}
				cx.OnKeyWith("pagedown", opts, func() { r.page(r.pageSize) })
				cx.OnKeyWith("pageup", opts, func() { r.page(-r.pageSize) })
				return nil
			},
		})
	}
	v.Children = children
	return v
}

// Item is one entry in the timeline. It participates in the Root's roving
// focus and provides ItemState to its Marker, Connector, Title, Time and
// Description children.
type Item struct {
	View core.View
	// Value identifies this item for selection, agents and automatic status
	// derivation.
	Value string
	// Status is this item's status; StatusAuto derives it from Root's Value
	// or defaults to StatusUpcoming.
	Status Status
	// StatusFunc computes the status reactively, overriding Status.
	StatusFunc func() Status
}

type itemCtx struct {
	root     *rootCtx
	ref      *core.Ref
	value    string
	status   func() Status
	selected func() bool
	disabled func() bool
	titleRef *core.Ref
}

var itemKey = core.NewKey[*itemCtx]("nsgo-ui/timeline.Item", nil)

func useItem(cx *core.Scope, part string) *itemCtx {
	it := itemKey.Use(cx)
	if it == nil {
		panic("timeline." + part + " must be rendered inside timeline.Item")
	}
	return it
}

// ItemStateOf returns the state of the timeline Item cx renders in.
func ItemStateOf(cx *core.Scope) ItemState { return useItem(cx, "ItemStateOf") }

func (i *itemCtx) Value() string { return i.value }
func (i *itemCtx) Status() Status {
	return i.status()
}
func (i *itemCtx) Index() int {
	idx, _ := i.root.indexOf(i.ref)
	return idx
}
func (i *itemCtx) Count() int {
	_, n := i.root.indexOf(i.ref)
	return n
}
func (i *itemCtx) First() bool    { idx, _ := i.root.indexOf(i.ref); return idx == 0 }
func (i *itemCtx) Last() bool     { idx, n := i.root.indexOf(i.ref); return n > 0 && idx == n-1 }
func (i *itemCtx) Selected() bool { return i.selected() }
func (i *itemCtx) Disabled() bool { return i.disabled() }

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := useRoot(cx, "Item")
	ref := primitive.RefOr(it.View.Ref)
	disabled := primitive.Any(r.comp.Disabled, it.View.Disabled)
	selected := func() bool {
		return it.Value != "" && r.state.Get() == it.Value
	}
	status := func() Status {
		if it.StatusFunc != nil {
			if s := it.StatusFunc(); s != StatusAuto {
				return s
			}
		}
		if it.Status != StatusAuto {
			return it.Status
		}
		return r.deriveStatus(ref, it.Value)
	}

	titleRef := new(core.Ref)
	ictx := &itemCtx{
		root:     r,
		ref:      ref,
		value:    it.Value,
		status:   status,
		selected: selected,
		disabled: disabled,
		titleRef: titleRef,
	}

	v := it.View
	v.Ref = ref
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelledBy = []*core.Ref{titleRef}
	}

	r.addRecord(cx, &itemRecord{
		ref:      ref,
		value:    it.Value,
		label:    primitive.LabelOf(v, it.Value),
		disabled: disabled,
	})

	v = primitive.Part{
		Slot:                  primitive.Slot("timeline", "item"),
		Scope:                 cx,
		Ref:                   ref,
		Role:                  core.RoleGroup,
		Selected:              selected,
		Disabled:              r.comp.Disabled,
		ReadOnly:              r.comp.ReadOnly,
		FocusableWhenDisabled: r.comp.FocusableWhenDisabled(),
		OnPress: func(core.PressEvent) {
			if it.Value != "" {
				_ = r.selectValue(it.Value, behavior.ReasonItemPress)
			}
		},
		PartStates: func() core.PartStates {
			s := status()
			data := []string{s.String()}
			idx, n := r.indexOf(ref)
			if idx == 0 {
				data = append(data, "first")
			}
			if n > 0 && idx == n-1 {
				data = append(data, "last")
			}
			return core.PartStates{
				Selected: selected(),
				Disabled: disabled(),
				Data:     itemData(data, selected(), disabled()),
			}
		},
	}.Bind(v)

	v = r.roving.Bind(cx, v, behavior.RovingItem{
		Current: func() bool {
			return selected() || status() == StatusCurrent
		},
		Disabled: disabled,
	})

	itemKey.Provide(cx, ictx)
	primitive.ProvideVars(cx, primitive.Vars{
		"timeline-index": func() float64 { return float64(ictx.Index()) },
		"timeline-count": func() float64 { return float64(ictx.Count()) },
	})
	return v
}

// itemData returns data with the "selected" and "disabled" data states an
// Item's part shows.
func itemData(data []string, selected, disabled bool) []string {
	if selected {
		data = append(data, primitive.DataSelected)
	}
	if disabled {
		data = append(data, primitive.DataDisabled)
	}
	return data
}

// Marker is the dot or icon indicating an Item's status on the timeline
// rail. It is decorative (hidden from assistive technology) and mirrors the
// Item's status, selected and disabled states.
type Marker struct {
	View core.View
}

// Render implements core.Node.
func (m Marker) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Marker")
	return primitive.Part{
		Slot:    primitive.Slot("timeline", "marker"),
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			return core.PartStates{
				Selected: it.selected(),
				Disabled: it.disabled(),
				Data:     itemData([]string{it.status().String()}, it.selected(), it.disabled()),
			}
		},
	}.Bind(m.View)
}

// Connector is the line linking an Item to the next one. It is hidden from
// assistive technology and exposes the orientation, the Item's status, and
// "last" on the final item.
type Connector struct {
	View core.View
}

// Render implements core.Node.
func (c Connector) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Connector")
	return primitive.Part{
		Slot:    primitive.Slot("timeline", "connector"),
		NoFocus: true,
		Hidden:  func() bool { return true },
		PartStates: func() core.PartStates {
			data := []string{primitive.DataValue(primitive.DataOrientation, it.root.orientation.String()), it.status().String()}
			if it.Last() {
				data = append(data, "last")
			}
			return core.PartStates{
				Disabled: it.disabled(),
				Data:     itemData(data, false, it.disabled()),
			}
		},
	}.Bind(c.View)
}

// Title is an Item's heading. Its View defaults to RoleHeader and names its
// enclosing Item when the Item has no explicit Label.
type Title struct {
	View core.View
}

// Render implements core.Node.
func (t Title) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Title")
	v := t.View
	if v.Ref == nil {
		v.Ref = it.titleRef
	} else {
		it.titleRef = v.Ref
	}
	return primitive.Part{
		Slot: primitive.Slot("timeline", "title"),
		Role: core.RoleHeader,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: []string{it.status().String()}}
		},
	}.Bind(v)
}

// Time is an Item's timestamp.
type Time struct {
	View core.View
}

// Render implements core.Node.
func (t Time) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Time")
	return primitive.Part{
		Slot: primitive.Slot("timeline", "time"),
		Role: core.RoleText,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: []string{it.status().String()}}
		},
	}.Bind(t.View)
}

// Description is an Item's body text.
type Description struct {
	View core.View
}

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node {
	it := useItem(cx, "Description")
	return primitive.Part{
		Slot: primitive.Slot("timeline", "description"),
		Role: core.RoleText,
		PartStates: func() core.PartStates {
			return core.PartStates{Data: []string{it.status().String()}}
		},
	}.Bind(d.View)
}
