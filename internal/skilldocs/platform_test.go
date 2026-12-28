package skilldocs

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Density is a radio group bound to a preference the app keeps: every
// window's picker shows the same choice, and the next run starts with it.
func Density(cx *core.Scope) core.Node {
	p := primitive.NewPreference(cx, primitive.PreferenceOptions[string]{
		Values:  []string{"comfortable", "compact"},
		Default: "comfortable",
		Key:     "density", // the entry of cx.Storage() that keeps it
	})
	return radiogroup.Root{
		Value:         p.Get,
		OnValueChange: p.Change, // a canceled change keeps the radio
		View: core.View{Label: "Density", Children: []core.Node{
			radiogroup.Item{Value: "comfortable", View: core.View{Label: "Comfortable", TestID: "comfortable",
				Children: []core.Node{core.Text{Content: "Comfortable"}}}},
			radiogroup.Item{Value: "compact", View: core.View{Label: "Compact", TestID: "compact",
				Children: []core.Node{core.Text{Content: "Compact"}}}},
		}},
	}
}

func TestDensityPreference(t *testing.T) {
	app := nsgotest.Start(t, Density, contract.Desktop,
		nsgotest.Storage(map[string]string{"density": `"compact"`}))
	if !app.Find("id:compact").Props.Checked {
		t.Fatal("the stored choice was not restored")
	}
	app.Press("id:comfortable")
	if raw, _ := app.Storage().GetItem("density"); raw != `"comfortable"` {
		t.Fatalf("stored %q", raw)
	}
}

// StatusBar stays above the software keyboard: it rises by as much of it
// as the keyboard covers.
func StatusBar(cx *core.Scope) core.Node {
	lift := behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{Gap: 8})
	return lift.Bind(core.View{TestID: "status", Children: []core.Node{
		core.Text{ContentFunc: func() string {
			if behavior.PointerKindOf(cx).Hover {
				return "Hover a row to preview it"
			}
			return "Tap a row to preview it"
		}},
	}})
}

func TestStatusBarOnAPhone(t *testing.T) {
	env := core.Environment{OS: core.OSAndroid, Idiom: core.IdiomPhone}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Height: core.Pct(100), JustifyContent: core.JustifyEnd}, Children: []core.Node{StatusBar(cx)}}
	}, nsgotest.Environment(env))
	if !slices.Contains(app.Texts(), "Tap a row to preview it") {
		t.Fatalf("texts %q", app.Texts())
	}
	env.KeyboardHeight = 300
	app.SetEnvironment(env)
	if got := app.Find("id:status").Style.Transform.TranslateY; got != -308 { // with the gap
		t.Fatalf("lifted %v", got)
	}
}

// node is a box on the flow canvas, in canvas units.
type node struct {
	key  string
	rect core.Bounds
}

// Flow is a canvas that pans and zooms, whose nodes' outputs connect to
// other nodes' inputs and whose connections undo.
func Flow(cx *core.Scope, nodes []node) core.Node {
	edges := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	vp := behavior.NewViewport(cx, behavior.ViewportOptions{})
	undo := behavior.NewUndoStack(cx, behavior.UndoOptions[[]string]{
		Initial:   []string{},
		OnRestore: func(s []string, _ behavior.Reason) { edges.Set(s) },
	})
	conn := behavior.NewConnect(cx, behavior.ConnectOptions[string]{
		CanConnect: func(from, to string) bool {
			return strings.HasSuffix(from, ":out") && strings.HasSuffix(to, ":in") &&
				strings.Split(from, ":")[0] != strings.Split(to, ":")[0]
		},
		Connect: func(from, to string, _ behavior.Reason) bool {
			next := append(slices.Clone(edges.GetUntracked()), from+">"+to)
			edges.Set(next)
			undo.Record(next, "Connect "+from+" to "+to)
			return true
		},
	})
	children := []core.Node{conn.Keys(), undo.Keys()}
	for _, n := range nodes {
		// The node: placed by the viewport, brought into view as it takes
		// the focus, and C starts a connection from its output. Key is the
		// layout's own letter: compare Code ("KeyC") for the position.
		children = append(children, vp.BindNode(core.View{
			Label: n.key, TestID: n.key, Role: core.RoleButton, Focusable: func() bool { return true },
			StyleFunc: func() core.Style { return vp.Place(n.rect) },
			OnKeyDown: func(ev core.KeyEvent) bool { return ev.Key == "c" && conn.Start(n.key+":out") },
		}, func() core.Bounds { return n.rect }))
		// Its ports, at the middle of its left and right edges.
		for _, side := range []string{"in", "out"} {
			children = append(children, conn.BindPort(core.View{
				TestID: n.key + ":" + side, NoFocus: true,
				StyleFunc: func() core.Style {
					r := vp.Rect(n.rect)
					x := r.Origin.X
					if side == "out" {
						x += r.Size.Width
					}
					return core.Style{Position: core.Absolute, Left: core.Pt(x - 6), Top: core.Pt(r.Origin.Y + r.Size.Height/2 - 6),
						Width: core.Pt(12), Height: core.Pt(12)}
				},
			}, n.key+":"+side))
		}
	}
	return vp.Bind(core.View{
		Label: "Flow", TestID: "flow",
		Style:    core.Style{Width: core.Pt(360), Height: core.Pt(240), Overflow: core.Hidden},
		Children: children,
	})
}

func TestFlowCanvas(t *testing.T) {
	nodes := []node{
		{"prompt", core.Bounds{Origin: core.Point{X: 20, Y: 90}, Size: core.Size{Width: 80, Height: 40}}},
		{"answer", core.Bounds{Origin: core.Point{X: 220, Y: 90}, Size: core.Size{Width: 80, Height: 40}}},
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return Flow(cx, nodes) }, contract.Desktop)
	// + zooms the focused canvas and says the zoom.
	app.Focus("id:flow")
	app.Key("=")
	contract.Announced(t, app, "Zoom 125%")
	app.Key("0")
	// C, an arrow and Enter connect Prompt to Answer; Mod+Z undoes it.
	app.Focus("id:prompt")
	app.Key("c")
	app.Key("right")
	app.Key("enter")
	contract.Announced(t, app, "Connected prompt:out to answer:in")
	app.Key("mod+z")
	contract.Announced(t, app, "Undo Connect prompt:out to answer:in")
	// A pointer dragged from an output snaps to an input within reach.
	app.DragTo("id:prompt:out", "id:answer:in")
	contract.Announced(t, app, "Connected prompt:out to answer:in")
}
