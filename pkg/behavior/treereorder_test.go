package behavior_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type row = behavior.TreeReorderRow[string]

func outline(changes *[]behavior.TreeReorderChange[string], opts behavior.TreeReorderOptions[string], out **behavior.TreeReorder[string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		opts.OnChange = func(c behavior.TreeReorderChange[string]) { *changes = append(*changes, c) }
		t := behavior.NewTreeReorder(cx, opts)
		*out = t
		return core.View{TestID: "list", Children: []core.Node{
			core.Each(t.Rows, func(r row) string { return r.Key }, func(cx *core.Scope, r func() row, _ func() int) core.Node {
				key := r().Key
				return t.Bind(cx, core.View{
					TestID:    key,
					Label:     strings.ToUpper(key),
					Focusable: func() bool { return true },
					StyleFunc: func() core.Style {
						return core.Style{Height: core.Pt(30), Padding: core.Edges{Left: core.Points(20 * t.Depth(key))}}
					},
				}, key, behavior.ReorderItem{})
			}),
			t.Keys(),
		}}
	}
}

func rowsText(rows []row) string {
	var parts []string
	for _, r := range rows {
		parts = append(parts, fmt.Sprintf("%s%d", r.Key, r.Depth))
	}
	return strings.Join(parts, " ")
}

func TestTreeReorderKeyboard(t *testing.T) {
	var (
		changes []behavior.TreeReorderChange[string]
		tr      *behavior.TreeReorder[string]
	)
	opts := behavior.TreeReorderOptions[string]{
		Label: strings.ToUpper,
		// docs > guide, api; src > main; readme
		Default: []row{{"docs", 0}, {"guide", 1}, {"api", 1}, {"src", 0}, {"main", 1}, {"readme", 0}},
	}
	app := nsgotest.Start(t, outline(&changes, opts, &tr), contract.Desktop)
	rows := func() string {
		var out string
		app.Post(func() { out = rowsText(tr.Rows()) })
		app.Settle()
		return out
	}

	// readme goes one level in, last in src, then another, under main.
	app.Focus("id:readme")
	app.Key("space")
	app.Key("right")
	if got := rows(); got != "docs0 guide1 api1 src0 main1 readme1" {
		t.Fatalf("Right should put readme last in src, got %s", got)
	}
	app.Key("right")
	if got := rows(); got != "docs0 guide1 api1 src0 main1 readme2" {
		t.Fatalf("Right should nest readme under main, got %s", got)
	}
	app.Key("right") // no deeper than one under the row above
	app.Key("left")
	app.Key("left")
	app.Key("space")
	if got := rows(); got != "docs0 guide1 api1 src0 main1 readme0" {
		t.Fatalf("Left twice back to the top level, got %s", got)
	}
	if len(changes) != 0 {
		t.Fatalf("dropping where it started commits nothing: %+v", changes)
	}
	contract.Announced(t, app,
		"Picked up README, position 3 of 3 at the top level. Use Up and Down to move, Left and Right to change the level, Space to drop, Escape to cancel.",
		"README, position 2 of 2 in SRC, level 2.",
		"README, position 1 of 1 in MAIN, level 3.",
		"Dropped README back at its original place.",
	)

	// docs moves with its children; RTL mirrors Left and Right.
	app.Focus("id:docs")
	app.Key("space")
	app.Key("end")
	if got := rows(); got != "src0 main1 readme0 docs0 guide1 api1" {
		t.Fatalf("End moves the subtree last, got %s", got)
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Key("left") // deeper in RTL
	app.Key("enter")
	if got := rows(); got != "src0 main1 readme0 docs1 guide2 api2" {
		t.Fatalf("got %s", got)
	}
	c := changes[0]
	if c.Key != "docs" || c.Parent != "readme" || !c.HasParent || c.Index != 0 || c.Depth != 1 || c.Reason != behavior.ReasonMoveKey {
		t.Fatalf("change %+v", c)
	}

	// Escape puts it back.
	app.Key("space")
	app.Key("home")
	app.Key("escape")
	if got := rows(); got != "src0 main1 readme0 docs1 guide2 api2" {
		t.Fatalf("Escape: %s", got)
	}
}

func TestTreeReorderMaxDepthCanDropAndMove(t *testing.T) {
	var (
		changes []behavior.TreeReorderChange[string]
		tr      *behavior.TreeReorder[string]
	)
	opts := behavior.TreeReorderOptions[string]{
		Default:  []row{{"a", 0}, {"b", 0}, {"c", 1}, {"d", 0}},
		MaxDepth: 2,
		CanDrop: func(c behavior.TreeReorderChange[string]) bool {
			return c.Parent != "d" // d takes no children
		},
	}
	app := nsgotest.Start(t, outline(&changes, opts, &tr), contract.Desktop)
	rows := func() string {
		var out string
		app.Post(func() { out = rowsText(tr.Rows()) })
		app.Settle()
		return out
	}
	// b holds c: under a it would reach a third level.
	app.Focus("id:b")
	app.Key("space")
	app.Key("right")
	if got := rows(); got != "a0 b0 c1 d0" {
		t.Fatalf("MaxDepth 2 keeps b at the top: %s", got)
	}
	app.Key("escape")
	app.Focus("id:a")
	app.Key("space")
	app.Key("end")
	app.Key("right") // d takes no children
	app.Key("space")
	if got := rows(); got != "b0 c1 d0 a0" {
		t.Fatalf("CanDrop: %s", got)
	}

	var err error
	app.Post(func() { err = tr.Move("a", "b", true, 0) })
	app.Settle()
	if err != nil || rows() != "b0 a1 c1 d0" {
		t.Fatalf("Move: %v %s", err, rows())
	}
	if c := changes[len(changes)-1]; c.Reason != behavior.ReasonImperative || c.Index != 0 || c.Parent != "b" {
		t.Fatalf("imperative change %+v", c)
	}
	app.Post(func() { err = tr.Move("b", "a", true, 0) })
	app.Settle()
	if err == nil {
		t.Fatal("moved b into its own child")
	}
}

func TestTreeReorderPointer(t *testing.T) {
	var (
		changes []behavior.TreeReorderChange[string]
		tr      *behavior.TreeReorder[string]
	)
	opts := behavior.TreeReorderOptions[string]{Default: []row{{"a", 0}, {"b", 0}, {"c", 0}}}
	app := nsgotest.Start(t, outline(&changes, opts, &tr), contract.Desktop)
	// Down past b and sideways by an indent: c's sibling becomes b's child.
	contract.Drag(app, "id:a", contract.By(core.Point{X: 22, Y: 40}))
	if len(changes) != 1 {
		t.Fatalf("changes %+v", changes)
	}
	if c := changes[0]; c.Parent != "b" || c.Depth != 1 || c.Reason != behavior.ReasonDrag || rowsText(c.Rows) != "b0 a1 c0" {
		t.Fatalf("change %+v", c)
	}
}

func TestTreeReorderMessageWords(t *testing.T) {
	m := behavior.TreeReorderStep[string]{Kind: behavior.DragMoved, Label: "A", Depth: 0, Position: 2, Count: 3}
	if got := behavior.TreeReorderMessage(m); got != "A, position 2 of 3 at the top level, level 1." {
		t.Fatal(got)
	}
	if got := behavior.ReorderMessage(behavior.ReorderStep[string]{Kind: behavior.DragCanceled, Label: "2 items", Position: 1, Count: 4}); got != "Moved 2 items back to position 1 of 4." {
		t.Fatal(got)
	}
	_ = slices.Equal[[]int]
}
