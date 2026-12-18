// Package preferences is the headless component form of
// primitive.Preference and primitive.ColorScheme: declarative wrappers that
// own a persisted or controlled preference, provide it to their subtree
// through context, expose data states for styling, and register it with
// agent.Bridge.
//
//	preferences.ColorScheme{
//		View: core.View{Label: "Theme", Children: []core.Node{
//			// Inside, ColorSchemeOf(cx) binds directly to a segmented control
//			// or radio group (Value: cs.Get, OnValueChange: cs.Change).
//		}},
//		Key:   "app.theme",
//		Apply: true,
//	}
//
// Preference[T] wraps any comparable preference with optional persistence
// (Key), allowed Values, controlled Value or uncontrolled Default,
// cancelable OnValueChange, OnValueCommit and a Controller. ColorScheme
// specializes it for system/light/dark appearance with System, Resolved and
// Dark signals, whole-app Apply (Scope.SetAppearance) or subtree-scoped
// ApplySubtree (Scope.SetSubtreeAppearance), and a ColorSchemeToggle button.
//
// Every part shows its slot as data-slot: "preference" and
// "preference-reset", "color-scheme", "color-scheme-toggle" and
// "color-scheme-reset". Preference and ColorScheme show "stored" while a
// choice is stored; ColorScheme and its toggle show the resolved appearance
// as "appearance=light" or "appearance=dark" and the choice as
// "scheme=system", "scheme=light" or "scheme=dark", the toggle "pressed"
// while dark; Reset shows "default" while the value is the default.
//
// Preference registers a "preference" component and ColorScheme registers a
// "colorscheme" component with the active agent.Bridge, exposing their value,
// stored status, allowed items and "setValue" / "reset" actions.
package preferences

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// ColorSchemeValue is a color scheme choice or resolved platform appearance.
type ColorSchemeValue = primitive.ColorSchemeValue

const (
	ColorSchemeSystem  = primitive.ColorSchemeSystem
	ColorSchemeLight   = primitive.ColorSchemeLight
	ColorSchemeDark    = primitive.ColorSchemeDark
	ColorSchemeUnknown = primitive.ColorSchemeUnknown
)

// ReasonStorageSync is a preference following a choice made in another
// window or graph sharing its storage key.
var ReasonStorageSync = primitive.ReasonStorageSync

// State is the reactive state of a Preference[T] provided to its subtree.
type State[T comparable] interface {
	Get() T
	Peek() T
	Values() []T
	Default() T
	Is(v T) bool
	Stored() bool
	SaveErr() error
	Set(v T, reason behavior.Reason) bool
	Change(next T, details *primitive.Details)
	Reset() bool
}

// ColorSchemeState is the reactive state of a ColorScheme provided to its
// subtree.
type ColorSchemeState interface {
	State[ColorSchemeValue]
	System() ColorSchemeValue
	Resolved() ColorSchemeValue
	Dark() bool
}

// resettable lets a Reset part reset the nearest enclosing Preference or
// ColorScheme regardless of its value type.
type resettable interface {
	Reset() bool
	IsDefault() bool
}

var resetKey = core.NewKey[resettable]("nsgo-ui/preferences.Reset", nil)

// prefKey stores a typed Preference context per Go type T via a map on the
// scope so nested preferences of different types do not shadow each other.
type prefSlot struct {
	parent *prefSlot
	state  any
}

var prefSlotKey = core.NewKey[*prefSlot]("nsgo-ui/preferences.Preference", nil)
var schemeKey = core.NewKey[ColorSchemeState]("nsgo-ui/preferences.ColorScheme", nil)

// Of returns the State of the nearest enclosing Preference[T]. Call it
// inside a Preference[T].
func Of[T comparable](cx *core.Scope) State[T] {
	for slot := prefSlotKey.Use(cx); slot != nil; slot = slot.parent {
		if st, ok := slot.state.(State[T]); ok {
			return st
		}
	}
	panic("preferences.Of must be called inside a matching preferences.Preference")
}

// ColorSchemeOf returns the ColorSchemeState of the nearest enclosing
// ColorScheme. Call it inside a ColorScheme.
func ColorSchemeOf(cx *core.Scope) ColorSchemeState {
	st := schemeKey.Use(cx)
	if st == nil {
		panic("preferences.ColorSchemeOf must be called inside preferences.ColorScheme")
	}
	return st
}

// Preference owns a typed user preference for its subtree. Its View wraps
// Children and names the preference for agents via View.Label.
type Preference[T comparable] struct {
	View core.View
	// Values restricts allowed choices; every value is allowed when empty.
	Values []T
	// Default is the choice before anything is stored, or after Reset.
	Default T
	// Value makes the preference controlled; OnValueChange must store it.
	// When nil, the preference is uncontrolled and optionally persisted
	// under Key.
	Value func() T
	// Key persists an uncontrolled preference in Scope.Storage as JSON.
	Key string
	// OnValueChange runs before the value changes; Details.Cancel keeps the
	// current value.
	OnValueChange func(next T, details *primitive.Details)
	// OnValueCommit runs after a value change is applied.
	OnValueCommit func(value T, details *primitive.Details)
	// Disabled stops changes through Set, Change, Reset and agents.
	Disabled func() bool
	// ReadOnly stops changes through Set, Change, Reset and agents while
	// keeping the component enabled.
	ReadOnly func() bool
	// Controller, when set, exposes the preference API outside the tree.
	Controller *Controller[T]
}

type prefCtx[T comparable] struct {
	cx       *core.Scope
	opts     Preference[T]
	pref     *primitive.Preference[T]
	disabled func() bool
	readOnly func() bool
}

func (p *prefCtx[T]) allowed(v T) bool {
	return len(p.opts.Values) == 0 || slices.Contains(p.opts.Values, v)
}

func (p *prefCtx[T]) blocked() bool {
	return (p.disabled != nil && p.disabled()) || (p.readOnly != nil && p.readOnly())
}

func (p *prefCtx[T]) Get() T {
	if p.opts.Value != nil {
		return p.opts.Value()
	}
	return p.pref.Get()
}

func (p *prefCtx[T]) Peek() T {
	if p.opts.Value != nil {
		return core.Untracked(p.cx, p.opts.Value)
	}
	return p.pref.Peek()
}

func (p *prefCtx[T]) Values() []T { return slices.Clone(p.opts.Values) }
func (p *prefCtx[T]) Default() T  { return p.opts.Default }
func (p *prefCtx[T]) Is(v T) bool { return p.Get() == v }
func (p *prefCtx[T]) IsDefault() bool {
	return p.Get() == p.opts.Default
}

func (p *prefCtx[T]) Stored() bool {
	if p.pref == nil {
		return false
	}
	return p.pref.Stored()
}

func (p *prefCtx[T]) SaveErr() error {
	if p.pref == nil {
		return nil
	}
	return p.pref.SaveErr()
}

func (p *prefCtx[T]) Set(v T, reason behavior.Reason) bool {
	if p.blocked() || !p.allowed(v) {
		return false
	}
	if reason == 0 {
		reason = behavior.ReasonImperative
	}
	if p.opts.Value != nil {
		if v == p.Peek() {
			return false
		}
		d := primitive.NewDetails(p.cx, reason)
		if p.opts.OnValueChange != nil {
			p.opts.OnValueChange(v, d)
			if d.Canceled() {
				return false
			}
		}
		if p.opts.OnValueCommit != nil {
			p.opts.OnValueCommit(v, d)
		}
		return true
	}
	return p.pref.Set(v, reason)
}

func (p *prefCtx[T]) Change(next T, d *primitive.Details) {
	if d == nil {
		p.Set(next, 0)
		return
	}
	if next == p.Peek() {
		return
	}
	if !p.Set(next, d.Reason) {
		d.Cancel()
	}
}

func (p *prefCtx[T]) Reset() bool {
	if p.blocked() {
		return false
	}
	if p.opts.Value != nil {
		return p.Set(p.opts.Default, behavior.ReasonReset)
	}
	return p.pref.Reset()
}

// Render implements core.Node.
func (p Preference[T]) Render(cx *core.Scope) core.Node {
	v := p.View
	v.Ref = primitive.RefOr(v.Ref)
	disabled := primitive.Any(p.Disabled, v.Disabled)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "preference",
		Slot:      primitive.Slot("preference", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  disabled,
		ReadOnly:  p.ReadOnly,
	})

	ctx := &prefCtx[T]{
		cx:       cx,
		opts:     p,
		disabled: comp.Disabled,
		readOnly: comp.ReadOnly,
	}
	if p.Value == nil {
		ctx.pref = primitive.NewPreference(cx, primitive.PreferenceOptions[T]{
			Values:  p.Values,
			Default: p.Default,
			Key:     p.Key,
			OnValueChange: func(next T, d *primitive.Details) {
				if p.OnValueChange != nil {
					p.OnValueChange(next, d)
				}
				if !d.Canceled() && p.OnValueCommit != nil {
					p.OnValueCommit(next, d)
				}
			},
		})
	}

	comp.SetState(func() map[string]any {
		return map[string]any{
			"value":   ctx.Get(),
			"default": p.Default,
			"stored":  ctx.Stored(),
		}
	})
	if len(p.Values) > 0 {
		comp.SetItems(func() []agent.Item {
			out := make([]agent.Item, len(p.Values))
			for i, val := range p.Values {
				s := fmt.Sprint(val)
				out[i] = agent.Item{Value: s, Label: s}
			}
			return out
		})
	}
	comp.Action("setValue", func(args []any) (any, error) {
		if ctx.blocked() {
			return nil, fmt.Errorf("preference %q is not writable", comp.Label())
		}
		if len(args) == 0 {
			return nil, fmt.Errorf("setValue requires an argument")
		}
		target, err := parseValue[T](args[0], p.Values)
		if err != nil {
			return nil, err
		}
		if !ctx.allowed(target) {
			return nil, fmt.Errorf("value %v is not allowed", target)
		}
		if target == ctx.Peek() {
			return nil, nil
		}
		if !ctx.Set(target, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("reset", func([]any) (any, error) {
		if ctx.blocked() {
			return nil, fmt.Errorf("preference %q is not writable", comp.Label())
		}
		if ctx.Peek() == p.Default && !ctx.Stored() {
			return nil, nil
		}
		ctx.Reset()
		return nil, nil
	})

	p.Controller.attach(cx, ctx)
	parent := prefSlotKey.Use(cx)
	prefSlotKey.Provide(cx, &prefSlot{parent: parent, state: State[T](ctx)})
	resetKey.Provide(cx, ctx)

	v = comp.Root(v)
	return primitive.Part{
		PartStates: func() core.PartStates {
			var data []string
			if ctx.Stored() {
				data = append(data, "stored")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

func parseValue[T comparable](raw any, allowed []T) (T, error) {
	var zero T
	if v, ok := raw.(T); ok {
		return v, nil
	}
	if s, ok := raw.(string); ok {
		for _, a := range allowed {
			if fmt.Sprint(a) == s {
				return a, nil
			}
		}
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		return zero, fmt.Errorf("cannot convert %v to preference value: %w", raw, err)
	}
	return out, nil
}

// Controller exposes a Preference[T] to code outside its tree.
type Controller[T comparable] struct {
	root primitive.Controller[*prefCtx[T]]
}

// NewController returns a Controller to pass in Preference.Controller.
func NewController[T comparable]() *Controller[T] { return &Controller[T]{} }

func (c *Controller[T]) attach(cx *core.Scope, r *prefCtx[T]) {
	if c != nil {
		c.root.Attach(cx, r)
	}
}

func (c *Controller[T]) get() (*prefCtx[T], error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	if r, ok := c.root.API(); ok {
		return r, nil
	}
	return nil, primitive.ErrNotMounted
}

// Value returns the current choice.
func (c *Controller[T]) Value() (T, error) {
	r, err := c.get()
	if err != nil {
		var zero T
		return zero, err
	}
	return r.Peek(), nil
}

// Set changes the preference to v for ReasonImperative.
func (c *Controller[T]) Set(v T) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if r.blocked() {
		return fmt.Errorf("preference is not writable")
	}
	if !r.allowed(v) {
		return fmt.Errorf("value %v is not allowed", v)
	}
	if v == r.Peek() {
		return nil
	}
	if !r.Set(v, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	return nil
}

// Reset restores the default choice and clears the stored entry.
func (c *Controller[T]) Reset() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if r.blocked() {
		return fmt.Errorf("preference is not writable")
	}
	r.Reset()
	return nil
}

// ColorScheme owns the light/dark/system color scheme preference for its
// subtree. Its View wraps Children and names the control for agents via
// View.Label.
//
// Its View shows the resolved appearance ("light" or "dark"), the choice
// ("scheme-system", "scheme-light" or "scheme-dark") and "stored" as data
// states.
type ColorScheme struct {
	View core.View
	// Value makes the choice controlled; OnValueChange must store it.
	Value func() ColorSchemeValue
	// Default is the initial choice when Value is nil; ColorSchemeSystem
	// when empty.
	Default ColorSchemeValue
	// Key persists an uncontrolled choice in Scope.Storage.
	Key string
	// Apply applies the choice to the whole app via Scope.SetAppearance.
	Apply bool
	// ApplySubtree applies the choice only to this component's subtree via
	// Scope.SetSubtreeAppearance.
	ApplySubtree bool
	// OnValueChange runs before the choice changes; Details.Cancel keeps
	// the current choice.
	OnValueChange func(next ColorSchemeValue, details *primitive.Details)
	// OnValueCommit runs after a choice change is applied.
	OnValueCommit func(value ColorSchemeValue, details *primitive.Details)
	// OnSystemChange runs when the platform's own appearance changes.
	OnSystemChange func(system ColorSchemeValue)
	// Disabled stops changes through Set, Change, Reset, Toggle and agents.
	Disabled func() bool
	// ReadOnly stops changes while keeping the component enabled.
	ReadOnly func() bool
	// Controller, when set, exposes the color scheme API outside the tree.
	Controller *ColorSchemeController
}

type schemeCtx struct {
	cx       *core.Scope
	opts     ColorScheme
	cs       *primitive.ColorScheme
	disabled func() bool
	readOnly func() bool
}

var schemeValues = []ColorSchemeValue{ColorSchemeSystem, ColorSchemeLight, ColorSchemeDark}

func (s *schemeCtx) blocked() bool {
	return (s.disabled != nil && s.disabled()) || (s.readOnly != nil && s.readOnly())
}

func (s *schemeCtx) Get() ColorSchemeValue {
	if s.opts.Value != nil {
		if v := s.opts.Value(); v != "" {
			return v
		}
		return ColorSchemeSystem
	}
	return s.cs.Get()
}

func (s *schemeCtx) Peek() ColorSchemeValue {
	if s.opts.Value != nil {
		if v := core.Untracked(s.cx, s.opts.Value); v != "" {
			return v
		}
		return ColorSchemeSystem
	}
	return s.cs.Peek()
}

func (s *schemeCtx) Values() []ColorSchemeValue { return slices.Clone(schemeValues) }
func (s *schemeCtx) Default() ColorSchemeValue  { return s.opts.Default }
func (s *schemeCtx) Is(v ColorSchemeValue) bool { return s.Get() == v }
func (s *schemeCtx) IsDefault() bool            { return s.Get() == s.opts.Default }

func (s *schemeCtx) Stored() bool {
	if s.opts.Value != nil {
		return false
	}
	return s.cs.Stored()
}

func (s *schemeCtx) SaveErr() error {
	if s.opts.Value != nil {
		return nil
	}
	return s.cs.SaveErr()
}

func (s *schemeCtx) System() ColorSchemeValue { return s.cs.System() }

func (s *schemeCtx) Resolved() ColorSchemeValue {
	if v := s.Get(); v != ColorSchemeSystem {
		return v
	}
	if sys := s.System(); sys != ColorSchemeUnknown {
		return sys
	}
	if s.cx.Env().Dark() {
		return ColorSchemeDark
	}
	return ColorSchemeLight
}

func (s *schemeCtx) Dark() bool { return s.Resolved() == ColorSchemeDark }

func (s *schemeCtx) Set(v ColorSchemeValue, reason behavior.Reason) bool {
	if s.blocked() || !slices.Contains(schemeValues, v) {
		return false
	}
	if reason == 0 {
		reason = behavior.ReasonImperative
	}
	if s.opts.Value != nil {
		if v == s.Peek() {
			return false
		}
		d := primitive.NewDetails(s.cx, reason)
		if s.opts.OnValueChange != nil {
			s.opts.OnValueChange(v, d)
			if d.Canceled() {
				return false
			}
		}
		if s.opts.OnValueCommit != nil {
			s.opts.OnValueCommit(v, d)
		}
		return true
	}
	return s.cs.Set(v, reason)
}

func (s *schemeCtx) Change(next ColorSchemeValue, d *primitive.Details) {
	if d == nil {
		s.Set(next, 0)
		return
	}
	if next == s.Peek() {
		return
	}
	if !s.Set(next, d.Reason) {
		d.Cancel()
	}
}

func (s *schemeCtx) Reset() bool {
	if s.blocked() {
		return false
	}
	if s.opts.Value != nil {
		return s.Set(s.opts.Default, behavior.ReasonReset)
	}
	return s.cs.Reset()
}

func toAppearance(v ColorSchemeValue) core.Appearance {
	switch v {
	case ColorSchemeLight:
		return core.AppearanceLight
	case ColorSchemeDark:
		return core.AppearanceDark
	default:
		return core.AppearanceSystem
	}
}

// Render implements core.Node.
func (c ColorScheme) Render(cx *core.Scope) core.Node {
	if c.Default == "" {
		c.Default = ColorSchemeSystem
	}
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	disabled := primitive.Any(c.Disabled, v.Disabled)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "colorscheme",
		Slot:      primitive.Slot("color-scheme", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  disabled,
		ReadOnly:  c.ReadOnly,
	})

	cs := primitive.NewColorScheme(cx, primitive.ColorSchemeOptions{
		Default: c.Default,
		Key: func() string {
			if c.Value != nil {
				return ""
			}
			return c.Key
		}(),
		Apply:          c.Apply && c.Value == nil,
		OnSystemChange: c.OnSystemChange,
		OnValueChange: func(next ColorSchemeValue, d *primitive.Details) {
			if c.OnValueChange != nil {
				c.OnValueChange(next, d)
			}
			if !d.Canceled() && c.OnValueCommit != nil {
				c.OnValueCommit(next, d)
			}
		},
	})
	ctx := &schemeCtx{
		cx:       cx,
		opts:     c,
		cs:       cs,
		disabled: comp.Disabled,
		readOnly: comp.ReadOnly,
	}
	if c.Apply && c.Value != nil {
		cx.Effect(func() {
			a := toAppearance(ctx.Get())
			cx.Untrack(func() { cx.SetAppearance(a) })
		})
	}
	if c.ApplySubtree {
		cx.Effect(func() {
			a := toAppearance(ctx.Get())
			cx.Untrack(func() { cx.SetSubtreeAppearance(a) })
		})
	}

	comp.SetState(func() map[string]any {
		return map[string]any{
			"value":    string(ctx.Get()),
			"resolved": string(ctx.Resolved()),
			"system":   string(ctx.System()),
			"dark":     ctx.Dark(),
			"stored":   ctx.Stored(),
		}
	})
	comp.SetItems(func() []agent.Item {
		out := make([]agent.Item, len(schemeValues))
		for i, val := range schemeValues {
			out[i] = agent.Item{Value: string(val), Label: string(val)}
		}
		return out
	})
	comp.Action("setValue", func(args []any) (any, error) {
		if ctx.blocked() {
			return nil, fmt.Errorf("colorscheme %q is not writable", comp.Label())
		}
		raw, err := primitive.ArgString(args, "setValue")
		if err != nil {
			return nil, err
		}
		target := ColorSchemeValue(raw)
		if !slices.Contains(schemeValues, target) {
			return nil, fmt.Errorf("invalid color scheme %q", raw)
		}
		if target == ctx.Peek() {
			return nil, nil
		}
		if !ctx.Set(target, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("reset", func([]any) (any, error) {
		if ctx.blocked() {
			return nil, fmt.Errorf("colorscheme %q is not writable", comp.Label())
		}
		if ctx.Peek() == c.Default && !ctx.Stored() {
			return nil, nil
		}
		ctx.Reset()
		return nil, nil
	})

	c.Controller.attach(cx, ctx)
	parent := prefSlotKey.Use(cx)
	prefSlotKey.Provide(cx, &prefSlot{parent: parent, state: State[ColorSchemeValue](ctx)})
	schemeKey.Provide(cx, ctx)
	resetKey.Provide(cx, ctx)

	v = comp.Root(v)
	return primitive.Part{
		PartStates: func() core.PartStates {
			data := schemeData(ctx)
			if ctx.Stored() {
				data = append(data, "stored")
			}
			return core.PartStates{Data: data}
		},
	}.Bind(v)
}

// ColorSchemeToggle is a button inside ColorScheme that switches between
// light and dark (toggling the resolved scheme), or cycles system -> light ->
// dark when IncludeSystem is set.
type ColorSchemeToggle struct {
	View          core.View
	IncludeSystem bool
}

// Render implements core.Node.
func (t ColorSchemeToggle) Render(cx *core.Scope) core.Node {
	cs := ColorSchemeOf(cx)
	v := t.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Toggle color scheme"
	}
	return primitive.Part{
		Slot:    primitive.Slot("color-scheme", "toggle"),
		Scope:   cx,
		Pressed: cs.Dark,
		PartStates: func() core.PartStates {
			data := schemeData(cs)
			if cs.Dark() {
				data = append(data, primitive.DataPressed)
			}
			return core.PartStates{Data: data}
		},
		OnPress: func(core.PressEvent) {
			if t.IncludeSystem {
				switch cs.Peek() {
				case ColorSchemeSystem:
					cs.Set(ColorSchemeLight, behavior.ReasonTriggerPress)
				case ColorSchemeLight:
					cs.Set(ColorSchemeDark, behavior.ReasonTriggerPress)
				default:
					cs.Set(ColorSchemeSystem, behavior.ReasonTriggerPress)
				}
				return
			}
			if core.Untracked(cx, cs.Dark) {
				cs.Set(ColorSchemeLight, behavior.ReasonTriggerPress)
			} else {
				cs.Set(ColorSchemeDark, behavior.ReasonTriggerPress)
			}
		},
	}.Bind(primitive.Pressable(v))
}

// schemeData returns the data states of a color scheme's parts: its
// resolved appearance and its choice.
func schemeData(cs ColorSchemeState) []string {
	return []string{
		primitive.DataValue("appearance", string(cs.Resolved())),
		primitive.DataValue("scheme", string(cs.Get())),
	}
}

// Reset is a button inside Preference or ColorScheme that restores its
// default value and clears any stored entry.
type Reset struct {
	View core.View
}

// Render implements core.Node.
func (r Reset) Render(cx *core.Scope) core.Node {
	target := resetKey.Use(cx)
	if target == nil {
		panic("preferences.Reset must be rendered inside preferences.Preference or preferences.ColorScheme")
	}
	v := r.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Reset preference"
	}
	component := "preference"
	if _, ok := target.(*schemeCtx); ok {
		component = "color-scheme"
	}
	return primitive.Part{
		Slot:    primitive.Slot(component, "reset"),
		Scope:   cx,
		OnPress: func(core.PressEvent) { target.Reset() },
		PartStates: func() core.PartStates {
			if target.IsDefault() {
				return core.PartStates{Data: []string{"default"}}
			}
			return core.PartStates{}
		},
	}.Bind(primitive.Pressable(v))
}

// ColorSchemeController exposes a ColorScheme to code outside its tree.
type ColorSchemeController struct {
	root primitive.Controller[*schemeCtx]
}

// NewColorSchemeController returns a ColorSchemeController to pass in
// ColorScheme.Controller.
func NewColorSchemeController() *ColorSchemeController { return &ColorSchemeController{} }

func (c *ColorSchemeController) attach(cx *core.Scope, r *schemeCtx) {
	if c != nil {
		c.root.Attach(cx, r)
	}
}

func (c *ColorSchemeController) get() (*schemeCtx, error) {
	if c == nil {
		return nil, primitive.ErrNotMounted
	}
	if r, ok := c.root.API(); ok {
		return r, nil
	}
	return nil, primitive.ErrNotMounted
}

// Value returns the current choice.
func (c *ColorSchemeController) Value() (ColorSchemeValue, error) {
	r, err := c.get()
	if err != nil {
		return "", err
	}
	return r.Peek(), nil
}

// Resolved returns the resolved light or dark appearance.
func (c *ColorSchemeController) Resolved() (ColorSchemeValue, error) {
	r, err := c.get()
	if err != nil {
		return "", err
	}
	return core.Untracked(r.cx, r.Resolved), nil
}

// Set changes the color scheme to v for ReasonImperative.
func (c *ColorSchemeController) Set(v ColorSchemeValue) error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if r.blocked() {
		return fmt.Errorf("colorscheme is not writable")
	}
	if !slices.Contains(schemeValues, v) {
		return fmt.Errorf("invalid color scheme %q", v)
	}
	if v == r.Peek() {
		return nil
	}
	if !r.Set(v, behavior.ReasonImperative) {
		return primitive.ErrCanceled
	}
	return nil
}

// Reset restores the default color scheme and clears any stored entry.
func (c *ColorSchemeController) Reset() error {
	r, err := c.get()
	if err != nil {
		return err
	}
	if r.blocked() {
		return fmt.Errorf("colorscheme is not writable")
	}
	r.Reset()
	return nil
}
