package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tree"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// treesSection shows trees: files from paths to check for upload with
// expand-all and reveal buttons, a documentation tree marking the current
// page whose pages open after a moment, and a server tree loading its
// folders as they expand, one of which fails once.
func treesSection(t theme) core.Node {
	return agent.Section{
		Label: "Trees",
		Style: t.card(),
		Children: []core.Node{
			title("Trees"),
			core.Func(trees),
		},
	}
}

// treeLoadDelay is how long the server tree takes to list a folder.
const treeLoadDelay = 300 * time.Millisecond

func trees(cx *core.Scope) core.Node {
	t := newTheme(cx)
	upload := core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
	page := core.NewSignal(cx, "guide/install")
	opened := core.NewSignal(cx, "")
	ctl := tree.NewController[string]()

	// row renders an item of a data tree: a chevron, a check box in a
	// checkable tree, its label, and its children indented below.
	row := func(prefix string) func(d tree.ItemData[string]) core.View {
		return func(d tree.ItemData[string]) core.View {
			id := prefix + d.Item.Key
			chevron := " "
			if d.Group != nil {
				chevron = "▸"
			}
			children := []core.Node{core.View{TestID: id + "-row", Style: t.row().Merge(core.Style{Gap: 6, Padding: core.Symmetric(4, 8)}), Children: []core.Node{
				tree.Toggle{View: core.View{TestID: id + "-toggle", Style: core.Style{Width: core.Pt(14)},
					Class: "aria-expanded:rotate-90", Children: text(chevron)}},
				tree.ItemCheckbox{View: core.View{TestID: id + "-check", Style: core.Style{Width: core.Pt(14), Height: core.Pt(14), CornerRadius: 3, BorderWidth: 1, BorderColor: t.Border()},
					Class: "data-checked:bg-blue-600 data-indeterminate:bg-blue-300"}},
				core.Text{Content: d.Item.Label, Style: core.Style{FlexGrow: 1}},
			}}}
			if d.Group != nil {
				children = append(children, core.View{Style: core.Style{Padding: core.Edges{Left: 16}}, Children: []core.Node{d.Group}})
			}
			return core.View{TestID: id, Class: "data-current:font-bold data-pending:opacity-60 data-loading:opacity-60 data-failed:text-red-600", Children: children}
		}
	}
	box := func() core.Style {
		return t.list().Merge(core.Style{MinWidth: core.Pt(220), FlexGrow: 1})
	}

	// Files: checked for upload, leaves only.
	files := tree.Root[string]{
		View:       core.View{TestID: "upload-tree", Label: "Upload", Style: box()},
		Controller: ctl,
		Checkable:  true,
		Checked:    upload.Get,
		OnCheckedChange: func(v []string, _ *primitive.Details) {
			upload.Set(v)
		},
		Items: behavior.TreeFromPaths([]string{
			"src/main.go", "src/ui/view.go", "src/ui/theme.go", "docs/intro.md", "docs/api.md", "go.mod",
		}, "/"),
		RenderItem: row("upload-"),
	}
	button := func(id, label string, run func() error) core.Node {
		return nsgoui.Button{TestID: id, Text: label, Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() { _ = run() }}
	}
	filesCol := core.View{Style: core.Style{Gap: 6, FlexGrow: 1}, Children: []core.Node{
		files,
		hstack(6,
			button("upload-expand", "Expand all", ctl.ExpandAll),
			button("upload-collapse", "Collapse all", ctl.CollapseAll),
			button("upload-reveal", "Reveal theme.go", func() error { return ctl.Reveal("src/ui/theme.go") }),
		),
		core.Text{TestID: "upload-state", Style: t.caption(), ContentFunc: func() string {
			return "upload: " + strings.Join(upload.Get(), ", ")
		}},
	}}

	// Docs: navigation only; opening a page takes a moment.
	docs := tree.Root[string]{
		View:            core.View{TestID: "docs-tree", Label: "Documentation", Style: box()},
		Mode:            tree.SelectNone,
		ExpandOnPress:   true,
		Current:         func() (string, bool) { return page.Get(), true },
		DefaultExpanded: []string{"guide"},
		OnAction: func(key string, d *primitive.Details, done func(error)) {
			if strings.Count(key, "/") == 0 {
				done(nil)
				return
			}
			cx.Run(func() {
				cx.AfterFunc(400*time.Millisecond, func() {
					page.Set(key)
					opened.Set(key + " · " + d.Reason.String())
					done(nil)
				})
			})
		},
		Items:      behavior.TreeFromPaths([]string{"guide/install", "guide/first-app", "reference/core", "reference/ui"}, "/"),
		RenderItem: row("docs-"),
	}
	docsCol := core.View{Style: core.Style{Gap: 6, FlexGrow: 1}, Children: []core.Node{
		docs,
		core.Text{TestID: "docs-state", Style: t.caption(), ContentFunc: func() string {
			out := "page: " + page.Get()
			if o := opened.Get(); o != "" {
				out += " · opened " + o
			}
			return out
		}},
	}}

	// Server: folders list their contents as they expand; "logs" fails
	// the first time.
	var failed atomic.Bool
	server := tree.Root[string]{
		View:        core.View{TestID: "server-tree", Label: "Server", Style: box()},
		Items:       []behavior.TreeItem[string]{{Key: "/srv", Label: "srv"}, {Key: "/logs", Label: "logs"}, {Key: "/README", Label: "README"}},
		HasChildren: func(key string) bool { return !strings.Contains(key, ".") && key != "/README" },
		LoadChildren: func(key string, ctx context.Context) ([]behavior.TreeItem[string], error) {
			if err := serverDelay(ctx, cx, treeLoadDelay); err != nil {
				return nil, err
			}
			if key == "/logs" && !failed.Swap(true) {
				return nil, errors.New("connection reset")
			}
			var out []behavior.TreeItem[string]
			for i := 1; i <= 2; i++ {
				out = append(out,
					behavior.TreeItem[string]{Key: fmt.Sprintf("%s/dir%d", key, i), Label: fmt.Sprintf("dir%d", i)},
					behavior.TreeItem[string]{Key: fmt.Sprintf("%s/file%d.txt", key, i), Label: fmt.Sprintf("file%d.txt", i)},
				)
			}
			return out, nil
		},
		RenderItem: row("server-"),
	}

	return core.View{Style: core.Style{Direction: core.Row, Gap: 16, AlignItems: core.AlignStart}, Children: []core.Node{
		filesCol, docsCol, server,
	}}
}
