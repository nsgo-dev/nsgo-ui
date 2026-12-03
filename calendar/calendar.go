// Package calendar is a headless, unstyled month grid for picking one date,
// several dates or a range: a Root holding the value and the month shown,
// and parts the app places and styles.
//
//	calendar.Root{Mode: calendar.Range, View: core.View{Label: "Stay", Children: ...}}
//	  calendar.Previous{View: ...}
//	  calendar.Heading{View: ...}
//	  calendar.Next{View: ...}
//	  calendar.Grid{View: ..., Row: ..., Weekday: ..., Day: func(cx *core.Scope) core.Node {
//	    return calendar.Day{View: ...}       // StateOf(cx) reads the day
//	  }}                                     // Offset 1, 2, ... for more months
//
// A Grid lays out a row of Weekday column headers and the weeks of Day
// buttons itself, the same cells showing other days as the months turn; a
// Weekday or Day with no children shows the weekday's or the day's name.
// MonthSelect and YearSelect jump to a month or a year through a
// base.Select.
//
// The value is a []date.ISODate: one date in Single mode, the dates picked
// in Multiple mode (ascending) and a range's start and end in Range mode. A
// range takes two picks in either order: after the first, the days up to
// the day under the pointer or the keyboard show "preview", and the second
// reports the range; a second pick that would break MinDays, MaxDays or
// span an unavailable day starts a new range instead. Escape drops the
// first pick.
//
// The days are one Tab stop: the day the keyboard is on, else a selected
// day shown, else today, else the first day that can be picked. The arrows
// move a day (Left and Right mirrored in RTL) and a week, Home and End to
// the week's edges, Page Up and Page Down a month and with Shift a year,
// turning the months as the keyboard leaves them; Enter and Space pick. A
// turn of the months is announced.
//
// Days before Min or after Max are disabled, and the keyboard and the
// months stop at them; days Unavailable matches keep the focus but cannot
// be picked.
//
// Root renders base.Calendar with the parts placed by the app: Previous
// and Next are base.CalendarControl, Heading base.CalendarHeading, Grid
// base.CalendarGrid, Weekday base.CalendarHeaderCell and Day
// base.CalendarCell, so the selection, the keys, the focus, the preview
// and the announcements are base's. nsgo-ui adds the parts' slots and
// states, the names in Locale, the value as ISO dates with cancelable
// changes and their reasons and sources, the form value, the Controller
// and the agent actions. Every part shows its slot ("calendar",
// "calendar-previous", "calendar-next", "calendar-heading",
// "calendar-month-select", "calendar-year-select", "calendar-grid",
// "calendar-weekday", "calendar-day"); a Day shows "selected", "today",
// "disabled", "unavailable", "outside", "range-start", "range-middle",
// "range-end" and "preview", Previous and Next "disabled", and the root
// "disabled" and "readonly".
//
// Root registers a "calendar" component with the active agent.Bridge
// exposing "value" (ISO dates), "month" ("YYYY-MM") and "mode", with the
// "select" (a date, or a range's start and end, picked as presses would),
// "setValue" (dates), "clear", "setMonth" ("YYYY-MM" or a date), "next"
// and "previous" actions. Inside a form.Root the value is submitted under
// Name: each date, or a range as "start/end".
package calendar

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/datelink"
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
// primitive.DataDisabled), as base.CalendarCell names them.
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
// or Space is behavior.ReasonItemPress, the months turned by Previous or
// Next ReasonItemPress too, by the keyboard leaving the months shown
// ReasonListNavigation, by MonthSelect or YearSelect ReasonSelect, by a
// Controller or an agent ReasonImperative, and following the app's value
// ReasonProgrammatic.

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
	// mode, and on an end of the range clear it in Range mode; Multiple
	// always removes a selected date.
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
	// Today returns today's date, read as the calendar mounts; the wall
	// clock's in TimeZone when nil.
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
	today     date.ISODate
	// resync has base show the value again after a change it reported was
	// refused, as it shows its own pick at once.
	resync *core.Signal[int]
	// link is the date picker the calendar picks for, whose base.DatePicker
	// takes the picks, and start the start of a range picked halfway.
	link  *datelink.Link
	start *core.Signal[date.ISODate]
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

// toTime is d as base's calendars hold days, midnight UTC; the zero time
// for the zero date.
func toTime(d date.ISODate) time.Time {
	if d.IsZero() {
		return time.Time{}
	}
	return at(d)
}

// linked is c picking for the date picker l: its mode, value and, where c
// sets none, bounds.
func (c Root) linked(l *datelink.Link) Root {
	c.Mode = Single
	if l.Range {
		c.Mode = Range
	}
	c.Value = l.Value
	own := c.OnValueChange
	c.OnValueChange = func(v []date.ISODate, det *primitive.Details) {
		if own != nil {
			if own(v, det); det.Canceled() {
				return
			}
		}
		if !l.Pick(v, det.Reason) {
			det.Cancel()
		}
	}
	if c.Min.IsZero() {
		c.Min = l.Min
	}
	if c.Max.IsZero() {
		c.Max = l.Max
	}
	if l.Unavailable != nil {
		c.Unavailable = append(slices.Clone(c.Unavailable), Matcher(l.Unavailable))
	}
	return c
}

// Render implements core.Node.
func (c Root) Render(cx *core.Scope) core.Node {
	link := datelink.Key.Use(cx)
	if link != nil {
		c = c.linked(link)
		datelink.Key.Provide(cx, nil)
	}
	v := c.View
	v.Ref = primitive.RefOr(v.Ref)
	label := v.Label
	if label == "" && v.LabelFunc == nil {
		label = "Calendar"
	}
	r := &rootCtx{cx: cx, cfg: c, resync: core.NewSignal(cx, 0), link: link, start: core.NewSignal(cx, date.ISODate{})}
	if link != nil && link.Dropped != nil {
		// base reports a range's start to the picker, not its dropping.
		prev := date.ISODate{}
		cx.Effect(func() {
			s := r.start.Get()
			cx.Untrack(func() {
				if s.IsZero() && !prev.IsZero() {
					link.Dropped(prev)
				}
				prev = s
			})
		})
	}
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
	var loc *time.Location
	if c.TimeZone != "" {
		if l, err := time.LoadLocation(c.TimeZone); err == nil {
			loc = l
		}
	}
	if c.Today != nil {
		r.today = core.Untracked(cx, c.Today)
	} else {
		now := cx.WallTime()
		if loc != nil {
			now = now.In(loc)
		}
		r.today = date.FromTime(now)
	}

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
			first = r.today
		}
	}
	r.month = primitive.NewState(cx, primitive.StateOptions[date.ISODate]{
		Value:    month,
		Default:  r.clampPage(date.StartOfMonth(first)),
		OnChange: c.OnMonthChange,
	})

	c.Controller.attach(cx, r)
	r.register()
	primitive.RegisterState(r.comp, r.state, primitive.FormValue{
		Name:    c.Name,
		Entries: func() []any { return entries(r.state.Get(), c.Mode) },
	})
	rootKey.Provide(cx, r)
	v.PartStates = primitive.MergeStates(v.PartStates, primitive.DataStates(func() []string {
		if r.comp.Disabled() {
			return []string{primitive.DataDisabled}
		}
		return nil
	}))

	firstDay := int(r.weekStart)
	if firstDay == 0 {
		firstDay = 7
	}
	pageBy := base.CalendarPageByVisible
	if c.PageBy == PageSingle {
		pageBy = base.CalendarPageBySingle
	}
	bc := base.Calendar{
		Ref: v.Ref, Hooks: primitive.Hooks(v),
		Value: func() base.DateValue {
			r.resync.Get()
			v := r.state.Get()
			d := base.DateValue{Range: c.Mode == Range}
			if c.Mode != Multiple && len(v) > 0 {
				d.Start = toTime(v[0])
				if c.Mode == Range {
					d.End = toTime(v[len(v)-1])
				}
			}
			return d
		},
		Range:    c.Mode == Range,
		Multiple: c.Mode == Multiple,
		Dates: func() []time.Time {
			r.resync.Get()
			v := r.state.Get()
			out := make([]time.Time, len(v))
			for i, d := range v {
				out[i] = toTime(d)
			}
			return out
		},
		Deselectable: c.Deselectable,
		ReadOnly:     r.comp.ReadOnly,
		Month:        func() time.Time { return toTime(r.page()) },
		OnMonthChange: func(m time.Time, reason base.CalendarReason) {
			r.fromBase(reason, func(rs behavior.Reason) { r.setMonth(date.FromTime(m), rs) }, true)
		},
		CalendarConfig: base.CalendarConfig{
			NumberOfMonths:     r.months(),
			FirstDayOfWeek:     firstDay,
			DisabledMatcher:    func(time.Time) bool { return r.comp.Disabled() },
			UnavailableMatcher: func(t time.Time) bool { return r.unavailable(date.FromTime(t)) },
			Min:                toTime(c.Min),
			Max:                toTime(c.Max),
			MinDays:            c.MinDays,
			MaxDays:            c.MaxDays,
			AllowUnavailable:   c.AllowUnavailable,
			PageBy:             pageBy,
			FitWeeks:           !c.FixedWeeks,
			HideOutsideDays:    !c.ShowOutsideDays,
			Today:              toTime(r.today),
			TimeZone:           loc,
		},
		OnValueChange: r.changed,
		Parts:         true,
		Children:      v.Children,
		Class:         v.Class, Style: v.Style, TestID: v.TestID, OnLayout: v.OnLayout, Tooltip: v.Tooltip,
	}
	if link != nil {
		// In a date picker base's calendar picks the base.DatePicker's
		// value itself, closing it as a pick does.
		bc.Value, bc.Dates, bc.Range = nil, nil, false
		bc.OnValueChange = func(base.CalendarChange) { r.start.Set(date.ISODate{}) }
	}
	out := primitive.Adopt(cx, bc, v)
	return r.comp.Root(out)
}

// fromBase runs set with the reason base's reason maps to, under the
// keyboard's source for a key; month says the months turned.
func (r *rootCtx) fromBase(reason base.CalendarReason, set func(behavior.Reason), month bool) {
	rs := behavior.ReasonItemPress
	switch reason {
	case base.CalendarReasonKeyboard:
		if month {
			rs = behavior.ReasonListNavigation
		}
		agent.WithSource(r.cx, agent.SourceKeyboard, func() { set(rs) })
		return
	case base.CalendarReasonSelect:
		rs = behavior.ReasonSelect
	case base.CalendarReasonValue:
		rs = behavior.ReasonProgrammatic
	}
	set(rs)
}

// changed takes a change base.Calendar reports.
func (r *rootCtx) changed(ch base.CalendarChange) {
	var next []date.ISODate
	if r.cfg.Mode == Multiple {
		for _, t := range ch.Dates {
			next = append(next, date.FromTime(t))
		}
	} else if ch.Value.IsSet() {
		next = append(next, date.FromTime(ch.Value.Start))
		if r.cfg.Mode == Range && !ch.Value.End.IsZero() {
			next = append(next, date.FromTime(ch.Value.End))
		}
	}
	next = normalize(next, r.cfg.Mode)
	r.start.Set(date.ISODate{})
	r.fromBase(ch.Reason, func(rs behavior.Reason) {
		if !r.state.Set(next, rs) {
			// base shows its pick already: show the value again.
			r.resync.Set(r.resync.GetUntracked() + 1)
		}
	}, false)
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

// inBounds reports whether d is within Min and Max.
func (r *rootCtx) inBounds(d date.ISODate) bool {
	return (r.cfg.Min.IsZero() || !d.Before(r.cfg.Min)) && (r.cfg.Max.IsZero() || !d.After(r.cfg.Max))
}

// unavailable reports whether a matcher of Unavailable matches d.
func (r *rootCtx) unavailable(d date.ISODate) bool {
	for _, m := range r.cfg.Unavailable {
		if m != nil && m(d) {
			return true
		}
	}
	return false
}

// pickable reports whether d can be picked.
func (r *rootCtx) pickable(d date.ISODate) bool { return r.inBounds(d) && !r.unavailable(d) }

// spans reports whether a range may run from a to b, a not after b.
func (r *rootCtx) spans(a, b date.ISODate) bool {
	n := date.DaysBetween(a, b) + 1
	if r.cfg.MinDays > 0 && n < r.cfg.MinDays || r.cfg.MaxDays > 0 && n > r.cfg.MaxDays {
		return false
	}
	if !r.cfg.AllowUnavailable {
		for d := a; !d.After(b); d = date.AddDays(d, 1) {
			if r.unavailable(d) {
				return false
			}
		}
	}
	return true
}

// picked returns the value after dates are picked as presses would: a
// date, a date toggled or a range from its start and end.
func (r *rootCtx) picked(dates []date.ISODate) ([]date.ISODate, error) {
	cur := r.state.Peek()
	for _, d := range dates {
		if !r.pickable(d) {
			return nil, fmt.Errorf("calendar %q cannot pick %s", r.comp.Label(), d)
		}
	}
	switch r.cfg.Mode {
	case Single:
		if len(dates) != 1 {
			return nil, fmt.Errorf("calendar %q picks one date", r.comp.Label())
		}
		if r.cfg.Deselectable && slices.Equal(cur, dates) {
			return nil, nil
		}
		return dates, nil
	case Multiple:
		next := slices.Clone(cur)
		for _, d := range dates {
			if i := slices.Index(next, d); i >= 0 {
				next = slices.Delete(next, i, i+1)
			} else {
				next = append(next, d)
			}
		}
		return normalize(next, Multiple), nil
	}
	if len(dates) != 2 {
		return nil, fmt.Errorf("calendar %q picks a range's start and end", r.comp.Label())
	}
	next := normalize(dates, Range)
	if !r.spans(next[0], next[1]) {
		return nil, fmt.Errorf("calendar %q cannot pick the range %s to %s", r.comp.Label(), next[0], next[1])
	}
	return next, nil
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
	p := core.Untracked(r.cx, r.page)
	if !d.Before(p) && d.Before(date.AddMonths(p, r.months())) {
		return
	}
	m := date.StartOfMonth(d)
	if !d.Before(p) {
		m = date.AddMonths(m, 1-r.months())
	}
	r.setMonth(m, reason)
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

// parseDates reads ISO dates for action.
func parseDates(ss []string, action string) ([]date.ISODate, error) {
	var out []date.ISODate
	for _, s := range ss {
		d, err := date.ParseISO(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("%s wants dates as YYYY-MM-DD, got %q", action, s)
		}
		out = append(out, d)
	}
	return out, nil
}

// pick applies dates picked as presses would, for reason, turning the
// months to the first.
func (r *rootCtx) pick(dates []date.ISODate, reason behavior.Reason) error {
	if err := primitive.Blocked(r.comp, r.state, reason); err != nil {
		return err
	}
	next, err := r.picked(dates)
	if err != nil {
		return err
	}
	if slices.Equal(next, r.state.Peek()) {
		return nil
	}
	if !r.state.Set(next, reason) {
		return primitive.ErrCanceled
	}
	r.reveal(dates[0], reason)
	return nil
}

// register exposes the calendar to agents.
func (r *rootCtx) register() {
	cx, comp := r.cx, r.comp
	primitive.ExposeAs(comp, "value", r.state, func(v []date.ISODate) any { return ISOStrings(v) })
	comp.SetState(func() map[string]any {
		p := r.page()
		return map[string]any{"month": fmt.Sprintf("%04d-%02d", p.Year, int(p.Month)), "mode": r.cfg.Mode.String()}
	})
	comp.Action("select", func(args []any) (any, error) {
		ss, err := primitive.ArgStrings(args, "select")
		if err != nil {
			return nil, err
		}
		dates, err := parseDates(ss, "select")
		if err != nil {
			return nil, err
		}
		if err := r.pick(dates, behavior.ReasonImperative); err != nil {
			return nil, err
		}
		return ISOStrings(r.state.Peek()), nil
	})
	comp.Action("setValue", func(args []any) (any, error) {
		ss, err := primitive.ArgStrings(args, "setValue")
		if err != nil {
			return nil, err
		}
		v, err := parseDates(ss, "setValue")
		if err != nil {
			return nil, err
		}
		for _, d := range v {
			if !r.pickable(d) {
				return nil, fmt.Errorf("calendar %q cannot pick %s", comp.Label(), d)
			}
		}
		v = normalize(v, r.cfg.Mode)
		if slices.Equal(v, r.state.Peek()) {
			return ISOStrings(v), nil
		}
		if !r.state.Set(v, behavior.ReasonImperative) {
			if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return nil, primitive.ErrCanceled
		}
		return ISOStrings(v), nil
	})
	comp.Action("clear", func([]any) (any, error) {
		if len(r.state.Peek()) == 0 {
			return nil, nil
		}
		if !r.state.Set(nil, behavior.ReasonImperative) {
			if err := primitive.Blocked(comp, r.state, behavior.ReasonImperative); err != nil {
				return nil, err
			}
			return nil, primitive.ErrCanceled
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
	turn := func(n int, edge string) func([]any) (any, error) {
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
