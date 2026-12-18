package skilldocs

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Picker filters thousands of options as you type: only the rows near the
// viewport render, the keys keep the focus in the input and move a
// highlight through every row, and Enter or a press picks one.
func Picker(cx *core.Scope, items []behavior.ListItem[string], pick func(string)) core.Node {
	query := core.NewSignal(cx, "")
	var v *behavior.Virtualizer
	lb := behavior.NewListbox(cx, behavior.ListboxOptions[string]{
		Items:         func() []behavior.ListItem[string] { return items },
		Query:         query.Get,
		Mode:          behavior.FilterFuzzy,
		Focus:         behavior.ListFocusVirtual,
		AutoHighlight: true,
		Reveal:        func(i int) { v.ScrollToIndex(i, core.ScrollAlignNearest, false) },
		OnSelect:      func(key string, _ behavior.Reason) { pick(key) },
	})
	v = behavior.NewVirtualizer(cx, behavior.VirtualizerOptions{
		Count:         func() int { return len(lb.Rows()) },
		Key:           func(i int) any { return lb.Rows()[i].ID() },
		EstimatedSize: 28,
		Row: func(cx *core.Scope, row behavior.VirtualRow) core.Node {
			r := lb.Rows()[row.Index()]
			if r.Kind != behavior.ListRowOption {
				return core.Text{Content: r.Label}
			}
			return lb.Item(cx, core.View{
				TestID: r.Key, Label: r.Label,
				Children: []core.Node{core.Text{Content: r.Label}},
			}, r.Key)
		},
	})
	return core.View{Children: []core.Node{
		lb.HostInput(cx, core.Input{TestID: "search", Label: "Search", Value: query.Get, OnChange: query.Set}),
		v.List(core.List{Style: core.Style{Height: core.Pt(280)}}),
		lb.Keys(),
	}}
}

// Chat follows new messages while at the bottom; scrolled up, it counts
// them on a button that scrolls back down.
func Chat(cx *core.Scope, messages *core.Signal[[]string]) core.Node {
	stick := behavior.NewStickToBottom(cx, behavior.StickToBottomOptions{})
	return core.View{Children: []core.Node{
		stick.List(core.List{
			TestID: "chat",
			Style:  core.Style{Height: core.Pt(300)},
			Count:  func() int { return len(messages.Get()) },
			Key:    func(i int) any { return messages.Get()[i] },
			Row: func(cx *core.Scope, row core.ListRow) core.Node {
				return core.Text{ContentFunc: func() string { return messages.Get()[row.Index()] }}
			},
		}),
		core.Show{
			When: func() bool { return stick.Unseen() > 0 },
			Then: func(*core.Scope) core.Node {
				return core.View{
					Role: core.RoleButton, TestID: "jump", OnPress: func(core.PressEvent) { stick.ScrollToBottom() },
					Children: []core.Node{core.Text{ContentFunc: func() string { return fmt.Sprint(stick.Unseen(), " new") }}},
				}
			},
		},
	}}
}

// EditableName shows a name that Enter, F2 or a double press turn into an input;
// a blank name is refused and the input stays open.
func EditableName(cx *core.Scope, name *core.Signal[string]) core.Node {
	edit := behavior.NewInlineEdit(cx, behavior.InlineEditOptions{
		Value: name.Get,
		OnCommit: func(text string, _ behavior.Reason) bool {
			if text == "" {
				return false
			}
			name.Set(text)
			return true
		},
	})
	return edit.Node(
		core.View{TestID: "name", Label: "Rename", Children: []core.Node{core.Text{ContentFunc: name.Get}}},
		core.Input{TestID: "name-input", Label: "Name"},
	)
}

func TestListSnippets(t *testing.T) {
	var items []behavior.ListItem[string]
	for i := range 5000 {
		items = append(items, behavior.ListItem[string]{Key: fmt.Sprint("item-", i), Label: fmt.Sprint("Item ", i)})
	}
	var picked []string
	messages := []string{}
	for i := range 30 {
		messages = append(messages, fmt.Sprint("message ", i))
	}
	var chat *core.Signal[[]string]
	var name *core.Signal[string]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		chat = core.NewSignalFunc(cx, messages, slices.Equal[[]string])
		name = core.NewSignal(cx, "Draft")
		return core.View{Children: []core.Node{
			Picker(cx, items, func(k string) { picked = append(picked, k) }),
			Chat(cx, chat),
			EditableName(cx, name),
		}}
	}, contract.Desktop)

	app.Focus("id:search")
	app.Key("down")
	app.Key("pagedown")
	app.Key("enter")
	if !slices.Equal(picked, []string{"item-11"}) || !app.Exists("id:item-11") || app.Exists("id:item-2000") {
		t.Fatalf("picked %v", picked)
	}
	app.Type("id:search", "item 4999")
	app.Key("enter")
	if picked[len(picked)-1] != "item-4999" {
		t.Fatalf("picked %v", picked)
	}

	app.Scroll("id:chat", -200)
	app.Post(func() { chat.Set(append(slices.Clone(chat.GetUntracked()), "late 1", "late 2")) })
	app.Settle()
	if !app.Exists("text:2 new") {
		t.Fatalf("no unseen count\n%s", app.Dump())
	}
	app.Press("id:jump")
	if app.Exists("id:jump") {
		t.Fatal("the button goes once at the bottom")
	}

	app.Focus("id:name")
	app.Key("f2")
	app.Clear("id:name-input")
	app.Type("id:name-input", "Plan")
	app.Submit("id:name-input")
	if name.GetUntracked() != "Plan" {
		t.Fatalf("name = %q", name.GetUntracked())
	}
	contract.CheckFocus(t, app, "id:name")
}

func TestTreeDataSnippet(t *testing.T) {
	tree := behavior.NewTreeCollection(behavior.TreeFromPaths([]string{"src/a.go", "src/b.go", "go.mod"}, "/"))
	checked := behavior.ToggleTreeChecked(tree, nil, "src", behavior.TreeCheckLeaf) // [src/a.go src/b.go]
	checked = behavior.ToggleTreeChecked(tree, checked, "src/b.go", behavior.TreeCheckLeaf)
	states := behavior.TreeCheckedStates(tree, checked, behavior.TreeCheckLeaf) // src: indeterminate
	rows := tree.VisibleRows(func(key string) bool { return key == "src" })     // src, src/a.go, src/b.go, go.mod

	if !slices.Equal(checked, []string{"src/a.go"}) || states["src"] != behavior.TreeIndeterminate || len(rows) != 4 {
		t.Fatalf("checked %v, states %v, rows %d", checked, states, len(rows))
	}
}
