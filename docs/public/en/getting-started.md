---
title: Get started
description: Add NSGo UI to an NSGo app, build an accessible screen, and verify it with contract tests.
group: Get started
order: 10
---

NSGo UI requires Go 1.27+ and an [NSGo](https://nsgo.dev/docs/getting-started/) module (NSGo 0.7.0 or later). Create an app if you do not have one yet:

```sh
nsgo init -module example.com/settings settings
cd settings
```

## Install the module

```sh
go get github.com/nsgo-dev/nsgo-ui
```

## Build a screen

Install `agent.Bridge` in your root component before returning children, then combine `pkg/nsgoui` controls with headless components such as `field` and `tabs`:

```go
package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
)

func Root(cx *core.Scope) core.Node {
	_ = agent.New(cx, agent.Options{})
	name := core.NewSignal(cx, "")
	tab := core.NewSignal(cx, "general")
	alerts := core.NewSignal(cx, false)

	return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
		agent.Section{Label: "Project", Children: []core.Node{
			field.Root{
				Label:    "Project name",
				Error:    "A project needs a name.",
				Required: func() bool { return true },
				Invalid:  func() bool { return name.Get() == "" },
				View: core.View{Style: core.Style{Gap: 4}, Children: []core.Node{
					field.Label{},
					nsgoui.Input{TestID: "name", Value: name.Get, OnChange: name.Set},
					field.Error{},
				}},
			},
		}},
		tabs.Root{
			Value:         tab.Get,
			OnValueChange: func(v string, _ *primitive.Details) { tab.Set(v) },
			View: core.View{Label: "Settings", Children: []core.Node{
				tabs.List{View: core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
					tabs.Tab{Value: "general", View: core.View{TestID: "tab-general", Label: "General", Children: []core.Node{core.Text{Content: "General"}}}},
					tabs.Tab{Value: "alerts", View: core.View{TestID: "tab-alerts", Label: "Alerts", Children: []core.Node{core.Text{Content: "Alerts"}}}},
				}}},
				tabs.Panel{Value: "general", View: core.View{Children: []core.Node{
					core.Text{Content: "General settings"},
				}}},
				tabs.Panel{Value: "alerts", View: core.View{TestID: "panel-alerts", Children: []core.Node{
					nsgoui.Switch{Label: "Email alerts", Checked: alerts.Get, OnChange: alerts.Set},
				}}},
			}},
		},
	}}
}

func main() { nsgo.Run(Root) }
```

Run it:

```sh
nsgo dev
```

Inactive tab panels stay mounted by default, so `agent.Bridge` can switch to the `Alerts` tab and toggle `Email alerts` even while `General` is active.

## Test it

Verify keyboard behavior, RTL layout, and agent readiness headlessly with `pkg/contract`:

```go
package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestSettings(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Root(cx)
	}, contract.Desktop)

	tabOpts := contract.PatternOptions{Items: []string{"id:tab-general", "id:tab-alerts"}}
	contract.CheckPattern(t, app, contract.PatternTabs, tabOpts)
	contract.CheckRTL(t, app, tabOpts)
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Project > Project name", "Settings"},
		HiddenLabels:   []string{"Email alerts"},
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Email alerts", Action: "setChecked", Args: []any{true}},
			Shown: []string{"id:panel-alerts"},
		}},
	})
}
```

Run checks and tests with NSGo's test runner:

```sh
go tool nsgo check
go tool nsgo test ./...
```

## Explore the playground

From a checkout of `nsgo-ui`, run the interactive workspace that exercises every shipped component, behavior primitive, value package, and the Agent Console:

```sh
go tool nsgo dev examples/playground
```

See [Playground and examples](playground.md) for details.
