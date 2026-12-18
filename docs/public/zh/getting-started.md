---
title: 快速开始
description: 将 NSGo UI 加入 NSGo 应用，构建可访问界面，并通过契约测试验证。
group: 入门
order: 10
---

NSGo UI 需要 Go 1.27+ 与 [NSGo](https://nsgo.dev/zh/docs/getting-started/) 模块（NSGo 0.7.0 或更高版本）。如果还没有应用，先创建一个：

```sh
nsgo init -module example.com/settings settings
cd settings
```

## 安装模块

```sh
go get github.com/nsgo-dev/nsgo-ui
```

## 构建界面

在根组件返回子节点前安装 `agent.Bridge`，再将 `pkg/nsgoui` 控件与 `field`、`tabs` 等无头组件组合起来：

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

运行应用：

```sh
nsgo dev
```

未激活的标签面板默认保持挂载状态，因此即使当前停留在 `General` 标签页，`agent.Bridge` 也能自动切换到 `Alerts` 并操作 `Email alerts`。

## 编写测试

使用 `pkg/contract` 在无头环境下验证键盘模式、RTL 布局与 Agent 就绪度：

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

使用 NSGo 的测试运行器执行检查与测试：

```sh
go tool nsgo check
go tool nsgo test ./...
```

## 体验演示场

在 `nsgo-ui` 仓库根目录启动交互演示场，体验全部组件、行为原语、值工具包与 Agent 控制台：

```sh
go tool nsgo dev examples/playground
```

更多说明见[演示场与示例](playground.md)。
