// Package menubar is a headless application menu bar: a Root containing
// menu.Root components behind a single Tab stop that remembers the last
// focused trigger.
//
//	menubar.Root{View: core.View{Label: "Application", Children: []core.Node{
//		menu.Root{Label: "File", Children: []core.Node{
//			menu.Trigger{View: core.View{Label: "File", Children: ...}},
//			menu.Content{View: core.View{Children: ...}},
//		}},
//		menu.Root{Label: "Edit", Children: []core.Node{
//			menu.Trigger{View: core.View{Label: "Edit", Children: ...}},
//			menu.Content{View: core.View{Children: ...}},
//		}},
//	}}}
//
// In a horizontal menubar (the default), Left and Right (mirrored in RTL),
// Home and End move focus between enabled triggers, Down opens the focused
// menu at its first item and Up at its last. While a menu is open, Left and
// Right switch to the adjacent menu (after closing any open submenu or
// opening a SubTrigger), and resting the pointer on another trigger switches
// to that menu at once. In a vertical menubar, Up and Down move between
// triggers, Right (Left in RTL) opens a menu and Left (Right in RTL) closes
// it.
//
// Root registers a "menubar" component with the active agent.Bridge exposing
// its menus as Items, its "orientation" and "open" state, and the "open" and
// "close" actions, and pushes its label onto the agent section path so child
// menus and items inside them can be reached through Reveals.
package menubar

import (
	"fmt"
	"slices"
	"strings"

	imenubar "github.com/nsgo-dev/nsgo-ui/internal/menubar"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root groups menu.Root components into a menubar. Its View defaults to
// RoleMenu; View.Label names the menubar and its agent section, and
// View.Disabled disables every menu trigger inside it.
type Root struct {
	View core.View
	// Orientation picks the arrow keys that move between menu triggers:
	// Horizontal (default) uses Left/Right, Vertical uses Up/Down.
	Orientation primitive.Orientation
	// NoLoop stops arrow navigation at the first and last triggers instead
	// of wrapping around.
	NoLoop bool
	// FocusableWhenDisabled keeps disabled menu triggers reachable with
	// arrow keys; pressing them still does nothing.
	FocusableWhenDisabled bool
}

type state struct {
	cx          *core.Scope
	roving      *behavior.RovingFocus
	orientation primitive.Orientation
	noLoop      bool
	menus       []*imenubar.Menu
	switching   bool
}

func (s *state) sorted() []*imenubar.Menu {
	out := slices.Clone(s.menus)
	slices.SortStableFunc(out, func(a, b *imenubar.Menu) int {
		at, bt := a.Trigger(), b.Trigger()
		switch {
		case at != nil && bt != nil && at.Before(bt):
			return -1
		case at != nil && bt != nil && bt.Before(at):
			return 1
		}
		return 0
	})
	return out
}

func (s *state) openMenu() *imenubar.Menu {
	for _, m := range s.menus {
		if m.Peek() {
			return m
		}
	}
	return nil
}

func (s *state) anyOpen() bool { return s.openMenu() != nil }

func (s *state) closeOthers(keep *imenubar.Menu, reason behavior.Reason) {
	for _, m := range s.menus {
		if m != keep && m.Peek() {
			_ = m.CloseMenu(false, reason)
		}
	}
}

func (s *state) switchTo(target *imenubar.Menu, hover bool, reason behavior.Reason) bool {
	if target == nil || target.Disabled() {
		return false
	}
	s.switching = true
	defer func() { s.switching = false }()
	s.closeOthers(target, reason)
	if ref := target.Trigger(); ref != nil {
		s.roving.Focus(ref)
	}
	return target.OpenMenu(false, hover, reason) == nil
}

func (s *state) move(from *imenubar.Menu, delta int, reason behavior.Reason) bool {
	var enabled []*imenubar.Menu
	for _, m := range s.sorted() {
		if !m.Disabled() {
			enabled = append(enabled, m)
		}
	}
	if len(enabled) < 2 {
		return false
	}
	idx := slices.Index(enabled, from)
	if idx < 0 {
		return false
	}
	next := idx + delta
	if next < 0 || next >= len(enabled) {
		if s.noLoop {
			return false
		}
		next = (next%len(enabled) + len(enabled)) % len(enabled)
	}
	if next == idx {
		return false
	}
	return s.switchTo(enabled[next], false, reason)
}

func (s *state) find(want string) (*imenubar.Menu, error) {
	menus := s.sorted()
	for _, exact := range []bool{true, false} {
		for _, m := range menus {
			label := core.Untracked(s.cx, m.Label)
			match := label == want
			if !exact {
				match = strings.EqualFold(strings.TrimSpace(label), strings.TrimSpace(want))
			}
			if !match {
				continue
			}
			if m.Disabled() {
				return nil, fmt.Errorf("menu %q is disabled", label)
			}
			return m, nil
		}
	}
	return nil, fmt.Errorf("unknown menu %q", want)
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "menubar",
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleMenu,
		Disabled:  v.Disabled,

		FocusableWhenDisabled: r.FocusableWhenDisabled,
	})
	st := &state{
		cx:          cx,
		orientation: r.Orientation,
		noLoop:      r.NoLoop,
		roving: behavior.NewRovingFocus(cx, behavior.RovingOptions{
			Axis:                  r.Orientation.Axis(),
			HomeKeys:              true,
			NoWrap:                r.NoLoop,
			Remember:              true,
			FocusableWhenDisabled: r.FocusableWhenDisabled,
		}),
	}
	comp.SetState(func() map[string]any {
		active := ""
		for _, m := range st.sorted() {
			if m.Open() {
				active = m.Label()
				break
			}
		}
		return map[string]any{
			"orientation": r.Orientation.String(),
			"open":        active != "",
			"active":      active,
		}
	})
	comp.SetItems(func() []agent.Item {
		menus := st.sorted()
		out := make([]agent.Item, 0, len(menus))
		for _, m := range menus {
			label := core.Untracked(cx, m.Label)
			out = append(out, agent.Item{
				Value:    label,
				Label:    label,
				Disabled: m.Disabled(),
			})
		}
		return out
	})
	comp.Action("open", func(args []any) (any, error) {
		want, err := primitive.ArgString(args, "open")
		if err != nil {
			return nil, err
		}
		m, err := st.find(want)
		if err != nil {
			return nil, err
		}
		st.closeOthers(m, behavior.ReasonImperative)
		if err := m.OpenMenu(false, false, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return core.Untracked(cx, m.Label), nil
	})
	comp.Action("close", func([]any) (any, error) {
		if m := st.openMenu(); m != nil {
			return nil, m.CloseMenu(false, behavior.ReasonImperative)
		}
		return nil, nil
	})
	agent.ProvideSection(cx, core.Untracked(cx, comp.Label))

	host := &imenubar.Host{
		Vertical:              func() bool { return r.Orientation == primitive.Vertical },
		Disabled:              comp.Disabled,
		FocusableWhenDisabled: comp.FocusableWhenDisabled,
		Register: func(mcx *core.Scope, m *imenubar.Menu) {
			st.menus = append(st.menus, m)
			mcx.Cleanup(func() {
				st.menus = slices.DeleteFunc(st.menus, func(e *imenubar.Menu) bool { return e == m })
			})
		},
		BindTrigger: func(tcx *core.Scope, m *imenubar.Menu, tv core.View) core.View {
			tv.OnMouseEnter = primitive.Chain(func(core.MouseEvent) {
				if st.anyOpen() && !m.Peek() && !m.Disabled() {
					st.switchTo(m, true, behavior.ReasonHover)
				}
			}, tv.OnMouseEnter)
			return st.roving.Bind(tcx, tv, behavior.RovingItem{
				Disabled: m.Disabled,
				Activate: func() {
					if st.anyOpen() && !m.Peek() && !m.Disabled() {
						st.switchTo(m, false, behavior.ReasonKeyboard)
					}
				},
			})
		},
		Opened: func(m *imenubar.Menu, reason behavior.Reason) {
			if st.switching {
				return
			}
			st.closeOthers(m, reason)
		},
		Move:    st.move,
		AnyOpen: st.anyOpen,
	}
	imenubar.Provide(cx, host)

	v = comp.Root(v)
	v.Children = append(slices.Clone(v.Children), st.roving.Keys())
	return v
}
