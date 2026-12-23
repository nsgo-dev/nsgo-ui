// Package colorpicker is a headless color picker built on value/color,
// behavior.Area and behavior.Listbox.
//
// A Root holds the selected color (a value/color.Color) in a working color
// space (HSV by default, or HSL, SRGB, OKLCH), formats it in a chosen output
// format, checks it against a target gamut (sRGB by default, or Display P3)
// with out-of-gamut data states, participates in an enclosing form.Root and
// field.Root, and registers a "colorpicker" component with the active
// agent.Bridge.
//
// Its parts are:
//   - Area / AreaThumb: a 2D color surface over behavior.Area.
//   - Slider / SliderThumb: a 1D channel slider with configurable channel
//     and orientation.
//   - Swatch: a color preview with out-of-gamut state.
//   - Input: a CSS color text field whose Escape reverts draft text.
//   - ChannelInput: a numeric spin-button input for a single channel whose
//     Escape reverts draft text.
//   - EyeDropper: a screen color sampler enabled only where
//     Env.CanPickScreenColor reports true.
//   - Swatches / SwatchItem: a preset palette listbox over behavior.Listbox.
//
// Dragging and key stepping report intermediate values to OnValueChange and
// commit once through OnValueCommit when the interaction ends. Arrow keys
// adjust by one step, Shift multiplies by 10, PageUp/PageDown step by a
// tenth of the channel range, and Home/End jump to the bounds.
//
// Agents read "value" (formatted text), "space", "gamut", "outOfGamut" and
// "channels", and act with "setValue", "setChannel" and "fitGamut".
package colorpicker

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonEyeDropper is a color picked from the screen through EyeDropper.
var ReasonEyeDropper = behavior.NewReason("eyedropper")

// Channel identifies a single color channel controlled by Area, Slider or
// ChannelInput.
type Channel string

const (
	// ChannelHue is the hue angle in degrees (0 to 360) in HSV, HSL and OKLCH.
	ChannelHue Channel = "h"
	// ChannelSaturation is saturation (0 to 100) in HSV and HSL.
	ChannelSaturation Channel = "s"
	// ChannelBrightness is value/brightness (0 to 100) in HSV.
	ChannelBrightness Channel = "v"
	// ChannelLightness is lightness (0 to 100 in HSL, 0 to 1 in OKLCH).
	ChannelLightness Channel = "l"
	// ChannelChroma is chroma (0 to 0.4) in OKLCH.
	ChannelChroma Channel = "c"
	// ChannelRed, ChannelGreen and ChannelBlue are sRGB channels (0 to 255).
	ChannelRed   Channel = "r"
	ChannelGreen Channel = "g"
	ChannelBlue  Channel = "b"
	// ChannelAlpha is opacity (0 to 1).
	ChannelAlpha Channel = "alpha"
)

// Format chooses how the picker formats its color for Input, form submission
// and agents.
type Format string

const (
	// FormatAuto formats the color in its working Space.
	FormatAuto Format = ""
	// FormatHex formats as #rrggbb or #rrggbbaa (mapped into sRGB).
	FormatHex Format = "hex"
	// FormatRGB formats as CSS rgb(...).
	FormatRGB Format = "rgb"
	// FormatHSL formats as CSS hsl(...).
	FormatHSL Format = "hsl"
	// FormatHSV formats as color(--hsv ...).
	FormatHSV Format = "hsv"
	// FormatOKLCH formats as CSS oklch(...).
	FormatOKLCH Format = "oklch"
	// FormatDisplayP3 formats as CSS color(display-p3 ...).
	FormatDisplayP3 Format = "display-p3"
)

// Orientation is the axis a Slider or Swatches listbox runs along.
type Orientation uint8

const (
	// Horizontal runs left to right (mirrored in RTL).
	Horizontal Orientation = iota
	// Vertical runs bottom to top for Slider and top to bottom for Swatches.
	Vertical
)

func (o Orientation) String() string {
	if o == Vertical {
		return "vertical"
	}
	return "horizontal"
}

// Controller reads and mutates a ColorPicker from outside its component tree.
type Controller struct {
	state *primitive.StateController[color.Color]
	root  *root
}

// NewController creates an unattached Controller.
func NewController() *Controller {
	return &Controller{state: &primitive.StateController[color.Color]{}}
}

func (c *Controller) attach(cx *core.Scope, r *root) {
	if c == nil {
		return
	}
	c.state.Attach(cx, r.state)
	c.root = r
	cx.Cleanup(func() {
		if c.root == r {
			c.root = nil
		}
	})
}

// Value returns the current color, or the zero Color before attachment.
func (c *Controller) Value() color.Color {
	if c == nil || c.root == nil {
		return color.Color{}
	}
	return c.root.value()
}

// Set changes the color for behavior.ReasonImperative.
func (c *Controller) Set(v color.Color) bool {
	if c == nil || c.root == nil {
		return false
	}
	return c.root.setColor(v, behavior.ReasonImperative)
}

// SetString parses CSS color text and sets the color for
// behavior.ReasonImperative.
func (c *Controller) SetString(s string) bool {
	if c == nil || c.root == nil {
		return false
	}
	parsed, err := color.ParseColor(s)
	if err != nil {
		return false
	}
	return c.root.setColor(parsed, behavior.ReasonImperative)
}

// SetChannel sets a single channel for behavior.ReasonImperative.
func (c *Controller) SetChannel(ch Channel, v float64) bool {
	if c == nil || c.root == nil {
		return false
	}
	return c.root.setChannel(ch, v, behavior.ReasonImperative)
}

// FitGamut maps the current color into the target gamut for
// behavior.ReasonImperative.
func (c *Controller) FitGamut() bool {
	if c == nil || c.root == nil {
		return false
	}
	return c.root.fitGamut(behavior.ReasonImperative)
}

// OutOfGamut reports whether the current color lies outside the target gamut.
func (c *Controller) OutOfGamut() bool {
	if c == nil || c.root == nil {
		return false
	}
	return c.root.outOfGamut()
}

// Formatted returns the current color formatted according to Format.
func (c *Controller) Formatted() string {
	if c == nil || c.root == nil {
		return ""
	}
	return c.root.formatted(c.root.value())
}

// Reset restores the initial default color for behavior.ReasonReset.
func (c *Controller) Reset() bool {
	if c == nil || c.root == nil {
		return false
	}
	return c.root.state.Reset()
}

// State exposes reactive picker state to styled views inside Root via StateOf.
type State struct {
	r *root
}

// StateOf returns the reactive State of the enclosing Root, or nil outside one.
func StateOf(cx *core.Scope) *State {
	r := rootKey.Use(cx)
	if r == nil {
		return nil
	}
	return &State{r: r}
}

// Color returns the current color. Tracked.
func (s *State) Color() color.Color { return s.r.value() }

// Formatted returns the current color formatted according to Format. Tracked.
func (s *State) Formatted() string { return s.r.formatted(s.r.value()) }

// Space returns the active working color space. Tracked.
func (s *State) Space() color.Space { return s.r.space() }

// Gamut returns the target gamut space (sRGB or Display P3). Tracked.
func (s *State) Gamut() color.Space { return s.r.gamut() }

// OutOfGamut reports whether the current color lies outside Gamut. Tracked.
func (s *State) OutOfGamut() bool { return s.r.outOfGamut() }

// DisplayColor returns the current color mapped into Gamut and packed as a
// core.Color for rendering swatches and gradients. Tracked.
func (s *State) DisplayColor() core.Color { return ToCoreColor(s.r.value(), s.r.gamut()) }

// Channel returns the current UI value of channel ch. Tracked.
func (s *State) Channel(ch Channel) float64 { return s.r.channelValue(s.r.value(), ch) }

// Disabled reports whether the picker is disabled. Tracked.
func (s *State) Disabled() bool { return s.r.comp.Disabled() }

// ReadOnly reports whether the picker is read-only. Tracked.
func (s *State) ReadOnly() bool { return s.r.comp.ReadOnly() }

// Dragging reports whether any Area or Slider inside Root is currently being
// dragged. Tracked.
func (s *State) Dragging() bool { return s.r.dragging.Get() > 0 }

// ToCoreColor maps c into gamut (sRGB when empty) and converts it to a
// core.Color suitable for core.Style.Background.
func ToCoreColor(c color.Color, gamut color.Space) core.Color {
	if !c.Space.Valid() {
		return core.Transparent
	}
	if gamut == "" {
		gamut = color.SRGB
	}
	mapped := color.ToGamut(c, gamut)
	s := color.ToGamut(mapped, color.SRGB)
	q := func(v float64) uint32 {
		if math.IsNaN(v) {
			return 0
		}
		return uint32(math.Round(math.Min(1, math.Max(0, v)) * 255))
	}
	a := s.Alpha
	if math.IsNaN(a) {
		a = 1
	}
	hex := q(s.C[0])<<16 | q(s.C[1])<<8 | q(s.C[2])
	return core.RGBA(hex, float32(math.Min(1, math.Max(0, a))))
}

// FromCoreColor converts a concrete core.Color to an sRGB value/color.Color.
// Deferred semantic or theme token colors (where c.IsDeferred() is true) cannot
// be read without a scope; resolve them via cx.ResolveColor(c) first, otherwise
// FromCoreColor returns the zero color.Color.
func FromCoreColor(c core.Color) color.Color {
	if c.IsDeferred() {
		return color.Color{}
	}
	r, g, b, a := c.Components()
	return color.New(color.SRGB, r, g, b).WithAlpha(a)
}

// Root is the color picker container. Its View holds the parts; View.Label
// names the picker for agents and assistive technology (the enclosing field's
// label when empty) and View.Disabled disables every part.
type Root struct {
	View core.View
	// Value makes the color controlled; OnValueChange must store accepted
	// values.
	Value func() color.Color
	// DefaultValue is the initial color when Value is nil. A zero Color
	// starts as opaque black in the active Space.
	DefaultValue color.Color
	// OnValueChange runs before each change (including live drags and key
	// steps); Details.Cancel keeps the current color.
	OnValueChange func(value color.Color, details *primitive.Details)
	// OnValueCommit reports the final color once an interaction ends: after
	// a press, drag end, key step, input commit, swatch pick or eye dropper
	// sample. It cannot cancel anything.
	OnValueCommit func(value color.Color, details *primitive.Details)
	// Space is the working color space (HSV, HSL, SRGB, OKLCH); HSV when
	// empty.
	Space color.Space
	// SpaceFunc, when non-nil, overrides Space reactively.
	SpaceFunc func() color.Space
	// Format selects the text output format; FormatAuto formats in the
	// working Space.
	Format Format
	// FormatFunc, when non-nil, overrides Format reactively.
	FormatFunc func() Format
	// Gamut is the target gamut to check against (color.SRGB or
	// color.DisplayP3); color.SRGB when empty.
	Gamut color.Space
	// GamutFunc, when non-nil, overrides Gamut reactively.
	GamutFunc func() color.Space
	// Precision configures significant digits for FormatColor (0 uses 5).
	Precision int
	// Controller reads and mutates the picker from outside.
	Controller *Controller
	// Name is what an enclosing form.Root submits the formatted color under;
	// empty takes the enclosing field.Root's Name.
	Name string
	// ReadOnly keeps controls focusable but blocks user and agent edits.
	ReadOnly func() bool
}

var rootKey = core.NewKey[*root]("nsgo-ui/colorpicker.root", nil)

type root struct {
	cx         *core.Scope
	cfg        Root
	comp       *primitive.Component
	state      *primitive.State[color.Color]
	lastHue    float64
	dragging   *core.Signal[int]
	flushers   []func()
	primaryRef *core.Ref
	labelled   bool
	inputRef   *core.Ref
}

func use(cx *core.Scope, part string) *root {
	r := rootKey.Use(cx)
	if r == nil {
		panic("colorpicker." + part + " must be rendered inside colorpicker.Root")
	}
	return r
}

func sameColor(a, b color.Color) bool {
	if a.Space != b.Space {
		return false
	}
	eq := func(x, y float64) bool {
		if math.IsNaN(x) && math.IsNaN(y) {
			return true
		}
		return math.Abs(x-y) <= 1e-9
	}
	return eq(a.C[0], b.C[0]) && eq(a.C[1], b.C[1]) && eq(a.C[2], b.C[2]) && eq(a.Alpha, b.Alpha)
}

// colorsMatch reports whether two colors represent the same visual color
// within a small tolerance (for highlighting matching preset swatches).
func colorsMatch(a, b color.Color) bool {
	if !a.Space.Valid() || !b.Space.Valid() {
		return false
	}
	if sameColor(a, b) {
		return true
	}
	sa := color.ConvertColor(a, color.SRGB)
	sb := color.ConvertColor(b, color.SRGB)
	aa, ab := sa.Alpha, sb.Alpha
	if math.IsNaN(aa) {
		aa = 1
	}
	if math.IsNaN(ab) {
		ab = 1
	}
	if math.Abs(aa-ab) > 1e-3 {
		return false
	}
	return color.ColorDistance(a, b) < 1e-3
}

// Render implements core.Node.
func (p Root) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "colorpicker",
		Label:     p.View.Label,
		LabelFunc: p.View.LabelFunc,
		Ref:       primitive.RefOr(p.View.Ref),
		Role:      core.RoleGroup,
		Disabled:  p.View.Disabled,
		ReadOnly:  p.ReadOnly,
	})
	r := &root{
		cx:       cx,
		cfg:      p,
		comp:     comp,
		dragging: core.NewSignal(cx, 0),
		labelled: p.View.Label != "" || p.View.LabelFunc != nil,
	}
	initial := p.DefaultValue
	if !initial.Space.Valid() {
		initial = color.New(r.spaceUntracked(), 0, 0, 0)
	}
	r.recordHue(initial)
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[color.Color]{
		Value:    p.Value,
		Default:  initial,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: p.OnValueChange,
		OnCommit: p.OnValueCommit,
	}, sameColor)
	p.Controller.attach(cx, r)

	primitive.RegisterState(comp, r.state, primitive.FormValue{
		Name: p.Name,
		Value: func() any {
			return r.formatted(r.value())
		},
		Entries: func() []any {
			c := r.value()
			if !c.Space.Valid() {
				return nil
			}
			return []any{r.formatted(c)}
		},
		Empty: func() bool {
			return !r.value().Space.Valid()
		},
		Flush: func() {
			for _, fn := range r.flushers {
				fn()
			}
		},
		Focus: func() {
			if r.inputRef != nil {
				r.inputRef.Focus()
				return
			}
			if r.primaryRef != nil {
				r.primaryRef.Focus()
				return
			}
			comp.Ref().Focus()
		},
	})

	rootKey.Provide(cx, r)
	r.register()

	v := p.View
	v.Ref = comp.Ref()
	v.PartStates = primitive.MergeStates(v.PartStates, func() core.PartStates {
		return partStates(r.outOfGamut(), r.dragging.Get() > 0, false, false, "")
	})
	return comp.Root(v)
}

func partStates(outOfGamut, dragging, picking, unsupported bool, orient string) core.PartStates {
	var data []string
	if outOfGamut {
		data = append(data, "out-of-gamut")
	}
	if dragging {
		data = append(data, "dragging")
	}
	if picking {
		data = append(data, "picking")
	}
	if unsupported {
		data = append(data, "unsupported")
	}
	if orient != "" {
		data = append(data, "orientation="+orient)
	}
	return core.PartStates{Data: data}
}

func (r *root) register() {
	primitive.ExposeAs(r.comp, "value", r.state, func(c color.Color) any {
		return r.formatted(c)
	})
	r.comp.SetState(func() map[string]any {
		c := r.peek()
		sp := r.spaceUntracked()
		chs := map[string]float64{
			string(ChannelAlpha): r.channelValue(c, ChannelAlpha),
		}
		for _, ch := range spaceChannels(sp) {
			chs[string(ch)] = r.channelValue(c, ch)
		}
		return map[string]any{
			"space":      string(sp),
			"gamut":      string(core.Untracked(r.cx, r.gamut)),
			"outOfGamut": core.Untracked(r.cx, r.outOfGamut),
			"channels":   chs,
		}
	})
	r.comp.Action("setValue", func(args []any) (any, error) {
		if len(args) == 0 {
			return nil, fmt.Errorf("colorpicker: setValue requires a color string")
		}
		s, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("colorpicker: setValue expects a string, got %T", args[0])
		}
		parsed, err := color.ParseColor(s)
		if err != nil {
			return nil, fmt.Errorf("colorpicker: invalid color %q: %w", s, err)
		}
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.setColor(parsed, behavior.ReasonImperative)
		return r.formatted(r.peek()), nil
	})
	r.comp.Action("setChannel", func(args []any) (any, error) {
		if len(args) < 2 {
			return nil, fmt.Errorf("colorpicker: setChannel requires channel and value")
		}
		name, ok := args[0].(string)
		if !ok {
			return nil, fmt.Errorf("colorpicker: setChannel expects channel name string, got %T", args[0])
		}
		v, ok := toFloat(args[1])
		if !ok {
			return nil, fmt.Errorf("colorpicker: setChannel expects numeric value, got %T", args[1])
		}
		ch := Channel(strings.ToLower(strings.TrimSpace(name)))
		if !validChannel(ch) {
			return nil, fmt.Errorf("colorpicker: unknown channel %q", name)
		}
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.setChannel(ch, v, behavior.ReasonImperative)
		return r.formatted(r.peek()), nil
	})
	r.comp.Action("fitGamut", func(_ []any) (any, error) {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		r.fitGamut(behavior.ReasonImperative)
		return r.formatted(r.peek()), nil
	})
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func (r *root) space() color.Space {
	var sp color.Space
	if r.cfg.SpaceFunc != nil {
		sp = r.cfg.SpaceFunc()
	} else {
		sp = r.cfg.Space
	}
	if !sp.Valid() {
		return color.HSV
	}
	return sp
}

func (r *root) spaceUntracked() color.Space {
	return core.Untracked(r.cx, r.space)
}

func (r *root) format() Format {
	if r.cfg.FormatFunc != nil {
		return r.cfg.FormatFunc()
	}
	return r.cfg.Format
}

func (r *root) gamut() color.Space {
	var g color.Space
	if r.cfg.GamutFunc != nil {
		g = r.cfg.GamutFunc()
	} else {
		g = r.cfg.Gamut
	}
	if !g.Valid() {
		return color.SRGB
	}
	return g
}

func (r *root) value() color.Color {
	return r.state.Get()
}

func (r *root) peek() color.Color {
	return r.state.Peek()
}

func (r *root) outOfGamut() bool {
	c := r.value()
	if !c.Space.Valid() {
		return false
	}
	return !color.IsInGamut(c, r.gamut())
}

func (r *root) formatted(c color.Color) string {
	if !c.Space.Valid() {
		return ""
	}
	opts := color.FormatOptions{Precision: r.cfg.Precision}
	switch r.format() {
	case FormatHex:
		opts.Hex = true
		return color.FormatColor(c, opts)
	case FormatRGB:
		return color.FormatColor(color.ConvertColor(c, color.SRGB), opts)
	case FormatHSL:
		return color.FormatColor(color.ConvertColor(c, color.HSL), opts)
	case FormatHSV:
		return color.FormatColor(color.ConvertColor(c, color.HSV), opts)
	case FormatOKLCH:
		return color.FormatColor(color.ConvertColor(c, color.OKLCH), opts)
	case FormatDisplayP3:
		return color.FormatColor(color.ConvertColor(c, color.DisplayP3), opts)
	default:
		sp := r.space()
		if c.Space != sp {
			c = color.ConvertColor(c, sp)
		}
		return color.FormatColor(c, opts)
	}
}

func (r *root) recordHue(c color.Color) {
	if !c.Space.Valid() {
		return
	}
	switch c.Space {
	case color.HSV, color.HSL:
		if !math.IsNaN(c.C[0]) {
			r.lastHue = normalizeHue(c.C[0])
		}
	case color.OKLCH:
		if !math.IsNaN(c.C[2]) {
			r.lastHue = normalizeHue(c.C[2])
		}
	}
}

func normalizeHue(h float64) float64 {
	if math.IsNaN(h) {
		return 0
	}
	if h == 360 {
		return 360
	}
	m := math.Mod(h, 360)
	if m < 0 {
		m += 360
	}
	return m
}

func (r *root) convertFor(c color.Color, target color.Space) color.Color {
	if !c.Space.Valid() {
		return color.New(target, 0, 0, 0)
	}
	if c.Space == target {
		return c
	}
	out := color.ConvertColor(c, target)
	// Preserve hue when converting achromatic colors into cylindrical spaces.
	switch target {
	case color.HSV, color.HSL:
		if math.IsNaN(out.C[0]) {
			out.C[0] = r.lastHue
		}
	case color.OKLCH:
		if math.IsNaN(out.C[2]) {
			out.C[2] = r.lastHue
		}
	}
	return out
}

func (r *root) setColor(c color.Color, reason behavior.Reason) bool {
	if !c.Space.Valid() {
		return false
	}
	sp := r.spaceUntracked()
	next := r.convertFor(c, sp)
	r.recordHue(next)
	return r.state.Set(next, reason)
}

func (r *root) fitGamut(reason behavior.Reason) bool {
	cur := r.peek()
	if !cur.Space.Valid() {
		return false
	}
	g := core.Untracked(r.cx, r.gamut)
	if color.IsInGamut(cur, g) {
		return false
	}
	mapped := color.ToGamut(cur, g)
	return r.setColor(mapped, reason)
}

func (r *root) beginDrag() {
	r.dragging.Update(func(n int) int { return n + 1 })
	r.state.Begin()
}

func (r *root) endDrag(reason behavior.Reason) {
	r.dragging.Update(func(n int) int {
		if n > 0 {
			return n - 1
		}
		return 0
	})
	r.state.Commit(reason)
}

func (r *root) cancelDrag(start color.Color) {
	r.dragging.Update(func(n int) int {
		if n > 0 {
			return n - 1
		}
		return 0
	})
	r.state.Set(start, behavior.ReasonDrag)
	r.state.Commit(behavior.ReasonDrag)
}

func (r *root) addFlusher(cx *core.Scope, fn func()) {
	r.flushers = append(r.flushers, fn)
	idx := len(r.flushers) - 1
	cx.Cleanup(func() {
		if idx < len(r.flushers) {
			r.flushers[idx] = func() {}
		}
	})
}

func (r *root) notePrimary(ref *core.Ref) {
	if r.primaryRef == nil {
		r.primaryRef = ref
	}
}

func (r *root) disabled() bool {
	return core.Untracked(r.cx, r.comp.Disabled)
}

func (r *root) readOnly() bool {
	return core.Untracked(r.cx, r.comp.ReadOnly)
}

func (r *root) editable() bool {
	return !r.disabled() && !r.readOnly()
}

// Channel metadata and conversions.

type channelSpec struct {
	space color.Space // space this channel natively belongs to (empty = active space)
	index int         // index into Color.C, or -1 for Alpha
	min   float64
	max   float64
	step  float64
	scale float64 // UI value = internal * scale
	label string
}

func validChannel(ch Channel) bool {
	switch ch {
	case ChannelHue, ChannelSaturation, ChannelBrightness, ChannelLightness,
		ChannelChroma, ChannelRed, ChannelGreen, ChannelBlue, ChannelAlpha:
		return true
	}
	return false
}

func spaceChannels(sp color.Space) [3]Channel {
	switch sp {
	case color.HSL:
		return [3]Channel{ChannelHue, ChannelSaturation, ChannelLightness}
	case color.SRGB:
		return [3]Channel{ChannelRed, ChannelGreen, ChannelBlue}
	case color.OKLCH:
		return [3]Channel{ChannelLightness, ChannelChroma, ChannelHue}
	default:
		return [3]Channel{ChannelHue, ChannelSaturation, ChannelBrightness}
	}
}

func defaultAreaChannels(sp color.Space) (x, y Channel) {
	switch sp {
	case color.HSL:
		return ChannelSaturation, ChannelLightness
	case color.SRGB:
		return ChannelRed, ChannelGreen
	case color.OKLCH:
		return ChannelChroma, ChannelLightness
	default:
		return ChannelSaturation, ChannelBrightness
	}
}

func specFor(ch Channel, active color.Space) channelSpec {
	switch ch {
	case ChannelHue:
		switch active {
		case color.OKLCH:
			return channelSpec{space: color.OKLCH, index: 2, min: 0, max: 360, step: 1, scale: 1, label: "Hue"}
		case color.HSL:
			return channelSpec{space: color.HSL, index: 0, min: 0, max: 360, step: 1, scale: 1, label: "Hue"}
		default:
			return channelSpec{space: color.HSV, index: 0, min: 0, max: 360, step: 1, scale: 1, label: "Hue"}
		}
	case ChannelSaturation:
		if active == color.HSL {
			return channelSpec{space: color.HSL, index: 1, min: 0, max: 100, step: 1, scale: 1, label: "Saturation"}
		}
		return channelSpec{space: color.HSV, index: 1, min: 0, max: 100, step: 1, scale: 1, label: "Saturation"}
	case ChannelBrightness:
		return channelSpec{space: color.HSV, index: 2, min: 0, max: 100, step: 1, scale: 1, label: "Brightness"}
	case ChannelLightness:
		if active == color.OKLCH {
			return channelSpec{space: color.OKLCH, index: 0, min: 0, max: 1, step: 0.01, scale: 1, label: "Lightness"}
		}
		return channelSpec{space: color.HSL, index: 2, min: 0, max: 100, step: 1, scale: 1, label: "Lightness"}
	case ChannelChroma:
		return channelSpec{space: color.OKLCH, index: 1, min: 0, max: 0.4, step: 0.004, scale: 1, label: "Chroma"}
	case ChannelRed:
		return channelSpec{space: color.SRGB, index: 0, min: 0, max: 255, step: 1, scale: 255, label: "Red"}
	case ChannelGreen:
		return channelSpec{space: color.SRGB, index: 1, min: 0, max: 255, step: 1, scale: 255, label: "Green"}
	case ChannelBlue:
		return channelSpec{space: color.SRGB, index: 2, min: 0, max: 255, step: 1, scale: 255, label: "Blue"}
	case ChannelAlpha:
		return channelSpec{space: active, index: -1, min: 0, max: 1, step: 0.01, scale: 1, label: "Alpha"}
	default:
		return channelSpec{space: color.HSV, index: 0, min: 0, max: 360, step: 1, scale: 1, label: "Hue"}
	}
}

func (r *root) channelRange(ch Channel, customStep float64) number.Range {
	sp := specFor(ch, r.space())
	step := sp.step
	if customStep > 0 && !math.IsInf(customStep, 0) {
		step = customStep
	}
	return number.Range{
		Min:       sp.min,
		Max:       sp.max,
		Step:      step,
		LargeStep: step * 10,
	}
}

func (r *root) channelValue(c color.Color, ch Channel) float64 {
	active := r.space()
	sp := specFor(ch, active)
	if sp.index < 0 {
		a := c.Alpha
		if math.IsNaN(a) {
			return 1
		}
		return number.Clamp(a, 0, 1)
	}
	conv := r.convertFor(c, sp.space)
	v := conv.C[sp.index]
	if math.IsNaN(v) {
		if ch == ChannelHue {
			return r.lastHue
		}
		return sp.min
	}
	return number.Clamp(v*sp.scale, sp.min, sp.max)
}

func (r *root) withChannel(c color.Color, ch Channel, uiVal float64) color.Color {
	active := r.spaceUntracked()
	sp := specFor(ch, active)
	clamped := number.Clamp(uiVal, sp.min, sp.max)
	if sp.index < 0 {
		out := r.convertFor(c, active)
		out.Alpha = clamped
		return out
	}
	inSpace := r.convertFor(c, sp.space)
	inSpace.C[sp.index] = clamped / sp.scale
	if ch == ChannelHue {
		r.lastHue = normalizeHue(clamped)
	}
	if sp.space == active {
		return inSpace
	}
	return r.convertFor(inSpace, active)
}

func (r *root) withChannels(c color.Color, ch1 Channel, v1 float64, ch2 Channel, v2 float64) color.Color {
	active := r.spaceUntracked()
	s1 := specFor(ch1, active)
	s2 := specFor(ch2, active)
	// Fast path: both channels live in the same space (the common Area case).
	if s1.index >= 0 && s2.index >= 0 && s1.space == s2.space {
		inSpace := r.convertFor(c, s1.space)
		c1 := number.Clamp(v1, s1.min, s1.max)
		c2 := number.Clamp(v2, s2.min, s2.max)
		inSpace.C[s1.index] = c1 / s1.scale
		inSpace.C[s2.index] = c2 / s2.scale
		if ch1 == ChannelHue {
			r.lastHue = normalizeHue(c1)
		}
		if ch2 == ChannelHue {
			r.lastHue = normalizeHue(c2)
		}
		if s1.space == active {
			return inSpace
		}
		return r.convertFor(inSpace, active)
	}
	out := r.withChannel(c, ch1, v1)
	return r.withChannel(out, ch2, v2)
}

func (r *root) setChannel(ch Channel, v float64, reason behavior.Reason) bool {
	next := r.withChannel(r.peek(), ch, v)
	r.recordHue(next)
	return r.state.Set(next, reason)
}

func (r *root) setChannels(ch1 Channel, v1 float64, ch2 Channel, v2 float64, reason behavior.Reason) bool {
	next := r.withChannels(r.peek(), ch1, v1, ch2, v2)
	r.recordHue(next)
	return r.state.Set(next, reason)
}

// stepChannel applies a keyboard move to v in rng, with Shift multiplying step
// by 10, PageUp/PageDown moving by a tenth of the range, and Home/End jumping
// to Min/Max.
func stepChannel(v float64, ev core.KeyEvent, rng number.Range, opts number.KeyOptions) (float64, bool) {
	m, ok := number.StepFromKey(ev, opts)
	if !ok {
		return v, false
	}
	if ev.Key == "pageup" || ev.Key == "pagedown" {
		lo, hi := rng.Bounds()
		tenth := (hi - lo) / 10
		if tenth > 0 && !math.IsInf(tenth, 0) {
			next := v + float64(m.Steps)*tenth
			return roundPrecision(number.Clamp(next, lo, hi), rng.Step), true
		}
	}
	return roundPrecision(number.StepBy(v, m, rng, number.StepOptions{}), rng.Step), true
}

func roundPrecision(v, step float64) float64 {
	if step <= 0 {
		return v
	}
	// Avoid floating-point drift such as 0.30000000000000004.
	const scale = 1e6
	return math.Round(v*scale) / scale
}

func formatChannelValue(ch Channel, v float64, active color.Space) string {
	switch ch {
	case ChannelHue:
		return fmt.Sprintf("%s°", trimFloat(v, 1))
	case ChannelSaturation, ChannelBrightness:
		return fmt.Sprintf("%s%%", trimFloat(v, 1))
	case ChannelLightness:
		if active == color.OKLCH {
			return trimFloat(v, 3)
		}
		return fmt.Sprintf("%s%%", trimFloat(v, 1))
	case ChannelChroma:
		return trimFloat(v, 4)
	case ChannelAlpha:
		return fmt.Sprintf("%d%%", int(math.Round(v*100)))
	default:
		return trimFloat(v, 1)
	}
}

func formatChannelNumber(ch Channel, v float64, active color.Space) string {
	switch ch {
	case ChannelChroma:
		return trimFloat(v, 4)
	case ChannelAlpha:
		return trimFloat(v, 2)
	case ChannelLightness:
		if active == color.OKLCH {
			return trimFloat(v, 3)
		}
		return trimFloat(v, 1)
	default:
		return trimFloat(v, 1)
	}
}

func trimFloat(v float64, decimals int) string {
	if math.Abs(v) < 1e-9 {
		v = 0
	}
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}
