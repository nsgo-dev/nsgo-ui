package behavior_test

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type virtualFixture struct {
	app   *nsgotest.App
	v     *behavior.Virtualizer
	lb    *behavior.Listbox[string]
	count *core.Signal[int]
	ends  int
	picks []string
}

// startVirtual renders count rows of 30 points in a 300 point list, the
// options of a real-focus Listbox kept at their Tab stop.
func startVirtual(t *testing.T, count int) *virtualFixture {
	t.Helper()
	f := &virtualFixture{}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.count = core.NewSignal(cx, count)
		items := func() []behavior.ListItem[string] {
			out := make([]behavior.ListItem[string], f.count.Get())
			for i := range out {
				out[i] = behavior.ListItem[string]{Key: fmt.Sprint("r", i), Label: fmt.Sprint("Row ", i), Disabled: i == 3}
			}
			return out
		}
		f.lb = behavior.NewListbox(cx, behavior.ListboxOptions[string]{
			Items:    items,
			Reveal:   func(i int) { f.v.ScrollToIndex(i, core.ScrollAlignNearest, false) },
			OnSelect: func(key string, _ behavior.Reason) { f.picks = append(f.picks, key) },
			Visible:  func() (int, int) { return f.v.Visible() },
		})
		f.v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
			Count:         f.count.Get,
			Key:           func(i int) any { return fmt.Sprint("r", i) },
			EstimatedSize: 40,
			Keep:          func() []int { return []int{f.lb.StopIndex(), f.lb.HighlightedIndex()} },
			OnEnd:         func() { f.ends++ },
			Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
				key := row.Key.(string)
				id := key
				if row.Kept {
					id += "-kept"
				}
				return f.lb.Item(cx, core.View{
					TestID: id, Label: "Row " + key[1:],
					Style:    core.Style{Height: core.Pt(30)},
					Children: []core.Node{core.Text{Content: key}},
				}, key)
			},
		})
		return core.View{Children: []core.Node{
			core.View{Role: core.RoleButton, TestID: "before", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "before"}}},
			f.v.List(core.List{TestID: "list", Style: core.Style{Height: core.Pt(300)}}),
			f.lb.Keys(),
		}}
	}, desktopEnv)
	return f
}

func TestVirtualizerScrollSizesAndEnd(t *testing.T) {
	f := startVirtual(t, 200)
	if first, last := f.v.Visible(); first != 0 || last != 9 {
		t.Fatalf("visible = %d..%d", first, last)
	}
	if f.app.Exists("id:r100") {
		t.Fatal("row 100 renders before it is near the viewport")
	}
	if !f.v.Measured(2) || f.v.Size(2) != 30 || f.v.Measured(150) || f.v.Size(150) != 40 {
		t.Fatalf("sizes: measured(2)=%v %v, measured(150)=%v %v", f.v.Measured(2), f.v.Size(2), f.v.Measured(150), f.v.Size(150))
	}
	if f.ends != 0 {
		t.Fatalf("OnEnd ran at the start of a long list")
	}
	f.app.Post(func() { f.v.ScrollToIndex(100, core.ScrollAlignStart, false) })
	f.app.Settle()
	if first, _ := f.v.Visible(); first != 100 || !f.app.Exists("id:r100") {
		t.Fatalf("start: first = %d", first)
	}
	f.app.Post(func() { f.v.ScrollToIndex(105, core.ScrollAlignNearest, false) })
	f.app.Settle()
	if first, _ := f.v.Visible(); first != 100 {
		t.Fatalf("nearest scrolled a row already in view: first = %d", first)
	}
	f.app.Post(func() { f.v.ScrollToIndex(150, core.ScrollAlignCenter, false) })
	f.app.Settle()
	if first, last := f.v.Visible(); first > 150 || last < 150 || first < 140 {
		t.Fatalf("center: %d..%d", first, last)
	}
	f.app.Post(func() { f.v.ScrollToIndex(199, core.ScrollAlignEnd, false) })
	f.app.Settle()
	if _, last := f.v.Visible(); last != 199 || f.ends != 1 {
		t.Fatalf("end: last = %d, ends = %d", last, f.ends)
	}
	// More rows: OnEnd runs again only when the count changed.
	f.app.Post(func() { f.count.Set(220) })
	f.app.Settle()
	f.app.Post(func() { f.v.ScrollToIndex(219, core.ScrollAlignEnd, false) })
	f.app.Settle()
	if f.ends != 2 {
		t.Fatalf("ends = %d after loading more", f.ends)
	}
	if got := f.v.TotalSize(); got <= 220*30 || got > 220*40 {
		t.Fatalf("total size = %v", got)
	}
}

func TestVirtualizerKeepsTheStopAndFollowsTheKeys(t *testing.T) {
	f := startVirtual(t, 200)
	// The keys move through rows that are not rendered.
	f.set(func() { f.lb.Focus("r1") })
	contract.CheckFocus(t, f.app, "id:r1")
	f.app.Key("down")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:r4") // row 3 is disabled
	f.app.Key("end")
	contract.CheckFocus(t, f.app, "id:r199")
	f.app.Key("pageup")
	contract.CheckFocus(t, f.app, "id:r189")
	f.app.Key("home")
	contract.CheckFocus(t, f.app, "id:r0")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:r1")

	// Scrolled away from the focus left on row 1, the stop stays rendered,
	// and focusing it scrolls back to it, moving the focus from its kept
	// copy to the list's.
	f.app.Focus("id:before")
	f.app.Post(func() { f.v.ScrollToIndex(120, core.ScrollAlignStart, false) })
	f.app.Settle()
	if f.app.Exists("id:r1") || len(f.app.QueryMounted("id:r1-kept")) != 1 {
		t.Fatalf("row 1 is not kept out of the window\n%s", f.app.Dump())
	}
	f.set(func() { f.lb.Focus("r1") })
	contract.CheckFocus(t, f.app, "id:r1")
	if len(f.app.QueryMounted("id:r1-kept")) != 0 {
		t.Fatal("a stop in view needs no kept copy")
	}
	// Tab enters at the first option in view while the stop is not.
	f.app.Focus("id:before")
	f.app.Post(func() { f.v.ScrollToIndex(120, core.ScrollAlignStart, false) })
	f.app.Settle()
	f.app.Key("tab")
	contract.CheckFocus(t, f.app, "id:r120")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:r121")
	f.app.Key("enter")
	if len(f.picks) != 1 || f.picks[0] != "r121" {
		t.Fatalf("picks = %v", f.picks)
	}
}
func (f *virtualFixture) set(fn func()) {
	f.app.Post(fn)
	f.app.Settle()
}

func TestVirtualizerKeptRowsFollowTheirKeys(t *testing.T) {
	var keys *core.Signal[int]
	var v *behavior.Virtualizer
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		// keys is the first key: the rows are keys, keys+1, ...
		keys = core.NewSignal(cx, 0)
		v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
			Count: func() int { return 200 },
			Key:   func(i int) any { return fmt.Sprint("k", keys.Get()+i) },
			Keep:  func() []int { return []int{1} },
			Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
				id := row.Key.(string)
				if row.Kept {
					id += "-kept"
				}
				return core.View{TestID: id, Style: core.Style{Height: core.Pt(30)}}
			},
		})
		return v.List(core.List{Style: core.Style{Height: core.Pt(300)}})
	}, desktopEnv)
	app.Post(func() { v.ScrollToIndex(120, core.ScrollAlignStart, false) })
	app.Settle()
	if len(app.QueryMounted("id:k1-kept")) != 1 {
		t.Fatalf("row 1 is not kept\n%s", app.Dump())
	}
	// A row comes in above the kept index: the kept copy shows the row
	// now at that index.
	app.Post(func() { keys.Set(5) })
	app.Settle()
	if len(app.QueryMounted("id:k1-kept")) != 0 || len(app.QueryMounted("id:k6-kept")) != 1 {
		t.Fatalf("the kept copy did not follow its index to another row\n%s", app.Dump())
	}
}

func TestVirtualizerNoReuseChurnWarningAndTypedRecycling(t *testing.T) {
	// 1. Default mode (no RowType): multi-view rows scroll without triggering
	// core.List's Dynamic reuse-churn warning.
	var buf bytes.Buffer
	oldOut := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(oldOut)

	var v *behavior.Virtualizer
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
			Count:         func() int { return 100 },
			Key:           func(i int) any { return fmt.Sprintf("k-%d", i) },
			EstimatedSize: 50,
			Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
				k := row.Key.(string)
				return core.View{
					TestID: k,
					Style:  core.Style{Height: core.Pt(50)},
					Children: []core.Node{
						core.View{}, core.View{}, core.View{},
						core.Text{Content: k},
					},
				}
			},
		})
		return v.List(core.List{TestID: "default-list", Style: core.Style{Height: core.Pt(200)}})
	}, desktopEnv)

	for _, idx := range []int{20, 40, 60, 80, 99, 0} {
		app.Post(func() { v.ScrollToIndex(idx, core.ScrollAlignStart, false) })
		app.Settle()
		if !app.Exists(fmt.Sprintf("id:k-%d", idx)) {
			t.Fatalf("scrolled row k-%d not mounted", idx)
		}
	}
	if out := buf.String(); strings.Contains(out, "while reusing") {
		t.Fatalf("unexpected core.List reuse-churn warning: %q", out)
	}

	// 2. Explicit RowType: spare cells recycle in place by row kind with
	// bounded cell creation, reactive updates, and no reuse-churn warning.
	buf.Reset()
	built := map[any]int{}
	kindOf := func(i int) any {
		if i%5 == 0 {
			return "header"
		}
		return "item"
	}
	var tv *behavior.Virtualizer
	app2 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		tv = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
			Count:         func() int { return 200 },
			Key:           func(i int) any { return fmt.Sprintf("t-%d", i) },
			RowType:       kindOf,
			EstimatedSize: 50,
			Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
				rt := kindOf(core.Untracked(cx, row.Index))
				built[rt]++
				return core.View{
					Style: core.Style{Height: core.Pt(50)},
					Children: []core.Node{
						core.View{}, core.View{}, core.View{},
						core.Text{ContentFunc: func() string { return fmt.Sprintf("%v-%d", rt, row.Index()) }},
					},
				}
			},
		})
		return tv.List(core.List{TestID: "typed-list", Style: core.Style{Height: core.Pt(200)}})
	}, desktopEnv)

	for idx := 15; idx <= 150; idx += 15 {
		app2.Post(func() { tv.ScrollToIndex(idx, core.ScrollAlignStart, false) })
		app2.Settle()
	}
	if !app2.Exists("text:header-150") || !tv.Measured(150) || tv.Size(150) != 50 {
		t.Fatalf("typed row 150 missing or unmeasured: exists=%v measured=%v size=%v", app2.Exists("text:header-150"), tv.Measured(150), tv.Size(150))
	}
	if built["header"] > 8 || built["item"] > 24 {
		t.Fatalf("expected typed cell reuse, built=%v", built)
	}
	if out := buf.String(); strings.Contains(out, "while reusing") {
		t.Fatalf("unexpected core.List reuse-churn warning in typed list: %q", out)
	}
}
