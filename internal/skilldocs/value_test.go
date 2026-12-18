package skilldocs_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/text"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Volume is a slider the keys step, snapping to its middle mark and saying
// its value in the app's language.
func Volume(cx *core.Scope) core.Node {
	shape := number.Range{Min: 0, Max: 100, Step: 1, SmallStep: 0.1,
		Snap: number.Snap{Points: []float64{50}, Threshold: 2}}
	value := core.NewSignal(cx, 40.0)
	env := cx.Env()
	say := func() string {
		return number.FormatNumber(value.Get()/100, i18n.Language(cx), number.FormatOptions{Percent: true, Decimals: -1})
	}
	return core.View{
		TestID:    "volume",
		Role:      core.RoleAdjustable,
		Label:     "Volume",
		Focusable: func() bool { return true },
		AccessibilityValue: func() core.AccessibilityValue {
			return core.AccessibilityValue{Max: 100, Now: float32(value.Get()), Text: say()}
		},
		OnKeyDown: func(ev core.KeyEvent) bool {
			move, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: number.ArrowsHorizontal, RTL: env.RTL()})
			if ok {
				value.Set(number.StepBy(value.Get(), move, shape, number.StepOptions{}))
			}
			return ok
		},
		Children: []core.Node{core.Text{ContentFunc: say}},
	}
}

// Highlight shows label with the parts query matches in bold.
func Highlight(query, label string) core.Node {
	var spans []core.Span
	for _, seg := range text.MatchSegments(label, text.MatchRanges(query, label, text.Contains)) {
		span := core.Span{Content: seg.Text}
		if seg.Match {
			span.Style.FontWeight = core.FontWeightBold
		}
		spans = append(spans, span)
	}
	return core.Text{Spans: spans}
}

func TestValueSnippets(t *testing.T) {
	app := nsgotest.Start(t, Volume, contract.Desktop)
	app.Focus("id:volume")
	for range 8 {
		app.Key("right")
	}
	// Eight steps go from 40 to 48, and a large step from there stops at
	// the mark.
	if got := app.Find("id:volume").Props.Value.Now; got != 48 {
		t.Fatalf("after eight steps = %v, want 48", got)
	}
	app.Key("pageup")
	if got := app.Find("id:volume").Props.Value; got.Now != 50 || got.Text != "50%" {
		t.Fatalf("a large step from 48 = %+v, want the mark, said 50%%", got)
	}
	app.Key("alt+left")
	if got := app.Find("id:volume").Props.Value.Now; got != 49.9 {
		t.Fatalf("a small step = %v, want 49.9", got)
	}

	spans := Highlight("brul", "Crème Brûlée").(core.Text).Spans
	if len(spans) != 3 || spans[1].Content != "Brûl" || spans[1].Style.FontWeight != core.FontWeightBold {
		t.Fatalf("spans = %+v", spans)
	}
}
