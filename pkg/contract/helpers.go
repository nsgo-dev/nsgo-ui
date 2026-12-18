package contract

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Announced reports an error unless the screen reader announcements made
// since the previous Announced call on app (app.Announced) include want in
// order, each said exactly, others allowed between them. With no want it
// reports an error if anything was announced. It then clears
// app.Announced, so the next call sees only later announcements.
func Announced(t testing.TB, app *nsgotest.App, want ...string) {
	t.Helper()
	said := app.Announced
	app.Announced = nil
	if len(want) == 0 {
		if len(said) > 0 {
			t.Errorf("Announced: want nothing announced, got %q", said)
		}
		return
	}
	i := 0
	for _, s := range said {
		if i < len(want) && s == want[i] {
			i++
		}
	}
	if i < len(want) {
		t.Errorf("Announced: %q not announced in order; announced %q", want[i], said)
	}
}

// ChangeCheck describes a committed change a ChangeLog must have seen.
// Empty fields, and a nil After, match anything.
type ChangeCheck struct {
	// Label is the component's label.
	Label string
	// Key is the state key that changed, as "value" or "open".
	Key string
	// After is the new value, compared by its fmt.Sprint text.
	After any
	// Reason is the change's behavior.Reason name, as "stepKey".
	Reason string
	// Source is who made it: "keyboard", "mouse", "touch", "pen",
	// "virtual", "agent", "programmatic" or "user".
	Source string
}

func (c ChangeCheck) matches(ch agent.Change) bool {
	return (c.Label == "" || c.Label == ch.Label) &&
		(c.Key == "" || c.Key == ch.Key) &&
		(c.After == nil || fmt.Sprint(c.After) == fmt.Sprint(ch.After)) &&
		(c.Reason == "" || c.Reason == ch.Reason) &&
		(c.Source == "" || c.Source == ch.Source)
}

func (c ChangeCheck) String() string {
	var parts []string
	for _, f := range []struct{ k, v string }{{"label", c.Label}, {"key", c.Key}, {"reason", c.Reason}, {"source", c.Source}} {
		if f.v != "" {
			parts = append(parts, f.k+"="+f.v)
		}
	}
	if c.After != nil {
		parts = append(parts, fmt.Sprintf("after=%v", c.After))
	}
	return "{" + strings.Join(parts, " ") + "}"
}

// ChangeLog records the committed changes a bridge's components report,
// with their reasons and sources, for Expect to check.
type ChangeLog struct {
	app     *nsgotest.App
	changes []agent.Change
}

// Changes starts recording the committed changes of the components bridge
// sees, until the app's root scope is cleaned up.
func Changes(app *nsgotest.App, bridge *agent.Bridge) *ChangeLog {
	l := &ChangeLog{app: app}
	app.Post(func() { bridge.Observe(func(ch agent.Change) { l.changes = append(l.changes, ch) }) })
	app.Settle()
	return l
}

// All returns the changes recorded since the previous Expect.
func (l *ChangeLog) All() []agent.Change {
	l.app.Settle()
	return append([]agent.Change(nil), l.changes...)
}

// Expect reports an error unless the changes recorded since the previous
// Expect include want in order, others allowed between them, or with no
// want, unless there were none. It then clears the log.
func (l *ChangeLog) Expect(t testing.TB, want ...ChangeCheck) {
	t.Helper()
	got := l.All()
	l.changes = nil
	if len(want) == 0 {
		if len(got) > 0 {
			t.Errorf("Changes: want no change, got %s", describeChanges(got))
		}
		return
	}
	i := 0
	for _, ch := range got {
		if i < len(want) && want[i].matches(ch) {
			i++
		}
	}
	if i < len(want) {
		t.Errorf("Changes: no change %v in order; changes %s", want[i], describeChanges(got))
	}
}

func describeChanges(chs []agent.Change) string {
	if len(chs) == 0 {
		return "none"
	}
	var b strings.Builder
	for i, ch := range chs {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "{label=%s key=%s after=%v reason=%s source=%s}", ch.Label, ch.Key, ch.After, ch.Reason, ch.Source)
	}
	return b.String()
}

// DragTarget is where Drag moves a view: To another view or By a distance.
type DragTarget struct {
	to string
	by core.Point
}

// To drags onto the middle of the view selector locates.
func To(selector string) DragTarget { return DragTarget{to: selector} }

// By drags by d, in points, Y growing downward.
func By(d core.Point) DragTarget { return DragTarget{by: d} }

// Drag puts a finger on the middle of the view selector locates, moves it
// as target says and lifts it, as nsgotest.App.Drag does: past the slop,
// views listening to touches and pans hear it, and the press under the
// finger is cancelled.
func Drag(app *nsgotest.App, selector string, target DragTarget) {
	if target.to != "" {
		app.DragTo(selector, target.to)
		return
	}
	app.Drag(selector, target.by)
}

// Platform is the family of platforms an app formats its keyboard
// shortcuts for: Command and the Apple glyphs (⌘K) on Apple platforms,
// Control and plus signs (Ctrl+K) on the others.
type Platform uint8

const (
	// PlatformApple is a macOS desktop, as Desktop.
	PlatformApple Platform = iota + 1
	// PlatformOther is a Windows desktop.
	PlatformOther
)

// Env returns the desktop environment of p.
func (p Platform) Env() core.Environment {
	if p == PlatformOther {
		return core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}
	}
	return desktopEnv
}

// OtherDesktop starts an nsgotest.App in a Windows desktop environment,
// PlatformOther's.
var OtherDesktop = nsgotest.Environment(PlatformOther.Env())

// SetPlatform switches app to p's desktop environment and settles, so
// shortcut labels (behavior.FormatShortcut, Shortcut.Label) show p's
// format. It sets the whole environment, left to right; pass p.Env() as
// CheckRTL's BaseEnv to keep it there.
func SetPlatform(app *nsgotest.App, p Platform) {
	app.SetEnvironment(p.Env())
}
