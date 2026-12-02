package contract

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// DataProbe reads which data states parts show (core.PartStates.Data),
// such as their slot and state names: bind each part's View with Bind,
// then ask Shows. It styles the views it binds with an opacity of 0.05
// while they show the state asked about, through View.ClassFunc.
type DataProbe struct {
	asked *core.Signal[string]
}

// NewDataProbe returns a DataProbe for the views of the tree cx renders.
func NewDataProbe(cx *core.Scope) *DataProbe {
	return &DataProbe{asked: core.NewSignal(cx, "")}
}

// Bind returns v styled by what the probe asks about.
func (p *DataProbe) Bind(v core.View) core.View {
	own := v.ClassFunc
	v.ClassFunc = func() string {
		class := ""
		if own != nil {
			class = own()
		}
		if state := p.asked.Get(); state != "" {
			class += " [&[data-" + state + "]]:opacity-5"
		}
		return class
	}
	return v
}

// Shows reports whether the bound view with selector shows the data state
// state: a name, as "selected", or name=value, as "slot=tabs-tab".
func (p *DataProbe) Shows(app *nsgotest.App, selector, state string) bool {
	p.asked.Set(state)
	app.Settle()
	defer func() {
		p.asked.Set("")
		app.Settle()
	}()
	return app.FindMounted(selector).Style.Opacity == 0.05
}

// CheckData fails t unless the bound view with selector shows each of
// states and none of absent.
func (p *DataProbe) CheckData(t testing.TB, app *nsgotest.App, selector string, states []string, absent ...string) {
	t.Helper()
	for _, s := range states {
		if !p.Shows(app, selector, s) {
			t.Errorf("%s: data-%s is not shown", selector, s)
		}
	}
	for _, s := range absent {
		if p.Shows(app, selector, s) {
			t.Errorf("%s: data-%s is shown", selector, s)
		}
	}
}
