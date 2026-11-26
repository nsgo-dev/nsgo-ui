package behavior

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/core"
)

const defaultTypeaheadTimeout = time.Second

// TypeaheadOptions configures a Typeahead prefix matcher.
type TypeaheadOptions struct {
	// Timeout resets the typed buffer after inactivity; defaults to 1s.
	Timeout time.Duration
}

// Typeahead accumulates printable characters within a time window and locates
// matching items by visible label prefix, cycling through matches when the same
// character is pressed repeatedly.
type Typeahead struct {
	cx      *core.Scope
	timeout time.Duration
	query   string
	lastAt  time.Time
}

// NewTypeahead creates a Typeahead matcher using cx's clock (supporting manual
// clocks in tests).
func NewTypeahead(cx *core.Scope, opts TypeaheadOptions) *Typeahead {
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTypeaheadTimeout
	}
	return &Typeahead{cx: cx, timeout: timeout}
}

// Reset clears the buffered query immediately.
func (t *Typeahead) Reset() {
	t.query = ""
	t.lastAt = time.Time{}
}

// Query returns the active prefix buffer, or empty if expired.
func (t *Typeahead) Query() string {
	if t.query != "" && t.cx.Now().Sub(t.lastAt) > t.timeout {
		t.Reset()
	}
	return t.query
}

// IsKey reports whether key (from core.KeyEvent.Key) is a printable single-rune
// character suitable for typeahead when no command/control/alt modifier is held.
func IsTypeaheadKey(ev core.KeyEvent) (string, bool) {
	if ev.Modifiers.Control || ev.Modifiers.Alt || ev.Modifiers.Platform {
		return "", false
	}
	r, size := utf8.DecodeRuneInString(ev.Key)
	if r == utf8.RuneError || size != len(ev.Key) || !unicode.IsPrint(r) {
		return "", false
	}
	return ev.Key, true
}

// Match appends ch to the active query (resetting if expired) and searches
// count items starting after current when cycling a repeated single letter or
// from current when extending a multi-character prefix. Disabled items are skipped.
func (t *Typeahead) Match(ch string, count int, label func(int) string, disabled func(int) bool, current int) (int, bool) {
	if count <= 0 || ch == "" {
		return -1, false
	}
	now := t.cx.Now()
	if !t.lastAt.IsZero() && now.Sub(t.lastAt) > t.timeout {
		t.query = ""
	}
	t.lastAt = now

	folded := strings.ToLower(ch)
	if t.query == "" && strings.TrimSpace(folded) == "" {
		return -1, false
	}

	repeatSingle := len(t.query) > 0 && allSameRune(t.query, folded)
	if repeatSingle {
		// Pressing "a", "a", "a" cycles items starting with "a".
		t.query = folded
		start := 0
		if current >= 0 {
			start = (current + 1) % count
		}
		return t.findPrefix(folded, count, label, disabled, start)
	}

	t.query += folded
	start := max(current, 0)
	if idx, ok := t.findPrefix(t.query, count, label, disabled, start); ok {
		return idx, true
	}
	// If extending the buffer matched nothing, fall back to the new character alone.
	if len(t.query) > len(folded) {
		t.query = folded
		next := 0
		if current >= 0 {
			next = (current + 1) % count
		}
		return t.findPrefix(folded, count, label, disabled, next)
	}
	return -1, false
}

func (t *Typeahead) findPrefix(prefix string, count int, label func(int) string, disabled func(int) bool, start int) (int, bool) {
	for offset := range count {
		idx := (start + offset) % count
		if disabled != nil && disabled(idx) {
			continue
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(label(idx))), prefix) {
			return idx, true
		}
	}
	return -1, false
}

func allSameRune(s, target string) bool {
	tr, ts := utf8.DecodeRuneInString(target)
	if tr == utf8.RuneError || ts != len(target) {
		return false
	}
	for _, r := range s {
		if r != tr {
			return false
		}
	}
	return true
}
