package combobox

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// SelectAll is an option of a multiple combobox that selects every enabled
// option shown, or those of Group, and clears them once they all are
// selected, for ReasonSelectAll. It is Selected while they all are and
// Indeterminate while some are; the keys reach it as an option, ahead of
// the options it selects (render a group's in the List's Heading). It
// stops adding at MaxSelected. It renders nothing in a single combobox.
type SelectAll struct {
	View  core.View
	Group string
}

// Render implements core.Node.
func (a SelectAll) Render(cx *core.Scope) core.Node {
	b := use(cx, "SelectAll")
	if !b.multiple {
		return nil
	}
	group := a.Group
	count := func(d int) {
		m := b.selectAllAt.GetUntracked()
		m[group] += d
		b.selectAllAt.Set(m)
	}
	cx.Untrack(func() { count(1) })
	cx.Cleanup(func() {
		if !b.cx.Disposed() {
			count(-1)
		}
	})
	label := "Select all"
	if group != "" {
		label += " " + group
	}
	all := func() bool { x, _ := b.allSelected(group); return x }
	v := b.bindRow(cx, a.View, rowSelectAll, group)
	v.Indeterminate = func() bool { x, some := b.allSelected(group); return some && !x }
	return primitive.Part{
		Scope:         cx,
		Role:          core.RoleOption,
		Label:         label,
		Disabled:      primitive.Any(b.disabled, b.comp.ReadOnly),
		Selected:      all,
		SelectionItem: func() bool { return true },
	}.Bind(v)
}

// Create is an option that makes an item of the input's text through the
// Root's OnCreate, for ReasonCreate, and selects it. It renders while the
// trimmed text has MinLength characters or more (1 when 0) and names no
// item; the keys reach it after the options, and Enter creates while no
// option is highlighted. It is pending (Busy, "pending") while OnCreate
// runs and shows the "error" data state after it fails. Without children
// it reads Create "text".
type Create struct {
	View      core.View
	MinLength int
}

// Render implements core.Node.
func (c Create) Render(cx *core.Scope) core.Node {
	b := use(cx, "Create")
	if b.createAction == nil {
		return nil
	}
	if c.MinLength > 0 {
		b.createMin = c.MinLength
	}
	return core.Show{
		When: b.canCreate,
		Then: func(cx *core.Scope) core.Node {
			cx.Untrack(func() { b.creates.Update(func(n int) int { return n + 1 }) })
			cx.Cleanup(func() {
				if !b.cx.Disposed() {
					b.creates.Update(func(n int) int { return n - 1 })
				}
			})
			label := func() string { return fmt.Sprintf("Create %q", strings.TrimSpace(b.input.Get())) }
			v := c.View
			if len(v.Children) == 0 {
				v.Children = []core.Node{core.Text{ContentFunc: label}}
			}
			v = b.createAction.Bind(b.bindRow(cx, v, rowCreate, ""))
			return primitive.Part{Scope: cx, Role: core.RoleOption, LabelFunc: label}.Bind(v)
		},
	}
}

var chipKey = core.NewKey[*chipCtx]("nsgo-ui/combobox.chip", nil)

// chipCtx is what a ChipRemove reads of its Chip.
type chipCtx struct {
	label  func() string
	remove func()
}

// Chips shows the selected options of a multiple combobox, a Chip per key
// from Chip, in the order they were selected. With Limit, only the first
// Limit show while the focus is outside the combobox, and a ChipsOverflow
// counts the rest. It is a RoleGroup named "Selected" unless View says
// otherwise.
type Chips[K comparable] struct {
	View  core.View
	Chip  func(cx *core.Scope, item func() Item[K]) core.Node
	Limit int
}

// Render implements core.Node.
func (c Chips[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "Chips")
	s.chipLimit.Set(c.Limit)
	v := primitive.Part{Role: core.RoleGroup, Label: "Selected"}.Bind(c.View)
	if c.Chip == nil {
		return v
	}
	v.Children = append(slices.Clip(v.Children), core.Each(s.shownChips, func(k K) K { return k },
		func(cx *core.Scope, key func() K, _ func() int) core.Node {
			k := core.Untracked(cx, key)
			return c.Chip(cx, func() Item[K] { return s.itemOf(k) })
		}))
	return v
}

// collapsed reports a Limit hiding chips: the focus is outside the
// combobox. Tracked.
func (s *state[K]) collapsed() bool {
	return s.chipLimit.Get() > 0 && !s.focused.Get() && !s.chip.Get().ok
}

// shownChips returns the selected keys the Chips show. Tracked.
func (s *state[K]) shownChips() []K {
	sel := s.set.State.Get()
	if n := s.chipLimit.Get(); s.collapsed() && len(sel) > n {
		return sel[:n]
	}
	return sel
}

// hiddenChips returns the number of selected keys the Chips' Limit hides.
// Tracked.
func (s *state[K]) hiddenChips() int {
	return len(s.set.State.Get()) - len(s.shownChips())
}

// ChipsOverflow shows how many chips the Chips' Limit hides, "+N" unless
// Format writes it, and renders only while it hides any. Its label is "N
// more".
type ChipsOverflow struct {
	View   core.View
	Format func(hidden int) string
}

// Render implements core.Node.
func (o ChipsOverflow) Render(cx *core.Scope) core.Node {
	b := use(cx, "ChipsOverflow")
	return core.Show{
		When: func() bool { return b.hidden() > 0 },
		Then: func(cx *core.Scope) core.Node {
			v := primitive.Part{LabelFunc: func() string { return fmt.Sprintf("%d more", b.hidden()) }}.Bind(o.View)
			v.Children = append(slices.Clip(v.Children), core.Text{ContentFunc: func() string {
				if o.Format != nil {
					return o.Format(b.hidden())
				}
				return fmt.Sprintf("+%d", b.hidden())
			}})
			return v
		},
	}
}

// Chip is one selected option inside Chips. It takes the keyboard focus
// from the input with Left (Right in RTL) while the input is empty: Left
// and Right move between chips, past the last back to the input,
// Backspace and Delete remove the chip for ReasonChipRemove, moving the
// focus to the chip before or after it, and Escape returns to the input.
// It is named by its item's label.
type Chip[K comparable] struct {
	View  core.View
	Value K
}

// Render implements core.Node.
func (c Chip[K]) Render(cx *core.Scope) core.Node {
	s := useKeyed[K](cx, "Chip")
	k := c.Value
	ref := primitive.RefOr(c.View.Ref)
	s.chipRefs[k] = ref
	cx.Cleanup(func() {
		if s.chipRefs[k] == ref {
			delete(s.chipRefs, k)
		}
	})
	label := func() string { return s.label(s.itemOf(k)) }
	chipKey.Provide(cx, &chipCtx{label: label, remove: func() { s.removeChip(k, 0) }})
	b := s.base
	v := c.View
	v.Focusable = func() bool {
		f := s.chip.Get()
		return f.ok && f.key == k
	}
	return primitive.Part{
		Scope:     cx,
		Ref:       ref,
		LabelFunc: label,
		Disabled:  b.disabled,
		ReadOnly:  b.comp.ReadOnly,
		OnFocus:   func() { s.chip.Set(chipFocus[K]{key: k, ok: true}) },
		OnBlur: func() {
			b.cx.Post(func() {
				if f := s.chip.GetUntracked(); f.ok && f.key == k && !ref.HoldsFocus() {
					s.chip.Set(chipFocus[K]{})
				}
				b.closeOnFocusOut()
			})
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			rtl := core.Untracked(cx, cx.Env().RTL)
			switch ev.Key {
			case "left", "right":
				back := ev.Key == "left"
				if rtl {
					back = !back
				}
				d := 1
				if back {
					d = -1
				}
				s.moveChip(k, d)
			case "backspace":
				s.removeChip(k, -1)
			case "delete":
				s.removeChip(k, 1)
			case "escape":
				s.chip.Set(chipFocus[K]{})
				b.inputRef.Focus()
			default:
				return false
			}
			return true
		},
	}.Bind(v)
}

// focusChip moves the keyboard focus to the chip of k.
func (s *state[K]) focusChip(k K) {
	ref := s.chipRefs[k]
	if ref == nil {
		return
	}
	s.chip.Set(chipFocus[K]{key: k, ok: true})
	ref.Focus()
}

// focusLastChip moves the focus from the empty input to the last chip,
// reporting whether there was one.
func (s *state[K]) focusLastChip() bool {
	keys := core.Untracked(s.cx, s.shownChips)
	if len(keys) == 0 || s.chipRefs[keys[len(keys)-1]] == nil {
		return false
	}
	s.focusChip(keys[len(keys)-1])
	return true
}

// moveChip moves the focus d chips from k, past the last to the input.
func (s *state[K]) moveChip(k K, d int) {
	keys := core.Untracked(s.cx, s.shownChips)
	i := slices.Index(keys, k) + d
	switch {
	case i < 0:
	case i >= len(keys):
		s.chip.Set(chipFocus[K]{})
		s.inputRef.Focus()
	default:
		s.focusChip(keys[i])
	}
}

// removeChip deselects k and moves the focus to the chip d away from it
// (-1 before, 1 after), or the input; d 0 focuses the input.
func (s *state[K]) removeChip(k K, d int) {
	keys := core.Untracked(s.cx, s.shownChips)
	i := slices.Index(keys, k)
	sel := s.set.State.Peek()
	if err := s.set.Commit(slices.DeleteFunc(slices.Clone(sel), func(x K) bool { return x == k }), ReasonChipRemove); err != nil {
		return
	}
	next := -1
	switch {
	case d < 0 && i > 0:
		next = i - 1
	case d != 0 && i+1 < len(keys):
		next = i + 1
	}
	if next >= 0 {
		s.focusChip(keys[next])
		return
	}
	s.chip.Set(chipFocus[K]{})
	s.inputRef.Focus()
}

// ChipRemove is a button inside a Chip that removes it for
// ReasonChipRemove, keeping the focus in the input. It takes no keyboard
// focus (Backspace on the chip does the same) and is named "Remove" and
// the chip's label.
type ChipRemove struct {
	View core.View
}

// Render implements core.Node.
func (r ChipRemove) Render(cx *core.Scope) core.Node {
	b := use(cx, "ChipRemove")
	c := chipKey.Use(cx)
	if c == nil {
		panic("combobox: ChipRemove must be inside a Chip")
	}
	ref := primitive.RefOr(r.View.Ref)
	b.dismiss.Layer().AddRef(ref)
	return primitive.Part{
		Scope:     cx,
		Ref:       ref,
		Role:      core.RoleButton,
		LabelFunc: func() string { return "Remove " + c.label() },
		Disabled:  primitive.Any(b.disabled, b.comp.ReadOnly),
		NoFocus:   true,
		OnPress:   func(core.PressEvent) { c.remove() },
	}.Bind(r.View)
}

// chipKeys binds Left (Right in RTL) in the empty input of a multiple
// combobox to move the focus to the last chip.
func (s *state[K]) chipKeys(cx *core.Scope) core.Node {
	if !s.set.Multiple() {
		return nil
	}
	return core.Show{
		When: func() bool { return s.input.Get() == "" && len(s.set.State.Get()) > 0 },
		Then: func(cx *core.Scope) core.Node {
			rtl := cx.Env().RTL
			for _, key := range []string{"left", "right"} {
				back := key == "left"
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyAlways}, func() {
					if back != core.Untracked(cx, rtl) {
						s.focusLastChip()
					}
				})
			}
			return nil
		},
	}
}
