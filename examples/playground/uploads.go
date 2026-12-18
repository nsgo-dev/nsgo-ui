package main

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// uploadsSection shows fileinput: attachments chosen with the picker or
// the camera, dropped anywhere in the window or pasted, checked against
// types, sizes and a count, and a folder import reading folders through.
// uploads is the attachments' controller, which the window-wide Dropzone
// in Root drops into.
func uploadsSection(t theme, uploads *fileinput.Controller) core.Node {
	return agent.Section{
		Label: "Uploads",
		Style: t.card(),
		Children: []core.Node{
			title("Uploads"),
			core.Func(func(cx *core.Scope) core.Node { return uploadsBody(cx, uploads) }),
		},
	}
}

func uploadsBody(cx *core.Scope, uploads *fileinput.Controller) core.Node {
	t := newTheme(cx)
	last := core.NewSignal(cx, "none")
	changed := func(name string) func([]fileinput.File, *primitive.Details) {
		return func(files []fileinput.File, d *primitive.Details) {
			last.Set(fmt.Sprintf("%s: %d files · %s · %s", name, len(files), d.Reason, d.Source))
		}
	}
	zone := func(id string, children ...core.Node) core.View {
		dashed := t.Border()
		return core.View{
			TestID: id,
			Class:  "data-dragging:opacity-70 data-accept:border-green-600 data-reject:border-red-600 data-rejected:border-amber-500",
			Style: core.Style{
				Gap: 8, Padding: core.All(16), CornerRadius: 8, BorderWidth: 1, BorderColor: dashed,
				AlignItems: core.AlignCenter, Background: t.Background(), FocusVisible: t.focusRing(),
			},
			Children: children,
		}
	}
	row := func(prefix string) func(cx *core.Scope, file func() fileinput.File) core.Node {
		return func(cx *core.Scope, file func() fileinput.File) core.Node {
			name := fileinput.RelativePath(file())
			return fileinput.Item{View: core.View{
				TestID: prefix + name,
				Style:  t.row().Merge(core.Style{Gap: 8}),
				Children: []core.Node{
					core.Text{Content: name, Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}},
					core.Text{ContentFunc: func() string { return fileinput.FormatFileSize(file().Size) }, Style: t.caption()},
					fileinput.ItemRemove{View: core.View{TestID: prefix + "rm-" + name, Label: "Remove " + name, Style: t.control().Merge(core.Style{Padding: core.Symmetric(0, 6)}), Children: text("×")}},
				},
			}}
		}
	}
	rejections := core.Func(func(cx *core.Scope) core.Node {
		status := fileinput.StatusOf(cx)
		return core.Text{
			TestID: "upload-rejected",
			Style:  t.caption(),
			ContentFunc: func() string {
				var out []string
				for _, r := range status.Rejections() {
					reasons := make([]string, len(r.Reasons))
					for i, x := range r.Reasons {
						reasons[i] = string(x)
					}
					out = append(out, fileinput.RelativePath(r.File)+" ("+strings.Join(reasons, ", ")+")")
				}
				if len(out) == 0 {
					return ""
				}
				return "Rejected: " + strings.Join(out, "; ")
			},
		}
	})

	attachments := field.Root{Label: "Attachments", Name: "attachments", View: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		field.Label{View: core.View{Style: t.caption()}},
		fileinput.Root{
			Controller:    uploads,
			Multiple:      true,
			Accept:        []string{"image/*", ".pdf", ".txt", ".md"},
			MaxSize:       5_000_000,
			MaxFiles:      5,
			OnValueCommit: changed("attachments"),
			View: core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
				fileinput.Dropzone{Paste: true, View: zone("upload-zone",
					core.Text{Content: "Drop files anywhere in the window, or focus here and paste", Style: t.caption()},
					hstack(8,
						fileinput.Trigger{View: core.View{TestID: "upload-pick", Style: t.control(), Children: text("Choose files")}},
						core.Show{When: cx.Env().CanTakePhoto, Then: func(*core.Scope) core.Node {
							return fileinput.Trigger{Capture: true, View: core.View{TestID: "upload-camera", Style: t.control(), Children: text("Take photo")}}
						}},
					),
				)},
				rejections,
				fileinput.List{View: core.View{TestID: "upload-list", Style: t.list()}, Row: row("upload-")},
				core.Text{Content: "Images, PDF, text or Markdown; up to 5 files of 5 MB each.", Style: t.caption()},
			}},
		},
	}}}

	folder := fileinput.Root{
		Multiple:      true,
		Directory:     true,
		OnValueCommit: changed("folder"),
		View: core.View{Label: "Folder import", Style: core.Style{Gap: 8}, Children: []core.Node{
			core.Text{Content: "Folder import", Style: t.caption()},
			fileinput.Dropzone{View: zone("folder-zone",
				core.Text{Content: "Drop folders here; system files are skipped", Style: t.caption()},
				fileinput.Trigger{View: core.View{TestID: "folder-pick", Style: t.control(), Children: text("Choose folder")}},
			)},
			fileinput.List{View: core.View{TestID: "folder-list", Style: t.list()}, Row: row("folder-")},
		}},
	}

	return core.View{Style: core.Style{Gap: 16}, Children: []core.Node{
		attachments,
		folder,
		core.Text{TestID: "uploads-state", ContentFunc: func() string { return "last: " + last.Get() }, Style: t.caption()},
	}}
}
