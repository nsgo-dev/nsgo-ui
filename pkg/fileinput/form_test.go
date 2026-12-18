package fileinput_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/fileinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestFormParticipation(t *testing.T) {
	var (
		submitted form.Values
		reasons   []string
	)
	ctl := form.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{Controller: ctl, OnSubmit: func(v form.Values, _ *primitive.Details) { submitted = v },
			View: core.View{Label: "Apply", Children: []core.Node{
				field.Root{Label: "Resume", Name: "resume", Required: func() bool { return true }, View: core.View{Children: []core.Node{
					fileinput.Root{
						Multiple:      true,
						OnValueChange: func(_ []fileinput.File, d *primitive.Details) { reasons = append(reasons, d.Reason.String()) },
						View: core.View{Children: []core.Node{
							fileinput.Trigger{View: core.View{TestID: "trigger", Children: text("Choose")}},
							fileinput.List{Row: func(cx *core.Scope, file func() fileinput.File) core.Node {
								return fileinput.Item{View: core.View{TestID: "item-" + file().Name, Children: text(file().Name)}}
							}},
						}},
					},
				}}},
				form.Submit{View: core.View{TestID: "submit", Children: text("Send")}},
			}},
		}
	}, contract.Desktop)
	picked := file(t, "cv.pdf", 10)
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{picked} }
	if got := app.Find("id:trigger").Props.Label; got != "Resume" {
		t.Fatalf("trigger label %q, want the field's", got)
	}
	contract.CheckPattern(t, app, contract.PatternFormControl, contract.PatternOptions{Selector: "id:trigger", Trigger: "id:submit"})
	app.Press("id:submit")
	files := submitted.All("resume")
	if len(files) != 1 || files[0].(fileinput.File).Name != "cv.pdf" {
		t.Fatalf("submitted %v", submitted)
	}
	app.Post(func() { ctl.Reset() })
	app.Settle()
	if app.Exists("id:item-cv.pdf") || !slices.Equal(reasons, []string{"picker", "reset"}) {
		t.Fatalf("reset left the file; reasons %q", reasons)
	}
}
