// Package menubar is the internal coordination context between menubar.Root
// and the menu.Root components rendered inside it.
package menubar

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// Menu is one menu.Root registered with an enclosing menubar.Root.
type Menu struct {
	Label     func() string
	Open      func() bool
	Peek      func() bool
	Disabled  func() bool
	Trigger   func() *core.Ref
	OpenMenu  func(last, hover bool, reason behavior.Reason) error
	CloseMenu func(returnFocus bool, reason behavior.Reason) error
}

// Host is the menubar.Root context shared with its child menu.Roots.
type Host struct {
	Vertical              func() bool
	Disabled              func() bool
	FocusableWhenDisabled func() bool
	Register              func(cx *core.Scope, m *Menu)
	BindTrigger           func(cx *core.Scope, m *Menu, v core.View) core.View
	Opened                func(m *Menu, reason behavior.Reason)
	Move                  func(m *Menu, delta int, reason behavior.Reason) bool
	AnyOpen               func() bool
}

var hostKey = core.NewKey[*Host]("nsgo-ui/internal/menubar.Host", nil)

// Provide exposes h to menu components rendered under cx.
func Provide(cx *core.Scope, h *Host) { hostKey.Provide(cx, h) }

// Use returns the enclosing menubar Host, or nil outside a menubar.Root.
func Use(cx *core.Scope) *Host { return hostKey.Use(cx) }
