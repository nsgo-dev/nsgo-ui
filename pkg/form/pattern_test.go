package form_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/radiogroup"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFormControlPattern(t *testing.T) {
	h := account(t)
	contract.CheckPattern(t, h.app, contract.PatternFormControl, contract.PatternOptions{
		Selector: "id:email", Trigger: "id:submit", Text: "grace@example.com",
	})
	if len(h.submits) != 0 {
		t.Fatalf("a blocked submit went through: %+v", h.submits)
	}

	// A required radio group is a form control too: a press on a radio
	// gives it a value.
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{View: core.View{Label: "Plan", Children: []core.Node{
			field.Root{Label: "Plan", Required: yes, View: core.View{Children: []core.Node{
				radiogroup.Root{Name: "plan", View: core.View{TestID: "plan", Children: []core.Node{
					radiogroup.Item{Value: "free", View: sized("plan-free", "Free")},
					radiogroup.Item{Value: "pro", View: sized("plan-pro", "Pro")},
				}}},
			}}},
			form.Submit{View: core.View{TestID: "submit", Label: "Choose", Children: []core.Node{core.Text{Content: "Choose"}}}},
		}}}
	}, contract.Desktop)
	contract.CheckPattern(t, app, contract.PatternFormControl, contract.PatternOptions{
		Selector: "id:plan", Trigger: "id:submit", Items: []string{"id:plan-pro"},
	})
}
