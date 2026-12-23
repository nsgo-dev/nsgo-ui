package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/avatar"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/resizable"
	"github.com/nsgo-dev/nsgo-ui/pkg/scrollarea"
	"github.com/nsgo-dev/nsgo/core"
)

// layoutsSection shows avatar (a photo swapped without flashing its
// initials, and one that fails), scrollarea (a build log that follows new
// lines, with its own scroll bar and a button back to the end) and
// resizable (an editor's panes, the file list collapsing, kept across
// launches).
func layoutsSection(t theme) core.Node {
	return agent.Section{
		Label: "Layout",
		Style: t.card(),
		Children: []core.Node{
			title("Avatars, scroll areas and panes"),
			core.Func(layouts),
		},
	}
}

// photo returns a 32-pixel PNG filled with c.
func photo(c color.RGBA) core.ImageSource {
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return core.ImageSource{Data: buf.Bytes(), Size: core.Size{Width: 32, Height: 32}}
}

func layouts(cx *core.Scope) core.Node {
	t := newTheme(cx)
	return core.View{
		Style: core.Style{Gap: 16},
		Children: []core.Node{
			avatars(cx, t),
			buildLog(cx, t),
			editorPanes(cx, t),
		},
	}
}

func avatars(cx *core.Scope, t theme) core.Node {
	photos := []core.ImageSource{photo(color.RGBA{0x4f, 0x7c, 0xf7, 0xff}), photo(color.RGBA{0xf2, 0x9d, 0x38, 0xff})}
	current := core.NewSignal(cx, 0)
	status := core.NewSignal(cx, avatar.StatusIdle)
	circle := core.Style{
		Width: core.Pt(40), Height: core.Pt(40), CornerRadius: 20, Overflow: core.Hidden,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter,
		Background: t.Surface3(), BorderWidth: 1, BorderColor: t.LineFaint(),
	}
	face := core.Style{Width: core.Pt(40), Height: core.Pt(40)}
	initials := func(s string) avatar.Fallback {
		return avatar.Fallback{Delay: 300 * time.Millisecond, View: core.View{Children: []core.Node{
			core.Text{Content: s, Style: t.caption()},
		}}}
	}
	return hstack(12,
		avatar.Root{View: core.View{TestID: "avatar-ada", Label: "Ada Lovelace", Style: circle, Children: []core.Node{
			avatar.Image{
				View:           core.Image{TestID: "avatar-ada-photo", Style: face, SourceFunc: func() core.ImageSource { return photos[current.Get()] }},
				OnStatusChange: status.Set,
			},
			initials("AL"),
		}}},
		avatar.Root{View: core.View{TestID: "avatar-alan", Label: "Alan Turing", Style: circle, Children: []core.Node{
			avatar.Image{View: core.Image{TestID: "avatar-alan-photo", Style: face, Source: core.Src("asset:missing-avatar.png")}},
			initials("AT"),
		}}},
		core.View{
			TestID:   "avatar-swap",
			Label:    "Change photo",
			Style:    t.control(),
			OnPress:  func(core.PressEvent) { current.Set(1 - current.Get()) },
			Children: text("Change photo"),
		},
		core.Text{TestID: "avatar-status", ContentFunc: func() string { return status.Get().String() }, Style: t.caption()},
	)
}

func buildLog(cx *core.Scope, t theme) core.Node {
	lines := core.NewSignal(cx, 12)
	ctl := scrollarea.NewController()
	logLines := core.Dynamic(func(*core.Scope) core.Node {
		var out core.Group
		for i := range lines.Get() {
			out = append(out, core.Text{Content: fmt.Sprintf("[%02d] step %d finished", i+1, i+1), Style: t.mono()})
		}
		return out
	})
	area := scrollarea.Root{
		StickToEnd: true,
		Controller: ctl,
		View: core.View{
			TestID: "build-log",
			Label:  "Build log",
			Style:  t.codeBox().Merge(core.Style{Height: core.Pt(140), Padding: core.All(0)}),
			Children: []core.Node{
				scrollarea.Viewport{
					View: core.Scroll{TestID: "build-log-viewport", Style: core.Style{FlexGrow: 1}},
					Children: []core.Node{scrollarea.Content{View: core.View{
						Style: core.Style{Padding: core.All(10), Gap: 2}, Children: []core.Node{logLines},
					}}},
				},
				scrollarea.Scrollbar{
					Orientation: primitive.Vertical,
					View: core.View{
						TestID: "build-log-bar",
						Class:  "transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0",
						Style:  core.Style{Position: core.Absolute, Top: core.Pt(2), Bottom: core.Pt(2), Right: core.Pt(2), Width: core.Pt(6)},
						Children: []core.Node{scrollarea.Thumb{View: core.View{
							Style: core.Style{Width: core.Pt(6), CornerRadius: 3, Background: t.Border()},
						}}},
					},
				},
				scrollarea.ScrollToEnd{View: core.View{
					TestID:   "build-log-latest",
					Label:    "Jump to latest",
					Style:    t.control().Merge(core.Style{Position: core.Absolute, Right: core.Pt(16), Bottom: core.Pt(8)}),
					Children: text("Latest ↓"),
				}},
			},
		},
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		area,
		hstack(8,
			core.View{TestID: "build-log-add", Label: "Add line", Style: t.control(),
				OnPress: func(core.PressEvent) { lines.Set(lines.Get() + 1) }, Children: text("Add line")},
			core.View{TestID: "build-log-top", Label: "Back to top", Style: t.control(),
				OnPress: func(core.PressEvent) { _ = ctl.ScrollToStart() }, Children: text("Back to top")},
		),
	}}
}

func editorPanes(cx *core.Scope, t theme) core.Node {
	layout := core.NewSignal(cx, "")
	ctl := resizable.NewController()
	pane := func(id, label string) core.View {
		return core.View{
			TestID: id,
			Label:  label,
			Style:  core.Style{Overflow: core.Hidden},
			Children: []core.Node{core.View{Style: core.Style{Padding: core.All(10)}, Children: []core.Node{
				core.Text{Content: label, Style: t.caption()},
			}}},
		}
	}
	grip := func(id string) resizable.Handle {
		// The band takes 6 points between the panes, its line as wide.
		return resizable.Handle{TakesRoom: true, Thickness: 6, View: core.View{
			TestID: id,
			Style: core.Style{
				Width: core.Pt(6), Background: t.Border(),
				Active: &core.Style{Background: t.Accent()}, FocusVisible: &core.Style{Background: t.Accent()},
			},
		}}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		resizable.Root{
			AutoSaveID: "playground-editor",
			Controller: ctl,
			OnLayoutCommit: func(l []float64, d *primitive.Details) {
				parts := make([]string, len(l))
				for i, v := range l {
					parts[i] = fmt.Sprintf("%.0f", v)
				}
				layout.Set(strings.Join(parts, " / ") + " · " + d.Reason.String())
			},
			View: core.View{
				TestID: "editor-panes",
				Label:  "Editor panes",
				Style:  t.codeBox().Merge(core.Style{Height: core.Pt(140), Padding: core.All(0), Gap: 0}),
				Children: []core.Node{
					resizable.Panel{ID: "files", DefaultSize: resizable.Percent(25), MinSize: resizable.Points(120),
						MaxSize: resizable.Percent(40), Collapsible: true, View: pane("pane-files", "Files")},
					grip("grip-files"),
					resizable.Panel{ID: "code", MinSize: resizable.Percent(30), View: pane("pane-code", "Code")},
					grip("grip-preview"),
					resizable.Panel{ID: "preview", DefaultSize: resizable.Percent(30), MinSize: resizable.Points(100),
						View: pane("pane-preview", "Preview")},
				},
			},
		},
		hstack(8,
			core.View{TestID: "editor-toggle-files", Label: "Toggle files", Style: t.control(),
				OnPress: func(core.PressEvent) {
					if ctl.Collapsed("files") {
						_ = ctl.Expand("files")
					} else {
						_ = ctl.Collapse("files")
					}
				}, Children: text("Toggle files")},
			core.View{TestID: "editor-reset", Label: "Reset panes", Style: t.control(),
				OnPress: func(core.PressEvent) { _ = ctl.SetLayout([]float64{25, 45, 30}) }, Children: text("Reset panes")},
			core.Text{TestID: "editor-layout", ContentFunc: layout.Get, Style: t.caption()},
		),
	}}
}
