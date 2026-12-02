// Package calendar is a headless, unstyled month grid for picking one date,
// several dates or a range: a Root holding the value and the month shown,
// and parts the app places and styles.
//
//	calendar.Root{Mode: calendar.Range, View: core.View{Label: "Stay", Children: ...}}
//	  calendar.Previous{View: ...}
//	  calendar.Heading{View: ...}
//	  calendar.Next{View: ...}
//	  calendar.Grid{View: ...}            // Offset 1, 2, ... for more months
//	    calendar.Weekdays{View: ...}      // Weekday{Day} per column
//	    calendar.Weeks{View: ..., Day: func(cx *core.Scope, day date.ISODate) core.Node {
//	      return calendar.Day{Date: day, View: ...}
//	    }}
//
// A Grid with no children renders Weekdays and Weeks itself, and a Day with
// no children shows its day number. MonthSelect and YearSelect jump to a
// month or a year through a base.Select.
//
// The value is a []date.ISODate: one date in Single mode, the dates picked
// in Multiple mode (ascending) and a range's start and end in Range mode. A
// range takes two picks: the first is its anchor, the days between it and
// the day under the pointer or the keyboard show "preview", and the second
// pick reports the range, in either order. Escape drops the anchor.
//
// The days are one Tab stop: the day the keyboard was last on while it is
// shown, else the first selected day shown, else today, else the first day
// that can be picked. The arrows move a day (Left and Right mirrored in RTL)
// and a week, Home and End to the week's edges, Page Up and Page Down a
// month and with Shift a year, turning the months as the keyboard leaves
// them; Enter and Space pick. A change of month is announced.
//
// Days before Min or after Max are disabled, and the keyboard stays within
// them; days Unavailable matches, and while a range is drafted the days
// that would make it shorter than MinDays, longer than MaxDays or span an
// unavailable day (unless AllowUnavailable), keep the focus but cannot be
// picked.
//
// Every part renders on base: Previous, Next and every Day are base.Button,
// MonthSelect and YearSelect base.Select, and the matchers On, Between,
// DaysOfWeek, Before and After are base's DisabledMatcher functions. The
// month grid itself is nsgo-ui's until base.Calendar takes parts placed by
// the app (see docs/architecture.md). Every part shows its slot
// ("calendar", "calendar-previous", "calendar-next", "calendar-heading",
// "calendar-month-select", "calendar-year-select", "calendar-grid",
// "calendar-weekdays", "calendar-weekday", "calendar-weeks",
// "calendar-week", "calendar-day"); a Day shows "selected", "today",
// "disabled", "unavailable", "outside", "range-start", "range-middle",
// "range-end" and "preview", Previous and Next "disabled", and the root
// "disabled" and "readonly".
//
// Root registers a "calendar" component with the active agent.Bridge
// exposing "value" (ISO dates), "month" ("YYYY-MM"), "mode" and, while a
// range is drafted, "anchor", with the "select" (a date, picked as a press
// would), "setValue" (dates), "clear", "setMonth" ("YYYY-MM" or a date),
// "next" and "previous" actions. Inside a form.Root the value is submitted
// under Name: each date, or a range as "start/end".
package calendar

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Mode is what a calendar picks.
type Mode uint8

const (
	// Single picks one date.
	Single Mode = iota
	// Multiple picks any dates, each press adding or removing one.
	Multiple
	// Range picks a start and an end.
	Range
)

func (m Mode) String() string {
	switch m {
	case Multiple:
		return "multiple"
	case Range:
		return "range"
	}
	return "single"
}

// PageBy is how far Previous and Next turn the months.
type PageBy uint8

const (
	// PageVisible turns by the months shown.
	PageVisible PageBy = iota
	// PageSingle turns by one month.
	PageSingle
)

// WeekdayFormat is how long a Weekday's name is.
type WeekdayFormat uint8

const (
	// WeekdayShort is two letters or so: "We".
	WeekdayShort WeekdayFormat = iota
	// WeekdayNarrow is a letter: "W".
	WeekdayNarrow
	// WeekdayAbbreviated is "Wed".
	WeekdayAbbreviated
	// WeekdayWide is "Wednesday".
	WeekdayWide
)

func (f WeekdayFormat) width() date.Width {
	switch f {
	case WeekdayNarrow:
		return date.Narrow
	case WeekdayAbbreviated:
		return date.Abbreviated
	case WeekdayWide:
		return date.Wide
	}
	return date.ShortWidth
}

// Data states of a Day beside the shared ones (primitive.DataSelected,
// primitive.DataDisabled).
const (
	DataToday       = "today"
	DataUnavailable = "unavailable"
	DataOutside     = "outside"
	DataRangeStart  = "range-start"
	DataRangeMiddle = "range-middle"
	DataRangeEnd    = "range-end"
	DataPreview     = "preview"
)

// The reasons of a calendar's changes: a day pressed or picked with Enter
// or Space is behavior.ReasonItemPress, a month turned by Previous or Next
// ReasonItemPress too, by the keyboard leaving the months shown
// ReasonListNavigation, by MonthSelect or YearSelect ReasonSelect, and by a
// Controller or an agent ReasonImperative.

// Root owns the value and the month shown. Its View defaults to RoleGroup
// labelled "Calendar"; View.Disabled disables every part.
type Root struct {
	View core.View
	// Mode is Single, Multiple or Range.
	Mode Mode
	// Value makes the value controlled; OnValueChange must store it.
	Value func() []date.ISODate
	// DefaultValue is the initial value when Value is nil.
	DefaultValue []date.ISODate
	// OnValueChange runs before each change; Details.Cancel keeps the
	// current value.
	OnValueChange func(value []date.ISODate, details *primitive.Details)
	// OnValueCommit reports each change once it is applied.
	OnValueCommit func(value []date.ISODate, details *primitive.Details)
	// Deselectable lets a press on the selected date clear it in Single
	// mode, and on a range's anchor drop it in Range mode; Multiple always
	// removes a selected date.
	Deselectable bool
	// Month makes the first month shown controlled, any day of it;
	// OnMonthChange must store it.
	Month func() date.ISODate
	// DefaultMonth is the first month shown when Month is nil: the first
	// date of the value, else today, when zero.
	DefaultMonth date.ISODate
	// OnMonthChange runs before the months turn, with the first of the
	// first month shown; Details.Cancel keeps them.
	OnMonthChange func(month date.ISODate, details *primitive.Details)
	// Months is how many months show, one Grid each; 0 is 1.
	Months int
	// PageBy is how far Previous and Next turn the months.
	PageBy PageBy
	// Min and Max bound the days: the days outside are disabled and the
	// months stop at theirs. A zero bound is open.
	Min, Max date.ISODate
	// Unavailable matches the days that cannot be picked.
	Unavailable []Matcher
	// MinDays and MaxDays bound how many days a range spans, both ends
	// counted; 0 is no bound.
	MinDays, MaxDays int
	// AllowUnavailable lets a range span unavailable days.
	AllowUnavailable bool
	// ReadOnly keeps the days focusable but stops a person or an agent from
	// changing the value.
	ReadOnly func() bool
	// Locale names the months and days, a BCP 47 tag; i18n.Language(cx)
	// when empty.
	Locale string
	// WeekStartsOn is the first day of the week, 1 for Monday to 7 for
	// Sunday as ISO 8601 numbers them; the locale's (the user's own setting
	// when Locale is empty) when 0.
	WeekStartsOn int
	// WeekdayFormat is how long a Weekday's name is.
	WeekdayFormat WeekdayFormat
	// FixedWeeks always shows 6 weeks, so the grid keeps its height.
	FixedWeeks bool
	// ShowOutsideDays shows the days of the months around in the first and
	// last weeks; otherwise their cells stay empty and hidden.
	ShowOutsideDays bool
	// Today returns today's date; the wall clock's in TimeZone when nil.
	Today func() date.ISODate
	// TimeZone is the IANA time zone today is read in, as "Asia/Shanghai";
	// the local one when empty.
	TimeZone string
	// Controller, when set, reads and changes the value and the month from
	// outside.
	Controller *Controller
	// Name is what an enclosing form.Root submits the value under; empty
	// takes the enclosing field.Root's Name.
	Name string
}

type rootCtx struct {
	cx    *core.Scope
	comp  *primitive.Component
	state *primitive.State[[]date.ISODate]
	month *primitive.State[date.ISODate]
	cfg   Root

	locale    string
	weekStart time.Weekday
	today     *core.Memo[date.ISODate]

	// anchor is a drafted range's first pick; preview the day the pointer
	// or the keyboard is on while it is; cursor the day the keyboard was
	// last on and focusTo the day it goes to next.
	anchor, preview, cursor, focusTo *core.Signal[date.ISODate]
	// reach is how far a drafted range may go from its anchor before an
	// unavailable day stops it.
	reach *core.Memo[[2]date.ISODate]
	// tabStop is stop's day, worked out once for every day.
	tabStop *core.Memo[date.ISODate]
}

var rootKey = core.NewKey[*rootCtx]("nsgo-ui/calendar.Root", nil)

func use(cx *core.Scope, part string) *rootCtx {
	r := rootKey.Use(cx)
	if r == nil {
		panic("calendar." + part + " must be rendered inside calendar.Root")
	}
	return r
}

// normalize returns v in mode's shape: at most one date for Single, the
// dates sorted without repeats for Multiple and a start and an end for
// Range; zero dates are dropped.
func normalize(v []date.ISODate, mode Mode) []date.ISODate {
	v = slices.DeleteFunc(slices.Clone(v), date.ISODate.IsZero)
	switch mode {
	case Single:
		if len(v) > 1 {
			v = v[:1]
		}
	case Multiple:
		slices.SortFunc(v, date.ISODate.Compare)
		v = slices.Compact(v)
	case Range:
		if len(v) == 0 {
			return nil
		}
		a, b := v[0], v[0]
		if len(v) > 1 {
			b = v[1]
		}
		if b.Before(a) {
			a, b = b, a
		}
		v = []date.ISODate{a, b}
	}
	if len(v) == 0 {
		return nil
	}
	return v
}

// ISOStrings writes dates as YYYY-MM-DD.
func ISOStrings(dates []date.ISODate) []string {
	out := make([]string, len(dates))
	for i, d := range dates {
		out[i] = d.String()
	}
	return out
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	label := v.Label
	if label == "" && v.LabelFunc == nil {
		label = "Calendar"
	}
	r := &rootCtx{cx: cx, cfg: c}
	r.comp = primitive.New(cx, primitive.Spec{
		Kind:      "calendar",
		Slot:      primitive.Slot("calendar", ""),
		Label:     label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Role:      core.RoleGroup,
		Disabled:  v.Disabled,
		ReadOnly:  c.ReadOnly,
	})
	r.locale = c.Locale
	if r.locale == "" {
		r.locale = core.Untracked(cx, func() string { return i18n.Language(cx) })
	}
	switch {
	case c.WeekStartsOn >= 1 && c.WeekStartsOn <= 7:
		r.weekStart = time.Weekday(c.WeekStartsOn % 7)
	case c.Locale != "":
		r.weekStart = date.FirstDayOfWeek(c.Locale)
	default:
		r.weekStart = time.Weekday(core.Untracked(cx, func() int { return i18n.Regional(cx).FirstDayOfWeek }) % 7)
	}
	r.today = core.NewMemo(cx, func() date.ISODate {
		if c.Today != nil {
			return c.Today()
		}
		loc := time.Local
		if c.TimeZone != "" {
			if l, err := time.LoadLocation(c.TimeZone); err == nil {
				loc = l
			}
		}
		return date.FromTime(cx.WallTime().In(loc))
	})
	r.anchor = core.NewSignal(cx, date.ISODate{})
	r.preview = core.NewSignal(cx, date.ISODate{})
	r.cursor = core.NewSignal(cx, date.ISODate{})
	r.focusTo = core.NewSignal(cx, date.ISODate{})

	var value func() []date.ISODate
	if c.Value != nil {
		value = func() []date.ISODate { return normalize(c.Value(), c.Mode) }
	}
	r.state = primitive.NewStateFunc(cx, primitive.StateOptions[[]date.ISODate]{
		Value:    value,
		Default:  normalize(c.DefaultValue, c.Mode),
		Disabled: r.comp.Disabled,
		ReadOnly: r.comp.ReadOnly,
		OnChange: c.OnValueChange,
		OnCommit: c.OnValueCommit,
	}, slices.Equal)

	var month func() date.ISODate
	if c.Month != nil {
		month = func() date.ISODate { return r.clampPage(date.StartOfMonth(c.Month())) }
	}
	first := c.DefaultMonth
	if first.IsZero() {
		if v := r.state.Peek(); len(v) > 0 {
			first = v[0]
		} else {
			first = r.today.GetUntracked()
		}
	}
	r.month = primitive.NewState(cx, primitive.StateOptions[date.ISODate]{
		Value:   month,
		Default: r.clampPage(date.StartOfMonth(first)),
		OnChange: func(m date.ISODate, d *primitive.Details) {
			if c.OnMonthChange != nil {
				c.OnMonthChange(m, d)
			}
		},
		OnCommit: func(m date.ISODate, d *primitive.Details) {
			if d.Reason != behavior.ReasonProgrammatic {
				behavior.Announce(cx, core.Untracked(cx, r.title), behavior.Polite)
			}
		},
	})
	r.reach = core.NewMemo(cx, r.computeReach)
	r.tabStop = core.NewMemo(cx, r.stop)

	c.Controller.attach(cx, r)
	r.register()
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name:    c.Name,
		Entries: func() []any { return entries(r.state.Get(), c.Mode) },
		Focus:   r.focusStop,
	})
	rootKey.Provide(cx, r)
	v.PartStates = primitive.MergeStates(v.PartStates, primitive.DataStates(func() []string {
		if r.comp.Disabled() {
			return []string{primitive.DataDisabled}
		}
		return nil
	}))
	return r.comp.Root(v)
}

// entries submits each date, or a range as "start/end".
func entries(v []date.ISODate, mode Mode) []any {
	if mode == Range && len(v) == 2 {
		return []any{v[0].String() + "/" + v[1].String()}
	}
	out := make([]any, len(v))
	for i, d := range v {
		out[i] = d.String()
	}
	return out
}

func (r *rootCtx) months() int { return max(r.cfg.Months, 1) }

// clampPage keeps the first month shown where the months shown stay within
// Min and Max.
func (r *rootCtx) clampPage(m date.ISODate) date.ISODate {
	if !r.cfg.Max.IsZero() {
		if last := date.AddMonths(date.StartOfMonth(r.cfg.Max), 1-r.months()); m.After(last) {
			m = last
		}
	}
	if !r.cfg.Min.IsZero() {
		if lo := date.StartOfMonth(r.cfg.Min); m.Before(lo) {
			m = lo
		}
	}
	return m
}

// page returns the first of the first month shown, tracked.
func (r *rootCtx) page() date.ISODate { return r.clampPage(date.StartOfMonth(r.month.Get())) }

// monthAt returns the first of the month shown at offset, tracked.
func (r *rootCtx) monthAt(offset int) date.ISODate { return date.AddMonths(r.page(), offset) }

// shows reports whether d is in a month shown, tracked.
func (r *rootCtx) shows(d date.ISODate) bool {
	p := r.page()
	return !d.Before(p) && d.Before(date.AddMonths(p, r.months()))
}

// inBounds reports whether d is within Min and Max.
func (r *rootCtx) inBounds(d date.ISODate) bool {
	return (r.cfg.Min.IsZero() || !d.Before(r.cfg.Min)) && (r.cfg.Max.IsZero() || !d.After(r.cfg.Max))
}

func (r *rootCtx) clamp(d date.ISODate) date.ISODate { return date.ClampDate(d, r.cfg.Min, r.cfg.Max) }

// unavailable reports whether a matcher of Unavailable matches d.
func (r *rootCtx) unavailable(d date.ISODate) bool {
	for _, m := range r.cfg.Unavailable {
		if m != nil && m(d) {
			return true
		}
	}
	return false
}

// spanScan is how far computeReach looks for an unavailable day.
const spanScan = 400

// computeReach is the days a drafted range may run to from its anchor:
// up to the nearest unavailable day on each side, within spanScan days.
func (r *rootCtx) computeReach() [2]date.ISODate {
	a := r.anchor.Get()
	if a.IsZero() || r.cfg.AllowUnavailable || len(r.cfg.Unavailable) == 0 {
		return [2]date.ISODate{}
	}
	var out [2]date.ISODate
	for i, step := range []int{-1, 1} {
		for n := 1; n <= spanScan; n++ {
			d := date.AddDays(a, step*n)
			if r.unavailable(d) {
				out[i] = d
				break
			}
		}
	}
	return out
}

// draftBlocks reports whether a drafted range cannot end on d, tracked.
func (r *rootCtx) draftBlocks(d date.ISODate) bool {
	a := r.anchor.Get()
	if a.IsZero() {
		return false
	}
	n := abs(date.DaysBetween(a, d)) + 1
	if r.cfg.MinDays > 0 && n < r.cfg.MinDays && !(d == a && r.cfg.Deselectable) {
		return true
	}
	if r.cfg.MaxDays > 0 && n > r.cfg.MaxDays {
		return true
	}
	if r.cfg.AllowUnavailable || len(r.cfg.Unavailable) == 0 {
		return false
	}
	reach := r.reach.Get()
	lo, hi := d, a
	if a.Before(d) {
		lo, hi = a, d
	}
	if n > spanScan {
		return true
	}
	return !reach[0].IsZero() && !reach[0].Before(lo) || !reach[1].IsZero() && !reach[1].After(hi)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// blocked reports whether d keeps the focus but cannot be picked: it is
// unavailable, or a drafted range cannot end on it. Tracked.
func (r *rootCtx) blocked(d date.ISODate) bool { return r.unavailable(d) || r.draftBlocks(d) }

// pickable reports whether a press on d changes the value, tracked.
func (r *rootCtx) pickable(d date.ISODate) bool {
	return !r.comp.Disabled() && !r.comp.ReadOnly() && r.inBounds(d) && !r.blocked(d)
}

// drafting reports whether a range is half picked, tracked.
func (r *rootCtx) drafting() bool { return !r.anchor.Get().IsZero() }

// selected reports whether d shows selected, tracked.
func (r *rootCtx) selected(d date.ISODate) bool {
	if a := r.anchor.Get(); !a.IsZero() {
		return d == a
	}
	v := r.state.Get()
	if r.cfg.Mode == Range {
		return len(v) == 2 && !d.Before(v[0]) && !d.After(v[1])
	}
	return slices.Contains(v, d)
}

// rangeData returns the range states of d, tracked.
func (r *rootCtx) rangeData(d date.ISODate) []string {
	if r.cfg.Mode != Range || r.drafting() {
		return nil
	}
	v := r.state.Get()
	if len(v) != 2 || d.Before(v[0]) || d.After(v[1]) {
		return nil
	}
	var out []string
	if d == v[0] {
		out = append(out, DataRangeStart)
	}
	if d == v[1] {
		out = append(out, DataRangeEnd)
	}
	if d != v[0] && d != v[1] {
		out = append(out, DataRangeMiddle)
	}
	return out
}

// previewed reports whether d is in the range a drafted range would make
// ending on the day the pointer or the keyboard is on, tracked.
func (r *rootCtx) previewed(d date.ISODate) bool {
	a, p := r.anchor.Get(), r.preview.Get()
	if a.IsZero() || p.IsZero() {
		return false
	}
	lo, hi := a, p
	if p.Before(a) {
		lo, hi = p, a
	}
	return !d.Before(lo) && !d.After(hi)
}

// pick picks d as a press would for reason, and reports whether it did.
func (r *rootCtx) pick(d date.ISODate, reason behavior.Reason) bool {
	cx := r.cx
	if !core.Untracked(cx, func() bool { return r.pickable(d) }) {
		return false
	}
	cur := r.state.Peek()
	switch r.cfg.Mode {
	case Single:
		next := []date.ISODate{d}
		if slices.Equal(cur, next) {
			if !r.cfg.Deselectable {
				return false
			}
			next = nil
		}
		return r.state.Set(next, reason)
	case Multiple:
		next := slices.Clone(cur)
		if i := slices.Index(next, d); i >= 0 {
			next = slices.Delete(next, i, i+1)
		} else {
			next = normalize(append(next, d), Multiple)
		}
		if len(next) == 0 {
			next = nil
		}
		return r.state.Set(next, reason)
	}
	a := r.anchor.GetUntracked()
	if a.IsZero() {
		cx.Batch(func() {
			r.anchor.Set(d)
			r.preview.Set(d)
		})
		return true
	}
	if d == a && r.cfg.Deselectable {
		r.cancelDraft()
		return true
	}
	r.cancelDraft()
	return r.state.Set(normalize([]date.ISODate{a, d}, Range), reason)
}

// cancelDraft drops a drafted range's anchor, and reports whether there
// was one.
func (r *rootCtx) cancelDraft() bool {
	if r.anchor.GetUntracked().IsZero() {
		return false
	}
	r.cx.Batch(func() {
		r.anchor.Set(date.ISODate{})
		r.preview.Set(date.ISODate{})
	})
	return true
}

// setMonth shows the months from m's for reason.
func (r *rootCtx) setMonth(m date.ISODate, reason behavior.Reason) bool {
	m = r.clampPage(date.StartOfMonth(m))
	if m == core.Untracked(r.cx, r.page) {
		return false
	}
	return r.month.Set(m, reason)
}

// pageStep is how many months Previous and Next turn.
func (r *rootCtx) pageStep() int {
	if r.cfg.PageBy == PageSingle {
		return 1
	}
	return r.months()
}

// canTurn reports whether the months can turn by n, tracked.
func (r *rootCtx) canTurn(n int) bool {
	p := r.page()
	return r.clampPage(date.AddMonths(p, n)) != p
}

// reveal turns the months so d shows, for reason.
func (r *rootCtx) reveal(d date.ISODate, reason behavior.Reason) {
	if core.Untracked(r.cx, func() bool { return r.shows(d) }) {
		return
	}
	m := date.StartOfMonth(d)
	if !d.Before(core.Untracked(r.cx, r.page)) {
		m = date.AddMonths(m, 1-r.months())
	}
	r.setMonth(m, reason)
}

// moveTo moves the keyboard to d, within Min and Max, turning the months
// to show it.
func (r *rootCtx) moveTo(d date.ISODate) {
	d = r.clamp(d)
	r.cx.Batch(func() {
		r.reveal(d, behavior.ReasonListNavigation)
		r.cursor.Set(d)
		r.focusTo.Set(d)
		if r.drafting() {
			r.preview.Set(d)
		}
	})
}

// stop returns the day that is the Tab stop, tracked: the cursor while it
// shows, else the first selected day shown, else today, else the first day
// that can be picked, else the first day shown.
func (r *rootCtx) stop() date.ISODate {
	if r.comp.Disabled() {
		return date.ISODate{}
	}
	ok := func(d date.ISODate) bool { return !d.IsZero() && r.shows(d) && r.inBounds(d) }
	if c := r.cursor.Get(); ok(c) {
		return c
	}
	if a := r.anchor.Get(); ok(a) {
		return a
	}
	for _, d := range r.state.Get() {
		if ok(d) {
			return d
		}
	}
	if r.cfg.Mode == Range {
		if v := r.state.Get(); len(v) == 2 && v[0].Before(r.page()) && !v[1].Before(r.page()) {
			return r.page()
		}
	}
	if t := r.today.Get(); ok(t) && !r.blocked(t) {
		return t
	}
	p := r.page()
	end := date.AddMonths(p, r.months())
	for d := p; d.Before(end); d = date.AddDays(d, 1) {
		if r.inBounds(d) && !r.blocked(d) {
			return d
		}
	}
	for d := p; d.Before(end); d = date.AddDays(d, 1) {
		if r.inBounds(d) {
			return d
		}
	}
	return date.ISODate{}
}

// focusStop moves the keyboard to the Tab stop.
func (r *rootCtx) focusStop() {
	if d := r.tabStop.GetUntracked(); !d.IsZero() {
		r.focusTo.Set(d)
	}
}

// title names the months shown, tracked: "November 2026", or with several
// "November – December 2026".
func (r *rootCtx) title() string {
	first := r.page()
	if r.months() == 1 {
		return r.monthTitle(first)
	}
	last := date.AddMonths(first, r.months()-1)
	return date.FormatDateRange(first, last, r.locale, date.FormatOptions{Skeleton: "yMMMM"})
}

// monthTitle names m's month, "November 2026".
func (r *rootCtx) monthTitle(m date.ISODate) string {
	if r.locale == "" {
		return fmt.Sprintf("%04d-%02d", m.Year, int(m.Month))
	}
	return date.FormatDate(m, r.locale, date.FormatOptions{Skeleton: "yMMMM"})
}

// dayLabel names d for assistive technology, "Wednesday, November 25, 2026".
func (r *rootCtx) dayLabel(d date.ISODate) string {
	return date.FormatDate(d, r.locale, date.FormatOptions{Style: date.Full})
}

// dayNumber writes d's day of the month in the locale's digits.
func (r *rootCtx) dayNumber(d date.ISODate) string {
	if r.locale == "" {
		return fmt.Sprint(d.Day)
	}
	return date.FormatDate(d, r.locale, date.FormatOptions{Skeleton: "d"})
}

// parseMonth reads "YYYY-MM" or a date.
func parseMonth(s string) (date.ISODate, error) {
	s = strings.TrimSpace(s)
	if len(s) == len("2006-01") {
		s += "-01"
	}
	d, err := date.ParseISO(s)
	if err != nil {
		return date.ISODate{}, fmt.Errorf("want a month as YYYY-MM or a date as YYYY-MM-DD, got %q", s)
	}
	return d, nil
}

// register exposes the calendar to agents.
func (r *rootCtx) register() {
	cx, comp := r.cx, r.comp
	primitive.ExposeAs(comp, "value", r.state, func(v []date.ISODate) any { return ISOStrings(v) })
	comp.SetState(func() map[string]any {
		st := map[string]any{"month": fmt.Sprintf("%04d-%02d", r.page().Year, int(r.page().Month)), "mode": r.cfg.Mode.String()}
		if a := r.anchor.Get(); !a.IsZero() {
			st["anchor"] = a.String()
		}
		return st
	})
	blocked := func() error {
		if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
			return err
		}
		return primitive.ErrCanceled
	}
	comp.Action("select", func(args []any) (any, error) {
		s, err := primitive.ArgString(args, "select")
		if err != nil {
			return nil, err
		}
		d, err := date.ParseISO(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("select wants a date as YYYY-MM-DD, got %q", s)
		}
		if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		if !core.Untracked(cx, func() bool { return r.inBounds(d) && !r.blocked(d) }) {
			return nil, fmt.Errorf("calendar %q cannot pick %s", comp.Label(), d)
		}
		r.reveal(d, behavior.ReasonImperative)
		if !r.pick(d, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		return ISOStrings(r.state.Peek()), nil
	})
	comp.Action("setValue", func(args []any) (any, error) {
		ss, err := primitive.ArgStrings(args, "setValue")
		if err != nil {
			return nil, err
		}
		var v []date.ISODate
		for _, s := range ss {
			d, err := date.ParseISO(strings.TrimSpace(s))
			if err != nil {
				return nil, fmt.Errorf("setValue wants dates as YYYY-MM-DD, got %q", s)
			}
			if !r.inBounds(d) || r.unavailable(d) {
				return nil, fmt.Errorf("calendar %q cannot pick %s", comp.Label(), d)
			}
			v = append(v, d)
		}
		v = normalize(v, r.cfg.Mode)
		r.cancelDraft()
		if slices.Equal(v, r.state.Peek()) {
			return ISOStrings(v), nil
		}
		if !r.state.Set(v, behavior.ReasonImperative) {
			return nil, blocked()
		}
		return ISOStrings(v), nil
	})
	comp.Action("clear", func([]any) (any, error) {
		r.cancelDraft()
		if len(r.state.Peek()) == 0 {
			return nil, nil
		}
		if !r.state.Set(nil, behavior.ReasonImperative) {
			return nil, blocked()
		}
		return nil, nil
	})
	month := func(m date.ISODate) (any, error) {
		m = r.clampPage(date.StartOfMonth(m))
		if m != core.Untracked(cx, r.page) && !r.setMonth(m, behavior.ReasonImperative) {
			return nil, primitive.ErrCanceled
		}
		p := core.Untracked(cx, r.page)
		return fmt.Sprintf("%04d-%02d", p.Year, int(p.Month)), nil
	}
	comp.Action("setMonth", func(args []any) (any, error) {
		s, err := primitive.ArgString(args, "setMonth")
		if err != nil {
			return nil, err
		}
		m, err := parseMonth(s)
		if err != nil {
			return nil, err
		}
		return month(m)
	})
	turn := func(n int, edge string) agentAction {
		return func([]any) (any, error) {
			if !core.Untracked(cx, func() bool { return r.canTurn(n) }) {
				return nil, fmt.Errorf("calendar %q shows its %s month", comp.Label(), edge)
			}
			return month(date.AddMonths(core.Untracked(cx, r.page), n))
		}
	}
	comp.Action("next", turn(r.pageStep(), "last"))
	comp.Action("previous", turn(-r.pageStep(), "first"))
}

type agentAction = func([]any) (any, error)
