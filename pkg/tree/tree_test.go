package tree_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// files is a tree's data: each key's children ("" holds the top level),
// which moves change and the view renders again.
type files struct {
	kids     map[string][]string
	disabled map[string]bool
	ver      *core.Signal[int]
	moves    []string
}

func newFiles() *files {
	return &files{
		kids: map[string][]string{
			"":       {"docs", "src", "readme"},
			"docs":   {"guides", "api"},
			"guides": {"intro"},
			"src":    {"main"},
		},
		disabled: map[string]bool{},
	}
}

func (f *files) move(m tree.Move[string], d *primitive.Details) {
	f.moves = append(f.moves, fmt.Sprintf("%s->%s[%d] %s %s", m.Key, m.Parent, m.Index, d.Reason, d.Source))
	for p, ks := range f.kids {
		f.kids[p] = slices.DeleteFunc(ks, func(k string) bool { return k == m.Key })
	}
	f.kids[m.Parent] = slices.Insert(f.kids[m.Parent], m.Index, m.Key)
	f.ver.Update(func(n int) int { return n + 1 })
}

func (f *files) items(parent string) []core.Node {
	var out []core.Node
	for _, k := range f.kids[parent] {
		children := []core.Node{core.View{TestID: k + "-row", Style: core.Style{Height: core.Pt(30)}, Children: []core.Node{
			tree.Toggle{View: core.View{TestID: k + "-toggle", Style: core.Style{Width: core.Pt(20), Height: core.Pt(20)}}},
			core.Text{Content: k},
		}}}
		if k == "intro" {
			children = append(children, nsgoui.Button{Label: "Edit intro"})
		}
		if len(f.kids[k]) > 0 {
			children = append(children, tree.Group{View: core.View{TestID: k + "-group", Children: f.items(k)}})
		}
		disabled := f.disabled[k]
		out = append(out, tree.Item[string]{Value: k, View: core.View{
			TestID:   k,
			Label:    strings.ToUpper(k[:1]) + k[1:],
			Disabled: func() bool { return disabled },
			Children: children,
		}})
	}
	return out
}

func (f *files) render(root tree.Root[string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		f.ver = core.NewSignal(cx, 0)
		root.View.Label = "Files"
		root.View.TestID = "tree"
		root.View.Children = []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			f.ver.Get()
			return core.Group(f.items(""))
		})}
		return root
	}
}

func shown(app *nsgotest.App, ids ...string) bool {
	for _, id := range ids {
		if !app.Exists("id:" + id) {
			return false
		}
	}
	return true
}

func TestKeyboardNavigationAndExpansion(t *testing.T) {
	f := newFiles()
	var (
		value    []string
		expanded []string
	)
	app := nsgotest.Start(t, f.render(tree.Root[string]{
		OnValueChange:    func(v []string, _ *primitive.Details) { value = v },
		OnExpandedChange: func(v []string, _ *primitive.Details) { expanded = v },
	}), contract.Desktop)

	root := app.Find("id:tree")
	if root.Props.Role != core.RoleTree || root.Props.Label != "Files" {
		t.Fatalf("root props = %+v", root.Props)
	}
	docs := app.Find("id:docs").Props
	if docs.Role != core.RoleTreeItem || docs.Level != 1 || !docs.Expandable || docs.Expanded || docs.Label != "Docs" {
		t.Fatalf("docs props = %+v", docs)
	}
	if app.Find("id:readme").Props.Expandable {
		t.Fatal("a leaf must not be expandable")
	}
	if app.Exists("id:docs-group") {
		t.Fatal("collapsed group should be hidden")
	}

	app.Key("tab")
	contract.CheckFocus(t, app, "id:docs")
	app.Key("down") // skips the collapsed children
	contract.CheckFocus(t, app, "id:src")
	if !slices.Equal(value, []string{"src"}) {
		t.Fatalf("single selection follows the focus: %v", value)
	}
	app.Key("right")
	if !shown(app, "src-group", "main") || !app.Find("id:src").Props.Expanded || !slices.Equal(expanded, []string{"src"}) {
		t.Fatal("Right should expand src")
	}
	contract.CheckFocus(t, app, "id:src")
	app.Key("right")
	contract.CheckFocus(t, app, "id:main")
	if app.Find("id:main").Props.Level != 2 {
		t.Fatal("main is on level 2")
	}
	app.Key("right") // a leaf: nothing
	contract.CheckFocus(t, app, "id:main")
	app.Key("left")
	contract.CheckFocus(t, app, "id:src")
	app.Key("left")
	if app.Exists("id:src-group") {
		t.Fatal("Left should collapse src")
	}
	app.Key("left") // top level and collapsed: stays
	contract.CheckFocus(t, app, "id:src")

	app.Key("*")
	if !shown(app, "docs-group", "src-group") || app.Exists("id:guides-group") {
		t.Fatal("* expands the focused item's siblings only")
	}
	app.Key("end")
	contract.CheckFocus(t, app, "id:readme")
	app.Key("home")
	contract.CheckFocus(t, app, "id:docs")
	app.Key("m")
	contract.CheckFocus(t, app, "id:main")
	app.Key("a") // "ma" still matches main
	contract.CheckFocus(t, app, "id:main")
	app.Key("r")
	contract.CheckFocus(t, app, "id:readme")

	app.Press("id:docs-toggle")
	if app.Exists("id:docs-group") {
		t.Fatal("the toggle should collapse docs")
	}
	if p := app.Find("id:docs-toggle").Props; !p.ElementsHidden {
		t.Fatalf("toggle props = %+v", p)
	}
}

func TestMultipleSelectionAndControlledExpansion(t *testing.T) {
	f := newFiles()
	f.disabled["src"] = true
	var (
		value  []string
		open   *core.Signal[[]string]
		veto   bool
		ranges []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		open = core.NewSignalFunc(cx, []string{"docs"}, slices.Equal[[]string])
		return f.render(tree.Root[string]{
			Multiple:      true,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v; ranges = append(ranges, fmt.Sprint(v)) },
			Expanded:      open.Get,
			OnExpandedChange: func(v []string, d *primitive.Details) {
				if veto {
					d.Cancel()
					return
				}
				open.Set(v)
			},
		})(cx)
	}, contract.Desktop)

	if !app.Find("id:tree").Props.MultiSelectable || !shown(app, "docs-group") {
		t.Fatal("tree should be multiselectable with docs expanded")
	}
	app.Key("tab")
	app.Key("down")
	contract.CheckFocus(t, app, "id:guides")
	if len(value) != 0 {
		t.Fatal("a multiple selection does not follow the focus")
	}
	app.Key("enter")
	app.Key("shift+down")
	app.Key("shift+down") // skips disabled src
	if !slices.Equal(value, []string{"guides", "api", "readme"}) {
		t.Fatalf("range = %v (%v)", value, ranges)
	}
	app.Key("mod+a")
	if !slices.Equal(value, []string{"docs", "guides", "api", "readme"}) {
		t.Fatalf("select all = %v", value)
	}
	if slices.Contains(value, "src") || !app.Find("id:src").Props.Disabled {
		t.Fatal("disabled item selected")
	}

	veto = true
	app.Key("home")
	app.Key("left")
	if !shown(app, "docs-group") {
		t.Fatal("canceled collapse applied")
	}
	veto = false
	app.Post(func() { open.Set([]string{"docs", "guides"}) })
	app.Settle()
	if !shown(app, "guides-group", "intro") || app.Find("id:intro").Props.Level != 3 {
		t.Fatal("controlled expansion not reflected")
	}

	// Collapsing the ancestors of the focused item moves the focus to the
	// nearest one still shown.
	app.Key("down")
	app.Key("down")
	contract.CheckFocus(t, app, "id:intro")
	app.Post(func() { open.Set([]string{}) })
	app.Settle()
	contract.CheckFocus(t, app, "id:docs")
}

func TestKeyboardDragReordersAndNests(t *testing.T) {
	f := newFiles()
	app := nsgotest.Start(t, f.render(tree.Root[string]{
		DefaultExpanded: []string{"docs"},
		DefaultValue:    []string{"api"},
		OnMove:          f.move,
	}), contract.Desktop)

	app.Key("tab")
	contract.CheckFocus(t, app, "id:api")
	app.Key("space")
	app.Key("up")
	if got := app.Announced[len(app.Announced)-1]; got != "Api, inside Guides." {
		t.Fatalf("announced %q", got)
	}
	app.Key("enter")
	if !slices.Equal(f.moves, []string{"api->guides[1] keyboard keyboard"}) {
		t.Fatalf("moves = %v", f.moves)
	}
	if !shown(app, "guides-group", "api") || app.Find("id:api").Props.Level != 3 {
		t.Fatal("the moved item should show inside guides")
	}
	contract.CheckFocus(t, app, "id:api")

	// Escape puts it back; the item keeps the focus.
	app.Key("space")
	app.Key("down")
	app.Key("escape")
	if len(f.moves) != 1 {
		t.Fatalf("canceled drag moved: %v", f.moves)
	}
	contract.CheckFocus(t, app, "id:api")

	// Down twice from intro's sibling: past the end of guides, to the end of
	// docs, which leaves guides.
	app.Key("space")
	app.Key("down")
	app.Key("space")
	if got := f.moves[len(f.moves)-1]; got != "api->docs[1] keyboard keyboard" {
		t.Fatalf("moves = %v", f.moves)
	}
	if !slices.Equal(f.kids["docs"], []string{"guides", "api"}) {
		t.Fatalf("docs = %v", f.kids["docs"])
	}
}

func TestTreePattern(t *testing.T) {
	f := newFiles()
	f.disabled["src"] = true
	app := nsgotest.Start(t, f.render(tree.Root[string]{OnMove: f.move}), contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTree, contract.PatternOptions{
		Selector: "id:tree",
		Items:    []string{"id:docs", "id:src", "id:readme"},
		Disabled: []string{"id:src"},
		Reorder:  true,
	})
	// Down passes inside the disabled src, which cannot expand to show docs.
	if !slices.Equal(f.moves, []string{"docs->[1] keyboard keyboard"}) {
		t.Fatalf("moves = %v", f.moves)
	}
	// A pointer cannot drop inside it either.
	app.DragTo("id:readme-row", "id:src-row")
	if slices.ContainsFunc(f.moves, func(m string) bool { return strings.HasPrefix(m, "readme->src") }) {
		t.Fatalf("dropped inside a disabled item: %v", f.moves)
	}
}

func TestPointerDragNestsAndReorders(t *testing.T) {
	f := newFiles()
	app := nsgotest.Start(t, f.render(tree.Root[string]{OnMove: f.move}), contract.Desktop)

	// The middle of a row nests, its edges reorder.
	contract.Drag(app, "id:readme-row", contract.To("id:src-row"))
	if !slices.Equal(f.moves, []string{"readme->src[1] drag touch"}) || !shown(app, "src-group", "readme") {
		t.Fatalf("moves = %v", f.moves)
	}
	contract.Drag(app, "id:docs-row", contract.By(core.Point{Y: 100})) // the bottom quarter of readme, last in src
	if got := f.moves[len(f.moves)-1]; got != "docs->src[2] drag touch" {
		t.Fatalf("moves = %v", f.moves)
	}
	// An item cannot go inside its own descendants.
	n := len(f.moves)
	contract.Drag(app, "id:src-row", contract.To("id:main-row"))
	if len(f.moves) != n {
		t.Fatalf("moved into a descendant: %v", f.moves)
	}
}

func TestAgentActionsAndReveals(t *testing.T) {
	f := newFiles()
	var (
		bridge *agent.Bridge
		value  []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return f.render(tree.Root[string]{
			OnMove:        f.move,
			OnValueChange: func(v []string, _ *primitive.Details) { value = v },
		})(cx)
	}, contract.Desktop)

	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		HiddenLabels: []string{"Edit intro"},
		Components: []contract.ComponentCheck{{
			Ref: "Files", Kind: "tree",
			Items:   []string{"docs", "guides", "intro", "api", "src", "main", "readme"},
			Actions: []string{"setValue", "toggle", "clear", "expand", "collapse", "expandAll", "collapseAll", "move"},
			State:   map[string]any{"value": "", "expanded": "[]", "multiple": false},
		}},
	})
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Reveals: []contract.RevealCheck{{
			Step:  agent.Step{Ref: "Edit intro", Action: "press"},
			Shown: []string{"id:docs-group", "id:guides-group", "id:intro"},
		}},
	})

	app.Post(func() {
		res := bridge.Act(context.Background(), []agent.Step{
			{Ref: "Files", Action: "collapse", Args: []any{"docs"}},
			{Ref: "Files", Action: "expand", Args: []any{"Main"}},
			{Ref: "Files", Action: "setValue", Args: []any{"intro"}},
			{Ref: "Files", Action: "move", Args: []any{"readme", "docs", "before"}},
		})
		if !res.OK {
			t.Fatalf("act: %+v", res)
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Files", Action: "move", Args: []any{"docs", "intro", "inside"}}}); res.OK {
			t.Fatal("moved an item into its descendant")
		}
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Files", Action: "move", Args: []any{"docs", "src", "over"}}}); res.OK {
			t.Fatal("accepted an unknown position")
		}
	})
	app.Settle()
	if !slices.Equal(f.moves, []string{"readme->[0] imperative agent"}) || !slices.Equal(f.kids[""], []string{"readme", "docs", "src"}) {
		t.Fatalf("moves = %v, top = %v", f.moves, f.kids[""])
	}
	if app.Exists("id:docs-group") || !shown(app, "src-group") || !slices.Equal(value, []string{"intro"}) {
		t.Fatal("collapse, expand and setValue not applied")
	}
}

func TestWithoutOnMoveNothingDrags(t *testing.T) {
	f := newFiles()
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return f.render(tree.Root[string]{})(cx)
	}, contract.Desktop)
	app.DragTo("id:readme-row", "id:src-row")
	app.Key("tab")
	app.Key("space")
	app.Key("down")
	contract.CheckFocus(t, app, "id:src") // Space pressed docs; Down moved the focus
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Files", Actions: []string{"setValue", "toggle", "clear", "expand", "collapse", "expandAll", "collapseAll"}}},
	})
}

func TestRTLMirrorsLeftAndRight(t *testing.T) {
	f := newFiles()
	app := nsgotest.Start(t, f.render(tree.Root[string]{}), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}))
	app.Key("tab")
	app.Key("left")
	if !shown(app, "docs-group") {
		t.Fatal("Left expands in RTL")
	}
	app.Key("left")
	contract.CheckFocus(t, app, "id:guides")
	app.Key("right")
	contract.CheckFocus(t, app, "id:docs")
}
