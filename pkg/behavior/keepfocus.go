package behavior

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// KeepFocus waits this long for the new view, checking every keepFocusPoll
// after the updates that follow the change.
const (
	keepFocusWait = time.Second
	keepFocusPoll = 50 * time.Millisecond
	keepFocusPost = 3
)

// KeepFocus keeps the keyboard focus through a change that rebuilds the
// focused view, as a row that moves to another list or an item whose key
// changes: call it as the change that removes the focused view is made,
// with find returning the new view's Ref. Once the new view renders,
// within the updates that follow or up to a second later, it takes the
// focus. It does nothing when no view holds the focus as it is called or
// the focused view outlives the change, as when an agent or a shortcut
// moves another item, and gives up once the focus is on another view:
// the user moved it. On macOS, clicking a native button does not move
// keyboard focus to it by default, so KeepFocus takes effect on keyboard
// activation there and on both mouse and keyboard on Linux and Windows.
func KeepFocus(cx *core.Scope, find func() *core.Ref) {
	from := core.FocusedRef(cx)
	if from == nil || find == nil {
		return
	}
	// done focuses the new view once it is placed and reports whether
	// KeepFocus is finished.
	done := func() bool {
		if _, placed := from.Bounds(); placed || cx.Disposed() {
			// The focused view was not rebuilt: nothing to keep.
			return true
		}
		if now := core.FocusedRef(cx); now != nil {
			if _, placed := now.Bounds(); placed {
				return true // the user moved the focus
			}
		}
		to := find()
		if to == nil {
			return false
		}
		if _, placed := to.Bounds(); !placed {
			return false
		}
		if !to.HoldsFocus() {
			to.Focus()
		}
		return true
	}
	var poll func(left time.Duration)
	poll = func(left time.Duration) {
		if !done() && left > 0 {
			cx.AfterFunc(keepFocusPoll, func() { poll(left - keepFocusPoll) })
		}
	}
	var post func(n int)
	post = func(n int) {
		switch {
		case done():
		case n > 1:
			cx.Post(func() { post(n - 1) })
		default:
			cx.AfterFunc(keepFocusPoll, func() { poll(keepFocusWait - keepFocusPoll) })
		}
	}
	cx.Post(func() { post(keepFocusPost) })
}
