package behavior_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// flow is three nodes: Prompt's output on the left, the inputs of Answer
// and Summary on the right, one above the other.
func flow(t *testing.T, opts behavior.ConnectOptions[string]) (*nsgotest.App, *behavior.Connect[string], *[]string) {
	t.Helper()
	var edges []string
	opts.Connect = func(from, to string, r behavior.Reason) bool {
		edges = append(edges, from+">"+to+":"+r.String())
		return !strings.HasPrefix(to, "locked")
	}
	if opts.CanConnect == nil {
		opts.CanConnect = func(from, to string) bool { return strings.HasSuffix(from, ":out") && strings.HasSuffix(to, ":in") }
	}
	names := map[string]string{"prompt:out": "Prompt output", "answer:in": "Answer input", "summary:in": "Summary input", "locked:in": "Locked input"}
	opts.Label = func(k string) string { return names[k] }
	var c *behavior.Connect[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		c = behavior.NewConnect(cx, opts)
		port := func(key string, x, y core.Points) core.Node {
			return c.BindPort(core.View{
				TestID: key, Label: names[key],
				Style: core.Style{Position: core.Absolute, Left: core.Pt(x), Top: core.Pt(y), Width: core.Pt(12), Height: core.Pt(12)},
			}, key)
		}
		return core.View{
			Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)},
			Children: []core.Node{
				core.View{TestID: "prompt", Label: "Prompt", Role: core.RoleButton, Focusable: func() bool { return true },
					Style:     core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(40), Height: core.Pt(40)},
					OnKeyDown: func(ev core.KeyEvent) bool { return ev.Key == "c" && c.Start("prompt:out") }},
				port("prompt:out", 50, 100),
				port("answer:in", 300, 50),
				port("summary:in", 300, 200),
				port("locked:in", 300, 350),
				c.Keys(),
			},
		}
	}, contract.Desktop)
	return app, c, &edges
}

func TestConnectByPointerSnapsWithinRadius(t *testing.T) {
	app, c, edges := flow(t, behavior.ConnectOptions[string]{})
	// From Prompt's output to just short of Answer's input: within the
	// radius it snaps there and connects as the pointer lifts.
	app.Drag("id:prompt:out", core.Point{X: 100, Y: -20}, core.Point{X: 230, Y: -40})
	if !slices.Equal(*edges, []string{"prompt:out>answer:in:drag"}) {
		t.Fatalf("edges %v", *edges)
	}
	contract.Announced(t, app, "Connecting from Prompt output", "Prompt output to Answer input", "Connected Prompt output to Answer input")
	if c.Active() {
		t.Fatal("still drawing")
	}
	// Let go far from any port: nothing connects.
	app.Drag("id:prompt:out", core.Point{X: 100, Y: 50})
	if len(*edges) != 1 {
		t.Fatalf("edges %v", *edges)
	}
	contract.Announced(t, app, "Connection canceled")
	// An output cannot start a connection to another output: dragging
	// from an input finds no target.
	app.Drag("id:answer:in", core.Point{X: -240, Y: 50})
	if len(*edges) != 1 {
		t.Fatalf("an input connected: %v", *edges)
	}
}

func TestConnectDraftAndRoles(t *testing.T) {
	app, c, edges := flow(t, behavior.ConnectOptions[string]{Radius: func() core.Points { return 60 }})
	f := app.Touch("id:prompt:out", core.Point{X: 6, Y: 6})
	f.Move(core.Point{X: 120, Y: 60})
	f.Move(core.Point{X: 240, Y: 90})
	app.Settle()
	d, ok := c.Draft()
	if !ok || d.From != "prompt:out" || !d.HasTo || d.To != "summary:in" || d.Keyboard {
		t.Fatalf("draft %+v %v", d, ok)
	}
	roles := []behavior.ConnectRole{c.Role("prompt:out"), c.Role("summary:in"), c.Role("answer:in")}
	if !slices.Equal(roles, []behavior.ConnectRole{behavior.ConnectSource, behavior.ConnectTarget, behavior.ConnectCandidate}) {
		t.Fatalf("roles %v", roles)
	}
	app.Key("escape")
	if c.Active() {
		t.Fatal("Escape did not drop the connection")
	}
	f.Lift()
	if len(*edges) != 0 {
		t.Fatalf("connected after Escape: %v", *edges)
	}
}

func TestConnectByKeyboard(t *testing.T) {
	app, c, edges := flow(t, behavior.ConnectOptions[string]{})
	app.Focus("id:prompt")
	app.Key("c")
	contract.Announced(t, app, "Connecting from Prompt output. Choose a port with the arrow keys, then press Enter.")
	// Enter before choosing says there is nothing to connect to.
	app.Key("enter")
	contract.Announced(t, app, "No port to connect to")
	// Right picks the input nearest that way, Down the one below it.
	app.Key("right")
	contract.Announced(t, app, "Prompt output to Answer input")
	app.Key("down")
	contract.Announced(t, app, "Prompt output to Summary input")
	app.Key("enter")
	if !slices.Equal(*edges, []string{"prompt:out>summary:in:keyboard"}) {
		t.Fatalf("edges %v", *edges)
	}
	contract.Announced(t, app, "Connected Prompt output to Summary input")
	// Tab drops a connection being drawn, as Escape does.
	app.Key("c")
	app.Key("tab")
	if c.Active() {
		t.Fatal("Tab did not drop it")
	}
	// A connection the app refuses is announced.
	app.Key("c")
	app.Key("down")
	app.Key("down")
	app.Key("down")
	app.Key("space")
	contract.Announced(t, app, "Cannot connect Prompt output to Locked input")
}

func TestConnectFromCode(t *testing.T) {
	app, c, edges := flow(t, behavior.ConnectOptions[string]{
		Message: func(m behavior.ConnectMessage[string], label func(string) string, keyboard bool) string {
			if m.Kind == behavior.ConnectConnected {
				return label(m.From) + " into " + label(m.To)
			}
			return behavior.DefaultConnectMessage(m, label, keyboard)
		},
	})
	app.Post(func() {
		if !c.Start("prompt:out") || !c.Target("answer:in") || c.Target("prompt:out") || !c.Commit(0) {
			t.Error("connect from code failed")
		}
		// An input has nothing to connect to.
		if c.Start("answer:in") {
			t.Error("started from an input")
		}
	})
	app.Settle()
	if !slices.Equal(*edges, []string{"prompt:out>answer:in:imperative"}) {
		t.Fatalf("edges %v", *edges)
	}
	contract.Announced(t, app, "Prompt output into Answer input", "No port to connect to")
}

func TestConnectDisabled(t *testing.T) {
	app, c, edges := flow(t, behavior.ConnectOptions[string]{Disabled: func() bool { return true }})
	app.Drag("id:prompt:out", core.Point{X: 250, Y: -50})
	app.Post(func() { c.Start("prompt:out") })
	app.Settle()
	if len(*edges) != 0 || c.Active() {
		t.Fatal("connected while disabled")
	}
}
