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
// MonthSelect and YearSelect jump to a month or a year through a select.
//
// The value is a []date.ISODate: one date in Single mode, the dates picked
// in Multiple mode (ascending) and a range's start and end in Range mode. A
// range takes two picks in either order: after the first, the days up to
// the day under the pointer or the keyboard show "preview", and the second
// reports the range; a second pick that would break MinDays, MaxDays or
// span an unavailable day starts a new range instead. Escape drops the
// first pick.
//
// The days are one Tab stop (behavior.GridFocus): the day the keyboard is
// on, else a selected day shown, else today, else the first day that can
// be picked. The arrows move a day (Left and Right mirrored in RTL) and a
// week, Home and End to the week's edges, Page Up and Page Down a month
// and with Shift a year, turning the months as the keyboard leaves them;
// Enter and Space pick. A turn of the months is announced.
//
// Days before Min or after Max are disabled, and the keyboard and the
// months stop at them; days Unavailable matches keep the focus but cannot
// be picked.
//
// The days, the weekdays and the months are named in Locale, for screen
// readers too. The value is ISO dates with cancelable changes and their
// reasons and sources. Every part shows its slot ("calendar",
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

	"github.com/nsgo-dev/nsgo-ui/internal/datelink"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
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
	// half is the start of a range picked halfway, which the days show in
	// place of the value until its end is picked; zero for none.
	half *core.Signal[date.ISODate]
	// cursor is the day the keyboard is on, zero while no day has the
	// focus, and hover the day under the pointer.
	cursor, hover *core.Signal[date.ISODate]
	// stop is the day Tab reaches, and preview the range half a range
	// would make with the day hovered or focused.
	stop    *core.Memo[date.ISODate]
	preview *core.Memo[[2]date.ISODate]
	// grid is the days' Tab stop and focus, every Grid's, and cells the
	// days mounted.
	grid  *behavior.GridFocus
	cells []*dayCell
	// link is the date picker the calendar picks for.
	link *datelink.Link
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
	r := &rootCtx{cx: cx, cfg: c, link: link, half: core.NewSignal(cx, date.ISODate{}),
		cursor: core.NewSignal(cx, date.ISODate{}), hover: core.NewSignal(cx, date.ISODate{})}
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
	if c.Today != nil {
		r.today = core.Untracked(cx, c.Today)
	} else {
		now := cx.WallTime()
		if c.TimeZone != "" {
			if loc, err := time.LoadLocation(c.TimeZone); err == nil {
				now = now.In(loc)
			}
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
	// A new value drops a range picked halfway.
	first := true
	cx.Effect(func() {
		r.state.Get()
		if first {
			first = false
			return
		}
		cx.Untrack(func() { r.half.Set(date.ISODate{}) })
	})
	if link != nil {
		if link.Start != nil {
			cx.Effect(func() {
				s := r.half.Get()
				cx.Untrack(func() { link.Start(s) })
			})
		}
		if link.Open != nil {
			// A picker closing drops a range picked halfway.
			cx.Effect(func() {
				if !link.Open() {
					cx.Untrack(func() { r.half.Set(date.ISODate{}) })
				}
			})
		}
	}

	var month func() date.ISODate
	if c.Month != nil {
		month = func() date.ISODate { return r.clampPage(date.StartOfMonth(c.Month())) }
	}
	start := c.DefaultMonth
	if start.IsZero() {
		if v := r.state.Peek(); len(v) > 0 {
			start = v[0]
		} else {
			start = r.today
		}
	}
	r.month = primitive.NewState(cx, primitive.StateOptions[date.ISODate]{
		Value:    month,
		Default:  r.clampPage(date.StartOfMonth(start)),
		OnChange: c.OnMonthChange,
	})

	r.grid = behavior.NewGridFocus(cx, behavior.GridOptions{Manual: true})
	// Leaving the days forgets where the keyboard was.
	cx.Effect(func() {
		if r.grid.Focused() == nil {
			cx.Untrack(func() { r.cursor.Set(date.ISODate{}) })
		}
	})
	r.stop = core.NewMemo(cx, r.stopDay)
	r.preview = core.NewMemo(cx, r.previewRange)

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
	v.Children = append(slices.Clip(v.Children), r.keys())
	return r.comp.Root(v)
}

// keys binds the days' keys while one has the focus: the arrows, Home and
// End along the week, the Page keys by a month and with Shift by a year,
// turning the months past those shown, Enter and Space picking, and
// Escape dropping a range picked halfway.
func (r *rootCtx) keys() core.Node {
	focused := func() bool { return r.grid.Focused() != nil }
	return core.Group{
		core.Show{When: focused, Then: func(cx *core.Scope) core.Node {
			move := func(key string, by func(d date.ISODate) date.ISODate) {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyNotEditing, Repeat: true}, primitive.KeyHandler(cx, func() {
					r.moveTo(by(core.Untracked(cx, r.stop.Get)))
				}))
			}
			rtl := func() bool { return core.Untracked(cx, cx.Env().RTL) }
			days := func(n int) func(date.ISODate) date.ISODate {
				return func(d date.ISODate) date.ISODate { return date.AddDays(d, n) }
			}
			months := func(n int) func(date.ISODate) date.ISODate {
				return func(d date.ISODate) date.ISODate { return date.AddMonths(d, n) }
			}
			move("left", func(d date.ISODate) date.ISODate {
				if rtl() {
					return date.AddDays(d, 1)
				}
				return date.AddDays(d, -1)
			})
			move("right", func(d date.ISODate) date.ISODate {
				if rtl() {
					return date.AddDays(d, -1)
				}
				return date.AddDays(d, 1)
			})
			move("up", days(-7))
			move("down", days(7))
			move("home", func(d date.ISODate) date.ISODate { return date.StartOfWeek(d, r.weekStart) })
			move("end", func(d date.ISODate) date.ISODate { return date.EndOfWeek(d, r.weekStart) })
			move("pageup", months(-1))
			move("pagedown", months(1))
			move("shift+pageup", months(-12))
			move("shift+pagedown", months(12))
			for _, key := range []string{"enter", "space"} {
				cx.OnKeyWith(key, core.KeyOptions{When: core.KeyNotEditing}, primitive.KeyHandler(cx, func() {
					r.pickDay(core.Untracked(cx, r.stop.Get), behavior.ReasonItemPress)
				}))
			}
			return nil
		}},
		core.Show{When: func() bool { return focused() && !r.half.Get().IsZero() }, Then: func(cx *core.Scope) core.Node {
			cx.OnKeyWith("escape", core.KeyOptions{When: core.KeyNotEditing}, func() { r.half.Set(date.ISODate{}) })
			return nil
		}},
	}
}

// stopDay is the day Tab reaches: the keyboard's, else a selected day
// shown, else today, else the first that can be picked, else the first
// enabled, else the page's first. Tracked.
func (r *rootCtx) stopDay() date.ISODate {
	if d := r.cursor.Get(); !d.IsZero() {
		return d
	}
	page := r.page()
	last := date.AddMonths(page, r.months())
	stops := func(d date.ISODate) bool {
		return !d.IsZero() && !d.Before(page) && d.Before(last) && !r.dayDisabled(d)
	}
	v := r.state.Get()
	if h := r.half.Get(); !h.IsZero() {
		v = []date.ISODate{h}
	}
	for _, d := range v {
		if stops(d) {
			return d
		}
		if r.cfg.Mode != Multiple {
			break
		}
	}
	if stops(r.today) {
		return r.today
	}
	for d := page; d.Before(last); d = date.AddDays(d, 1) {
		if !r.dayDisabled(d) && !r.unavailable(d) {
			return d
		}
	}
	for d := page; d.Before(last); d = date.AddDays(d, 1) {
		if !r.dayDisabled(d) {
			return d
		}
	}
	return page
}

// previewRange is the range half a range would make with the day hovered,
// else the keyboard's, its ends in order; zero for none. Tracked.
func (r *rootCtx) previewRange() [2]date.ISODate {
	h := r.half.Get()
	if h.IsZero() {
		return [2]date.ISODate{}
	}
	to := r.hover.Get()
	if to.IsZero() && r.grid.Focused() != nil {
		to = r.cursor.Get()
	}
	if to.IsZero() || r.dayDisabled(to) || r.unavailable(to) {
		return [2]date.ISODate{}
	}
	a, b := h, to
	if b.Before(a) {
		a, b = b, a
	}
	if !r.spans(a, b) {
		return [2]date.ISODate{}
	}
	return [2]date.ISODate{a, b}
}

// dayDisabled reports whether d takes no focus and no press: the calendar
// is disabled, or d is outside Min and Max. Tracked.
func (r *rootCtx) dayDisabled(d date.ISODate) bool { return r.comp.Disabled() || !r.inBounds(d) }

// moveTo moves the keyboard to d, or the nearest day past it that takes
// the focus, stopping at Min and Max and turning the months.
func (r *rootCtx) moveTo(d date.ISODate) {
	cx := r.cx
	from := core.Untracked(cx, r.stop.Get)
	dir := 1
	if d.Before(from) {
		dir = -1
	}
	if !r.cfg.Min.IsZero() && d.Before(r.cfg.Min) {
		d = r.cfg.Min
	}
	if !r.cfg.Max.IsZero() && d.After(r.cfg.Max) {
		d = r.cfg.Max
	}
	disabled := func(d date.ISODate) bool { return core.Untracked(cx, func() bool { return r.dayDisabled(d) }) }
	for i := 0; i < 366 && disabled(d); i++ {
		next := date.AddDays(d, dir)
		if !r.inBounds(next) {
			break
		}
		d = next
	}
	if disabled(d) {
		return
	}
	cx.Batch(func() {
		r.reveal(d, behavior.ReasonListNavigation)
		// The keyboard's day is the preview's, over the pointer's.
		r.hover.Set(date.ISODate{})
		r.cursor.Set(d)
	})
	if cell := r.cellOf(d); cell != nil {
		r.grid.FocusCell(cell.pos, false)
	}
}

// cellOf is the cell showing d as a day of its own month, nil for none.
func (r *rootCtx) cellOf(d date.ISODate) *dayCell {
	for _, c := range r.cells {
		if core.Untracked(r.cx, func() bool { return c.own.Get() && c.date.Get() == d }) {
			return c
		}
	}
	return nil
}

// pickDay picks d as a press does, for reason: the date, a date toggled,
// or a range's start or end. A range reports once its end is picked.
func (r *rootCtx) pickDay(d date.ISODate, reason behavior.Reason) {
	cx := r.cx
	if core.Untracked(cx, func() bool { return r.dayDisabled(d) || r.unavailable(d) || r.comp.ReadOnly() }) {
		return
	}
	cur := r.state.Peek()
	show := d
	switch r.cfg.Mode {
	case Multiple:
		next := slices.Clone(cur)
		if i := slices.Index(next, d); i >= 0 {
			next = slices.Delete(next, i, i+1)
		} else {
			next = normalize(append(next, d), Multiple)
		}
		r.state.Set(next, reason)
	case Single:
		next := []date.ISODate{d}
		if r.cfg.Deselectable && slices.Equal(cur, next) {
			next = nil
		}
		r.state.Set(next, reason)
	case Range:
		h := r.half.GetUntracked()
		a, b := h, d
		if b.Before(a) {
			a, b = b, a
		}
		switch {
		case !h.IsZero() && r.spans(a, b):
			// The second pick ends the range, the two ends in order.
			r.half.Set(date.ISODate{})
			show = a
			r.state.Set([]date.ISODate{a, b}, reason)
		case h.IsZero() && r.cfg.Deselectable && len(cur) == 2 && (d == cur[0] || d == cur[1]):
			r.state.Set(nil, reason)
		default:
			r.half.Set(d)
		}
	}
	r.reveal(show, reason)
}

// entries submits each date, or a range as "start/end".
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

// setMonth shows the months from m's for reason; the screen reader says
// the months a person turned to.
func (r *rootCtx) setMonth(m date.ISODate, reason behavior.Reason) bool {
	m = r.clampPage(date.StartOfMonth(m))
	if m == core.Untracked(r.cx, r.page) {
		return false
	}
	if !r.month.Set(m, reason) {
		return false
	}
	if reason == behavior.ReasonItemPress || reason == behavior.ReasonListNavigation {
		r.cx.Announce(r.monthsText(m))
	}
	return true
}

// monthsText names the months shown from page.
func (r *rootCtx) monthsText(page date.ISODate) string {
	names := make([]string, r.months())
	for i := range names {
		names[i] = r.monthTitle(date.AddMonths(page, i))
	}
	return strings.Join(names, " – ")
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
