package command

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

type dialogCtx struct {
	cx      *core.Scope
	open    *primitive.State[bool]
	input   *core.Ref
	noClose bool
}

var dialogKey = core.NewKey[*dialogCtx]("nsgo-ui/command.dialog", nil)

// Dialog is a command palette in a modal dialog.Root: a keyboard Shortcut
// opens it with the focus in the palette's Input, focus stays inside while it
// is open and returns where it was as it closes, and running a command
// closes it. Its Children are the dialog's parts, with a Root inside the
// dialog.Content:
//
//	command.Dialog{Label: "Command palette", Children: []core.Node{
//		dialog.Backdrop{View: core.View{...}},
//		dialog.Content{View: core.View{Children: []core.Node{
//			command.Root{View: core.View{Label: "Commands", Children: ...}},
//		}}},
//	}}
//
// A dialog.Trigger may open it too. Agents see the "dialog" component and
// the palette's "command" component, which runs commands while the dialog is
// closed without opening it.
type Dialog struct {
	// Open makes the dialog controlled; OnOpenChange then stores changes.
	Open         func() bool
	DefaultOpen  bool
	OnOpenChange func(open bool, details *primitive.Details)
	// Label names the dialog for agents and the shortcut for help menus.
	Label     string
	LabelFunc func() string
	// Shortcut is the chord opening the dialog, "mod+k" when empty; it
	// fires while editing text too.
	Shortcut string
	// NoShortcut registers no shortcut.
	NoShortcut bool
	// NoCloseOnSelect keeps the dialog open after running a command.
	NoCloseOnSelect bool
	// Controller, when set, opens and closes the dialog from outside.
	Controller *dialog.Controller
	Children   []core.Node
}

// Render implements core.Node.
func (d Dialog) Render(cx *core.Scope) core.Node {
	dc := &dialogCtx{
		cx: cx,
		open: primitive.NewState(cx, primitive.StateOptions[bool]{
			Value:    d.Open,
			Default:  d.DefaultOpen,
			OnChange: d.OnOpenChange,
		}),
		noClose: d.NoCloseOnSelect,
	}
	dialogKey.Provide(cx, dc)
	if !d.NoShortcut {
		key := d.Shortcut
		if key == "" {
			key = "mod+k"
		}
		opts := behavior.ShortcutOptions{
			Key:          key,
			AllowInInput: true,
			OnTrigger:    primitive.KeyHandler(cx, func() { dc.open.Set(true, behavior.ReasonKeyboard) }),
		}
		if d.Label != "" || d.LabelFunc != nil {
			opts.Title = primitive.LabelOf(core.View{Label: d.Label, LabelFunc: d.LabelFunc}, "")
		}
		behavior.NewShortcut(cx, opts)
	}
	return dialog.Root{
		Label:        d.Label,
		LabelFunc:    d.LabelFunc,
		Open:         dc.open.Get,
		OnOpenChange: func(open bool, det *primitive.Details) { dc.open.Set(open, det.Reason) },
		InitialFocus: func() *core.Ref { return dc.input },
		Controller:   d.Controller,
		Children:     d.Children,
	}
}
