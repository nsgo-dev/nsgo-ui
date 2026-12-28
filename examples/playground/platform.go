package main

import (
	"fmt"
	stdmaps "maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/internal/keyname"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// platformSection shows what follows the user and the platform: the color
// scheme and a density kept between runs and across windows, the pointer,
// a status line kept above the software keyboard, and a flow canvas that
// pans, zooms, connects its nodes and undoes.
func platformSection(t theme) core.Node {
	return agent.Section{
		Label: "Platform and Canvas",
		Style: t.card(),
		Children: []core.Node{
			title("Platform and Canvas"),
			labelled(t, "Appearance — primitive.ColorScheme, Apply", core.Func(schemePicker)),
			labelled(t, "Density — primitive.Preference, kept and followed by every window", core.Func(densityChoice)),
			labelled(t, "Composer — behavior.PointerKindOf, KeyboardInset, AvoidKeyboard", core.Func(composer)),
			labelled(t, "Flow — behavior.Viewport, Connect, UndoStack with MoveItems", core.Func(flowCanvas)),
		},
	}
}

// schemePicker chooses System, Light or Dark for the whole app, kept
// between runs.
func schemePicker(cx *core.Scope) core.Node {
	t := newTheme(cx)
	scheme := primitive.NewColorScheme(cx, primitive.ColorSchemeOptions{Key: "playground.scheme", Apply: true})
	option := func(v primitive.ColorSchemeValue, label string) core.Node {
		return segmented.Item{Value: string(v), View: core.View{TestID: "scheme-" + string(v), Label: label, Style: t.control(), Children: text(label)}}
	}
	return hstack(12,
		segmented.Root{
			Value:         func() string { return string(scheme.Get()) },
			OnValueChange: func(v string, d *primitive.Details) { scheme.Change(primitive.ColorSchemeValue(v), d) },
			View: core.View{TestID: "scheme", Label: "Appearance", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
				option(primitive.ColorSchemeSystem, "System"),
				option(primitive.ColorSchemeLight, "Light"),
				option(primitive.ColorSchemeDark, "Dark"),
			}},
		},
		core.Text{TestID: "scheme-resolved", Style: t.caption(), ContentFunc: func() string {
			if scheme.Get() == primitive.ColorSchemeSystem {
				return fmt.Sprintf("Showing %s, following the system", scheme.Resolved())
			}
			return fmt.Sprintf("Showing %s, chosen here", scheme.Resolved())
		}},
	)
}

var densities = []string{"comfortable", "compact"}

// densityPicker is a radio group bound to the density preference of the
// window it renders in.
func densityPicker(cx *core.Scope, id string) core.Node {
	t := newTheme(cx)
	p := primitive.NewPreference(cx, primitive.PreferenceOptions[string]{Values: densities, Default: "comfortable", Key: "playground.density"})
	var items []core.Node
	for _, d := range densities {
		label := strings.ToUpper(d[:1]) + d[1:]
		items = append(items, radiogroup.Item{Value: d, View: core.View{TestID: id + "-" + d, Label: label, Style: t.control(), Children: text(label)}})
	}
	return radiogroup.Root{
		Value:         p.Get,
		OnValueChange: p.Change,
		View: core.View{TestID: id, Label: "Density", StyleFunc: func() core.Style {
			gap := core.Points(8)
			if p.Is("compact") {
				gap = 2
			}
			return core.Style{Direction: core.Row, Gap: gap}
		}, Children: items},
	}
}

// densityChoice is the density picker, and a button that opens another
// window with its own picker following the same entry.
func densityChoice(cx *core.Scope) core.Node {
	t := newTheme(cx)
	return hstack(12,
		densityPicker(cx, "density"),
		core.View{TestID: "density-window", Role: core.RoleButton, Label: "Open in a window", Style: t.control(), Children: text("Open in a window"),
			OnPress: func(core.PressEvent) {
				cx.OpenWindow(core.WindowOptions{Title: "Density"}, func(cx *core.Scope) core.Node {
					return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{densityPicker(cx, "density-other")}}
				})
			}},
	)
}

// composer is a message field with a status line under it that the
// software keyboard never covers: it rises above the keyboard.
func composer(cx *core.Scope) core.Node {
	t := newTheme(cx)
	lift := behavior.NewAvoidKeyboard(cx, behavior.AvoidKeyboardOptions{Gap: 8})
	return core.View{Style: core.Style{Gap: 6, Width: core.Pt(360)}, Children: []core.Node{
		nsgoui.Input{TestID: "composer", Label: "Message"},
		lift.Bind(core.View{TestID: "composer-status", Style: t.panel(), Children: []core.Node{
			core.Text{TestID: "composer-status-text", Style: t.caption(), ContentFunc: func() string {
				k := behavior.PointerKindOf(cx)
				pointer := map[core.Pointer]string{core.PointerFine: "mouse", core.PointerCoarse: "touch", core.PointerNone: "remote"}[k.Pointer]
				hover := "cannot hover"
				if k.Hover {
					hover = "can hover"
				}
				kb := "keyboard hidden"
				if behavior.KeyboardOpen(cx) {
					kb = fmt.Sprintf("keyboard %.0f pt, lifted %.0f pt", behavior.KeyboardInset(cx), lift.Lift())
				}
				return fmt.Sprintf("Pointer %s, %s · %s", pointer, hover, kb)
			}},
		}}),
	}}
}

// flowNodes are the flow's nodes, their ports and where they start.
var flowNodes = []struct {
	key, label string
	in, out    bool
	at         core.Point
}{
	{"prompt", "Prompt", false, true, core.Point{X: 30, Y: 90}},
	{"answer", "Answer", true, true, core.Point{X: 230, Y: 30}},
	{"summary", "Summary", true, false, core.Point{X: 230, Y: 160}},
	{"review", "Review", true, false, core.Point{X: 640, Y: 360}},
}

const flowNodeW, flowNodeH = 110, 44

// flowState is what the flow's undo keeps: the nodes' places and the
// edges, as "from>to" of their nodes.
type flowState struct {
	positions map[string]core.Point
	edges     []string
}

func (a flowState) equal(b flowState) bool {
	return stdmaps.Equal(a.positions, b.positions) && slices.Equal(a.edges, b.edges)
}

func flowLabel(key string) string {
	for _, n := range flowNodes {
		if n.key == key {
			return n.label
		}
	}
	return key
}

// portLabel names a port: "Prompt output", "Answer input".
func portLabel(port string) string {
	node, side, _ := strings.Cut(port, ":")
	if side == "out" {
		return flowLabel(node) + " output"
	}
	return flowLabel(node) + " input"
}

// flowCanvas is a 480 by 240 canvas of nodes that pans and zooms, whose
// nodes move and connect output to input, and whose changes undo.
func flowCanvas(cx *core.Scope) core.Node {
	t := newTheme(cx)
	const w, h = 480, 240
	start := map[string]core.Point{}
	for _, n := range flowNodes {
		start[n.key] = n.at
	}
	positions := core.NewSignalFunc(cx, start, stdmaps.Equal[map[string]core.Point, map[string]core.Point])
	edges := core.NewSignalFunc(cx, []string{"prompt>answer"}, slices.Equal[[]string])
	ref := new(core.Ref)
	comp := primitive.New(cx, primitive.Spec{Kind: "canvas", Label: "Flow", Ref: ref, Role: core.RoleGroup})

	vp := behavior.NewViewport(cx, behavior.ViewportOptions{
		OnCommit: func(v behavior.ViewportValue, r behavior.Reason) {
			comp.Emit("zoom", nil, math.Round(v.Zoom*100)/100, primitive.NewDetails(cx, r))
		},
		Message: func(z float64) string { return fmt.Sprintf("Flow at %d percent", int(math.Round(z*100))) },
	})
	undo := behavior.NewUndoStack(cx, behavior.UndoOptions[flowState]{
		Initial: flowState{positions: start, edges: edges.GetUntracked()},
		Equal:   flowState.equal,
		OnRestore: func(s flowState, r behavior.Reason) {
			comp.Emit("edges", edges.GetUntracked(), s.edges, primitive.NewDetails(cx, r))
			positions.Set(s.positions)
			edges.Set(s.edges)
		},
	})
	record := func(label string) {
		undo.Record(flowState{positions: positions.GetUntracked(), edges: edges.GetUntracked()}, label)
	}
	moves := behavior.NewMoveItems(cx, behavior.MoveItemsOptions[string]{
		Value: positions.Get,
		Scale: vp.Zoom,
		Label: flowLabel,
		OnChange: func(c behavior.MoveChange[string]) {
			comp.Emit("positions", positions.GetUntracked(), c.Positions, primitive.NewDetails(cx, c.Reason))
			positions.Set(c.Positions)
			record("Move " + strings.Join(nodeLabels(c.Keys), ", "))
		},
	})
	connect := behavior.NewConnect(cx, behavior.ConnectOptions[string]{
		CanConnect: func(from, to string) bool {
			f, fs, _ := strings.Cut(from, ":")
			n, ts, _ := strings.Cut(to, ":")
			return fs == "out" && ts == "in" && f != n
		},
		Point: func(p core.Point) core.Point {
			b, _ := ref.Bounds()
			return vp.ToCanvas(core.Point{X: p.X - b.Origin.X, Y: p.Y - b.Origin.Y})
		},
		Label: portLabel,
		Connect: func(from, to string, r behavior.Reason) bool {
			edge := strings.TrimSuffix(from, ":out") + ">" + strings.TrimSuffix(to, ":in")
			before := edges.GetUntracked()
			next := slices.Clone(before)
			label := "Connect " + portLabel(from) + " to " + portLabel(to)
			if i := slices.Index(next, edge); i >= 0 {
				// Connecting a pair again removes its edge.
				next = slices.Delete(next, i, i+1)
				label = "Disconnect " + portLabel(from) + " from " + portLabel(to)
			} else {
				next = append(next, edge)
			}
			comp.Emit("edges", before, next, primitive.NewDetails(cx, r))
			edges.Set(next)
			record(label)
			return true
		},
	})
	box := func(key string) core.Bounds {
		return core.Bounds{Origin: moves.Position(key), Size: core.Size{Width: flowNodeW, Height: flowNodeH}}
	}
	all := func() core.Bounds {
		lo, hi := core.Point{X: math.MaxFloat32, Y: math.MaxFloat32}, core.Point{X: -math.MaxFloat32, Y: -math.MaxFloat32}
		for _, n := range flowNodes {
			b := core.Untracked(cx, func() core.Bounds { return box(n.key) })
			lo = core.Point{X: min(lo.X, b.Origin.X), Y: min(lo.Y, b.Origin.Y)}
			hi = core.Point{X: max(hi.X, b.Origin.X+b.Size.Width), Y: max(hi.Y, b.Origin.Y+b.Size.Height)}
		}
		return core.Bounds{Origin: lo, Size: core.Size{Width: hi.X - lo.X, Height: hi.Y - lo.Y}}
	}

	comp.SetState(func() map[string]any {
		v := vp.Value()
		return map[string]any{"zoom": math.Round(v.Zoom*100) / 100, "edges": edges.Get(), "canUndo": undo.CanUndo()}
	})
	comp.Action("fit", func([]any) (any, error) {
		vp.Fit(all(), behavior.FitOptions{Padding: 16, MaxZoom: 1})
		return core.Untracked(cx, vp.Zoom), nil
	})
	comp.Action("zoomTo", func(args []any) (any, error) {
		z, err := primitive.ArgFloat(args, "zoomTo")
		if err != nil {
			return nil, err
		}
		vp.ZoomTo(z)
		return core.Untracked(cx, vp.Zoom), nil
	})
	comp.Action("connect", func(args []any) (any, error) {
		if len(args) != 2 {
			return nil, fmt.Errorf("connect takes the node to connect from and the node to connect to")
		}
		from, err := primitive.ArgString(args[:1], "connect")
		if err != nil {
			return nil, err
		}
		to, err := primitive.ArgString(args[1:], "connect")
		if err != nil {
			return nil, err
		}
		if !connect.Start(strings.ToLower(from)+":out") || !connect.Target(strings.ToLower(to)+":in") {
			connect.Cancel()
			return nil, fmt.Errorf("%s cannot connect to %s", from, to)
		}
		connect.Commit(behavior.ReasonImperative)
		return core.Untracked(cx, edges.Get), nil
	})
	comp.Action("undo", func([]any) (any, error) {
		if !undo.Undo() {
			return nil, fmt.Errorf("nothing to undo")
		}
		return nil, nil
	})
	comp.Action("redo", func([]any) (any, error) {
		if !undo.Redo() {
			return nil, fmt.Errorf("nothing to redo")
		}
		return nil, nil
	})

	// The edges and the connection being drawn, in frame points.
	lines := core.Canvas{
		TestID: "flow-lines",
		Style:  core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Width: core.Pt(w), Height: core.Pt(h)},
		Draw: func(d *core.Drawing, _ core.Size) {
			line := func(a, b core.Point) {
				d.BeginPath().MoveTo(float32(a.X), float32(a.Y)).LineTo(float32(b.X), float32(b.Y)).Stroke()
			}
			out := func(k string) core.Point {
				r := vp.Rect(box(k))
				return core.Point{X: r.Origin.X + r.Size.Width, Y: r.Origin.Y + r.Size.Height/2}
			}
			in := func(k string) core.Point {
				r := vp.Rect(box(k))
				return core.Point{X: r.Origin.X, Y: r.Origin.Y + r.Size.Height/2}
			}
			d.SetLineWidth(2).SetStrokeColor(t.Border())
			for _, e := range edges.Get() {
				from, to, _ := strings.Cut(e, ">")
				line(out(from), in(to))
			}
			if dr, ok := connect.Draft(); ok {
				d.SetStrokeColor(t.Accent()).SetLineDash(6, 4)
				end := vp.ToScreen(dr.At)
				if dr.HasTo {
					end = in(strings.TrimSuffix(dr.To, ":in"))
				}
				line(out(strings.TrimSuffix(dr.From, ":out")), end)
			}
		},
	}
	children := []core.Node{lines}
	for _, n := range flowNodes {
		k := n.key
		children = append(children, vp.BindNode(primitive.TrackInput(cx, moves.Bind(core.View{
			TestID: "flow-" + k, Role: core.RoleButton, Focusable: always,
			LabelFunc: func() string {
				var to []string
				for _, e := range edges.Get() {
					if from, dst, _ := strings.Cut(e, ">"); from == k {
						to = append(to, flowLabel(dst))
					}
				}
				if len(to) == 0 {
					return n.label
				}
				return n.label + ", connected to " + strings.Join(to, " and ")
			},
			OnKeyDown: func(ev core.KeyEvent) bool {
				// C connects from the node's output.
				return n.out && keyname.Is(ev, "c") && !ev.Modifiers.Control && !ev.Modifiers.Platform && connect.Start(k+":out")
			},
			StyleFunc: func() core.Style {
				s := t.control().Merge(vp.Place(box(k))).Merge(core.Style{JustifyContent: core.JustifyCenter, Padding: core.All(0)})
				if moves.IsDragging(k) {
					s.Opacity = core.Alpha(0.7)
				}
				return s
			},
			Children: []core.Node{core.Text{Content: n.label, Style: ui.TypeCaption}},
		}, k)), func() core.Bounds { return box(k) }))
		port := func(side string, at func() core.Point) core.Node {
			key := k + ":" + side
			return connect.BindPort(core.View{
				TestID: "flow-" + k + "-" + side, Label: portLabel(key), NoFocus: true,
				StyleFunc: func() core.Style {
					p := at()
					s := core.Style{Position: core.Absolute, Left: core.Pt(p.X - 7), Top: core.Pt(p.Y - 7), Width: core.Pt(14), Height: core.Pt(14),
						CornerRadius: 7, BorderWidth: 2, BorderColor: t.Border(), Background: t.Background()}
					switch connect.Role(key) {
					case behavior.ConnectSource, behavior.ConnectTarget:
						s.Background, s.BorderColor = t.Accent(), t.Accent()
					case behavior.ConnectCandidate:
						s.BorderColor = t.Accent()
					}
					return s
				},
			}, key)
		}
		if n.in {
			children = append(children, port("in", func() core.Point {
				r := vp.Rect(box(k))
				return core.Point{X: r.Origin.X, Y: r.Origin.Y + r.Size.Height/2}
			}))
		}
		if n.out {
			children = append(children, port("out", func() core.Point {
				r := vp.Rect(box(k))
				return core.Point{X: r.Origin.X + r.Size.Width, Y: r.Origin.Y + r.Size.Height/2}
			}))
		}
	}
	children = append(children, moves.Keys(), connect.Keys(), undo.Keys())

	button := func(id, label string, press func(), enabled func() bool) core.Node {
		v := core.View{TestID: id, Role: core.RoleButton, Label: label, Style: t.control(), Children: text(label), OnPress: func(core.PressEvent) { press() }}
		if enabled != nil {
			v.Disabled = func() bool { return !enabled() }
		}
		return v
	}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		hstack(6,
			button("flow-fit", "Fit", func() { vp.Fit(all(), behavior.FitOptions{Padding: 16, MaxZoom: 1}) }, nil),
			button("flow-zoom-out", "−", func() { vp.ZoomBy(1 / 1.25) }, nil),
			core.Text{TestID: "flow-zoom", Style: t.caption(), ContentFunc: func() string { return fmt.Sprintf("%d%%", int(math.Round(vp.Zoom()*100))) }},
			button("flow-zoom-in", "+", func() { vp.ZoomBy(1.25) }, nil),
			button("flow-reset", "Reset View", func() { vp.Set(behavior.ViewportValue{Zoom: 1}, 0) }, nil),
			button("flow-undo", "Undo", func() { undo.Undo() }, undo.CanUndo),
			button("flow-redo", "Redo", func() { undo.Redo() }, undo.CanRedo),
		),
		core.Text{Content: "Drag the empty canvas or scroll to pan; pinch, or scroll with Control or Command, to zoom; focus it for +, − and 0. Focus a node and press C to connect it with the arrows and Enter.", Style: t.caption()},
		comp.Root(primitive.TrackInput(cx, vp.Bind(core.View{
			Ref: ref, TestID: "flow", Label: "Flow",
			Style: core.Style{Width: core.Pt(w), Height: core.Pt(h), Overflow: core.Hidden, BorderWidth: 1, BorderColor: t.Border(), CornerRadius: 8,
				Background: t.Background(), FocusVisible: t.focusRing()},
			Children: children,
		}))),
	}}
}

// nodeLabels names moved nodes for an undo label.
func nodeLabels(keys []string) []string {
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = flowLabel(k)
	}
	return out
}
