package preferences_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/preferences"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPreferencesSlotsAndStates(t *testing.T) {
	var (
		probe  *contract.DataProbe
		scheme *core.Signal[preferences.ColorSchemeValue]
		size   *core.Signal[string]
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		probe = contract.NewDataProbe(cx)
		scheme = core.NewSignal(cx, preferences.ColorSchemeLight)
		size = core.NewSignal(cx, "m")
		return core.View{Children: []core.Node{
			preferences.Preference[string]{
				Values: []string{"s", "m"}, Default: "m", Value: size.Get,
				OnValueChange: func(v string, _ *primitive.Details) { size.Set(v) },
				View: probe.Bind(core.View{TestID: "pref", Label: "Size", Children: []core.Node{
					preferences.Reset{View: probe.Bind(core.View{TestID: "pref-reset", Label: "Reset size"})},
				}}),
			},
			preferences.ColorScheme{
				Value:         scheme.Get,
				OnValueChange: func(v preferences.ColorSchemeValue, _ *primitive.Details) { scheme.Set(v) },
				View: probe.Bind(core.View{TestID: "scheme", Label: "Theme", Children: []core.Node{
					preferences.ColorSchemeToggle{View: probe.Bind(core.View{TestID: "toggle", Style: core.Style{Height: core.Pt(20)}})},
					preferences.Reset{View: probe.Bind(core.View{TestID: "scheme-reset"})},
				}}),
			},
		}}
	}, contract.Desktop)
	app.Settle()

	probe.CheckData(t, app, "id:pref", []string{"slot=preference"}, "stored")
	probe.CheckData(t, app, "id:pref-reset", []string{"slot=preference-reset", "default"})
	probe.CheckData(t, app, "id:scheme", []string{"slot=color-scheme", "appearance=light", "scheme=light"}, "light", "scheme-light")
	probe.CheckData(t, app, "id:toggle", []string{"slot=color-scheme-toggle", "appearance=light", "scheme=light"}, "pressed")
	probe.CheckData(t, app, "id:scheme-reset", []string{"slot=color-scheme-reset"}, "default")
	for _, id := range []string{"id:toggle", "id:pref-reset", "id:scheme-reset"} {
		if v := app.FindMounted(id); v.Props.Role != core.RoleButton {
			t.Fatalf("%s role = %v, want a button", id, v.Props.Role)
		}
	}

	app.Press("id:toggle")
	app.Settle()
	probe.CheckData(t, app, "id:toggle", []string{"appearance=dark", "scheme=dark", "pressed"})
	probe.CheckData(t, app, "id:scheme", []string{"appearance=dark", "scheme=dark"})
}
