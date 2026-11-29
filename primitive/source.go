package primitive

import (
	"runtime"
	"sync"
	"weak"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
)

// input is what one window's parts recorded of the user's input: the
// pointer that went down in the press now under way, and the device of the
// last input they saw.
type input struct {
	down     agent.ChangeSource
	last     agent.ChangeSource
	tracking bool
}

var (
	inputsMu sync.Mutex
	inputs   = map[weak.Pointer[core.Env]]*input{}
)

func inputOf(cx *core.Scope) *input {
	if cx == nil || !cx.HasTree() {
		return nil
	}
	env := cx.Env()
	key := weak.Make(env)
	inputsMu.Lock()
	defer inputsMu.Unlock()
	in := inputs[key]
	if in == nil {
		in = &input{}
		inputs[key] = in
		runtime.AddCleanup(env, func(k weak.Pointer[core.Env]) {
			inputsMu.Lock()
			delete(inputs, k)
			inputsMu.Unlock()
		}, key)
	}
	return in
}

// track turns on the window's mouse button tracking, so a press going down
// can tell a mouse from a finger; the platform reports a button held only
// once something has read them.
func track(cx *core.Scope) {
	if in := inputOf(cx); in != nil && !in.tracking {
		in.tracking = true
		cx.Untrack(func() { core.MouseButtonsDown(cx) })
	}
}

func mouseHeld(cx *core.Scope) bool {
	if cx == nil || !cx.HasTree() {
		return false
	}
	held := false
	cx.Untrack(func() { held = len(core.MouseButtonsDown(cx)) > 0 })
	return held
}

// pressDown records a pointer going down on a part: a mouse while a mouse
// button is held, a finger otherwise.
func pressDown(cx *core.Scope) {
	in := inputOf(cx)
	if in == nil {
		return
	}
	in.down = agent.SourceTouch
	if mouseHeld(cx) {
		in.down = agent.SourceMouse
	}
	in.last = in.down
}

// pressSource is the device of ev on cx's window, as SourceOf reports it.
func pressSource(cx *core.Scope, ev core.PressEvent) agent.ChangeSource {
	switch in := inputOf(cx); {
	case ev.Keyboard:
		return agent.SourceKeyboard
	case in != nil && in.down != agent.SourceUser:
		return in.down
	case mouseHeld(cx):
		return agent.SourceMouse
	case ev.Position == (core.Point{}) && ev.PagePosition == (core.Point{}):
		// Assistive technology presses at the view's origin with no
		// pointer going down.
		return agent.SourceVirtual
	default:
		return agent.SourceTouch
	}
}

// note records src as the window's last input and ends the press under way.
func note(cx *core.Scope, src agent.ChangeSource) {
	if in := inputOf(cx); in != nil {
		in.last, in.down = src, agent.SourceUser
	}
}

// SourceOf returns the device that made ev on cx's window: SourceKeyboard
// for a core.KeyEvent and a press made with Return or Space, SourceMouse for
// mouse events, SourceTouch for a core.TouchEvent, and for any other press
// the pointer recorded going down on a part bound with Part.Scope (a mouse
// while a mouse button is held, a finger otherwise), or SourceVirtual for a
// press no pointer went down for, as a screen reader's activation. Other
// events report the source active on cx (agent.Source).
func SourceOf(cx *core.Scope, ev any) agent.ChangeSource {
	switch e := ev.(type) {
	case core.PressEvent:
		return pressSource(cx, e)
	case core.KeyEvent:
		return agent.SourceKeyboard
	case core.MouseEvent, core.MouseButtonEvent, core.ContextMenuEvent:
		return agent.SourceMouse
	case core.TouchEvent:
		return agent.SourceTouch
	}
	return agent.Source(cx)
}

// IsFocusFromKeyboard reports whether focus arriving now on cx's window
// came from the keyboard rather than a pointer, as focus-visible styles
// decide: true before any input and after a key, false while a mouse button
// is held or when the last input the window's parts recorded was a pointer
// press. Components open a tooltip or show a focus ring only then.
func IsFocusFromKeyboard(cx *core.Scope) bool {
	if mouseHeld(cx) {
		return false
	}
	in := inputOf(cx)
	return in == nil || !in.last.IsPointer()
}

// withInput runs the handlers of one press under its device.
func withInput(cx *core.Scope, src agent.ChangeSource, fn func()) {
	if active := agent.Source(cx); active == agent.SourceAgent || active == agent.SourceProgrammatic {
		// A press an agent or the app simulates keeps their source.
		fn()
		return
	}
	defer note(cx, src)
	agent.WithSource(cx, src, fn)
}

// KeyHandler wraps fn, the handler of a key binding (cx.OnKey, cx.OnKeyWith),
// so the changes it requests report SourceKeyboard, as TrackInput does for a
// part's own keys.
func KeyHandler(cx *core.Scope, fn func()) func() {
	return func() { withInput(cx, agent.SourceKeyboard, fn) }
}
