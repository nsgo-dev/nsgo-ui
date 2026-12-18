package skilldocs

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Rating scores from 1 to Max stars: a closed Choice behind one Tab stop.
type Rating struct {
	// View is the root element; View.Label names the control.
	View core.View
	// Max is the number of stars; 5 when 0.
	Max int
	// Value makes the control controlled; OnValueChange must store it. The
	// score is the number of stars as text.
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
	// OnValueCommit reports each applied score; it cannot cancel it.
	OnValueCommit func(value string, details *primitive.Details)
	// Controller, when set, reads and sets the score from outside.
	Controller *primitive.StateController[string]
	// ReadOnly shows the score without letting it change.
	ReadOnly func() bool
}

// Render implements core.Node.
func (r Rating) Render(cx *core.Scope) core.Node {
	n := cmp.Or(r.Max, 5)
	var stars []agent.Item
	for i := 1; i <= n; i++ {
		stars = append(stars, agent.Item{Value: strconv.Itoa(i), Label: fmt.Sprintf("%d of %d stars", i, n)})
	}
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "rating",
		Label:     r.View.Label,
		LabelFunc: r.View.LabelFunc,
		Ref:       r.View.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  r.View.Disabled,
		ReadOnly:  r.ReadOnly,
		Closed:    true,
	})
	state := primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    r.Value,
		Default:  r.DefaultValue,
		Disabled: comp.Disabled,
		ReadOnly: comp.ReadOnly,
		OnChange: r.OnValueChange,
		OnCommit: r.OnValueCommit,
	})
	r.Controller.Attach(cx, state)
	choice := primitive.NewChoice(comp, state, func() []agent.Item { return stars })
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})
	score := func() int { s, _ := strconv.Atoi(state.Get()); return s }

	v := r.View
	v.Style = core.Style{Direction: core.Row, Gap: 4}.Merge(v.Style)
	v.Children = slices.Clone(v.Children)
	for i, star := range stars {
		selected := func() bool { return choice.Is(star.Value) }
		pick := func(reason behavior.Reason) { choice.Select(star.Value, reason) }
		v.Children = append(v.Children, rf.Bind(cx, primitive.Part{
			Scope:    cx, // presses and keys report their device in Details.Source
			Role:     core.RoleRadio,
			Label:    star.Label,
			Disabled: comp.Disabled,
			Selected: selected,
			Checked:  selected,
			OnPress:  func(core.PressEvent) { pick(behavior.ReasonItemPress) },
		}.Bind(core.View{
			TestID: "star-" + star.Value,
			Children: []core.Node{core.Text{ContentFunc: func() string {
				if i < score() {
					return "★"
				}
				return "☆"
			}}},
		}), behavior.RovingItem{Current: selected, Activate: func() { pick(behavior.ReasonListNavigation) }}))
	}
	v.Children = append(v.Children, rf.Keys())
	return comp.Root(v)
}

// Expander is a container whose Body shows while it is open. Agents see an
// "expander" with "open", "setOpen" and "toggle", and acting on a control in
// the closed Body opens it first.
type Expander struct {
	// View is the root element; View.Label names the expander.
	View core.View
	// Trigger is the button toggling Body; Body stays mounted, hidden, while
	// closed.
	Trigger, Body core.View
	// Open makes the state controlled; OnOpenChange must store it.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
}

// Render implements core.Node.
func (e Expander) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:     "expander",
		Label:    e.View.Label,
		Ref:      e.View.Ref,
		Disabled: e.View.Disabled,
	})
	open := primitive.NewState(cx, primitive.StateOptions[bool]{
		Value:    e.Open,
		Default:  e.DefaultOpen,
		Disabled: comp.Disabled,
		OnChange: e.OnOpenChange,
	})
	d := behavior.NewDisclosure(cx, behavior.DisclosureOptions{
		Open:         open.Get,
		Disabled:     comp.Disabled,
		OnOpenChange: func(v bool, reason behavior.Reason) { open.Set(v, reason) },
	})
	primitive.Expose(comp, "open", open)
	set := func(v bool, reason behavior.Reason) (any, error) {
		if d.Set(v, reason); open.Peek() != v {
			return nil, primitive.ErrCanceled
		}
		return v, nil
	}
	comp.Action("setOpen", func(args []any) (any, error) {
		v, err := primitive.ArgBool(args, "setOpen")
		if err != nil {
			return nil, err
		}
		return set(v, behavior.ReasonImperative)
	})
	comp.Action("toggle", func([]any) (any, error) { return set(!open.Peek(), behavior.ReasonImperative) })
	comp.OnReveal(func(target string) bool {
		if !comp.Contains("body", target) {
			return false
		}
		_, err := set(true, behavior.ReasonImperative)
		return err == nil
	})

	v := e.View
	v.Children = []core.Node{
		primitive.TrackInput(cx, d.BindTrigger(e.Trigger)),
		core.Func(func(cx *core.Scope) core.Node {
			comp.Region(cx, "body", d.Open)
			return d.BindPanel(e.Body)
		}),
	}
	return comp.Root(v)
}

// Custom lays out both custom components.
func Custom(cx *core.Scope) core.Node {
	proxy := core.NewSignal(cx, "")
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		Rating{View: core.View{Label: "Rating"}, DefaultValue: "3"},
		Expander{
			View:    core.View{Label: "Network"},
			Trigger: core.View{TestID: "network", Children: text("Network")},
			Body: core.View{TestID: "network-body", Children: []core.Node{
				nsgoui.Input{Label: "Proxy", Value: proxy.Get, OnChange: proxy.Set},
			}},
		},
	}}
}

func TestCustomComponents(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Custom(cx)
	}, contract.Desktop)

	stars := contract.PatternOptions{Items: []string{"id:star-1", "id:star-2", "id:star-3", "id:star-4", "id:star-5"}}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, stars)
	contract.CheckRTL(t, app, stars)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:network", Content: "id:network-body"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Rating", "Network"},
		HiddenLabels:   []string{"Proxy"},
		Components: []contract.ComponentCheck{
			{Ref: "Rating", Kind: "rating", Actions: []string{"setValue"}, Items: []string{"1", "2", "3", "4", "5"}},
			{Ref: "Network", Kind: "expander", State: map[string]any{"open": false}, Actions: []string{"setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"10.0.0.1"}},
			Shown: []string{"id:network-body"},
		}},
	})
}
