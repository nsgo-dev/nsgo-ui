package skilldocs

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	nsgoui "github.com/oneo-me/nsgo-ui"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/contract"
	"github.com/oneo-me/nsgo-ui/primitive"
)

// Segmented picks one of Options: a closed Choice behind one Tab stop.
type Segmented struct {
	// View is the root element; View.Label names the control.
	View core.View
	// Options are the segments in order; a Disabled one is skipped.
	Options []agent.Item
	// Value makes the control controlled; OnValueChange must store it.
	Value         func() string
	DefaultValue  string
	OnValueChange func(value string, details *primitive.Details)
}

// Render implements core.Node.
func (s Segmented) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "segmented",
		Label:     s.View.Label,
		LabelFunc: s.View.LabelFunc,
		Ref:       s.View.Ref,
		Role:      core.RoleRadioGroup,
		Disabled:  s.View.Disabled,
		Closed:    true,
	})
	choice := primitive.NewChoice(comp, primitive.NewState(cx, primitive.StateOptions[string]{
		Value:    s.Value,
		Default:  s.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: s.OnValueChange,
	}), func() []agent.Item { return s.Options })
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})

	v := s.View
	v.Style = core.Style{Direction: core.Row, Gap: 4}.Merge(v.Style)
	v.Children = slices.Clone(v.Children)
	for _, opt := range s.Options {
		selected := func() bool { return choice.Is(opt.Value) }
		pick := func() { choice.Select(opt.Value, behavior.ReasonSelect) }
		v.Children = append(v.Children, rf.Bind(cx, primitive.Part{
			Role:     core.RoleRadio,
			Label:    opt.Label,
			Disabled: primitive.Any(comp.Disabled, func() bool { return opt.Disabled }),
			Selected: selected,
			Checked:  selected,
			OnPress:  func(core.PressEvent) { pick() },
		}.Bind(core.View{
			TestID:   "segment-" + opt.Value,
			Children: []core.Node{core.Text{Content: opt.Label}},
		}), behavior.RovingItem{Current: selected, Activate: pick}))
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
		return set(v, behavior.ReasonTriggerPress)
	})
	comp.Action("toggle", func([]any) (any, error) { return set(!open.Peek(), behavior.ReasonTriggerPress) })
	comp.OnReveal(func(target string) bool {
		if !comp.Contains("body", target) {
			return false
		}
		_, err := set(true, behavior.ReasonFocus)
		return err == nil
	})

	v := e.View
	v.Children = []core.Node{
		d.BindTrigger(e.Trigger),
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
		Segmented{
			View:         core.View{Label: "Priority"},
			DefaultValue: "medium",
			Options: []agent.Item{
				{Value: "low", Label: "Low"},
				{Value: "medium", Label: "Medium"},
				{Value: "urgent", Label: "Urgent", Disabled: true},
				{Value: "high", Label: "High"},
			},
		},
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

	segments := contract.PatternOptions{
		Items:    []string{"id:segment-low", "id:segment-medium", "id:segment-urgent", "id:segment-high"},
		Disabled: []string{"id:segment-urgent"},
	}
	contract.CheckPattern(t, app, contract.PatternRadioGroup, segments)
	contract.CheckRTL(t, app, segments)
	contract.CheckPattern(t, app, contract.PatternDisclosure, contract.PatternOptions{Trigger: "id:network", Content: "id:network-body"})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Priority", "Network"},
		HiddenLabels:   []string{"Proxy"},
		Components: []contract.ComponentCheck{
			{Ref: "Priority", Kind: "segmented", Actions: []string{"setValue"}, Items: []string{"low", "medium", "urgent", "high"}},
			{Ref: "Network", Kind: "expander", State: map[string]any{"open": false}, Actions: []string{"setOpen", "toggle"}},
		},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Proxy", Action: "setValue", Args: []any{"10.0.0.1"}},
			Shown: []string{"id:network-body"},
		}},
	})
}
