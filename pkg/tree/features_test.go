package tree_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// paths is the data the data-driven trees render: src holds a.go, b.go and
// the ui folder, docs holds readme.md, and go.mod is a top-level leaf.
var paths = behavior.TreeFromPaths([]string{"src/a.go", "src/b.go", "src/ui/view.go", "docs/readme.md", "go.mod"}, "/")

// row renders a data item with a toggle, a check box and its label, and its
// children after the row.
func row(d tree.ItemData[string]) core.View {
	k := d.Item.Key
	children := []core.Node{core.View{TestID: k + "-row", Style: core.Style{Height: core.Pt(30), Direction: core.Row}, Children: []core.Node{
		tree.Toggle{View: core.View{TestID: k + "-toggle", Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}},
		tree.ItemCheckbox{View: core.View{TestID: k + "-check", Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}},
		core.Text{Content: d.Item.Label},
	}}}
	if d.Group != nil {
		children = append(children, d.Group)
	}
	return core.View{TestID: k, Class: "data-current:opacity-50 data-failed:opacity-25 data-error:opacity-75", Children: children}
}

// dataTree renders root over paths, labelled "Files".
func dataTree(root tree.Root[string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		root.View.Label = "Files"
		root.View.TestID = "tree"
		if root.Items == nil {
			root.Items = paths
		}
		root.RenderItem = row
		return root
	}
}

func snapshot(app *nsgotest.App, bridge *agent.Bridge, label string) agent.Component {
	var out agent.Component
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Label == label {
				out = c
			}
		}
	})
	app.Settle()
	return out
}

func act(t *testing.T, app *nsgotest.App, bridge *agent.Bridge, steps ...agent.Step) agent.ActResult {
	t.Helper()
	var res agent.ActResult
	app.Post(func() { res = bridge.Act(context.Background(), steps) })
	app.Settle()
	return res
}

func TestDataItemsFromPaths(t *testing.T) {
	app := nsgotest.Start(t, dataTree(tree.Root[string]{}), contract.Desktop)
	src := app.Find("id:src").Props
	if src.Role != core.RoleTreeItem || src.Label != "src" || !src.Expandable || src.Expanded {
		t.Fatalf("src props = %+v", src)
	}
	if app.Find("id:go.mod").Props.Expandable {
		t.Fatal("go.mod is a leaf")
	}
	app.Press("id:src-toggle")
	if !shown(app, "src/a.go", "src/ui") || app.Find("id:src/ui").Props.Level != 2 {
		t.Fatal("the toggle should show src's children on level 2")
	}
	app.Key("tab")
	app.Key("down")
	contract.CheckFocus(t, app, "id:src/a.go")
}

func TestCheckLeafStrategyCascades(t *testing.T) {
	var (
		checked []string
		changes []string
	)
	app := nsgotest.Start(t, dataTree(tree.Root[string]{
		Checkable:       true,
		DefaultExpanded: []string{"src"},
		OnCheckedChange: func(v []string, d *primitive.Details) {
			checked = v
			changes = append(changes, fmt.Sprintf("%v %s", v, d.Reason))
		},
	}), contract.Desktop)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:src")
	app.Key("space")
	if want := []string{"src/a.go", "src/b.go", "src/ui/view.go"}; !slices.Equal(checked, want) {
		t.Fatalf("Space on src checked %v, want %v", checked, want)
	}
	if p := app.Find("id:src").Props; !p.Checked || p.Indeterminate {
		t.Fatalf("src props = %+v", p)
	}
	if !app.Find("id:src/ui").Props.Checked {
		t.Fatal("src/ui should be checked with its leaves")
	}
	app.Key("down")
	if !app.Find("id:src/a.go").Props.Selected || app.Find("id:src/a.go").Props.Checked != true {
		t.Fatal("the single selection follows the focus, apart from the checks")
	}
	app.Key("space")
	if want := []string{"src/b.go", "src/ui/view.go"}; !slices.Equal(checked, want) {
		t.Fatalf("unchecking a.go: %v", checked)
	}
	if p := app.Find("id:src").Props; p.Checked || !p.Indeterminate {
		t.Fatalf("src should be mixed: %+v", p)
	}

	// The check box checks with a press, and screen readers skip it.
	if p := app.Find("id:src/a.go-check").Props; !p.ElementsHidden || !p.NoFocus {
		t.Fatalf("check box props = %+v", p)
	}
	app.Press("id:src/a.go-check")
	if !app.Find("id:src").Props.Checked || len(checked) != 3 {
		t.Fatalf("pressing the check box: %v", checked)
	}
	if !slices.Equal(changes[:2], []string{"[src/a.go src/b.go src/ui/view.go] keyboard", "[src/b.go src/ui/view.go] keyboard"}) ||
		changes[2] != "[src/a.go src/b.go src/ui/view.go] itemPress" {
		t.Fatalf("changes = %v", changes)
	}
}

func TestCheckStrategies(t *testing.T) {
	for _, tc := range []struct {
		strategy behavior.TreeCheckStrategy
		src, a   []string
	}{
		{behavior.TreeCheckLeaf, []string{"src/a.go", "src/b.go", "src/ui/view.go"}, []string{"src/b.go", "src/ui/view.go"}},
		{behavior.TreeCheckTrunk, []string{"src"}, []string{"src/b.go", "src/ui"}},
		{behavior.TreeCheckBranch, []string{"src", "src/a.go", "src/b.go", "src/ui", "src/ui/view.go"}, []string{"src/b.go", "src/ui", "src/ui/view.go"}},
		{behavior.TreeCheckIndependent, []string{"src"}, []string{"src", "src/a.go"}},
	} {
		t.Run(fmt.Sprint(tc.strategy), func(t *testing.T) {
			var bridge *agent.Bridge
			app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
				bridge = agent.New(cx, agent.Options{})
				return dataTree(tree.Root[string]{Checkable: true, CheckStrategy: tc.strategy})(cx)
			}, contract.Desktop)
			if res := act(t, app, bridge, agent.Step{Ref: "Files", Action: "check", Args: []any{"src"}}); !res.OK {
				t.Fatalf("check src: %+v", res)
			}
			if got := snapshot(app, bridge, "Files").State["checked"]; fmt.Sprint(got) != fmt.Sprint(tc.src) {
				t.Fatalf("checked = %v, want %v", got, tc.src)
			}
			act(t, app, bridge, agent.Step{Ref: "Files", Action: "check", Args: []any{"src/a.go"}})
			if got := snapshot(app, bridge, "Files").State["checked"]; fmt.Sprint(got) != fmt.Sprint(tc.a) {
				t.Fatalf("then a.go: checked = %v, want %v", got, tc.a)
			}
			if mixed := app.Find("id:src").Props.Indeterminate; mixed == (tc.strategy == behavior.TreeCheckIndependent) {
				t.Fatalf("src mixed = %v", mixed)
			}
		})
	}
}

func TestControlledCheckedAndController(t *testing.T) {
	ctl := tree.NewController[string]()
	if err := ctl.ExpandAll(); !errors.Is(err, primitive.ErrNotMounted) {
		t.Fatalf("before mount: %v", err)
	}
	var (
		checked *core.Signal[[]string]
		veto    bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		checked = core.NewSignalFunc(cx, []string{"go.mod"}, slices.Equal[[]string])
		return dataTree(tree.Root[string]{
			Controller: ctl,
			Checkable:  true,
			Checked:    checked.Get,
			OnCheckedChange: func(v []string, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				checked.Set(v)
			},
		})(cx)
	}, contract.Desktop)

	if !app.Find("id:go.mod").Props.Checked {
		t.Fatal("controlled checked value not shown")
	}
	app.Post(func() {
		if err := ctl.SetChecked([]string{"src/ui/view.go"}); err != nil {
			t.Errorf("SetChecked: %v", err)
		}
	})
	app.Settle()
	if !slices.Equal(checked.GetUntracked(), []string{"src/ui/view.go"}) || !slices.Equal(ctl.Checked(), []string{"src/ui/view.go"}) {
		t.Fatalf("checked = %v", checked.GetUntracked())
	}
	if !app.Find("id:src").Props.Indeterminate {
		t.Fatal("src should be mixed")
	}
	veto = true
	app.Post(func() {
		if err := ctl.SetChecked(nil); !errors.Is(err, primitive.ErrCanceled) {
			t.Errorf("vetoed SetChecked: %v", err)
		}
	})
	app.Settle()
	veto = false

	app.Post(func() {
		if err := ctl.Reveal("src/ui/view.go"); err != nil {
			t.Errorf("Reveal: %v", err)
		}
	})
	app.Settle()
	if !shown(app, "src/ui/view.go") || !slices.Equal(ctl.Expanded(), []string{"src", "src/ui"}) {
		t.Fatalf("Reveal expanded %v", ctl.Expanded())
	}
	app.Post(func() { _ = ctl.ExpandAll() })
	app.Settle()
	if !shown(app, "docs/readme.md", "src/ui/view.go") {
		t.Fatal("ExpandAll did not show every item")
	}
	app.Post(func() { _ = ctl.CollapseAll() })
	app.Settle()
	if app.Exists("id:src/a.go") || app.Exists("id:docs/readme.md") || len(ctl.Expanded()) != 0 {
		t.Fatalf("CollapseAll left %v", ctl.Expanded())
	}
	app.Post(func() {
		if err := ctl.SetValue([]string{"docs"}); err != nil {
			t.Errorf("SetValue: %v", err)
		}
		if err := ctl.Reveal("nope"); err == nil {
			t.Error("revealed an unknown item")
		}
	})
	app.Settle()
	if !app.Find("id:docs").Props.Selected {
		t.Fatal("SetValue did not select docs")
	}
}

// loader is a LoadChildren whose calls wait for the test to answer them.
type loader struct {
	calls   chan string
	answers chan answer
}

type answer struct {
	items []behavior.TreeItem[string]
	err   error
}

func newLoader() *loader {
	return &loader{calls: make(chan string, 8), answers: make(chan answer)}
}

func (l *loader) load(key string, ctx context.Context) ([]behavior.TreeItem[string], error) {
	l.calls <- key
	select {
	case a := <-l.answers:
		return a.items, a.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// answer waits for a call for key and answers it with a.
func (l *loader) answer(t *testing.T, key string, a answer) {
	t.Helper()
	select {
	case got := <-l.calls:
		if got != key {
			t.Fatalf("loaded %q, want %q", got, key)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("%q never loaded", key)
	}
	l.answers <- a
}

func TestLazyChildrenLoadFailAndRetry(t *testing.T) {
	l := newLoader()
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return dataTree(tree.Root[string]{
			Items:        []behavior.TreeItem[string]{{Key: "remote", Label: "Remote"}, {Key: "empty", Label: "Empty"}, {Key: "local", Label: "Local"}},
			HasChildren:  func(k string) bool { return k != "local" },
			LoadChildren: l.load,
		})(cx)
	}, contract.Desktop)

	if !app.Find("id:remote").Props.Expandable || app.Find("id:local").Props.Expandable {
		t.Fatal("remote has children to load, local has none")
	}
	app.Key("tab")
	app.Key("right")
	if p := app.Find("id:remote").Props; !p.Expanded || !p.Busy {
		t.Fatalf("remote should be expanded and loading: %+v", p)
	}
	if got := snapshot(app, bridge, "Files").State["loading"]; fmt.Sprint(got) != "[remote]" {
		t.Fatalf("loading = %v", got)
	}

	l.answer(t, "remote", answer{err: errors.New("offline")})
	app.WaitUntil(2*time.Second, func() bool { return !app.Find("id:remote").Props.Busy })
	if o := app.Find("id:remote").Style.Opacity; o != 0.25 {
		t.Fatalf("failed load lacks its data state: opacity %v", o)
	}
	if got := snapshot(app, bridge, "Files").State["loadFailed"]; fmt.Sprint(got) != "[remote]" {
		t.Fatalf("loadFailed = %v", got)
	}

	// Right on the expanded item that failed tries again.
	app.Key("right")
	if !app.Find("id:remote").Props.Busy {
		t.Fatal("Right should retry")
	}
	l.answer(t, "remote", answer{items: []behavior.TreeItem[string]{{Key: "remote/x", Label: "X"}, {Key: "remote/y", Label: "Y"}}})
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:remote/x") })
	if p := app.Find("id:remote/x").Props; p.Level != 2 || app.Find("id:remote").Props.Busy {
		t.Fatalf("loaded child props = %+v", p)
	}
	app.Key("right")
	contract.CheckFocus(t, app, "id:remote/x")
	// Loaded children may load their own.
	if !app.Find("id:remote/x").Props.Expandable {
		t.Fatal("a loaded child HasChildren reports is expandable")
	}

	// An item that loads no children becomes a leaf; collapsing and
	// expanding again after a failure retries too.
	app.Press("id:empty-toggle")
	l.answer(t, "empty", answer{err: errors.New("offline")})
	app.WaitUntil(2*time.Second, func() bool { return !app.Find("id:empty").Props.Busy })
	app.Press("id:empty-toggle")
	app.Press("id:empty-toggle")
	l.answer(t, "empty", answer{})
	app.WaitUntil(2*time.Second, func() bool { return !app.Find("id:empty").Props.Expandable })
}

func TestCurrentModeNoneActionAndExpandOnPress(t *testing.T) {
	var (
		bridge  *agent.Bridge
		current *core.Signal[string]
		runs    []string
		finish  func(error)
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		current = core.NewSignal(cx, "src/a.go")
		return dataTree(tree.Root[string]{
			Mode:            tree.SelectNone,
			DefaultExpanded: []string{"src"},
			ExpandOnPress:   true,
			Current:         func() (string, bool) { return current.Get(), true },
			OnAction: func(key string, d *primitive.Details, done func(error)) {
				runs = append(runs, fmt.Sprintf("%s %s %s", key, d.Reason, d.Source))
				finish = done
			},
		})(cx)
	}, contract.Desktop)

	if o := app.Find("id:src/a.go").Style.Opacity; o != 0.5 {
		t.Fatalf("current item lacks its data state: opacity %v", o)
	}
	if p := app.Find("id:src/a.go").Props; p.Selected || p.SelectionItem {
		t.Fatalf("items of a tree selecting nothing are not selection items: %+v", p)
	}
	app.Key("tab")
	contract.CheckFocus(t, app, "id:src/a.go")
	info := snapshot(app, bridge, "Files")
	if info.State["current"] != "src/a.go" || slices.Contains(info.Actions, "setValue") || !slices.Contains(info.Actions, "activate") {
		t.Fatalf("snapshot = %+v", info)
	}

	// A press expands the branch and starts the action; until it finishes
	// the item is busy and ignores presses.
	app.Press("id:docs-row")
	if !shown(app, "docs/readme.md") || len(runs) != 1 || !strings.HasPrefix(runs[0], "docs itemPress ") || !app.Find("id:docs").Props.Busy {
		t.Fatalf("press: runs %v", runs)
	}
	app.Press("id:docs-row")
	if !shown(app, "docs/readme.md") || len(runs) != 1 {
		t.Fatal("a pending item ignored no press")
	}
	app.Post(func() { finish(errors.New("denied")) })
	app.Settle()
	if p := app.Find("id:docs").Props; p.Busy || app.Find("id:docs").Style.Opacity != 0.75 {
		t.Fatal("a failed action should leave the error state")
	}
	if got := snapshot(app, bridge, "Files").State["actionFailed"]; fmt.Sprint(got) != "[docs]" {
		t.Fatalf("actionFailed = %v", got)
	}

	// The press focused the item; Enter acts on it from the keyboard.
	contract.CheckFocus(t, app, "id:docs")
	app.Key("enter")
	if runs[len(runs)-1] != "docs itemPress keyboard" {
		t.Fatalf("Enter: runs %v", runs)
	}
	app.Post(func() { finish(nil) })
	app.Settle()

	// An agent's activate waits for the action.
	var res agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Files", Action: "activate", Args: []any{"go.mod"}}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	if res.OK || runs[len(runs)-1] != "go.mod imperative agent" {
		t.Fatalf("activate finished before the action: %+v %v", res, runs)
	}
	app.Post(func() { finish(nil) })
	app.Settle()
	if !res.OK {
		t.Fatalf("activate: %+v", res)
	}

	app.Post(func() { current.Set("go.mod") })
	app.Settle()
	if app.Find("id:go.mod").Style.Opacity != 0.5 || app.Find("id:src/a.go").Style.Opacity == 0.5 {
		t.Fatal("current did not follow")
	}
}

func TestAltArrowsExpandSubtreeAndModASelectsVisible(t *testing.T) {
	var value, expanded []string
	app := nsgotest.Start(t, dataTree(tree.Root[string]{
		Mode:             tree.SelectMultiple,
		OnValueChange:    func(v []string, _ *primitive.Details) { value = v },
		OnExpandedChange: func(v []string, _ *primitive.Details) { expanded = v },
	}), contract.Desktop)
	app.Key("tab")
	app.Key("alt+right")
	if !slices.Equal(expanded, []string{"src", "src/ui"}) || !shown(app, "src/ui/view.go") || app.Exists("id:docs/readme.md") {
		t.Fatalf("Alt+Right expanded %v", expanded)
	}
	app.Key("mod+a")
	if want := []string{"src", "src/a.go", "src/b.go", "src/ui", "src/ui/view.go", "docs", "go.mod"}; !slices.Equal(value, want) {
		t.Fatalf("mod+a selected %v", value)
	}
	app.Key("alt+left")
	if len(expanded) != 0 {
		t.Fatalf("Alt+Left left %v", expanded)
	}
	contract.CheckFocus(t, app, "id:src")
}

func TestCheckableTreePatternAndRTL(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return dataTree(tree.Root[string]{Checkable: true, OnAction: func(string, *primitive.Details, func(error)) {}})(cx)
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTree, contract.PatternOptions{
		Selector:   "id:tree",
		Items:      []string{"id:src", "id:docs", "id:go.mod"},
		Checkboxes: []string{"id:src", "id:docs", "id:go.mod"},
	})
	contract.CheckRTL(t, app, contract.PatternOptions{Items: []string{"id:src-toggle", "id:src-check"}, LayoutOnly: true})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Files", Kind: "tree",
			Actions: []string{"setValue", "toggle", "clear", "expand", "collapse", "expandAll", "collapseAll", "check", "setChecked", "activate"},
		}},
	})
}

func TestCheckableSpaceChecksAheadOfDrag(t *testing.T) {
	var moves int
	var checked []string
	app := nsgotest.Start(t, dataTree(tree.Root[string]{
		Checkable:       true,
		OnMove:          func(tree.Move[string], *primitive.Details) { moves++ },
		OnCheckedChange: func(v []string, _ *primitive.Details) { checked = v },
	}), contract.Desktop)
	app.Key("tab")
	app.Key("space")
	app.Key("down")
	app.Key("enter")
	if moves != 0 || len(checked) != 3 {
		t.Fatalf("Space picked the item up (%d moves) instead of checking %v", moves, checked)
	}
	contract.CheckFocus(t, app, "id:docs")
}
