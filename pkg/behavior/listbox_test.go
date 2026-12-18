package behavior_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var fruit = []behavior.ListItem[string]{
	{Key: "apple", Label: "Apple", Group: "Pome"},
	{Key: "pear", Label: "Pear", Group: "Pome"},
	{Key: "sep", Separator: true},
	{Key: "cherry", Label: "Cherry", Group: "Drupe", Keywords: []string{"sour"}},
	{Key: "creme", Label: "Crème Peach", Group: "Drupe", Disabled: true},
	{Key: "plum", Label: "Plum", Group: "Drupe"},
}

// rowsOf renders rows as "group:", "-" and option keys.
func rowsOf(rows []behavior.ListRow[string]) []string {
	var out []string
	for _, r := range rows {
		switch r.Kind {
		case behavior.ListRowGroup:
			out = append(out, r.Label+":")
		case behavior.ListRowSeparator:
			out = append(out, "-")
		default:
			out = append(out, r.Key)
		}
	}
	return out
}

func TestListRowsFilterGroupsAndSeparators(t *testing.T) {
	for _, c := range []struct {
		query string
		mode  behavior.FilterMode
		score func(string, string) float64
		want  []string
	}{
		{"", behavior.FilterContains, nil, []string{"Pome:", "apple", "pear", "-", "Drupe:", "cherry", "creme", "plum"}},
		// Accent- and case-insensitive; the separator only stands between options.
		{"CREME", behavior.FilterContains, nil, []string{"Drupe:", "creme"}},
		{"p", behavior.FilterContains, nil, []string{"Pome:", "apple", "pear", "-", "Drupe:", "creme", "plum"}},
		{"p", behavior.FilterStartsWith, nil, []string{"Pome:", "pear", "-", "Drupe:", "creme", "plum"}},
		{"sour", behavior.FilterContains, nil, []string{"Drupe:", "cherry"}},
		{"zzz", behavior.FilterContains, nil, nil},
		// A score ranks options within groups and groups by their best.
		{"pl", behavior.FilterFuzzy, nil, []string{"Drupe:", "plum", "Pome:", "apple"}},
		{"x", behavior.FilterContains, func(q, label string) float64 {
			return map[string]float64{"Pear": 0.9, "Cherry": 0.5, "Plum": 0.7}[label]
		}, []string{"Pome:", "pear", "Drupe:", "plum", "cherry"}},
	} {
		got := rowsOf(behavior.ListRows(fruit, c.query, c.mode, c.score))
		if !slices.Equal(got, c.want) {
			t.Errorf("ListRows(%q, %d) = %v, want %v", c.query, c.mode, got, c.want)
		}
	}
	rows := behavior.ListRows(fruit, "pea", behavior.FilterContains, nil)
	for _, r := range rows {
		if r.Key == "creme" {
			if segs := text.MatchSegments(r.Label, r.Matches); len(segs) != 3 || segs[1].Text != "Pea" || !segs[1].Match {
				t.Errorf("creme segments = %+v", segs)
			}
		}
	}
	// Separators at the edges or twice in a row are dropped.
	items := []behavior.ListItem[string]{{Key: "s0", Separator: true}, {Key: "a", Label: "A"}, {Key: "s1", Separator: true},
		{Key: "s2", Separator: true}, {Key: "b", Label: "B"}, {Key: "s3", Separator: true}}
	if got := rowsOf(behavior.ListRows(items, "", 0, nil)); !slices.Equal(got, []string{"a", "-", "b"}) {
		t.Errorf("separators = %v", got)
	}
}

type listFixture struct {
	app       *nsgotest.App
	lb        *behavior.Listbox[string]
	items     *core.Signal[[]behavior.ListItem[string]]
	query     *core.Signal[string]
	selected  *core.Signal[string]
	highlight []string
	reasons   []behavior.Reason
	picks     []string
	ends      int
}

func (f *listFixture) focus(t *testing.T, key string) {
	t.Helper()
	f.set(func() { f.lb.Focus(key) })
	contract.CheckFocus(t, f.app, "id:"+key)
}

func (f *listFixture) set(fn func()) {
	f.app.Post(fn)
	f.app.Settle()
}

func startListbox(t *testing.T, opts behavior.ListboxOptions[string]) *listFixture {
	t.Helper()
	f := &listFixture{}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.items = core.NewSignalFunc(cx, fruit, func(a, b []behavior.ListItem[string]) bool { return false })
		f.query = core.NewSignal(cx, "")
		f.selected = core.NewSignal(cx, "")
		opts.Items = f.items.Get
		opts.Query = f.query.Get
		opts.OnHighlight = func(key string, index int) {
			f.highlight = append(f.highlight, fmt.Sprintf("%s@%d", key, index))
			f.reasons = append(f.reasons, f.lb.Reason())
		}
		opts.OnSelect = func(key string, reason behavior.Reason) {
			f.picks = append(f.picks, key+":"+reason.String())
			f.selected.Set(key)
		}
		opts.OnEnd = func() { f.ends++ }
		f.lb = behavior.NewListbox(cx, opts)
		list := core.View{Role: core.RoleListbox, Label: "Fruit", TestID: "list", Children: []core.Node{
			core.Each(f.lb.Rows, func(r behavior.ListRow[string]) string { return fmt.Sprint(r.Kind, r.Key, r.Label) },
				func(cx *core.Scope, r func() behavior.ListRow[string], _ func() int) core.Node {
					row := r()
					switch row.Kind {
					case behavior.ListRowGroup:
						return core.Text{Content: row.Label}
					case behavior.ListRowSeparator:
						return core.View{Style: core.Style{Height: core.Pt(1)}}
					}
					return f.lb.Item(cx, core.View{
						TestID:   row.Key,
						Label:    row.Label,
						Selected: func() bool { return f.selected.Get() == row.Key },
						Style:    core.Style{Height: core.Pt(20)},
						Children: []core.Node{core.Text{Content: row.Label}},
					}, row.Key)
				}),
			f.lb.Keys(),
		}}
		children := []core.Node{core.View{Role: core.RoleButton, TestID: "before", OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: "before"}}}}
		if opts.Focus == behavior.ListFocusVirtual {
			children = append(children, f.lb.HostInput(cx, core.Input{
				TestID: "input", Label: "Search",
				Value: f.query.Get, OnChange: f.query.Set,
			}))
		}
		return core.View{Children: append(children, list)}
	}, desktopEnv)
	return f
}

func TestListboxRealFocus(t *testing.T) {
	f := startListbox(t, behavior.ListboxOptions[string]{})
	contract.CheckPattern(t, f.app, contract.PatternListbox, contract.PatternOptions{
		Selector: "id:list",
		Items:    []string{"id:apple", "id:pear", "id:cherry", "id:creme", "id:plum"},
		Disabled: []string{"id:creme"},
	})
	if got := f.picks[len(f.picks)-1]; got != "apple:itemPress" {
		t.Fatalf("pick = %s", got)
	}
	// Tab comes back to the option focused last.
	f.focus(t, "pear")
	f.app.Key("tab")
	f.app.Key("shift+tab")
	contract.CheckFocus(t, f.app, "id:pear")
	// The arrows skip the disabled option and stop at the ends.
	f.focus(t, "cherry")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:plum")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:plum")
	if f.ends != 1 {
		t.Fatalf("OnEnd ran %d times, want once per row count", f.ends)
	}
	f.app.Key("pageup")
	contract.CheckFocus(t, f.app, "id:apple")
	f.app.Key("end")
	contract.CheckFocus(t, f.app, "id:plum")
	// Typeahead.
	f.app.Key("c")
	contract.CheckFocus(t, f.app, "id:cherry")
	// Enter on the focused option presses it.
	f.highlight, f.reasons = nil, nil
	f.app.Key("enter")
	if got := f.picks[len(f.picks)-1]; got != "cherry:itemPress" || !f.app.Find("id:cherry").Props.Selected {
		t.Fatalf("enter picked %v", f.picks)
	}
	f.app.Key("up")
	if !slices.Equal(f.highlight, []string{"pear@2"}) || f.reasons[0] != behavior.ReasonListNavigation {
		t.Fatalf("highlight %v %v", f.highlight, f.reasons)
	}
	// Filtering drops the focused option: the highlight clears.
	f.set(func() { f.query.Set("plum") })
	if k, ok := f.lb.Highlighted(); ok {
		t.Fatalf("highlight %q kept after it was filtered out", k)
	}
	if got := f.lb.StopIndex(); got != 1 {
		t.Fatalf("StopIndex = %d", got)
	}
}

func TestListboxLoopAndDisabledReachable(t *testing.T) {
	f := startListbox(t, behavior.ListboxOptions[string]{Loop: true, FocusableWhenDisabled: true})
	f.focus(t, "plum")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:apple")
	f.app.Key("up")
	contract.CheckFocus(t, f.app, "id:plum")
	f.app.Key("up")
	contract.CheckFocus(t, f.app, "id:creme") // reachable, but not picked
	f.app.Key("enter")
	f.app.Press("id:creme")
	if len(f.picks) != 0 || f.app.Find("id:creme").Props.Selected {
		t.Fatalf("disabled option picked: %v", f.picks)
	}
	if f.app.Find("id:creme").Props.Disabled {
		t.Fatal("a reachable disabled option stays enabled for the platform")
	}
}

func TestListboxVirtualFocus(t *testing.T) {
	f := startListbox(t, behavior.ListboxOptions[string]{Focus: behavior.ListFocusVirtual, AutoHighlight: true, Loop: true, Announce: true})
	if k, _ := f.lb.Highlighted(); k != "apple" {
		t.Fatalf("auto highlight = %q", k)
	}
	f.app.Focus("id:input")
	f.app.Key("down")
	f.app.Key("down")
	contract.CheckFocus(t, f.app, "id:input")
	if !f.lb.IsHighlighted("cherry") {
		t.Fatal("cherry is not highlighted")
	}
	contract.Announced(t, f.app, "Pear", "Cherry")
	f.app.Key("enter")
	if got := f.picks; !slices.Equal(got, []string{"cherry:select"}) {
		t.Fatalf("picks = %v", got)
	}
	// Typing filters and highlights the first match.
	f.app.Type("id:input", "plu")
	if k, _ := f.lb.Highlighted(); k != "plum" || f.lb.Reason() != behavior.ReasonInputChange {
		t.Fatalf("highlight after typing = %q (%v)", k, f.lb.Reason())
	}
	if f.app.Exists("id:apple") {
		t.Fatal("apple should be filtered out")
	}
	f.app.Clear("id:input")
	// The pointer highlights what it rests on, but not a disabled option.
	f.app.Hover("id:pear")
	if k, _ := f.lb.Highlighted(); k != "pear" || f.lb.Reason() != behavior.ReasonHover {
		t.Fatalf("hover highlight = %q", k)
	}
	f.app.Hover("id:creme")
	if k, _ := f.lb.Highlighted(); k != "pear" {
		t.Fatalf("hover highlighted the disabled option: %q", k)
	}
	f.app.Press("id:plum")
	if got := f.picks[len(f.picks)-1]; got != "plum:itemPress" {
		t.Fatalf("press picked %v", f.picks)
	}
	contract.CheckFocus(t, f.app, "id:input")
	// Home and End stay the caret's in the input; Up from the first loops.
	f.app.Key("home")
	if k, _ := f.lb.Highlighted(); k != "plum" {
		t.Fatalf("home moved the highlight to %q", k)
	}
	f.set(func() { f.lb.Highlight("apple", behavior.ReasonProgrammatic) })
	f.app.Key("up")
	if k, _ := f.lb.Highlighted(); k != "plum" {
		t.Fatalf("loop up = %q", k)
	}
}

func TestListboxControlledHighlight(t *testing.T) {
	var app *nsgotest.App
	var lb *behavior.Listbox[string]
	var stored *core.Signal[string]
	refuse := false
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		stored = core.NewSignal(cx, "pear")
		lb = behavior.NewListbox(cx, behavior.ListboxOptions[string]{
			Items:       func() []behavior.ListItem[string] { return fruit },
			Focus:       behavior.ListFocusVirtual,
			Highlighted: func() (string, bool) { return stored.Get(), stored.Get() != "" },
			OnHighlight: func(key string, _ int) {
				if !refuse {
					stored.Set(key)
				}
			},
		})
		return core.View{Children: []core.Node{
			lb.Host(cx, core.View{Role: core.RoleListbox, TestID: "list", Label: "Fruit", OnPress: func(core.PressEvent) {}, Style: core.Style{Height: core.Pt(40)}}),
			lb.Keys(),
		}}
	}, desktopEnv)
	app.Focus("id:list")
	app.Key("down")
	if stored.GetUntracked() != "cherry" {
		t.Fatalf("controlled highlight = %q", stored.GetUntracked())
	}
	refuse = true
	app.Key("down")
	if k, _ := lb.Highlighted(); k != "cherry" {
		t.Fatalf("a refused highlight moved to %q", k)
	}
	app.Key("end") // a list host takes Home and End
	refuse = false
	app.Key("end")
	if k, _ := lb.Highlighted(); k != "plum" {
		t.Fatalf("end = %q", k)
	}
}

func TestListboxHorizontalMirrorsAndHostTypeahead(t *testing.T) {
	var lb *behavior.Listbox[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		lb = behavior.NewListbox(cx, behavior.ListboxOptions[string]{
			Items:      func() []behavior.ListItem[string] { return fruit },
			Focus:      behavior.ListFocusVirtual,
			Horizontal: true,
		})
		return core.View{Children: []core.Node{
			lb.Host(cx, core.View{Role: core.RoleListbox, TestID: "list", Label: "Fruit", OnPress: func(core.PressEvent) {}, Style: core.Style{Height: core.Pt(40)}}),
			lb.Keys(),
		}}
	}, desktopEnv)
	app.Focus("id:list")
	app.Key("right")
	app.Key("right")
	if k, _ := lb.Highlighted(); k != "pear" {
		t.Fatalf("right = %q", k)
	}
	app.Key("down")
	if k, _ := lb.Highlighted(); k != "pear" {
		t.Fatalf("down moved a horizontal list to %q", k)
	}
	app.Key("p")
	app.Key("l")
	if k, _ := lb.Highlighted(); k != "plum" || lb.Reason() != behavior.ReasonListNavigation {
		t.Fatalf("typeahead on the host = %q", k)
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Key("right")
	if k, _ := lb.Highlighted(); k != "cherry" {
		t.Fatalf("right in RTL = %q, want the previous option", k)
	}
}
