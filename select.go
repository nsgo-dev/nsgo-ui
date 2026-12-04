package nsgoui

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
	"github.com/oneo-me/nsgo-ui/primitive"
	selectctl "github.com/oneo-me/nsgo-ui/select"
)

// Select wraps ui.Select[T] and registers a semantic "select" entry: a
// select.Root (selectctl) rendered as the ui.Select.
type Select[T comparable] ui.Select[T]

// Render implements core.Node.
func (s Select[T]) Render(cx *core.Scope) core.Node {
	us := ui.Select[T](s)
	field := primitive.FieldOf(cx)
	options := func() []ui.Option[T] {
		if us.OptionsFunc != nil {
			return us.OptionsFunc()
		}
		return us.Options
	}
	items := func() []selectctl.Option[T] {
		opts := options()
		out := make([]selectctl.Option[T], len(opts))
		for i, o := range opts {
			out[i] = selectctl.Option[T]{Value: o.Value, Label: optionLabel(o), Disabled: is(o.Disabled), Group: o.Group}
		}
		return out
	}
	view := core.View{Disabled: us.Disabled, LabelFunc: func() string {
		for _, l := range []string{call(us.LabelFunc), us.Label, field.LabelText()} {
			if l != "" {
				return l
			}
		}
		return us.Placeholder
	}}
	return selectctl.Root[T]{
		View:       view,
		ItemsFunc:  items,
		TriggerRef: us.Ref,
		Value: func() []T {
			if us.Value == nil {
				return nil
			}
			v := us.Value()
			for _, o := range options() {
				if o.Value == v {
					return []T{v}
				}
			}
			return nil
		},
		OnValueChange: func(next []T, d *primitive.Details) {
			switch {
			case len(next) > 0 && us.OnChange != nil:
				us.OnChange(next[0])
			case len(next) == 0 && us.OnClear != nil:
				us.OnClear()
			default:
				d.Cancel()
			}
		},
		As: func(bs base.Select) core.Node {
			return uiSelect[T]{ui: us, state: bs, labelled: field.LabelledBy(us.LabelledBy, us.Label != "" || us.LabelFunc != nil)}
		},
	}
}

// optionLabel is what an option of a ui.Select shows.
func optionLabel[T comparable](o ui.Option[T]) string {
	if l := call(o.LabelFunc); l != "" {
		return l
	}
	if o.Label != "" {
		return o.Label
	}
	return fmt.Sprint(o.Value)
}

// uiSelect renders the base.Select a ui.Select makes with the value,
// items, open state and hooks of a select.Root's base.Select.
type uiSelect[T comparable] struct {
	ui       ui.Select[T]
	state    base.Select
	labelled []*core.Ref
}

// Render implements core.Node.
func (u uiSelect[T]) Render(cx *core.Scope) core.Node {
	us := u.ui
	invalid := us.Invalid
	us.OnChange, us.OnClear = nil, nil
	if u.ui.OnClear != nil {
		us.OnClear = func() {}
	}
	b, ok := us.Render(cx).(base.Select)
	if !ok {
		panic("nsgoui.Select: ui.Select did not render a base.Select")
	}
	st := u.state
	b.Ref, b.Hooks, b.LabelledBy = st.Ref, st.Hooks, u.labelled
	b.Items, b.Value, b.ValueTitle = st.Items, st.Value, st.ValueTitle
	// ui's chevron follows its own open state, kept in step.
	turned := b.OnOpenChange
	b.Open, b.OnChange = st.Open, st.OnChange
	b.OnOpenChange = func(open bool, r base.Reason) {
		st.OnOpenChange(open, r)
		if turned != nil && core.Untracked(cx, st.Open) == open {
			turned(open, r)
		}
	}
	b.Disabled, b.Invalid = st.Disabled, primitive.Any(invalid, st.Invalid)
	b.Label, b.LabelFunc = "", st.LabelFunc
	b.OnPosition = st.OnPosition
	return b
}
