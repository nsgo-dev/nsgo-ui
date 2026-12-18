package toast_test

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestToastShortcutOverModalDialog(t *testing.T) {
	var m *toast.Manager
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m = toast.NewManager(cx)
		return core.View{Children: []core.Node{
			dialog.Root{Label: "Edit", DefaultOpen: true, Children: []core.Node{
				dialog.Content{View: core.View{TestID: "panel", Children: []core.Node{core.Text{Content: "Body"}}}},
			}},
			toast.Toaster{Manager: m, Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
				return toast.Toast{View: core.View{TestID: "toast", Children: []core.Node{
					toast.Title{}, toast.Close{View: core.View{TestID: "close", Children: []core.Node{core.Text{Content: "×"}}}},
				}}}
			}},
		}}
	}, contract.Desktop)
	app.Post(func() { m.Add(toast.Message{Title: "Saved"}) })
	app.Settle()
	app.Key("f6")
	app.Advance(time.Millisecond)
	if !app.Find("id:toast").Focused {
		t.Fatal("F6 did not focus the toast over the modal dialog")
	}
	app.Press("id:close")
	if app.Exists("id:toast") || !app.Exists("id:panel") {
		t.Fatal("closing the toast must leave the dialog open")
	}
}
