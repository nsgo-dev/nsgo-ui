package colorpicker

import (
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo/core"
)

// Swatch displays a color preview. When Color is nil it shows the picker's
// current color; it marks out-of-gamut colors with the "out-of-gamut" data
// state and sets View.Style.Background automatically when none is supplied.
type Swatch struct {
	View core.View
	// Color optionally overrides the color shown instead of the picker's
	// current color.
	Color func() color.Color
}

// Render implements core.Node.
func (s Swatch) Render(cx *core.Scope) core.Node {
	r := use(cx, "Swatch")
	cur := func() color.Color {
		if s.Color != nil {
			return s.Color()
		}
		return r.value()
	}
	oog := func() bool {
		c := cur()
		if !c.Space.Valid() {
			return false
		}
		return !color.IsInGamut(c, r.gamut())
	}
	v := s.View
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string {
			return r.formatted(cur())
		}
	}
	if v.Style.Background == 0 && v.StyleFunc == nil {
		base := v.Style
		v.StyleFunc = func() core.Style {
			st := base
			st.Background = ToCoreColor(cur(), r.gamut())
			return st
		}
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		return partStates(oog(), false, false, false, "")
	})
	return v
}

// EyeDropper is a button that samples a color from anywhere on screen via
// core.Scope.PickScreenColor. It is enabled only when
// Env.CanPickScreenColor() reports true and the picker is neither disabled
// nor read-only.
type EyeDropper struct {
	View core.View
}

// Render implements core.Node.
func (e EyeDropper) Render(cx *core.Scope) core.Node {
	r := use(cx, "EyeDropper")
	picking := core.NewSignal(cx, false)
	supported := func() bool { return cx.Env().CanPickScreenColor() }
	disabled := func() bool {
		if !supported() || r.comp.Disabled() || r.comp.ReadOnly() || picking.Get() {
			return true
		}
		return e.View.Disabled != nil && e.View.Disabled()
	}

	v := e.View
	v.Ref = primitive.RefOr(v.Ref)
	if v.Role == core.RoleNone {
		v.Role = core.RoleButton
	}
	if v.Label == "" && v.LabelFunc == nil {
		v.Label = "Pick color from screen"
	}
	v.Disabled = disabled
	if v.Focusable == nil {
		v.Focusable = func() bool { return !disabled() }
	}
	origPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !core.Untracked(cx, disabled) {
			picking.Set(true)
			cx.PickScreenColor(func(c core.Color, ok bool) {
				picking.Set(false)
				if ok && r.editable() {
					r.setColor(FromCoreColor(c), ReasonEyeDropper)
				}
			})
		}
		if origPress != nil {
			origPress(ev)
		}
	}
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(false, false, picking.Get(), !supported(), "")
		ps.Disabled = disabled()
		return ps
	})
	return primitive.TrackInput(cx, v)
}

// Swatches is a preset color palette implementing the listbox pattern over
// behavior.Listbox. SwatchItem children form a single Tab stop navigated with
// arrow keys (Horizontal by default, mirrored in RTL) and Home/End; pressing
// or activating an item selects its color.
type Swatches struct {
	View core.View
	// Orientation is Horizontal (default) or Vertical.
	Orientation Orientation
	// Loop wraps arrow navigation from the last swatch to the first.
	Loop bool
}

var swatchesKey = core.NewKey[*swatchesCtx]("nsgo-ui/colorpicker.swatches", nil)

type swatchEntry struct {
	id       int
	ref      *core.Ref
	value    color.Color
	label    func() string
	disabled func() bool
}

type swatchesCtx struct {
	root    *root
	lb      *behavior.Listbox[int]
	orient  Orientation
	entries []*swatchEntry
	version *core.Signal[int]
	nextID  int
}

func (sc *swatchesCtx) register(cx *core.Scope, e *swatchEntry) {
	sc.entries = append(sc.entries, e)
	sc.version.Update(func(n int) int { return n + 1 })
	cx.Cleanup(func() {
		if i := slices.Index(sc.entries, e); i >= 0 {
			sc.entries = slices.Delete(sc.entries, i, i+1)
			sc.version.Update(func(n int) int { return n + 1 })
		}
	})
}

func (sc *swatchesCtx) entryByID(id int) *swatchEntry {
	for _, e := range sc.entries {
		if e.id == id {
			return e
		}
	}
	return nil
}

// Render implements core.Node.
func (s Swatches) Render(cx *core.Scope) core.Node {
	r := use(cx, "Swatches")
	sc := &swatchesCtx{
		root:    r,
		orient:  s.Orientation,
		version: core.NewSignal(cx, 0),
	}
	sc.lb = behavior.NewListbox(cx, behavior.ListboxOptions[int]{
		Items: func() []behavior.ListItem[int] {
			_ = sc.version.Get()
			out := make([]behavior.ListItem[int], len(sc.entries))
			for i, e := range sc.entries {
				out[i] = behavior.ListItem[int]{
					Key:      e.id,
					Label:    e.label(),
					Disabled: r.comp.Disabled() || (e.disabled != nil && e.disabled()),
				}
			}
			return out
		},
		Horizontal: s.Orientation == Horizontal,
		Loop:       s.Loop,
		OnSelect: func(id int, reason behavior.Reason) {
			if !r.editable() {
				return
			}
			if e := sc.entryByID(id); e != nil {
				r.setColor(e.value, reason)
			}
		},
	})
	swatchesKey.Provide(cx, sc)

	v := s.View
	v.Ref = primitive.RefOr(v.Ref)
	if v.Role == core.RoleNone {
		v.Role = core.RoleListbox
	}
	if v.Label == "" && v.LabelFunc == nil {
		v.Label = "Color presets"
	}
	v = sc.lb.Host(cx, v)
	v.Children = append(v.Children[:len(v.Children):len(v.Children)], sc.lb.Keys())
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(false, false, false, false, s.Orientation.String())
		ps.Disabled = r.comp.Disabled()
		if r.comp.ReadOnly() {
			ps.Data = append(ps.Data, "readonly")
		}
		return ps
	})
	return primitive.TrackInput(cx, v)
}

// SwatchItem is a single selectable color option inside Swatches.
type SwatchItem struct {
	View core.View
	// Value is the preset color this item selects.
	Value color.Color
}

// Render implements core.Node.
func (it SwatchItem) Render(cx *core.Scope) core.Node {
	sc := swatchesKey.Use(cx)
	if sc == nil {
		panic("colorpicker.SwatchItem must be rendered inside colorpicker.Swatches")
	}
	r := sc.root
	sc.nextID++
	id := sc.nextID

	v := it.View
	v.Ref = primitive.RefOr(v.Ref)
	labelFn := func() string {
		if v.LabelFunc != nil {
			if s := v.LabelFunc(); s != "" {
				return s
			}
		}
		if v.Label != "" {
			return v.Label
		}
		return r.formatted(it.Value)
	}
	e := &swatchEntry{
		id:       id,
		ref:      v.Ref,
		value:    it.Value,
		label:    labelFn,
		disabled: v.Disabled,
	}
	sc.register(cx, e)

	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = labelFn
	}
	if v.Style.Background == 0 && v.StyleFunc == nil {
		base := v.Style
		v.StyleFunc = func() core.Style {
			st := base
			st.Background = ToCoreColor(it.Value, r.gamut())
			return st
		}
	}
	selected := func() bool {
		return colorsMatch(r.value(), it.Value)
	}
	oog := func() bool {
		return it.Value.Space.Valid() && !color.IsInGamut(it.Value, r.gamut())
	}
	if v.Role == core.RoleNone {
		v.Role = core.RoleOption
	}
	v.Selected = selected
	v = sc.lb.Item(cx, v, id)
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		ps := partStates(oog(), false, false, false, "")
		ps.Selected = selected()
		return ps
	})
	return primitive.TrackInput(cx, v)
}
