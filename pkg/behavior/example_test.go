package behavior_test

import (
	"fmt"
	"strconv"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

func ExampleNumberRange() {
	r := behavior.NumberRange{Min: 0, Max: 1, Step: 0.1}
	v := 0.2
	v = r.StepBy(v, 1) // 0.30000000000000004 without snapping
	fmt.Println(v, r.Snap(1.04), r.Percent(v))

	pct := behavior.NumberFormat{Percent: true}
	parsed, _ := pct.Parse("45%")
	fmt.Println(pct.Format(v), parsed)
	// Output:
	// 0.3 1 30
	// 30% 0.45
}

func ExampleNumberRange_Key() {
	// A spin button binds Up/Down, PageUp/PageDown and Home/End.
	_ = core.Func(func(cx *core.Scope) core.Node {
		r := behavior.NumberRange{Min: 0, Max: 100, Step: 1}
		value := core.NewSignal(cx, 50.0)
		return core.View{
			Role:  core.RoleSpinButton,
			Label: "Quantity",
			OnKeyDown: func(ev core.KeyEvent) bool {
				next, ok := r.Key(ev, value.Get(), behavior.AxisVertical, false)
				if ok {
					value.Set(next)
				}
				return ok
			},
		}
	})
}

func ExampleRepeat() {
	_ = core.Func(func(cx *core.Scope) core.Node {
		r := behavior.NumberRange{Min: 0, Max: 10}
		value := core.NewSignal(cx, 0.0)
		inc := behavior.NewRepeat(cx, behavior.RepeatOptions{
			OnStep: func() bool {
				value.Set(r.StepBy(value.Get(), 1))
				return value.Get() < 10 // stop repeating at the bound
			},
		})
		return inc.Bind(core.View{Label: "Increment", Children: []core.Node{core.Text{Content: "+"}}})
	})
}

func ExampleHoverIntent() {
	_ = core.Func(func(cx *core.Scope) core.Node {
		// One tooltip of the toolbar is open at a time.
		behavior.NewHoverGroup(cx, behavior.HoverGroupOptions{})
		tip := behavior.NewHoverIntent(cx, behavior.HoverIntentOptions{CloseDelay: -1})
		return core.View{Children: []core.Node{
			tip.BindTrigger(core.View{Label: "Bold", OnPress: func(core.PressEvent) {}}),
			core.Show{When: tip.Open, Then: func(*core.Scope) core.Node {
				return tip.BindContent(core.View{Children: []core.Node{core.Text{Content: "Bold (⌘B)"}}})
			}},
			tip.Keys(),
		}}
	})
}

func ExampleFilterItems() {
	labels := []string{"Crème brûlée", "Apple pie", "Café au lait"}
	keywords := [][]string{{"dessert"}, {"dessert", "baked"}, {"drink"}}
	matches := behavior.FilterItems("DESSERT bru", len(labels),
		func(i int) string { return labels[i] },
		func(i int) []string { return keywords[i] },
		behavior.FilterContains)
	fmt.Println(matches)
	// Output: [0]
}

func ExamplePageRange() {
	for _, it := range behavior.PageRange(5, 10, 1, 1) {
		if it.Ellipsis {
			fmt.Print("… ")
			continue
		}
		fmt.Print(strconv.Itoa(it.Page) + " ")
	}
	fmt.Println()
	// Output: 1 … 4 5 6 … 10
}
