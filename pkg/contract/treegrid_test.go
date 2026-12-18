package contract_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A tree is no tree grid: its items are not rows and have no cells.
func TestTreeGridReportsATree(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return tree.Root[string]{View: core.View{TestID: "files", Label: "Files"}, Items: behavior.TreeFromPaths([]string{"src/main.go", "go.mod", "README.md"}, "/"),
			RenderItem: func(d tree.ItemData[string]) core.View {
				return core.View{TestID: d.Item.Key, Children: []core.Node{core.Text{Content: d.Item.Label}, d.Group}}
			}}
	}, contract.Desktop)
	opts := contract.PatternOptions{Selector: "id:files", Items: []string{"id:src", "id:go.mod", "id:README.md"}}
	errs := failures(t, func(tb testing.TB) { contract.CheckPattern(tb, app, contract.PatternTreeGrid, opts) })
	wantFailure(t, errs, `"id:files" has role`)
	wantFailure(t, errs, `"id:src" has role`)
	wantFailure(t, errs, "did not focus its first cell")
	if s := contract.PatternTreeGrid.String(); s != "treegrid" {
		t.Fatalf("PatternTreeGrid is named %q", s)
	}
}
