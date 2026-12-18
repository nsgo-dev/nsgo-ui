// Package rating is a headless, unstyled star rating: a radio group of
// Items, one per star, that can take half stars and previews the score
// under the pointer.
//
//	rating.Root{View: core.View{Label: "Rating"}, DefaultValue: 3, AllowHalf: true, Children: ...}
//	  rating.Item{Index: 1, View: core.View{...}}
//	  ...
//	  rating.Item{Index: 5, View: core.View{...}}
//
// The value is a score from 0 to Max, in whole stars or, with AllowHalf,
// half stars. Each Item is a RoleRadio named by GetValueLabel ("3 stars"
// by default), checked while the score falls on its star, and the stars
// share one Tab stop (behavior.RovingFocus): Right and Up raise the score a
// step and Left and Down lower it (Left and Right mirrored in RTL), Home
// and End go to the lowest and highest score, and the focus follows the
// star of the score. Pressing a star gives its score, or with AllowHalf
// the half under the pointer; with Deselectable pressing the current score
// clears it to 0. On a desktop the pointer over the stars previews its
// score (behavior.Preview) until it leaves; OnHoverChange follows it.
//
// A ReadOnly rating is one RoleImage named by GetValueLabel of the score,
// its stars hidden from assistive technology and not focusable; a Disabled
// one takes no presses, keys or previews. Inside a form.Root the score is
// submitted under Name; a required field misses a score of 0.
//
// The views inside an Item read how much of its star the shown score, the
// preview or the value, fills as the "rating-fill" variable: 0, 0.5 or 1
// (primitive.Var). The parts show their slot (rating, rating-item); Items
// show "checked" or "unchecked", "filled" for a full star, "half" for a
// half one and "highlighted" while a preview fills them, and every part
// "disabled" and "readonly".
//
// Root registers a "rating" component with the active agent.Bridge
// exposing "value" with the scores as Items and a "setValue" action taking
// a score or its label.
package rating

import (
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root owns the score. View.Label names the rating for agents and, while it
// is interactive, for assistive technology; View.Disabled disables it.
type Root struct {
	View core.View
	// Value makes the score controlled; OnValueChange must store it.
	Value func() float64
	// DefaultValue is the initial score when Value is nil.
	DefaultValue float64
	// OnValueChange runs before each change; Details.Cancel keeps the
	// current score.
	OnValueChange func(value float64, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value float64, details *primitive.Details)
	// OnHoverChange follows the previewed score as the pointer moves over
	// the stars, 0 once it leaves.
	OnHoverChange func(value float64)
	// Controller, when set, reads and sets the score from outside.
	Controller *primitive.StateController[float64]
	// Max is the number of stars; 5 when 0 or less.
	Max int
	// AllowHalf lets the score take half stars.
	AllowHalf bool
	// Deselectable lets pressing the current score clear it to 0.
	Deselectable bool
	// ReadOnly shows the score as an image, taking nothing.
	ReadOnly func() bool
	// GetValueLabel names a score, for a star's label and a read-only
	// rating's name: "1 star", "3.5 stars" when nil.
	GetValueLabel func(value float64, max int) string
	// Name is what an enclosing form.Root submits the score under; empty
	// takes the enclosing field.Root's Name.
	Name string
}

type rootCtx struct {
	cx       *core.Scope
	comp     *primitive.Component
	state    *primitive.State[float64]
	preview  *behavior.Preview[float64]
	roving   *behavior.RovingFocus
	max      int
	step     float64
	deselect bool
	label    func(float64) string
	stars    map[int]*core.Ref
	// canceled records whether the last change's callback canceled it, so
	// an agent's write a controlled value does not follow is not one.
	canceled bool
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/rating.Root", nil)

// Render implements core.Node.
func (rt Root) Render(cx *core.Scope) core.Node {
	v := rt.View
	r := &rootCtx{cx: cx, max: rt.Max, step: 1, deselect: rt.Deselectable, stars: map[int]*core.Ref{}}
	if r.max <= 0 {
		r.max = 5
	}
	if rt.AllowHalf {
		r.step = 0.5
	}
	r.label = func(value float64) string {
		if rt.GetValueLabel != nil {
			return rt.GetValueLabel(value, r.max)
		}
		if value == 1 {
			return "1 star"
		}
		return strconv.FormatFloat(value, 'f', -1, 64) + " stars"
	}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "rating",
		Slot:      primitive.Slot("rating", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  v.Disabled,
		ReadOnly:  rt.ReadOnly,
		Closed:    true,
	})
	r.state = primitive.NewState(cx, primitive.StateOptions[float64]{
		Value:    rt.Value,
		Default:  rt.DefaultValue,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnChange: func(next float64, d *primitive.Details) {
			if rt.OnValueChange != nil {
				rt.OnValueChange(next, d)
			}
			r.canceled = d.Canceled()
		},
		OnCommit: rt.OnValueCommit,
	})
	rt.Controller.Attach(cx, r.state)
	r.preview = behavior.NewPreview(cx, behavior.PreviewOptions[float64]{
		Value: r.value,
		OnPreviewChange: func(key float64, ok bool, _ behavior.Reason) {
			if rt.OnHoverChange == nil {
				return
			}
			if !ok {
				key = 0
			}
			rt.OnHoverChange(key)
		},
		Label:   r.label,
		Message: func(string) string { return "" },
	})
	r.roving = behavior.NewRovingFocus(cx, behavior.RovingOptions{Move: r.key})
	primitive.Expose(r.comp, "value", r.state)
	r.comp.SetItems(r.items)
	r.comp.Action("setValue", r.setValue)
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name:  rt.Name,
		Empty: func() bool { return r.value() == 0 },
		Focus: func() {
			if ref := r.stars[r.starOf(r.peek())]; ref != nil {
				ref.Focus()
			}
		},
	})
	rootKey.Provide(cx, r)
	readOnly := r.comp.ReadOnly
	states := func() core.PartStates {
		var s core.PartStates
		if r.comp.Disabled() {
			s.Data = append(s.Data, primitive.DataDisabled)
		}
		return s
	}
	v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) { r.preview.Clear(behavior.ReasonHover) }, v.OnMouseLeave)
	bound := r.comp.Root(primitive.Part{PartStates: states}.Bind(v))
	bound.Children = append(bound.Children, r.roving.Keys())
	return core.Show{
		When: readOnly,
		Then: func(*core.Scope) core.Node {
			img := bound
			img.Role = core.RoleImage
			img.Label, img.LabelFunc = "", func() string { return r.label(r.value()) }
			return img
		},
		Else: func(*core.Scope) core.Node { return bound },
	}
}

// value is the score held in 0..Max on the step grid.
func (r *rootCtx) value() float64 {
	v := r.state.Get()
	if math.IsNaN(v) {
		return 0
	}
	return math.Min(math.Max(math.Round(v/r.step)*r.step, 0), float64(r.max))
}

func (r *rootCtx) peek() float64 { return core.Untracked(r.cx, r.value) }

// shown is the score the stars show: the preview, else the value.
func (r *rootCtx) shown() float64 {
	if r.comp.Disabled() || r.comp.ReadOnly() {
		return r.value()
	}
	return r.preview.Current()
}

// starOf is the star holding score v, the first for 0.
func (r *rootCtx) starOf(v float64) int { return max(1, int(math.Ceil(v))) }

// editable reports whether a person may change the score now.
func (r *rootCtx) editable() bool {
	return !core.Untracked(r.cx, func() bool { return r.comp.Disabled() || r.comp.ReadOnly() })
}

// key moves the score for an arrow key, Home or End, and returns the star
// of the new score to focus.
func (r *rootCtx) key(k behavior.RovingKey) *core.Ref {
	cur := r.peek()
	next := cur
	up := k.Key == "right" || k.Key == "up"
	if k.RTL && (k.Key == "left" || k.Key == "right") {
		up = k.Key == "left"
	}
	switch k.Key {
	case "home":
		next = r.step
	case "end":
		next = float64(r.max)
	default:
		if up {
			next = math.Min(cur+r.step, float64(r.max))
		} else {
			next = math.Max(cur-r.step, r.step)
		}
	}
	if r.editable() {
		r.state.Set(next, behavior.ReasonListNavigation)
	}
	return r.stars[r.starOf(r.peek())]
}

// choose gives score v from a press, or clears it when it is the score
// already and the rating is deselectable.
func (r *rootCtx) choose(v float64, reason behavior.Reason) bool {
	if r.deselect && v == r.peek() {
		v = 0
	}
	return r.state.Set(v, reason)
}

// items are the scores an agent can set.
func (r *rootCtx) items() []agent.Item {
	var out []agent.Item
	if r.deselect {
		out = append(out, agent.Item{Value: "0", Label: r.label(0)})
	}
	for v := r.step; v <= float64(r.max); v += r.step {
		out = append(out, agent.Item{Value: strconv.FormatFloat(v, 'f', -1, 64), Label: r.label(v)})
	}
	return out
}

// setValue is the agent action setting the score by its number or label.
func (r *rootCtx) setValue(args []any) (any, error) {
	var want float64
	if s, ok := firstString(args); ok {
		i := primitive.FindItem(r.items(), s)
		if i < 0 {
			return nil, fmt.Errorf("rating %q has no score %q", r.comp.Label(), s)
		}
		want, _ = strconv.ParseFloat(r.items()[i].Value, 64)
	} else {
		f, err := primitive.ArgFloat(args, "setValue")
		if err != nil {
			return nil, err
		}
		want = f
	}
	if want != 0 || !r.deselect {
		if math.Mod(want, r.step) != 0 || want < r.step || want > float64(r.max) {
			return nil, fmt.Errorf("rating %q takes scores from %v to %d in steps of %v", r.comp.Label(), r.step, r.max, r.step)
		}
	}
	r.canceled = false
	if !r.state.Set(want, behavior.ReasonImperative) && r.peek() != want {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if r.canceled {
			return nil, primitive.ErrCanceled
		}
	}
	return want, nil
}

// firstString returns the first argument when it is text: a score's
// number or label.
func firstString(args []any) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	s, ok := args[0].(string)
	return s, ok
}

// Item is the star of score Index, from 1 to Max: a RoleRadio named by the
// score it gives. Its View.Label replaces that name.
type Item struct {
	View  core.View
	Index int
}

// Render implements core.Node.
func (it Item) Render(cx *core.Scope) core.Node {
	r := rootKey.Use(cx)
	if r == nil {
		panic("rating.Item must be rendered inside rating.Root")
	}
	i := it.Index
	v := it.View
	v.Ref = primitive.RefOr(v.Ref)
	r.stars[i] = v.Ref
	cx.Cleanup(func() {
		if r.stars[i] == v.Ref {
			delete(r.stars, i)
		}
	})
	fill := func() float64 { return math.Min(math.Max(r.shown()-float64(i-1), 0), 1) }
	primitive.ProvideVars(cx, primitive.Vars{"rating-fill": fill})
	checked := func() bool { v := r.value(); return v > 0 && r.starOf(v) == i }
	disabled := r.comp.Disabled
	readOnly := r.comp.ReadOnly
	// at is the score under a point of the star: its half with AllowHalf.
	at := func(p core.Point) float64 {
		if r.step == 1 {
			return float64(i)
		}
		b, ok := v.Ref.Bounds()
		if !ok || b.Size.Width <= 0 {
			return float64(i)
		}
		left := p.X < b.Size.Width/2
		if core.Untracked(cx, cx.Env().RTL) {
			left = !left
		}
		if left {
			return float64(i) - 0.5
		}
		return float64(i)
	}
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string {
			if val := r.value(); checked() && val != float64(i) {
				return r.label(val)
			}
			return r.label(float64(i))
		}
	}
	v.OnMouseMove = primitive.Chain(func(e core.MouseEvent) {
		if r.editable() && core.Untracked(cx, cx.Env().Desktop) {
			r.preview.Show(at(e.Position), behavior.ReasonHover)
		}
	}, v.OnMouseMove)
	v = primitive.Part{
		Slot:     primitive.Slot("rating", "item"),
		Scope:    cx,
		Role:     core.RoleRadio,
		Checked:  checked,
		Disabled: disabled,
		ReadOnly: readOnly,
		Hidden:   readOnly,
		PartStates: func() core.PartStates {
			s := core.PartStates{Checked: checked()}
			if s.Checked {
				s.Data = append(s.Data, primitive.DataChecked)
			} else {
				s.Data = append(s.Data, primitive.DataUnchecked)
			}
			switch f := fill(); {
			case f >= 1:
				s.Data = append(s.Data, primitive.DataFilled)
			case f > 0:
				s.Data = append(s.Data, "half")
			}
			if _, ok := r.preview.Previewing(); ok && fill() > 0 && !r.comp.Disabled() && !r.comp.ReadOnly() {
				s.Data = append(s.Data, primitive.DataHighlighted)
			}
			if r.comp.Disabled() {
				s.Data = append(s.Data, primitive.DataDisabled)
			}
			return s
		},
		OnPress: func(e core.PressEvent) {
			score := float64(i)
			if !e.Keyboard {
				score = at(e.Position)
			}
			if r.choose(score, behavior.ReasonItemPress) {
				r.preview.Clear(behavior.ReasonItemPress)
			}
		},
	}.Bind(v)
	v = r.roving.Bind(cx, v, behavior.RovingItem{Current: checked, Disabled: disabled, Skip: readOnly})
	return v
}
