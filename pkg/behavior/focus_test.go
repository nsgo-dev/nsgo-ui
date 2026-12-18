package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// roving renders buttons a..e in a row bound to one group.
type rovingFixture struct {
	app      *nsgotest.App
	rf       *behavior.RovingFocus
	refs     map[string]*core.Ref
	selected *core.Signal[string]
	disabled *core.Signal[map[string]bool]
	skipped  *core.Signal[map[string]bool]
	extra    *core.Signal[bool]
	activate []string
}

func startRoving(t *testing.T, opts behavior.RovingOptions, ids ...string) *rovingFixture {
	t.Helper()
	f := &rovingFixture{refs: map[string]*core.Ref{}}
	for _, id := range append(ids, "late") {
		f.refs[id] = new(core.Ref)
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.selected = core.NewSignal(cx, "")
		f.disabled = core.NewSignalFunc(cx, map[string]bool{}, func(a, b map[string]bool) bool { return false })
		f.skipped = core.NewSignalFunc(cx, map[string]bool{}, func(a, b map[string]bool) bool { return false })
		f.extra = core.NewSignal(cx, false)
		f.rf = behavior.NewRovingFocus(cx, opts)
		item := func(cx *core.Scope, id string) core.Node {
			return f.rf.Bind(cx, core.View{
				Ref:      f.refs[id],
				Role:     core.RoleButton,
				TestID:   id,
				Style:    core.Style{Width: core.Pt(40), Height: core.Pt(20)},
				OnPress:  func(core.PressEvent) {},
				Children: []core.Node{core.Text{Content: id}},
			}, behavior.RovingItem{
				Current:  func() bool { return f.selected.Get() == id },
				Disabled: func() bool { return f.disabled.Get()[id] },
				Skip:     func() bool { return f.skipped.Get()[id] },
				Activate: func() { f.activate = append(f.activate, id) },
			})
		}
		children := []core.Node{
			core.View{Role: core.RoleButton, TestID: "before", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "before"}}},
		}
		for _, id := range ids {
			children = append(children, core.Func(func(cx *core.Scope) core.Node { return item(cx, id) }))
		}
		children = append(children,
			core.Show{When: f.extra.Get, Then: func(cx *core.Scope) core.Node { return item(cx, "late") }},
			f.rf.Keys(),
			core.View{Role: core.RoleButton, TestID: "after", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "after"}}},
		)
		return core.View{Style: core.Style{Direction: core.Row}, Children: children}
	}, desktopEnv)
	return f
}

func (f *rovingFixture) set(fn func()) {
	f.app.Post(fn)
	f.app.Settle()
}

func (f *rovingFixture) focused(t *testing.T, id string) {
	t.Helper()
	if !f.app.Find("id:" + id).Focused {
		t.Fatalf("expected %s focused\n%s", id, f.app.Dump())
	}
}

func (f *rovingFixture) stop(t *testing.T, id string) {
	t.Helper()
	f.app.Focus("id:before")
	f.app.Key("tab")
	f.focused(t, id)
}

func TestRovingFocusBothAxesAndRemember(t *testing.T) {
	// The zero Axis takes all four arrows.
	f := startRoving(t, behavior.RovingOptions{Remember: true}, "a", "b", "c")
	f.set(func() { f.selected.Set("b") })
	f.stop(t, "b") // before the focus has been in the group, Current picks the stop
	f.app.Key("down")
	f.focused(t, "c")
	f.app.Key("left")
	f.focused(t, "b")
	f.app.Key("up")
	f.focused(t, "a")
	f.app.Key("right")
	f.focused(t, "b")
	f.app.Key("right")
	f.focused(t, "c")
	// Remember: the item focused last keeps the stop over Current.
	f.stop(t, "c")
	f.set(func() {
		if !f.rf.Remember(f.refs["a"]) {
			t.Error("Remember(a) = false")
		}
	})
	f.stop(t, "a")

	// Without Remember the current item takes the stop back.
	g := startRoving(t, behavior.RovingOptions{}, "a", "b", "c")
	g.set(func() { g.selected.Set("a") })
	g.stop(t, "a")
	g.app.Key("right")
	g.focused(t, "b")
	g.stop(t, "a")
	if g.set(func() {
		if g.rf.Remember(g.refs["b"]) {
			t.Error("Remember without RovingOptions.Remember = true")
		}
	}); !slices.Equal(g.activate, []string{"b"}) {
		t.Fatalf("activations = %v", g.activate)
	}
}

func TestRovingFocusPreferredClaimsAndCheck(t *testing.T) {
	outside := "c" // read untracked: Check finds the stop again
	var refs map[string]*core.Ref
	g := startRoving(t, behavior.RovingOptions{
		Preferred: func(ref *core.Ref) bool { return refs != nil && ref == refs[outside] },
	}, "a", "b", "c")
	refs = g.refs
	g.set(g.rf.Check)
	g.stop(t, "c")
	outside = "b"
	g.set(g.rf.Check)
	g.stop(t, "b") // without Remember the preferred item takes the stop back
}

func TestRovingFocusClaims(t *testing.T) {
	var refs map[string]*core.Ref
	g := startRoving(t, behavior.RovingOptions{
		Claims: func(ref *core.Ref) bool { return refs != nil && (ref == refs["b"] || ref == refs["c"]) },
	}, "a", "b", "c")
	refs = g.refs
	g.set(func() {
		g.rf.Check()
		g.disabled.Set(map[string]bool{"b": true})
	})
	g.stop(t, "c") // the first enabled item claiming the stop
	g.set(func() { g.disabled.Set(map[string]bool{"b": true, "c": true}) })
	g.stop(t, "a") // none claims it enabled: the first enabled item
	g.set(func() { g.disabled.Set(map[string]bool{"a": true, "b": true, "c": true}) })
	if g.app.Find("id:a").Props.Focusable || g.app.Find("id:c").Props.Focusable {
		t.Fatal("disabled items are no stop without FocusableWhenDisabled")
	}
}

func TestRovingFocusDisabledItemsStayFocusable(t *testing.T) {
	f := startRoving(t, behavior.RovingOptions{FocusableWhenDisabled: true, HomeKeys: true}, "a", "b", "c", "d")
	f.set(func() { f.disabled.Set(map[string]bool{"a": true, "c": true}) })
	f.stop(t, "b") // an enabled item wins the stop over the disabled first one
	f.app.Key("right")
	f.focused(t, "c") // reachable, not activated
	f.app.Key("home")
	f.focused(t, "a")
	if !slices.Equal(f.activate, []string{}) && !slices.Equal(f.activate, nil) {
		t.Fatalf("disabled items activated: %v", f.activate)
	}
	f.app.Key("end")
	f.focused(t, "d")
	if !slices.Equal(f.activate, []string{"d"}) {
		t.Fatalf("activations = %v", f.activate)
	}
	f.set(func() { f.disabled.Set(map[string]bool{"a": true, "b": true, "c": true, "d": true}) })
	f.stop(t, "a") // every item disabled: one still takes the stop
	f.set(func() {
		if !f.rf.Focus(f.refs["c"]) {
			t.Error("Focus on a disabled reachable item = false")
		}
	})
	f.focused(t, "c")
}

func TestRovingFocusSkipAndCustomMove(t *testing.T) {
	// Move jumps two items, landing on "late" once it renders.
	order := []string{"a", "b", "c", "late"}
	var g *rovingFixture
	g = startRoving(t, behavior.RovingOptions{
		Move: func(k behavior.RovingKey) *core.Ref {
			if k.Key != "right" || k.From == nil {
				return nil
			}
			at := slices.IndexFunc(order, func(id string) bool { return g.refs[id] == k.From })
			return g.refs[order[min(at+2, len(order)-1)]]
		},
	}, "a", "b", "c")
	g.stop(t, "a")
	g.app.Key("right")
	g.focused(t, "c")
	g.app.Key("left") // ignored: Move returns nil
	g.focused(t, "c")
	g.app.Key("right") // "late" is not bound yet
	g.focused(t, "c")
	g.set(func() { g.extra.Set(true) })
	g.focused(t, "late")

	// Skipped items stay rendered and out of the group.
	h := startRoving(t, behavior.RovingOptions{}, "a", "b", "c")
	h.set(func() { h.skipped.Set(map[string]bool{"a": true, "b": true}) })
	h.stop(t, "c")
	h.app.Key("left")
	h.focused(t, "c")
	if !h.app.Exists("id:a") || len(h.rf.Items()) != 1 {
		t.Fatal("skipped items stay rendered but out of Items")
	}
}

func TestRovingFocusPendingFocusYieldsToTheUser(t *testing.T) {
	f := startRoving(t, behavior.RovingOptions{}, "a", "b")
	f.stop(t, "a")
	f.set(func() {
		if f.rf.Focus(f.refs["late"]) {
			t.Error("Focus on an item not bound yet = true")
		}
	})
	f.app.Focus("id:after") // the user moves on before it renders
	f.set(func() { f.extra.Set(true) })
	f.focused(t, "after")

	// A request for an item that comes much later has expired.
	g := startRoving(t, behavior.RovingOptions{}, "a", "b")
	g.stop(t, "a")
	g.set(func() { g.rf.Focus(g.refs["late"]) })
	g.app.Advance(2 * time.Second)
	g.set(func() { g.extra.Set(true) })
	g.focused(t, "a")
}

func TestSpatialMoveByLayout(t *testing.T) {
	// Six cards wrap three to a row: Down goes to the card below, Home and
	// End by tree order, and RTL mirrors the rows.
	ids := []string{"a", "b", "c", "d", "e", "f"}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Move: behavior.SpatialMove(behavior.SpatialOptions{})})
		var cards []core.Node
		for _, id := range ids {
			cards = append(cards, rf.Bind(cx, core.View{
				Role: core.RoleButton, TestID: id, OnPress: func(core.PressEvent) {},
				Style:    core.Style{Width: core.Pt(60), Height: core.Pt(40), Margin: core.All(4)},
				Children: []core.Node{core.Text{Content: id}},
			}, behavior.RovingItem{}))
		}
		cards = append(cards, rf.Keys())
		return core.View{Style: core.Style{Width: core.Pt(210), Direction: core.Row, Wrap: core.Wrap}, Children: cards}
	}, desktopEnv)
	app.Key("tab")
	contract.CheckFocus(t, app, "id:a")
	app.Key("down")
	contract.CheckFocus(t, app, "id:d")
	app.Key("right")
	contract.CheckFocus(t, app, "id:e")
	app.Key("up")
	contract.CheckFocus(t, app, "id:b")
	app.Key("up") // nothing above
	contract.CheckFocus(t, app, "id:b")
	app.Key("end")
	contract.CheckFocus(t, app, "id:f")
	app.Key("home")
	contract.CheckFocus(t, app, "id:a")
	checkRTL(t, app, contract.PatternOptions{Items: []string{"id:a", "id:b", "id:c"}})
}

func TestNearestInDirection(t *testing.T) {
	box := func(x, y, w, h core.Points) core.Bounds {
		return core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: w, Height: h}}
	}
	from := box(100, 100, 50, 50)
	cands := []core.Bounds{
		box(300, 100, 50, 50), // 0: far right, straight ahead
		box(170, 180, 50, 50), // 1: near, below the beam
		box(100, 20, 50, 50),  // 2: straight up
		box(20, 110, 50, 30),  // 3: left
		box(110, 300, 20, 20), // 4: down, inside the column
		box(160, 130, 50, 50), // 5: right, overlapping the beam
	}
	cases := []struct {
		dir  behavior.Direction
		want int
	}{
		{behavior.DirectionRight, 5},
		{behavior.DirectionUp, 2},
		{behavior.DirectionLeft, 3},
		{behavior.DirectionDown, 4},
	}
	for _, c := range cases {
		if got := behavior.NearestInDirection(from, cands, c.dir); got != c.want {
			t.Errorf("NearestInDirection(%v) = %d, want %d", c.dir, got, c.want)
		}
	}
	if got := behavior.NearestInDirection(from, cands[:1], behavior.DirectionLeft); got != -1 {
		t.Fatalf("nothing to the left = %d", got)
	}
	// Points: zero-sized rectangles.
	pt := box(0, 0, 0, 0)
	if got := behavior.NearestInDirection(pt, []core.Bounds{box(5, 0, 0, 0), box(-5, 0, 0, 0)}, behavior.DirectionRight); got != 0 {
		t.Fatalf("points = %d", got)
	}
	// Straight ahead beats nearer off-beam candidates.
	if got := behavior.NearestInDirection(from, []core.Bounds{box(160, 200, 20, 20), box(400, 120, 10, 10)}, behavior.DirectionRight); got != 1 {
		t.Fatalf("beam = %d", got)
	}
}

// checkRTL runs contract.CheckRTL headless: a platform's window keeps its
// layout direction when the test switches the environment.
func checkRTL(t *testing.T, app *nsgotest.App, opts contract.PatternOptions) {
	t.Helper()
	if nsgotest.Target() == "" {
		contract.CheckRTL(t, app, opts)
	}
}

type gridMove struct {
	cell  behavior.GridPosition
	from  behavior.GridPosition
	has   bool
	shift bool
	why   behavior.Reason
}

func TestGridFocusPagesCornersShiftAndPress(t *testing.T) {
	var moves []gridMove
	var activated []string
	var grid *behavior.GridFocus
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		grid = behavior.NewGridFocus(cx, behavior.GridOptions{
			PageSize: func() int { return 2 },
			OnMove: func(cell behavior.GridPosition, d behavior.GridMove) {
				moves = append(moves, gridMove{cell, d.From, d.HasFrom, d.Shift, d.Reason})
			},
		})
		var rows []core.Node
		for r := range 5 {
			var cells []core.Node
			for c := range 3 {
				id := string(rune('a'+r)) + string(rune('0'+c))
				cells = append(cells, grid.Bind(cx, core.View{
					Role: core.RoleCell, TestID: id, OnPress: func(core.PressEvent) {},
					Children: []core.Node{core.Text{Content: id}},
				}, behavior.GridCell{Row: r, Col: c, Activate: func() { activated = append(activated, id) }}))
			}
			rows = append(rows, core.View{Role: core.RoleRow, Style: core.Style{Direction: core.Row}, Children: cells})
		}
		rows = append(rows, grid.Keys())
		return core.View{Role: core.RoleGrid, Children: rows}
	}, desktopEnv)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:a0")
	app.Key("right")
	contract.CheckFocus(t, app, "id:a1")
	app.Key("pagedown")
	contract.CheckFocus(t, app, "id:c1")
	app.Key("pagedown")
	contract.CheckFocus(t, app, "id:e1")
	app.Key("pagedown") // the last row already
	contract.CheckFocus(t, app, "id:e1")
	app.Key("pageup")
	contract.CheckFocus(t, app, "id:c1")
	app.Key("mod+end")
	contract.CheckFocus(t, app, "id:e2")
	app.Key("mod+home")
	contract.CheckFocus(t, app, "id:a0")
	app.Key("shift+down")
	contract.CheckFocus(t, app, "id:b0")
	app.Key("shift+right")
	contract.CheckFocus(t, app, "id:b1")
	last := moves[len(moves)-1]
	if last.cell != (behavior.GridPosition{Row: 1, Col: 1}) || last.from != (behavior.GridPosition{Row: 1, Col: 0}) || !last.has || !last.shift || last.why != behavior.ReasonListNavigation {
		t.Fatalf("shift move = %+v", last)
	}
	if moves[0].shift || moves[0].from != (behavior.GridPosition{}) || !moves[0].has {
		t.Fatalf("first move = %+v", moves[0])
	}

	// A press, with Shift as a pointer range extends, focuses the cell.
	n := len(activated)
	app.PressWith("id:d2", core.Modifiers{Shift: true})
	contract.CheckFocus(t, app, "id:d2")
	last = moves[len(moves)-1]
	if last.cell != (behavior.GridPosition{Row: 3, Col: 2}) || !last.shift || last.why != behavior.ReasonItemPress {
		t.Fatalf("press move = %+v", last)
	}
	if len(activated) != n {
		t.Fatal("a press runs the cell's own handler, not Activate")
	}
	app.Post(func() { grid.FocusCell(behavior.GridPosition{Row: 4, Col: 0}, false) })
	app.Settle()
	contract.CheckFocus(t, app, "id:e0")
	if last = moves[len(moves)-1]; last.why != behavior.ReasonImperative {
		t.Fatalf("FocusCell move = %+v", last)
	}
	checkRTL(t, app, contract.PatternOptions{Items: []string{"id:e0", "id:e1", "id:e2"}})
}

// A touch presses a cell as a click does.
func TestGridFocusTouch(t *testing.T) {
	var moves []behavior.GridMove
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		grid := behavior.NewGridFocus(cx, behavior.GridOptions{
			OnMove: func(_ behavior.GridPosition, d behavior.GridMove) { moves = append(moves, d) },
		})
		var cells []core.Node
		for c := range 3 {
			id := "c" + itoa(c)
			cells = append(cells, grid.Bind(cx, core.View{
				Role: core.RoleCell, TestID: id, Style: core.Style{Width: core.Pt(40), Height: core.Pt(30)},
				Children: []core.Node{core.Text{Content: id}},
			}, behavior.GridCell{Col: c}))
		}
		return core.View{Role: core.RoleGrid, Children: append(cells, grid.Keys())}
	}, desktopEnv)
	app.Touch("id:c2", core.Point{X: 2, Y: 2}).Lift()
	contract.CheckFocus(t, app, "id:c2")
	if len(moves) != 1 || moves[0].Shift || moves[0].Reason != behavior.ReasonItemPress || moves[0].HasFrom {
		t.Fatalf("tap moves = %+v", moves)
	}
	app.Key("left")
	contract.CheckFocus(t, app, "id:c1")
}

func TestGridFocusRevealsUnrenderedCells(t *testing.T) {
	const rows, visible = 100, 4
	var first *core.Signal[int]
	var revealed []behavior.GridPosition
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		first = core.NewSignal(cx, 0)
		grid := behavior.NewGridFocus(cx, behavior.GridOptions{
			Rows:         func() int { return rows },
			Cols:         func() int { return 2 },
			PageSize:     func() int { return visible },
			CellDisabled: func(p behavior.GridPosition) bool { return p.Row == 50 },
			Reveal: func(p behavior.GridPosition) {
				revealed = append(revealed, p)
				switch f := first.GetUntracked(); {
				case p.Row < f:
					first.Set(p.Row)
				case p.Row >= f+visible:
					first.Set(p.Row - visible + 1)
				}
			},
		})
		window := func() []int {
			var out []int
			for r := first.Get(); r < min(first.Get()+visible, rows); r++ {
				out = append(out, r)
			}
			return out
		}
		return core.View{Role: core.RoleGrid, Children: []core.Node{
			core.Each(window, func(r int) int { return r }, func(cx *core.Scope, r func() int, _ func() int) core.Node {
				row := r()
				var cells []core.Node
				for c := range 2 {
					id := "r" + itoa(row) + "c" + itoa(c)
					cells = append(cells, grid.Bind(cx, core.View{
						Role: core.RoleCell, TestID: id, Focusable: func() bool { return true },
						Children: []core.Node{core.Text{Content: id}},
					}, behavior.GridCell{Row: row, Col: c}))
				}
				return core.View{Role: core.RoleRow, Children: cells}
			}),
			grid.Keys(),
		}}
	}, desktopEnv)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:r0c0")
	for range visible {
		app.Key("down")
	}
	contract.CheckFocus(t, app, "id:r4c0")
	if len(revealed) != 1 || revealed[0] != (behavior.GridPosition{Row: 4}) || first.GetUntracked() != 1 {
		t.Fatalf("revealed %v first %d", revealed, first.GetUntracked())
	}
	app.Key("mod+end")
	contract.CheckFocus(t, app, "id:r99c1")
	app.Key("mod+home")
	contract.CheckFocus(t, app, "id:r0c0")
	// Paging and arrows go through rows not rendered, over the disabled row 50.
	for range 12 {
		app.Key("pagedown")
	}
	contract.CheckFocus(t, app, "id:r48c0")
	app.Key("down")
	app.Key("down")
	contract.CheckFocus(t, app, "id:r51c0")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

func TestKeepFocusThroughARebuild(t *testing.T) {
	var todo, done *core.Signal[[]string]
	refs := map[string]*core.Ref{}
	var cx0 *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx0 = cx
		todo = core.NewSignalFunc(cx, []string{"x", "y", "z"}, slices.Equal[[]string])
		done = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		list := func(name string, items *core.Signal[[]string]) core.Node {
			return core.Each(items.Get, func(s string) string { return s }, func(cx *core.Scope, s func() string, _ func() int) core.Node {
				ref := new(core.Ref)
				refs[name+":"+s()] = ref
				return core.View{Ref: ref, Role: core.RoleButton, TestID: name + "-" + s(), OnPress: func(core.PressEvent) {},
					Children: []core.Node{core.Text{Content: s()}}}
			})
		}
		return core.View{Children: []core.Node{
			list("todo", todo), list("done", done),
			core.View{Role: core.RoleButton, TestID: "other", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "other"}}},
		}}
	}, desktopEnv)
	finish := func(id string) {
		behavior.KeepFocus(cx0, func() *core.Ref { return refs["done:"+id] })
		todo.Set(slices.DeleteFunc(slices.Clone(todo.GetUntracked()), func(s string) bool { return s == id }))
		done.Set(append(slices.Clone(done.GetUntracked()), id))
	}
	// Nothing focused: nothing to keep.
	app.Post(func() { finish("y") })
	app.Settle()
	if app.Find("id:done-y").Focused {
		t.Fatal("KeepFocus focused a view while none had the focus")
	}

	app.Focus("id:todo-x")
	app.Post(func() { finish("x") })
	app.Settle()
	contract.CheckFocus(t, app, "id:done-x")

	// Another item moves, as an agent's press: the focused view outlives
	// the change and keeps the focus.
	app.Post(func() { finish("z") })
	app.Settle()
	contract.CheckFocus(t, app, "id:done-x")
}

// The new view renders later, as after a save: KeepFocus waits for it,
// unless the user moves the focus first.
func TestKeepFocusWaitsAndYieldsToTheUser(t *testing.T) {
	var cx0 *core.Scope
	var showing *core.Signal[string]
	refs := map[string]*core.Ref{"a": new(core.Ref), "b": new(core.Ref), "other": new(core.Ref)}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx0 = cx
		showing = core.NewSignal(cx, "a")
		button := func(id string, ref *core.Ref) core.Node {
			return core.View{Ref: ref, Role: core.RoleButton, TestID: id, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: id}}}
		}
		return core.View{Children: []core.Node{
			button("other", refs["other"]),
			core.Show{When: func() bool { return showing.Get() == "a" }, Then: func(*core.Scope) core.Node { return button("a", refs["a"]) }},
			core.Show{When: func() bool { return showing.Get() == "b" }, Then: func(*core.Scope) core.Node { return button("b", refs["b"]) }},
		}}
	}, desktopEnv)
	save := func(to string) {
		app.Post(func() {
			behavior.KeepFocus(cx0, func() *core.Ref { return refs[to] })
			showing.Set("")
			cx0.AfterFunc(300*time.Millisecond, func() { showing.Set(to) })
		})
		app.Settle()
	}
	app.Focus("id:a")
	save("b")
	app.Advance(400 * time.Millisecond)
	contract.CheckFocus(t, app, "id:b")

	save("a")
	app.Post(refs["other"].Focus) // the focus moves on while it saves
	app.Settle()
	app.Advance(400 * time.Millisecond)
	if app.Find("id:a").Focused {
		t.Fatal("KeepFocus took the focus back from the user")
	}
	contract.CheckFocus(t, app, "id:other")
}

func TestAnnouncePoliteAndAssertive(t *testing.T) {
	var cx0 *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx0 = cx
		return core.View{}
	}, desktopEnv)
	said := func(fn func()) []string {
		n := len(app.Announced)
		app.Post(fn)
		app.Settle()
		return slices.Clone(app.Announced[n:])
	}
	if got := said(func() {
		behavior.Announce(cx0, "3 results", behavior.Polite)
		behavior.Announce(cx0, "2 results", behavior.Polite)
		behavior.Announce(cx0, "", behavior.Polite)
	}); !slices.Equal(got, []string{"2 results"}) {
		t.Fatalf("polite burst = %v", got)
	}
	if got := said(func() {
		behavior.Announce(cx0, "Saving", behavior.Polite)
		behavior.Announce(cx0, "Save failed", behavior.Assertive)
	}); !slices.Equal(got, []string{"Save failed"}) {
		t.Fatalf("assertive drops polite = %v", got)
	}
	if got := said(func() {
		behavior.Announce(cx0, "Moved", behavior.Assertive)
		behavior.Announce(cx0, "Item 2 of 3", behavior.Polite)
	}); !slices.Equal(got, []string{"Moved", "Item 2 of 3"}) {
		t.Fatalf("assertive then polite = %v", got)
	}
}

func TestGridFocusLeavesOutCellsOfSpareRows(t *testing.T) {
	var count *core.Signal[int]
	var grid *behavior.GridFocus
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		count = core.NewSignal(cx, 3)
		grid = behavior.NewGridFocus(cx, behavior.GridOptions{})
		// The list keeps the row it drops in a spare cell, its cell still
		// bound to the grid.
		return core.View{Role: core.RoleGrid, Children: []core.Node{
			core.List{Count: count.Get, Key: func(i int) any { return i }, Style: core.Style{Height: core.Pt(300)},
				Row: func(cx *core.Scope, row core.ListRow) core.Node {
					i := core.Untracked(cx, row.Index)
					id := "r" + itoa(i)
					return grid.Bind(cx, core.View{Role: core.RoleCell, TestID: id, Focusable: func() bool { return true },
						Style: core.Style{Height: core.Pt(30)}, Children: []core.Node{core.Text{Content: id}}}, behavior.GridCell{Row: i})
				}},
			grid.Keys(),
		}}
	}, desktopEnv)
	app.Focus("id:r0")
	app.Post(func() { count.Set(2) })
	app.Settle()
	app.Key("down")
	contract.CheckFocus(t, app, "id:r1")
	app.Key("mod+end")
	contract.CheckFocus(t, app, "id:r1")
	if p, _ := grid.Active(); p.Row != 1 {
		t.Fatalf("the grid moved to the spare row %d", p.Row)
	}
}
