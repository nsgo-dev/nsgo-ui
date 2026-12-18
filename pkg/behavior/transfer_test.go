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

type board = behavior.TransferList[string, string]

func boardApp(changes *[]behavior.TransferChange[string, string], opts behavior.TransferOptions[string, string], out **behavior.Transfer[string, string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		opts.OnChange = func(c behavior.TransferChange[string, string]) { *changes = append(*changes, c) }
		tr := behavior.NewTransfer(cx, opts)
		*out = tr
		var cols []core.Node
		for _, name := range []string{"todo", "doing", "done"} {
			cols = append(cols, tr.BindList(cx, core.View{
				TestID: name,
				Label:  name,
				Style:  core.Style{Width: core.Pt(100), MinHeight: core.Pt(200)},
				Children: []core.Node{core.Each(func() []string { return tr.Items(name) }, func(k string) string { return k },
					func(cx *core.Scope, k func() string, _ func() int) core.Node {
						key := k()
						return tr.Bind(cx, core.View{
							TestID:    key,
							Label:     strings.ToUpper(key),
							Focusable: func() bool { return true },
							Style:     core.Style{Height: core.Pt(40)},
						}, key, behavior.ReorderItem{})
					})},
			}, name))
		}
		cols = append(cols, tr.Keys())
		return core.View{Style: core.Style{Direction: core.Row}, Children: cols}
	}
}

func TestTransferKeyboard(t *testing.T) {
	var (
		changes []behavior.TransferChange[string, string]
		tr      *behavior.Transfer[string, string]
	)
	opts := behavior.TransferOptions[string, string]{
		Default: []board{{"todo", []string{"a", "b"}}, {"doing", []string{"c"}}, {"done", nil}},
		Label:   strings.ToUpper,
		// b is blocked: it cannot be done.
		Accepts: func(item, list string) bool { return !(item == "b" && list == "done") },
	}
	app := nsgotest.Start(t, boardApp(&changes, opts, &tr), contract.Desktop)
	items := func(list string) []string {
		var out []string
		app.Post(func() { out = tr.Items(list) })
		app.Settle()
		return out
	}

	app.Focus("id:a")
	app.Key("space")
	app.Key("right")
	if got := items("doing"); !slices.Equal(got, []string{"a", "c"}) {
		t.Fatalf("Right should move a to doing, got %v", got)
	}
	contract.CheckFocus(t, app, "id:a")
	app.Key("down")
	app.Key("right")
	app.Key("space")
	if got := items("done"); !slices.Equal(got, []string{"a"}) || len(items("todo")) != 1 {
		t.Fatalf("done = %v", got)
	}
	contract.CheckFocus(t, app, "id:a")
	if c := changes[0]; c.From != "todo" || c.To != "done" || c.Index != 0 || c.Reason != behavior.ReasonMoveKey {
		t.Fatalf("change %+v", c)
	}
	contract.Announced(t, app,
		"Picked up A in todo, position 1 of 2. Use Up and Down to move, Left and Right to change the list, Space to drop, Escape to cancel.",
		"A, doing, position 1 of 2.",
		"A, doing, position 2 of 2.",
		"A, done, position 1 of 1.",
		"Dropped A in done at position 1 of 1.",
	)

	// b skips done, which does not take it; Escape puts it back.
	app.Focus("id:b")
	app.Key("space")
	app.Key("right")
	app.Key("right")
	if got := items("doing"); !slices.Contains(got, "b") {
		t.Fatalf("b should stay in doing, got %v", got)
	}
	app.Key("escape")
	if got := items("todo"); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("Escape: %v", got)
	}
	contract.CheckFocus(t, app, "id:b")

	var err error
	app.Post(func() { err = tr.Move([]string{"b"}, "done", 0) })
	app.Settle()
	if err == nil {
		t.Fatal("moved b where it is not accepted")
	}
	app.Post(func() { err = tr.Move([]string{"c"}, "todo", 0) })
	app.Settle()
	if err != nil || !slices.Equal(items("todo"), []string{"c", "b"}) || changes[len(changes)-1].Reason != behavior.ReasonImperative {
		t.Fatalf("Move: %v %v", err, items("todo"))
	}
}

func TestTransferPointer(t *testing.T) {
	var (
		changes []behavior.TransferChange[string, string]
		tr      *behavior.Transfer[string, string]
	)
	opts := behavior.TransferOptions[string, string]{
		Default: []board{{"todo", []string{"a", "b"}}, {"doing", []string{"c"}}, {"done", nil}},
		Accepts: func(item, list string) bool { return !(item == "b" && list == "done") },
	}
	app := nsgotest.Start(t, boardApp(&changes, opts, &tr), contract.Desktop)

	// Over doing, below c: the target follows, the items stay until the drop.
	f := app.Touch("id:a", core.Point{X: 50, Y: 20})
	f.Move(core.Point{X: 150, Y: 70})
	if l, i, ok := tr.Target(); !ok || l != "doing" || i != 1 {
		t.Fatalf("target %v %v %v", l, i, ok)
	}
	f.Lift()
	if len(changes) != 1 || changes[0].To != "doing" || changes[0].Index != 1 || changes[0].Reason != behavior.ReasonDrag {
		t.Fatalf("changes %+v", changes)
	}

	// done does not take b: no target, nothing moves.
	contract.Drag(app, "id:b", contract.To("id:done"))
	if len(changes) != 1 {
		t.Fatalf("b dropped in done: %+v", changes)
	}
	// An empty list takes an item.
	contract.Drag(app, "id:c", contract.To("id:done"))
	if c := changes[len(changes)-1]; c.To != "done" || c.Index != 0 {
		t.Fatalf("change %+v", c)
	}
}
