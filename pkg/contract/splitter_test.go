package contract_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/resizable"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWindowSplitterPattern(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			resizable.Root{View: core.View{Style: core.Style{Width: core.Pt(210), Height: core.Pt(40)}, Children: []core.Node{
				resizable.Panel{MinSize: resizable.Percent(20), View: core.View{TestID: "a"}},
				resizable.Handle{View: core.View{TestID: "h", Style: core.Style{Width: core.Pt(10)}}},
				resizable.Panel{MinSize: resizable.Percent(20), View: core.View{TestID: "b"}},
			}}},
			// A splitter that reports a value but ignores the keys.
			core.View{TestID: "stuck", Label: "Resize", Role: core.RoleAdjustable, OnPress: func(core.PressEvent) {}, Style: core.Style{Height: core.Pt(10)},
				AccessibilityValue: func() core.AccessibilityValue {
					return core.AccessibilityValue{Min: 0, Max: 100, Now: 50, Text: "50%"}
				}},
			core.View{TestID: "plain", Label: "Plain", OnPress: func(core.PressEvent) {}, Style: core.Style{Height: core.Pt(10)}},
		}}
	}, contract.Desktop)

	opts := contract.PatternOptions{Selector: "id:h", Items: []string{"id:a", "id:b"}}
	contract.CheckPattern(t, app, contract.PatternWindowSplitter, opts)
	contract.CheckRTL(t, app, opts)
	if contract.PatternWindowSplitter.String() != "window-splitter" {
		t.Errorf("name = %q", contract.PatternWindowSplitter.String())
	}

	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternWindowSplitter, contract.PatternOptions{Selector: "id:stuck"})
	}), "want the minimum")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternWindowSplitter, contract.PatternOptions{Selector: "id:plain"})
	}), "want 17")
	// A collapsible pattern fails on a pane that cannot collapse.
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternWindowSplitter, contract.PatternOptions{Selector: "id:h", Collapsible: true})
	}), "want the pane expanded")
}
