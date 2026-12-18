package checkbox

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type groupCtx struct {
	cx        *core.Scope
	comp      *primitive.Component
	state     *primitive.State[[]string]
	items     *primitive.ItemSet
	allValues []string
	// version changes as checkboxes mount and unmount.
	version *core.Signal[int]
}

var groupKey = core.NewKey[*groupCtx]("nsgo-ui/checkbox.Group", nil)

// Group owns the checked values of the checkboxes inside it. Its View
// defaults to RoleGroup; View.Label names the group for agents and
// View.Disabled disables every checkbox.
type Group struct {
	View core.View
	// Value makes the checked values controlled; OnValueChange must store
	// them.
	Value func() []string
	// DefaultValue is the initially checked values when Value is nil.
	DefaultValue []string
	// OnValueChange runs before each change with the checked values in
	// checkbox order, after the checkbox's own OnCheckedChange;
	// Details.Cancel keeps the current ones.
	OnValueChange func(value []string, details *primitive.Details)
	// OnValueCommit reports each change once it is applied; it cannot
	// cancel it.
	OnValueCommit func(value []string, details *primitive.Details)
	// Controller, when set, reads and sets the value from outside.
	Controller *primitive.StateController[[]string]
	// AllValues are the values the parent checkbox checks; the values of
	// the checkboxes rendered in the group when nil.
	AllValues []string
	// ReadOnly keeps the checkboxes focusable but stops a person or an
	// agent from changing them.
	ReadOnly func() bool
	// Name is what an enclosing form.Root submits the checked values under,
	// one entry each; empty takes the enclosing field.Root's Name.
	Name string
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	v := g.View
	r := &groupCtx{cx: cx, items: primitive.NewItemSet(cx), allValues: g.AllValues, version: core.NewSignal(cx, 0)}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "checkboxgroup",
		Slot:      primitive.Slot("checkbox", "group"),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
		ReadOnly:  g.ReadOnly,
		Closed:    true,
	})
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]string]{
		Value:    g.Value,
		Default:  slices.Clone(g.DefaultValue),
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnChange: g.OnValueChange,
		OnCommit: g.OnValueCommit,
	}, slices.Equal[[]string])
	g.Controller.Attach(cx, r.state)
	primitive.Expose(r.comp, "value", r.state)
	r.comp.SetItems(r.items.Items)
	r.comp.Action("setValue", r.setValue)
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name: g.Name,
		Entries: func() []any {
			var out []any
			for _, v := range r.state.Get() {
				out = append(out, v)
			}
			return out
		},
	})
	groupKey.Provide(cx, r)
	return r.comp.Root(primitive.Part{
		PartStates: func() core.PartStates {
			var s core.PartStates
			if r.comp.Disabled() {
				s.Data = append(s.Data, primitive.DataDisabled)
			}
			if r.comp.ReadOnly() {
				s.Data = append(s.Data, primitive.DataReadOnly)
			}
			return s
		},
	}.Bind(v))
}

// groupDisabled is a checkbox's own Disabled, or its group's.
func groupDisabled(g *groupCtx, own func() bool) func() bool {
	if g == nil {
		return own
	}
	return primitive.Any(g.comp.Disabled, own)
}

// groupReadOnly is a checkbox's own ReadOnly, or its group's.
func groupReadOnly(g *groupCtx, own func() bool) func() bool {
	if g == nil {
		return own
	}
	return primitive.Any(g.comp.ReadOnly, own)
}

// all returns the values the parent checkbox stands for, and whether each
// is disabled.
func (r *groupCtx) all() ([]string, map[string]bool) {
	disabled := map[string]bool{}
	var values []string
	for _, it := range r.items.Items() {
		values = append(values, it.Value)
		disabled[it.Value] = it.Disabled
	}
	if r.allValues != nil {
		values = r.allValues
	}
	return values, disabled
}

// add registers value's checkbox.
func (r *groupCtx) add(cx *core.Scope, ref *core.Ref, value string, label func() string, disabled func() bool) {
	r.items.Add(cx, ref, value, label, disabled)
	r.version.Update(func(n int) int { return n + 1 })
	cx.Cleanup(func() { r.version.Update(func(n int) int { return n + 1 }) })
}

// values returns the enabled values the parent checkbox stands for,
// following the checkboxes as they mount.
func (r *groupCtx) values() []string {
	r.version.Get()
	return core.Untracked(r.cx, func() []string {
		values, disabled := r.all()
		return slices.DeleteFunc(slices.Clone(values), func(v string) bool { return disabled[v] })
	})
}

func (r *groupCtx) allChecked() bool {
	values := r.values()
	cur := r.state.Get()
	if len(values) == 0 {
		return false
	}
	for _, v := range values {
		if !slices.Contains(cur, v) {
			return false
		}
	}
	return true
}

func (r *groupCtx) someChecked() bool {
	values := r.values()
	cur := r.state.Get()
	for _, v := range values {
		if slices.Contains(cur, v) {
			return true
		}
	}
	return false
}

// ordered returns values without duplicates in checkbox order, those of no
// checkbox last.
func (r *groupCtx) ordered(values []string) []string {
	all, _ := r.all()
	out := []string{}
	for _, v := range all {
		if slices.Contains(values, v) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, v := range values {
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// apply sets the group's value to next for d, under d's source, and
// cancels d when the group keeps its value.
func (r *groupCtx) apply(next []string, d *primitive.Details) {
	ok := false
	agent.WithSource(r.cx, d.Source, func() { ok = r.state.Set(next, d.Reason) })
	if !ok && !slices.Equal(r.state.Peek(), next) {
		d.Cancel()
	}
}

// itemChange is the OnChange of value's checkbox: its own, then the
// group's.
func (r *groupCtx) itemChange(value string, own func(bool, *primitive.Details)) func(bool, *primitive.Details) {
	return func(checked bool, d *primitive.Details) {
		if own != nil {
			if own(checked, d); d.Canceled() {
				return
			}
		}
		cur := slices.Clone(r.state.Peek())
		if checked {
			cur = r.ordered(append(cur, value))
		} else {
			cur = slices.DeleteFunc(cur, func(v string) bool { return v == value })
		}
		r.apply(cur, d)
	}
}

// parentChange is the OnChange of the parent checkbox: its own, then
// checking or unchecking every enabled checkbox.
func (r *groupCtx) parentChange(own func(bool, *primitive.Details)) func(bool, *primitive.Details) {
	return func(checked bool, d *primitive.Details) {
		if own != nil {
			if own(checked, d); d.Canceled() {
				return
			}
		}
		values, disabled := r.all()
		cur := slices.Clone(r.state.Peek())
		for _, v := range values {
			if disabled[v] {
				continue
			}
			if has := slices.Contains(cur, v); checked && !has {
				cur = append(cur, v)
			} else if !checked && has {
				cur = slices.DeleteFunc(cur, func(x string) bool { return x == v })
			}
		}
		r.apply(r.ordered(cur), d)
	}
}

// setValue is the agent action checking exactly the checkboxes its
// arguments name by value or label.
func (r *groupCtx) setValue(args []any) (any, error) {
	wants, err := primitive.ArgStrings(args, "setValue")
	if err != nil {
		return nil, err
	}
	items := r.items.Items()
	var picked []string
	for _, want := range wants {
		i := primitive.FindItem(items, want)
		switch {
		case i < 0:
			return nil, fmt.Errorf("unknown checkbox %q", want)
		case items[i].Disabled:
			return nil, fmt.Errorf("checkbox %q is disabled", items[i].Label)
		}
		picked = append(picked, items[i].Value)
	}
	next := r.ordered(picked)
	if !r.state.Set(next, behavior.ReasonImperative) && !slices.Equal(r.state.Peek(), next) {
		if err := primitive.Blocked(r.comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return nil, primitive.ErrCanceled
	}
	return next, nil
}
