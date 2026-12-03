package calendar

import (
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Previous turns the months back by PageBy, as a base.CalendarControl
// labelled "Previous month" in the user's language, disabled at Min's
// month. A View with no children shows ‹.
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (p Previous) Render(cx *core.Scope) core.Node {
	return use(cx, "Previous").turnButton(cx, p.View, base.CalendarPrevious, -1, "previous")
}

// Next turns the months on by PageBy, as a base.CalendarControl labelled
// "Next month" in the user's language, disabled at Max's month. A View
// with no children shows ›.
type Next struct {
	View core.View
}

// Render implements core.Node.
func (n Next) Render(cx *core.Scope) core.Node {
	return use(cx, "Next").turnButton(cx, n.View, base.CalendarNext, 1, "next")
}

func (r *rootCtx) turnButton(cx *core.Scope, v core.View, kind base.CalendarItemKind, dir int, part string) core.Node {
	disabled := func() bool { return r.comp.Disabled() || !r.canTurn(dir*r.pageStep()) }
	out := primitive.Adopt(cx, base.CalendarControl{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Kind: kind, Label: v.Label,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Children: v.Children, TestID: v.TestID,
	}, v)
	out.Disabled = primitive.Any(out.Disabled, r.comp.Disabled)
	return primitive.Part{
		Slot:  primitive.Slot("calendar", part),
		Scope: cx,
		PartStates: primitive.DataStates(func() []string {
			if disabled() {
				return []string{primitive.DataDisabled}
			}
			return nil
		}),
	}.Bind(out)
}

// Heading names the month shown at Offset in Locale, "November 2026", as
// a base.CalendarHeading; a View with no children shows the name.
type Heading struct {
	View core.View
	// Offset is the month's, from 0 for the first shown.
	Offset int
}

// Render implements core.Node.
func (h Heading) Render(cx *core.Scope) core.Node {
	r := use(cx, "Heading")
	v := h.View
	name := func() string { return r.monthTitle(r.monthAt(h.Offset)) }
	out := primitive.Adopt(cx, base.CalendarHeading{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Offset: h.Offset,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	out.Children = v.Children
	if len(out.Children) == 0 {
		out.Children = []core.Node{core.Text{ContentFunc: name}}
	}
	out.Label, out.LabelFunc = v.Label, v.LabelFunc
	if out.Label == "" && out.LabelFunc == nil {
		out.LabelFunc = name
	}
	return primitive.Part{Slot: primitive.Slot("calendar", "heading")}.Bind(out)
}

// selectHooks are v's hooks with slot shown.
func selectHooks(v core.View, slot string) base.Hooks {
	h := primitive.Hooks(v)
	h.PartStates = primitive.MergeStates(primitive.SlotStates(slot), h.PartStates)
	return h
}

// MonthSelect picks the first month shown within its year, through a
// base.Select labelled "Month" listing the months by name, those wholly
// outside Min and Max disabled. Its View's Children, when set, are the
// select's trigger, which otherwise shows the month's name.
type MonthSelect struct {
	View core.View
}

// Render implements core.Node.
func (s MonthSelect) Render(cx *core.Scope) core.Node {
	r := use(cx, "MonthSelect")
	names := date.MonthNames(r.locale, date.Wide)
	items := func() []base.SelectItem {
		year := r.page().Year
		out := make([]base.SelectItem, 12)
		for i := range out {
			m := date.ISODate{Year: year, Month: time.Month(i + 1), Day: 1}
			out[i] = base.SelectItem{Value: strconv.Itoa(i + 1), Title: names[i], Disabled: !r.monthInBounds(m)}
		}
		return out
	}
	return r.pickSelect(s.View, "month-select", "Month", items,
		func() string { return strconv.Itoa(int(r.page().Month)) },
		func(n int) date.ISODate {
			p := core.Untracked(cx, r.page)
			return date.ISODate{Year: p.Year, Month: time.Month(n), Day: 1}
		})
}

// YearSelect picks the year of the first month shown, through a
// base.Select labelled "Year" listing From to To. Its View's Children,
// when set, are the select's trigger, which otherwise shows the year.
type YearSelect struct {
	View core.View
	// From and To are the first and last years listed: Min's and Max's
	// year, else 50 years before and after today's, when 0.
	From, To int
}

// Render implements core.Node.
func (s YearSelect) Render(cx *core.Scope) core.Node {
	r := use(cx, "YearSelect")
	items := func() []base.SelectItem {
		from, to := s.From, s.To
		if from == 0 {
			from = r.today.Year - 50
			if !r.cfg.Min.IsZero() {
				from = r.cfg.Min.Year
			}
		}
		if to == 0 {
			to = r.today.Year + 50
			if !r.cfg.Max.IsZero() {
				to = r.cfg.Max.Year
			}
		}
		var out []base.SelectItem
		for y := from; y <= to; y++ {
			out = append(out, base.SelectItem{Value: strconv.Itoa(y), Title: strconv.Itoa(y)})
		}
		return out
	}
	return r.pickSelect(s.View, "year-select", "Year", items,
		func() string { return strconv.Itoa(r.page().Year) },
		func(n int) date.ISODate {
			p := core.Untracked(cx, r.page)
			d, ok := date.New(n, p.Month, 1)
			if !ok {
				return p
			}
			return d
		})
}

// monthInBounds reports whether some day of m's month is within Min and
// Max.
func (r *rootCtx) monthInBounds(m date.ISODate) bool {
	return (r.cfg.Min.IsZero() || !date.EndOfMonth(m).Before(r.cfg.Min)) && (r.cfg.Max.IsZero() || !m.After(r.cfg.Max))
}

func (r *rootCtx) pickSelect(v core.View, part, label string, items func() []base.SelectItem, value func() string, month func(int) date.ISODate) core.Node {
	if v.Label == "" && v.LabelFunc == nil {
		v.Label = label
	}
	var trigger core.Node = core.Text{ContentFunc: func() string {
		cur := value()
		for _, it := range items() {
			if it.Value == cur {
				return it.Title
			}
		}
		return cur
	}}
	if len(v.Children) > 0 {
		trigger = core.Group(v.Children)
	}
	return base.Select{
		Hooks: selectHooks(v, primitive.Slot("calendar", part)),
		Ref:   v.Ref, LabelledBy: v.LabelledBy,
		Items: items,
		Value: func() *string { s := value(); return &s },
		OnChange: func(c base.SelectChange) {
			if c.Value == nil {
				return
			}
			if n, err := strconv.Atoi(*c.Value); err == nil {
				r.setMonth(month(n), behavior.ReasonSelect)
			}
		},
		Disabled: primitive.Any(r.comp.Disabled, v.Disabled),
		Class:    v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		Trigger: trigger, Label: v.Label, LabelFunc: v.LabelFunc, TestID: v.TestID,
	}
}

// Grid is the month shown at Offset, a base.CalendarGrid shown as a
// RoleGrid named by the month: a row of Weekday column headers and the
// month's weeks of Day buttons, which it lays out itself. Its cells are
// made once, a turn of the months changing the days they show.
type Grid struct {
	View core.View
	// Offset is the month's, from 0 for the first shown.
	Offset int
	// Row is the class and style of each row: the weekdays' and each
	// week's.
	Row core.View
	// Weekday makes each column header, a Weekday{} when nil.
	Weekday func(cx *core.Scope, day time.Weekday) core.Node
	// Day makes each day, a Day{} when nil; StateOf(cx) reads the day it
	// shows.
	Day func(cx *core.Scope) core.Node
}

// Render implements core.Node.
func (g Grid) Render(cx *core.Scope) core.Node {
	r := use(cx, "Grid")
	month := core.NewMemo(cx, func() date.ISODate { return r.monthAt(g.Offset) })
	v := primitive.Part{
		Slot:            primitive.Slot("calendar", "grid"),
		Role:            core.RoleGrid,
		LabelFunc:       func() string { return r.monthTitle(month.Get()) },
		MultiSelectable: r.cfg.Mode != Single,
	}.Bind(g.View)
	return primitive.Adopt(cx, base.CalendarGrid{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Offset: g.Offset,
		HeaderCell: func(wd time.Weekday) core.Node {
			return core.Func(func(cx *core.Scope) core.Node {
				weekdayKey.Provide(cx, &wd)
				if g.Weekday != nil {
					return g.Weekday(cx, wd)
				}
				return Weekday{}
			})
		},
		Cell: func(state func() base.CalendarDayState) core.Node {
			return core.Func(func(cx *core.Scope) core.Node {
				dayKey.Provide(cx, func() DayState { return dayState(state()) })
				if r.link != nil && r.cfg.Mode == Range {
					r.trackStart(cx, state)
				}
				if g.Day != nil {
					return g.Day(cx)
				}
				return Day{}
			})
		},
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
		RowClass: g.Row.Class, RowStyle: g.Row.Style,
	}, v)
}

var weekdayKey = core.NewKey[*time.Weekday]("nsgo-ui/calendar.Weekday", nil)

// Weekday is a Grid's column header, a base.CalendarHeaderCell shown as a
// RoleColumnHeader naming its weekday in full in Locale; a View with no
// children shows the name as Root.WeekdayFormat says.
type Weekday struct {
	View core.View
}

// Render implements core.Node.
func (w Weekday) Render(cx *core.Scope) core.Node {
	r := use(cx, "Weekday")
	wd := weekdayKey.Use(cx)
	if wd == nil {
		panic("calendar.Weekday must be rendered by a calendar.Grid")
	}
	v := w.View
	out := primitive.Adopt(cx, base.CalendarHeaderCell{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	if len(v.Children) == 0 {
		out.Children = []core.Node{core.Text{Content: date.WeekdayNames(r.locale, r.cfg.WeekdayFormat.width())[*wd]}}
	}
	out.Role, out.Disabled = core.RoleColumnHeader, v.Disabled
	out.Label, out.LabelFunc = v.Label, v.LabelFunc
	if out.Label == "" && out.LabelFunc == nil {
		out.Label = date.WeekdayNames(r.locale, date.Wide)[*wd]
	}
	return primitive.Part{Slot: primitive.Slot("calendar", "weekday")}.Bind(out)
}

// DayState is the day a Day shows.
type DayState struct {
	Date date.ISODate
	// Outside is a day of the month before or after its grid's.
	Selected, Today, Outside bool
	// RangeStart, RangeMiddle and RangeEnd are a complete range's days.
	RangeStart, RangeMiddle, RangeEnd bool
	// Disabled takes no focus and no press; Unavailable takes the focus
	// and no press.
	Disabled, Unavailable bool
	// Preview is a day of the range a first pick would make with the day
	// hovered or focused.
	Preview bool
}

func dayState(s base.CalendarDayState) DayState {
	return DayState{Date: date.FromTime(s.Date), Selected: s.Selected, Today: s.Today, Outside: s.Outside,
		RangeStart: s.RangeStart, RangeMiddle: s.RangeMiddle, RangeEnd: s.RangeEnd,
		Disabled: s.Disabled, Unavailable: s.Unavailable, Preview: s.Preview}
}

var dayKey = core.NewKey[func() DayState]("nsgo-ui/calendar.Day", nil)

// StateOf returns the day of the Grid.Day that cx renders, tracked: it
// changes as the months turn and the value changes. Nil outside one.
func StateOf(cx *core.Scope) func() DayState { return dayKey.Use(cx) }

// Day is a day of a Grid, a base.CalendarCell: a button labelled by its
// full date in Locale that picks it when pressed. A View with no children
// shows the day's number. A day of the months around is "outside"; unless
// Root.ShowOutsideDays it shows nothing and is hidden.
type Day struct {
	View core.View
}

// Render implements core.Node.
func (d Day) Render(cx *core.Scope) core.Node {
	r := use(cx, "Day")
	state := dayKey.Use(cx)
	if state == nil {
		panic("calendar.Day must be rendered by a calendar.Grid")
	}
	day := func() date.ISODate { return state().Date }
	v := d.View
	children := v.Children
	if len(children) == 0 {
		children = []core.Node{core.Text{ContentFunc: func() string { return r.dayNumber(day()) }}}
	}
	out := primitive.Adopt(cx, base.CalendarCell{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Children: children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	out.Label, out.LabelFunc = v.Label, v.LabelFunc
	if out.Label == "" && out.LabelFunc == nil {
		out.LabelFunc = func() string {
			if s := state(); s.Outside && !r.cfg.ShowOutsideDays {
				return "" // hidden: it names no day
			}
			return r.dayLabel(day())
		}
	}
	return primitive.Part{
		Slot:  primitive.Slot("calendar", "day"),
		Scope: cx,
		PartStates: primitive.DataStates(func() []string {
			s := state()
			var data []string
			if s.Selected {
				data = append(data, primitive.DataSelected)
			}
			if s.Disabled {
				data = append(data, primitive.DataDisabled)
			}
			return slices.Clip(data)
		}),
	}.Bind(out)
}

// trackStart follows the start of a range picked halfway through the day
// a cell shows: base marks it selected without a range's ends, and drops
// it on Escape.
func (r *rootCtx) trackStart(cx *core.Scope, state func() base.CalendarDayState) {
	cx.Effect(func() {
		s := state()
		if s.Outside {
			return
		}
		d := date.FromTime(s.Date)
		half := s.Selected && !s.RangeStart && !s.RangeMiddle && !s.RangeEnd
		cx.Untrack(func() {
			switch cur := r.start.GetUntracked(); {
			case half && cur != d:
				r.start.Set(d)
			case !half && cur == d:
				r.start.Set(date.ISODate{})
			}
		})
	})
}
