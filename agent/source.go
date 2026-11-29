package agent

import (
	"runtime"
	"sync"
	"weak"

	"github.com/nsgo-dev/nsgo/core"
)

// ChangeSource reports what initiated a component state change: the input
// device a person used, an agent acting through Bridge.Act, or application
// code.
type ChangeSource uint8

const (
	// SourceUser is user input whose device is unknown. Components resolve
	// it to a device source where they can (primitive.NewDetails).
	SourceUser ChangeSource = iota
	// SourceAgent is an action executed through Bridge.Act.
	SourceAgent
	// SourceProgrammatic is an imperative change initiated by application
	// code: a controlled value, a controller call or a State set for
	// behavior.ReasonProgrammatic.
	SourceProgrammatic
	// SourceKeyboard is a key: Return or Space pressing a control, an arrow
	// moving through a list, Escape closing a popup, typing.
	SourceKeyboard
	// SourceMouse is a mouse button, wheel or hover.
	SourceMouse
	// SourceTouch is a finger on a touch screen, or a pointer of unknown
	// kind that held no mouse button.
	SourceTouch
	// SourcePen is a stylus, reported where a platform tells it apart.
	SourcePen
	// SourceVirtual is assistive technology activating a control with no
	// pointer going down and no key, as a screen reader's activate action.
	SourceVirtual
)

func (s ChangeSource) String() string {
	switch s {
	case SourceAgent:
		return "agent"
	case SourceProgrammatic:
		return "programmatic"
	case SourceKeyboard:
		return "keyboard"
	case SourceMouse:
		return "mouse"
	case SourceTouch:
		return "touch"
	case SourcePen:
		return "pen"
	case SourceVirtual:
		return "virtual"
	default:
		return "user"
	}
}

// IsUser reports whether a person initiated the change, with a known device
// or not.
func (s ChangeSource) IsUser() bool { return s != SourceAgent && s != SourceProgrammatic }

// IsPointer reports whether the source is a mouse, a finger or a pen.
func (s ChangeSource) IsPointer() bool {
	return s == SourceMouse || s == SourceTouch || s == SourcePen
}

// window holds what one window's components share across their events: the
// ChangeSource active while a handler runs.
type window struct{ source ChangeSource }

var (
	windowsMu sync.Mutex
	windows   = map[weak.Pointer[core.Env]]*window{}
)

// windowOf returns the per-window state of cx's window, made on first use
// and dropped with the window's environment.
func windowOf(cx *core.Scope) *window {
	if cx == nil {
		return nil
	}
	env := cx.Env()
	if env == nil {
		return nil
	}
	key := weak.Make(env)
	windowsMu.Lock()
	defer windowsMu.Unlock()
	w := windows[key]
	if w == nil {
		w = &window{}
		windows[key] = w
		runtime.AddCleanup(env, func(k weak.Pointer[core.Env]) {
			windowsMu.Lock()
			delete(windows, k)
			windowsMu.Unlock()
		}, key)
	}
	return w
}

// Source returns the ChangeSource active on cx: the one WithSource set
// around the running code on cx's window, or on the Bridge registry cx is
// under (so an agent action reaches components in another window of the
// same bridge), or SourceUser outside both.
func Source(cx *core.Scope) ChangeSource {
	if w := windowOf(cx); w != nil && w.source != SourceUser {
		return w.source
	}
	if r := registryKey.Use(cx); r != nil {
		return r.source
	}
	return SourceUser
}

// WithSource runs fn with the ChangeSource of cx's window, and of the Bridge
// registry cx is under, set to src, so every change fn requests reports
// src. It works with or without a Bridge:
// Bridge.Act runs actions under SourceAgent, and components run the
// handlers of a press or a key under the device that made it.
func WithSource(cx *core.Scope, src ChangeSource, fn func()) {
	if r := registryKey.Use(cx); r != nil {
		prev := r.source
		r.source = src
		defer func() { r.source = prev }()
	}
	if w := windowOf(cx); w != nil {
		prev := w.source
		w.source = src
		defer func() { w.source = prev }()
	}
	fn()
}

// KeepSource returns fn bound to the ChangeSource active on cx now, for work
// deferred past the running handler (a timer, cx.Post, an effect after a
// commit): the returned func runs fn under that source, so a popup an agent
// opened after a delay still reports SourceAgent.
func KeepSource(cx *core.Scope, fn func()) func() {
	src := Source(cx)
	return func() { WithSource(cx, src, fn) }
}
