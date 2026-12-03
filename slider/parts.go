package slider

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Value shows the formatted values, a single value or the values joined
// by " – ", when its View has no children of its own.
type Value struct {
	View core.View
}

// Render implements core.Node.
func (p Value) Render(cx *core.Scope) core.Node {
	r := use(cx, "Value")
	v := p.View
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: r.text}}
	}
	return primitive.Part{Slot: primitive.Slot("slider", "value"), PartStates: r.states("", false)}.Bind(v)
}

// text is every thumb's value text, joined by " – ".
func (r *rootCtx) text() string {
	vals := r.values()
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = r.format(v, i)
	}
	return strings.Join(parts, " – ")
}

// Control is the area that takes the pointer, base.Slider's track:
// pressing it moves the nearest thumb there, and dragging moves it on. It
// is a child of the Root and holds the Track; its View gives the part its
// Ref, Class, Style and hooks.
type Control struct {
	View core.View
}

// Render implements core.Node; a Control is rendered by its Root.
func (Control) Render(*core.Scope) core.Node {
	panic("slider.Control must be a child of slider.Root's View")
}

// Track is the rail the values map onto, base.Slider's indicator: a child
// of the Control holding the Indicator, the Thumbs and the app's marks,
// placed in percents of its length. Its View gives the part its Ref,
// Class, Style, StyleFunc and hooks.
type Track struct {
	View core.View
}

// Render implements core.Node; a Track is rendered by its Root.
func (Track) Render(*core.Scope) core.Node {
	panic("slider.Track must be a child of slider.Control's View")
}

// Indicator is the filled part of the Track, base.Slider's range: from Min
// to a single thumb, or between the first and last thumbs. It is a child of
// the Track; without one the slider has no range.
type Indicator struct {
	View core.View
}

// Render implements core.Node; an Indicator is rendered by its Root.
func (Indicator) Render(*core.Scope) core.Node {
	panic("slider.Indicator must be a child of slider.Track's View")
}

// Thumb is the handle of value Index, a child of the Track: a Tab stop of
// RoleAdjustable taking the slider's keys. Its View.Label names it, the
// slider's label (with its number among several thumbs) when empty, and
// its View gives it a Ref, TestID, Class and hooks; the thumbs share the
// first one's Style and StyleFunc.
type Thumb struct {
	View  core.View
	Index int
}

// Render implements core.Node; a Thumb is rendered by its Root.
func (Thumb) Render(*core.Scope) core.Node {
	panic("slider.Thumb must be a child of slider.Track's View")
}

// hooks are base hooks for a part's bound view with its static Class
// joined to its ClassFunc, as base gives every thumb one class.
func hooks(v core.View) base.Hooks {
	h := primitive.Hooks(v)
	if v.Class != "" {
		own, class := h.ClassFunc, v.Class
		h.ClassFunc = func() string {
			if own == nil {
				return class
			}
			return class + " " + own()
		}
	}
	return h
}

// render renders the Root's bound view v as a base.Slider, its parts from
// the Control, Track, Indicator and Thumbs among its children.
func (r *rootCtx) render(cx *core.Scope, v core.View) core.Node {
	var (
		control, track, indicator *core.View
		thumbs                    []*core.View
		marks, children           []core.Node
	)
	for _, n := range v.Children {
		if c, ok := n.(Control); ok && control == nil {
			control = &c.View
			continue
		}
		children = append(children, n)
	}
	if control != nil {
		for _, n := range control.Children {
			if t, ok := n.(Track); ok && track == nil {
				track = &t.View
			}
		}
	}
	if track != nil {
		for _, n := range track.Children {
			switch p := n.(type) {
			case Indicator:
				if indicator == nil {
					indicator = &p.View
					continue
				}
			case Thumb:
				if p.Index >= 0 {
					for len(thumbs) <= p.Index {
						thumbs = append(thumbs, nil)
					}
					thumbs[p.Index] = &p.View
					continue
				}
			}
			marks = append(marks, n)
		}
	}

	b := base.Slider{
		ViewRef: v.Ref, Hooks: primitive.Hooks(v),
		Invalid: v.Invalid, Disabled: v.Disabled,
		Value: func() base.SliderValue { return base.SliderValue(r.values()) },
		Min:   func() float64 { return r.rng().Min },
		Max:   func() float64 { return r.rng().Max },
		Step:  func() float64 { return r.rng().Step },
		LargeStep: func() float64 {
			if r.large > 0 {
				return r.large
			}
			return 10 * r.rng().Step
		},
		MinStepsBetweenThumbs: r.minSteps,
		LabelledBy:            v.LabelledBy,
		LabelFunc:             r.comp.Label,
		OnChange:              r.change,
		OnChangeEnd: func(base.SliderValue) {
			reason := behavior.ReasonDrag
			if r.key {
				reason = behavior.ReasonStepKey
			}
			r.key = false
			// The thumb the pointer moved takes the focus once it lets go.
			if i := r.dragging.GetUntracked(); i >= 0 {
				if ref := r.thumbs[i]; ref != nil && !ref.HoldsFocus() {
					ref.Focus()
				}
			}
			r.dragging.Set(-1)
			r.state.Commit(reason)
		},
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		ValueText: func(x float64) string {
			vals := core.Untracked(cx, r.values)
			return r.format(x, max(slices.Index(vals, x), 0))
		},
		Marks:    marks,
		Children: children,
		TestID:   v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	if r.vertical {
		b.Axis = base.Vertical
	}
	part := func(slot string, view core.View) core.View {
		return primitive.Part{Slot: primitive.Slot("slider", slot), PartStates: r.states("", false)}.Bind(view)
	}
	if control != nil {
		c := part("control", *control)
		b.TrackClass, b.TrackStyle, b.TrackRef, b.TrackHooks = c.Class, c.Style, c.Ref, primitive.Hooks(c)
	} else {
		b.NoTrack = true
	}
	if track != nil {
		t := part("track", *track)
		b.IndicatorClass, b.IndicatorStyle, b.IndicatorStyleFunc, b.IndicatorRef, b.IndicatorHooks = t.Class, t.Style, t.StyleFunc, t.Ref, primitive.Hooks(t)
	}
	if indicator != nil {
		in := part("indicator", *indicator)
		b.RangeClass, b.RangeStyle, b.RangeStyleFunc, b.RangeRef, b.RangeHooks = in.Class, in.Style, in.StyleFunc, in.Ref, primitive.Hooks(in)
	} else {
		b.NoRange = true
	}
	for i := range max(len(thumbs), 1) {
		var tv core.View
		if i < len(thumbs) && thumbs[i] != nil {
			tv = *thumbs[i]
		}
		if i == 0 {
			b.ThumbStyle, b.ThumbStyleFunc = tv.Style, tv.StyleFunc
		}
		tv.Ref = primitive.RefOr(tv.Ref)
		r.thumbs[i] = tv.Ref
		if tv.Label == "" && tv.LabelFunc == nil {
			index := i
			tv.LabelFunc = func() string {
				label := r.comp.Label()
				if len(r.values()) > 1 {
					return fmt.Sprintf("%s %d", label, index+1)
				}
				return label
			}
		}
		tv = primitive.Part{
			Slot: primitive.Slot("slider", "thumb"), Scope: cx, PartStates: r.states("", true, i),
			ReadOnly: r.comp.ReadOnly,
			// A key the thumb takes moves it a step, not a drag.
			OnKeyDown: func(core.KeyEvent) bool { r.key = true; return false },
		}.Bind(tv)
		b.Thumbs = append(b.Thumbs, base.SliderThumb{Ref: tv.Ref, Hooks: hooks(tv), Label: tv.Label, LabelFunc: tv.LabelFunc, TestID: tv.TestID})
	}
	return b
}

// change takes the values base.Slider asks for, one interaction until
// OnChangeEnd.
func (r *rootCtx) change(next base.SliderValue) {
	cur := r.peek()
	reason := behavior.ReasonDrag
	if r.key {
		reason = behavior.ReasonStepKey
	} else {
		for i := range min(len(cur), len(next)) {
			if cur[i] != next[i] {
				r.dragging.Set(i)
				break
			}
		}
	}
	r.state.Begin()
	r.state.Set(slices.Clone([]float64(next)), reason)
}
