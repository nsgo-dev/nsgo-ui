package colorpicker

import (
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/color"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// Input is the text field showing and editing the formatted color string.
// Pressing Enter or blurring parses and commits the text (reverting invalid
// text to the current color). Pressing Escape reverts the draft text without
// changing the color.
type Input struct {
	View core.Input
}

// Render implements core.Node.
func (in Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	draft := core.NewSignal(cx, r.formatted(r.peek()))
	focused := core.NewSignal(cx, false)
	composing := false

	cx.Effect(func() {
		txt := r.formatted(r.value())
		cx.Untrack(func() { draft.Set(txt) })
	})

	commitText := func(reason behavior.Reason) {
		raw := strings.TrimSpace(draft.GetUntracked())
		if !r.editable() {
			draft.Set(r.formatted(r.peek()))
			return
		}
		if parsed, err := color.ParseColor(raw); err == nil {
			if !r.setColor(parsed, reason) {
				draft.Set(r.formatted(r.peek()))
			}
			return
		}
		draft.Set(r.formatted(r.peek()))
	}

	r.addFlusher(cx, func() { commitText(behavior.ReasonSubmit) })

	v := in.View
	v.Ref = r.comp.Field().ClaimRef(cx, v.Ref)
	r.inputRef = v.Ref
	r.notePrimary(v.Ref)

	p := primitive.Part{
		Scope:    cx,
		Ref:      v.Ref,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		PartStates: func() core.PartStates {
			return partStates(r.outOfGamut(), false, false, false, "")
		},
		OnFocus: func() { focused.Set(true) },
		OnBlur: func() {
			focused.Set(false)
			agent.WithSource(cx, agent.SourceKeyboard, func() {
				commitText(behavior.ReasonBlur)
			})
		},
	}
	if r.labelled || r.comp.Field() == nil {
		p.LabelFunc = func() string {
			if l := r.comp.Label(); l != "" {
				return l
			}
			return "Color"
		}
	}
	v = r.comp.Field().Control(p).BindInput(v)
	v.Value = draft.Get
	v.Invalid = primitive.Any(v.Invalid, r.comp.Invalid)
	v.OnChange = primitive.Chain(func(s string) {
		draft.Set(s)
	}, v.OnChange)
	v.OnCompositionChange = primitive.Chain(func(c core.Composition) {
		composing = c.Composing
	}, v.OnCompositionChange)
	v, enter := primitive.BindEnterSubmit(cx, v)
	v.OnSubmit = primitive.Chain(func(s string) {
		draft.Set(s)
		agent.WithSource(cx, agent.SourceKeyboard, func() {
			commitText(behavior.ReasonKeyboard)
		})
		enter.Submit()
	}, v.OnSubmit)

	keys := core.Show{
		When: func() bool { return focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
				if composing {
					return
				}
				draft.Set(r.formatted(r.peek()))
			}))
			return nil
		},
	}
	return core.Group{v, keys}
}

// ChannelInput is a numeric spin-button field for a single color channel.
// Up/Down step the channel (Shift ×10), PageUp/PageDown step by a tenth of
// the range, Home/End jump to the bounds, Enter/blur commit typed numbers,
// and Escape reverts the draft text without changing the color.
type ChannelInput struct {
	View core.Input
	// Channel selects which channel this input edits (ChannelHue when empty).
	Channel Channel
	// Step optionally overrides the channel's default step.
	Step float64
}

// Render implements core.Node.
func (ci ChannelInput) Render(cx *core.Scope) core.Node {
	r := use(cx, "ChannelInput")
	ch := ci.Channel
	if ch == "" {
		ch = ChannelHue
	}
	textOf := func() string {
		return formatChannelNumber(ch, r.channelValue(r.value(), ch), r.space())
	}
	textUntracked := func() string {
		return formatChannelNumber(ch, r.channelValue(r.peek(), ch), r.spaceUntracked())
	}
	draft := core.NewSignal(cx, textUntracked())
	focused := core.NewSignal(cx, false)
	composing := false

	cx.Effect(func() {
		txt := textOf()
		cx.Untrack(func() { draft.Set(txt) })
	})

	commitText := func(reason behavior.Reason) {
		if !r.editable() {
			draft.Set(textUntracked())
			return
		}
		raw := strings.TrimSpace(draft.GetUntracked())
		if val, ok := parseChannelInput(ch, raw); ok {
			rng := core.Untracked(cx, func() number.Range { return r.channelRange(ch, ci.Step) })
			lo, hi := rng.Bounds()
			clamped := roundPrecision(number.Clamp(val, lo, hi), rng.Step)
			if !r.setChannel(ch, clamped, reason) {
				draft.Set(textUntracked())
			}
			return
		}
		draft.Set(textUntracked())
	}

	r.addFlusher(cx, func() { commitText(behavior.ReasonSubmit) })

	v := ci.View
	v.Ref = primitive.RefOr(v.Ref)
	r.notePrimary(v.Ref)

	p := primitive.Part{
		Scope:    cx,
		Ref:      v.Ref,
		Role:     core.RoleSpinButton,
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		LabelFunc: func() string {
			return specFor(ch, r.space()).label
		},
		PartStates: func() core.PartStates {
			return partStates(r.outOfGamut(), false, false, false, "")
		},
		OnFocus: func() { focused.Set(true) },
		OnBlur: func() {
			focused.Set(false)
			agent.WithSource(cx, agent.SourceKeyboard, func() {
				commitText(behavior.ReasonBlur)
			})
		},
	}
	v = p.BindInput(v)
	v.Value = draft.Get
	v.Invalid = primitive.Any(v.Invalid, r.comp.Invalid)
	if v.KeyboardType == core.KeyboardDefault && v.KeyboardTypeFunc == nil {
		v.KeyboardType = core.KeyboardDecimal
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			rng := r.channelRange(ch, ci.Step)
			lo, hi := rng.Bounds()
			cur := r.channelValue(r.value(), ch)
			return core.AccessibilityValue{
				Min:  float32(lo),
				Max:  float32(hi),
				Now:  float32(cur),
				Text: formatChannelValue(ch, cur, r.space()),
			}
		}
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{
			{Name: core.ActionIncrement},
			{Name: core.ActionDecrement},
		}
	}
	v.OnAccessibilityAction = primitive.Chain(func(name string) {
		agent.WithSource(cx, agent.SourceVirtual, func() {
			if !r.editable() {
				return
			}
			rng := core.Untracked(cx, func() number.Range { return r.channelRange(ch, ci.Step) })
			cur := r.channelValue(r.peek(), ch)
			switch name {
			case core.ActionIncrement:
				r.setChannel(ch, roundPrecision(number.StepValue(cur, 1, rng), rng.Step), behavior.ReasonIncrementPress)
			case core.ActionDecrement:
				r.setChannel(ch, roundPrecision(number.StepValue(cur, -1, rng), rng.Step), behavior.ReasonDecrementPress)
			}
		})
	}, v.OnAccessibilityAction)
	v.OnChange = primitive.Chain(func(s string) {
		draft.Set(s)
	}, v.OnChange)
	v.OnCompositionChange = primitive.Chain(func(c core.Composition) {
		composing = c.Composing
	}, v.OnCompositionChange)
	v, enter := primitive.BindEnterSubmit(cx, v)
	v.OnSubmit = primitive.Chain(func(s string) {
		draft.Set(s)
		agent.WithSource(cx, agent.SourceKeyboard, func() {
			commitText(behavior.ReasonKeyboard)
		})
		enter.Submit()
	}, v.OnSubmit)

	keys := core.Show{
		When: func() bool { return focused.Get() && !r.comp.Disabled() },
		Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
				if composing {
					return
				}
				draft.Set(textUntracked())
			}))
			bindStep := func(key string, ev core.KeyEvent) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways, Repeat: true}, primitive.KeyHandler(cx, func() {
					if composing || !r.editable() {
						return
					}
					rng := core.Untracked(cx, func() number.Range { return r.channelRange(ch, ci.Step) })
					cur := r.channelValue(r.peek(), ch)
					if next, ok := stepChannel(cur, ev, rng, number.KeyOptions{
						Arrows:    number.ArrowsVertical,
						Composing: composing,
					}); ok {
						r.setChannel(ch, next, behavior.ReasonStepKey)
					}
				}))
			}
			bindStep("up", core.KeyEvent{Key: "up"})
			bindStep("down", core.KeyEvent{Key: "down"})
			bindStep("shift+up", core.KeyEvent{Key: "up", Modifiers: core.Modifiers{Shift: true}})
			bindStep("shift+down", core.KeyEvent{Key: "down", Modifiers: core.Modifiers{Shift: true}})
			bindStep("alt+up", core.KeyEvent{Key: "up", Modifiers: core.Modifiers{Alt: true}})
			bindStep("alt+down", core.KeyEvent{Key: "down", Modifiers: core.Modifiers{Alt: true}})
			bindStep("pageup", core.KeyEvent{Key: "pageup"})
			bindStep("pagedown", core.KeyEvent{Key: "pagedown"})
			bindStep("home", core.KeyEvent{Key: "home"})
			bindStep("end", core.KeyEvent{Key: "end"})
			return nil
		},
	}
	return core.Group{v, keys}
}

func parseChannelInput(ch Channel, raw string) (float64, bool) {
	if raw == "" {
		return 0, false
	}
	s := strings.TrimSpace(raw)
	isPercent := strings.HasSuffix(s, "%")
	s = strings.TrimSuffix(s, "%")
	s = strings.TrimSuffix(s, "°")
	s = strings.TrimSpace(s)
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	if ch == ChannelAlpha && isPercent {
		v /= 100
	}
	return v, true
}
