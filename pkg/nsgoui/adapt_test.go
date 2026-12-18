package nsgoui_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// TestSelectFollowsAdaptCompact opens the Select as a sheet where
// ui.SetAdapt asks for a small window's forms, and as a popup otherwise.
func TestSelectFollowsAdaptCompact(t *testing.T) {
	for _, compact := range []ui.CompactMode{ui.CompactOff, ui.CompactOn} {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			ui.SetAdapt(cx, ui.Adapt{Compact: compact})
			return core.View{TestID: "root", Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.All(24)}, Children: []core.Node{
				nsgoui.Select[string]{TestID: "size", Label: "Size", Value: func() string { return "s" },
					Options: []ui.Option[string]{{Value: "s", Label: "Small"}, {Value: "m", Label: "Medium"}}},
			}}
		}, contract.Desktop)
		app.Press("id:size")
		list, window := app.Find("role:listbox").Frame.Size.Width, app.Find("id:root").Frame.Size.Width
		if sheet := list == window; sheet != (compact == ui.CompactOn) {
			t.Errorf("compact %d: the list is %v wide in a %v-wide window", compact, list, window)
		}
	}
}
