package skilldocs

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// listFolder stands for a slow listing, such as a server's.
func listFolder(ctx context.Context, key string) ([]behavior.TreeItem[string], error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []behavior.TreeItem[string]{{Key: key + "/a.txt", Label: "a.txt"}, {Key: key + "/sub", Label: "sub"}}, nil
}

// Uploads shows files from paths to check for upload, which a button
// expands, and a server tree loading its folders as they expand.
func Uploads(cx *core.Scope) core.Node {
	checked := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	ctl := tree.NewController[string]()
	row := func(d tree.ItemData[string]) core.View {
		children := []core.Node{core.View{TestID: d.Item.Key + "-row", Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
			tree.Toggle{View: core.View{TestID: d.Item.Key + "-toggle", Children: text("▸")}},
			tree.ItemCheckbox{View: core.View{TestID: d.Item.Key + "-check", Style: core.Style{Width: core.Pt(14), Height: core.Pt(14)},
				Class: "data-checked:bg-blue-600 data-indeterminate:bg-blue-300"}},
			core.Text{Content: d.Item.Label},
		}}}
		if d.Group != nil {
			children = append(children, core.View{Style: core.Style{Padding: core.Edges{Left: 16}}, Children: []core.Node{d.Group}})
		}
		return core.View{TestID: d.Item.Key, Class: "data-loading:opacity-60 data-failed:text-red-600", Children: children}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		tree.Root[string]{
			View:            core.View{TestID: "upload", Label: "Upload"},
			Controller:      ctl,
			Checkable:       true, // leaves only: behavior.TreeCheckLeaf
			Checked:         checked.Get,
			OnCheckedChange: func(v []string, _ *primitive.Details) { checked.Set(v) },
			Items:           behavior.TreeFromPaths([]string{"src/main.go", "src/ui/view.go", "go.mod"}, "/"),
			RenderItem:      row,
		},
		nsgoui.Button{TestID: "expand-all", Text: "Expand all", OnPress: func() { _ = ctl.ExpandAll() }},
		tree.Root[string]{
			View:        core.View{TestID: "server", Label: "Server"},
			Mode:        tree.SelectNone,
			Items:       []behavior.TreeItem[string]{{Key: "/srv", Label: "srv"}},
			HasChildren: func(key string) bool { return !strings.HasSuffix(key, ".txt") },
			LoadChildren: func(key string, ctx context.Context) ([]behavior.TreeItem[string], error) {
				return listFolder(ctx, key) // on a goroutine of its own
			},
			RenderItem: row,
		},
	}}
}

func TestUploads(t *testing.T) {
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return Uploads(cx)
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternTree, contract.PatternOptions{
		Selector: "id:upload", Items: []string{"id:src", "id:go.mod"}, Checkboxes: []string{"id:src", "id:go.mod"},
	})
	app.Press("id:src-check")
	app.Press("id:expand-all")
	if !app.Exists("id:src/ui/view.go") || !app.Find("id:src/ui").Props.Checked {
		t.Fatal("src should be checked and expanded")
	}
	app.Press("id:/srv-toggle")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:/srv/sub") })
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{
			{Ref: "Upload", Kind: "tree", State: map[string]any{"checked": []string{"src/main.go", "src/ui/view.go"}}},
			{Ref: "Server", Kind: "tree", Items: []string{"/srv", "/srv/a.txt", "/srv/sub"}},
		},
	})
}
