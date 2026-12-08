package nsgoui

import "github.com/nsgo-dev/nsgo/core"

import "github.com/nsgo-dev/nsgo/ui"

// systemControls reports whether ui.AdaptOf(cx) gives cx's controls the
// platform's own look, as ui's controls read it.
func systemControls(cx *core.Scope) bool {
	switch ui.AdaptOf(cx).System {
	case ui.SystemOn:
		return true
	case ui.SystemAuto:
		os := core.Untracked(cx, cx.Env().OS)
		return os == core.OSMacOS || os == core.OSIOS
	}
	return false
}

// compactForms builds a control in a small window's forms or not, as
// ui.AdaptOf(cx).Compact says, as ui's controls do: with CompactAuto again
// as the window crosses ui.CompactWidth.
func compactForms(cx *core.Scope, build func(cx *core.Scope, compact bool) core.Node) core.Node {
	switch ui.AdaptOf(cx).Compact {
	case ui.CompactOn:
		return build(cx, true)
	case ui.CompactAuto:
		env := cx.Env()
		narrow := core.NewMemo(cx, func() bool { return env.Window().Width < ui.CompactWidth })
		return core.Dynamic(func(cx *core.Scope) core.Node {
			compact := narrow.Get()
			return core.Func(func(cx *core.Scope) core.Node { return build(cx, compact) })
		})
	}
	return build(cx, false)
}
