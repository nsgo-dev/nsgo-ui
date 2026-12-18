package calendar

import (
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	selectctl "github.com/nsgo-dev/nsgo-ui/pkg/select"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
)

var row = core.Style{Direction: core.Row}

// Previous turns the months back by PageBy, a button labelled "Previous
// month", disabled at Min's month. A View with no children shows ‹.
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (p Previous) Render(cx *core.Scope) core.Node {
	return use(cx, "Previous").turnButton(cx, p.View, -1, "previous", "Previous month", "‹")
}

// Next turns the months on by PageBy, a button labelled "Next month",
// disabled at Max's month. A View with no children shows ›.
type Next struct {
	View core.View
}

// Render implements core.Node.
func (n Next) Render(cx *core.Scope) core.Node {
	return use(cx, "Next").turnButton(cx, n.View, 1, "next", "Next month", "›")
}

func (r *rootCtx) turnButton(cx *core.Scope, v core.View, dir int, part, label, mark string) core.Node {
	disabled := func() bool { return r.comp.Disabled() || !r.canTurn(dir*r.pageStep()) }
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{Content: mark}}
	}
	return primitive.Pressable(primitive.Part{
		Slot:     primitive.Slot("calendar", part),
		Scope:    cx,
		Label:    label,
		Disabled: disabled,
		PartStates: primitive.DataStates(func() []string {
			if disabled() {
				return []string{primitive.DataDisabled}
			}
			return nil
		}),
		OnPress: func(core.PressEvent) {
			if core.Untracked(cx, disabled) {
				return
			}
			r.setMonth(date.AddMonths(core.Untracked(cx, r.page), dir*r.pageStep()), behavior.ReasonItemPress)
		},
	}.Bind(v))
}

// Heading names the month shown at Offset in Locale, "November 2026", as
// a RoleHeader; a View with no children shows the name.
type Heading struct {
	View core.View
	// Offset is the month's, from 0 for the first shown.
	Offset int
}

// Render implements core.Node.
func (h Heading) Render(cx *core.Scope) core.Node {
	r := use(cx, "Heading")
	name := func() string { return r.monthTitle(r.monthAt(h.Offset)) }
	v := primitive.Part{
		Slot:      primitive.Slot("calendar", "heading"),
		Role:      core.RoleHeader,
		LabelFunc: name,
	}.Bind(h.View)
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: name}}
	}
	return v
}

// MonthSelect picks the first month shown within its year, through a
// select labelled "Month" listing the months by name, those wholly
// outside Min and Max disabled. Its View is the select's trigger, whose
// Children, when set, show in place of the month's name.
type MonthSelect struct {
	View core.View
}

// Render implements core.Node.
func (s MonthSelect) Render(cx *core.Scope) core.Node {
	r := use(cx, "MonthSelect")
	names := date.MonthNames(r.locale, date.Wide)
	items := func() []selectctl.Option[int] {
		year := r.page().Year
		out := make([]selectctl.Option[int], 12)
		for i := range out {
			m := date.ISODate{Year: year, Month: time.Month(i + 1), Day: 1}
			out[i] = selectctl.Option[int]{Value: i + 1, Label: names[i], Disabled: !r.monthInBounds(m)}
		}
		return out
	}
	return r.pickSelect(s.View, "month-select", "Month", items,
		func() int { return int(r.page().Month) },
		func(n int) date.ISODate {
			p := core.Untracked(cx, r.page)
			return date.ISODate{Year: p.Year, Month: time.Month(n), Day: 1}
		})
}

// YearSelect picks the year of the first month shown, through a select
// labelled "Year" listing From to To. Its View is the select's trigger,
// whose Children, when set, show in place of the year.
type YearSelect struct {
	View core.View
	// From and To are the first and last years listed: Min's and Max's
	// year, else 50 years before and after today's, when 0.
	From, To int
}

// Render implements core.Node.
func (s YearSelect) Render(cx *core.Scope) core.Node {
	r := use(cx, "YearSelect")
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
	var years []selectctl.Option[int]
	for y := from; y <= to; y++ {
		years = append(years, selectctl.Option[int]{Value: y, Label: strconv.Itoa(y)})
	}
	return r.pickSelect(s.View, "year-select", "Year", func() []selectctl.Option[int] { return years },
		func() int { return r.page().Year },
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

// pickSelect is a select of items showing value, whose choice shows the
// months from month's. v is its trigger.
func (r *rootCtx) pickSelect(v core.View, part, label string, items func() []selectctl.Option[int], value func() int, month func(int) date.ISODate) core.Node {
	rootLabel, rootLabelFunc := v.Label, v.LabelFunc
	if rootLabel == "" && rootLabelFunc == nil {
		rootLabel = label
	}
	v.Label, v.LabelFunc = "", nil
	v.Ref = primitive.RefOr(v.Ref)
	if len(v.Children) == 0 {
		v.Children = []core.Node{selectctl.Value{}}
	}
	v = primitive.Part{Slot: primitive.Slot("calendar", part)}.Bind(v)
	return selectctl.Root[int]{
		View: core.View{Label: rootLabel, LabelFunc: rootLabelFunc, Disabled: primitive.Any(r.comp.Disabled, v.Disabled),
			Children: []core.Node{
				selectctl.Trigger{View: v},
				selectctl.Content{View: core.View{Children: []core.Node{selectctl.List{}}}},
			}},
		ItemsFunc: items,
		Value:     func() []int { return []int{value()} },
		OnValueChange: func(next []int, det *primitive.Details) {
			// The months follow the choice; the select's value is theirs.
			if len(next) == 1 {
				r.setMonth(month(next[0]), behavior.ReasonSelect)
			}
		},
		TriggerRef: v.Ref,
	}
}

// Grid is the month shown at Offset as a RoleGrid named by the month: a
// row of Weekday column headers and six weeks of Day buttons, which it
// lays out itself, the weeks past the month's hidden unless
// Root.FixedWeeks. Its cells are made once, a turn of the months changing
// the days they show.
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

// weeks is how many rows of days a Grid has.
const weeks = 6

// Render implements core.Node.
func (g Grid) Render(cx *core.Scope) core.Node {
	r := use(cx, "Grid")
	page := core.NewMemo(cx, func() date.ISODate { return r.monthAt(g.Offset) })
	first := core.NewMemo(cx, func() date.ISODate { return date.StartOfWeek(page.Get(), r.weekStart) })
	spans := core.NewMemo(cx, func() int { return len(date.MonthGrid(page.Get(), r.weekStart, false)) })
	rowView := func(children []core.Node, hidden func() bool) core.View {
		rv := core.View{Role: core.RoleRow, Class: g.Row.Class, ClassFunc: g.Row.ClassFunc, Style: row.Merge(g.Row.Style),
			StyleFunc: g.Row.StyleFunc, Children: children}
		if hidden != nil {
			own := rv.StyleFunc
			rv.StyleFunc = func() core.Style {
				var st core.Style
				if own != nil {
					st = own()
				}
				if hidden() {
					st = st.Merge(core.Style{Display: core.DisplayNone})
				}
				return st
			}
		}
		return rv
	}
	weekdays := make([]core.Node, 7)
	for i := range weekdays {
		wd := (r.weekStart + time.Weekday(i)) % 7
		weekdays[i] = core.Func(func(cx *core.Scope) core.Node {
			weekdayKey.Provide(cx, &wd)
			if g.Weekday != nil {
				return g.Weekday(cx, wd)
			}
			return Weekday{}
		})
	}
	rows := []core.Node{rowView(weekdays, nil)}
	for w := range weeks {
		days := make([]core.Node, 7)
		for d := range days {
			at := w*7 + d
			days[d] = core.Func(func(cx *core.Scope) core.Node {
				cellKey.Provide(cx, r.newCell(cx, page, first, at, behavior.GridPosition{Row: g.Offset*weeks + w, Col: d}))
				if g.Day != nil {
					return g.Day(cx)
				}
				return Day{}
			})
		}
		var hidden func() bool
		if !r.cfg.FixedWeeks && w >= 4 {
			hidden = func() bool { return w >= spans.Get() }
		}
		rows = append(rows, rowView(days, hidden))
	}
	v := primitive.Part{
		Slot:            primitive.Slot("calendar", "grid"),
		Role:            core.RoleGrid,
		LabelFunc:       func() string { return r.monthTitle(page.Get()) },
		MultiSelectable: r.cfg.Mode != Single,
	}.Bind(g.View)
	v.Children = append(rows, v.Children...)
	return v
}

var weekdayKey = core.NewKey[*time.Weekday]("nsgo-ui/calendar.Weekday", nil)

// Weekday is a Grid's column header, a RoleColumnHeader naming its weekday
// in full in Locale; a View with no children shows the name as
// Root.WeekdayFormat says.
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
	v := primitive.Part{
		Slot:  primitive.Slot("calendar", "weekday"),
		Role:  core.RoleColumnHeader,
		Label: date.WeekdayNames(r.locale, date.Wide)[*wd],
	}.Bind(w.View)
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{Content: date.WeekdayNames(r.locale, r.cfg.WeekdayFormat.width())[*wd]}}
	}
	return v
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

// dayCell is a day of a Grid: the cell at pos, showing the day at of its
// weeks, which changes as the months turn.
type dayCell struct {
	pos                behavior.GridPosition
	date               *core.Memo[date.ISODate]
	own, hidden        *core.Memo[bool]
	disabled           *core.Memo[bool]
	state              *core.Memo[DayState]
	isStop             func() bool
	disabledFn, hideFn func() bool
}

var cellKey = core.NewKey[*dayCell]("nsgo-ui/calendar.Day", nil)

// newCell makes the cell at pos of a Grid showing page from first, and
// enrolls it for the keyboard.
func (r *rootCtx) newCell(cx *core.Scope, page, first *core.Memo[date.ISODate], at int, pos behavior.GridPosition) *dayCell {
	c := &dayCell{pos: pos}
	c.date = core.NewMemo(cx, func() date.ISODate { return date.AddDays(first.Get(), at) })
	c.own = core.NewMemo(cx, func() bool { return date.IsSameMonth(c.date.Get(), page.Get()) })
	c.hidden = core.NewMemo(cx, func() bool { return !r.cfg.ShowOutsideDays && !c.own.Get() })
	c.disabled = core.NewMemo(cx, func() bool { return c.hidden.Get() || r.dayDisabled(c.date.Get()) })
	unavailable := core.NewMemo(cx, func() bool { return !c.hidden.Get() && r.unavailable(c.date.Get()) })
	c.state = core.NewMemo(cx, func() DayState {
		d := c.date.Get()
		s := DayState{Date: d, Today: d == r.today, Outside: !c.own.Get(), Disabled: c.disabled.Get(), Unavailable: unavailable.Get()}
		if c.hidden.Get() {
			return s
		}
		switch h := r.half.Get(); {
		case r.cfg.Mode == Multiple:
			_, s.Selected = slices.BinarySearchFunc(r.state.Get(), d, date.ISODate.Compare)
		case !h.IsZero():
			// Half a range: its start is selected, and no range shows.
			s.Selected = d == h
		case r.cfg.Mode == Range:
			if v := r.state.Get(); len(v) == 2 {
				s.Selected = !d.Before(v[0]) && !d.After(v[1])
				s.RangeStart, s.RangeEnd = d == v[0], d == v[1]
				s.RangeMiddle = s.Selected && !s.RangeStart && !s.RangeEnd
			}
		default:
			v := r.state.Get()
			s.Selected = len(v) > 0 && v[0] == d
		}
		p := r.preview.Get()
		s.Preview = !p[0].IsZero() && !d.Before(p[0]) && !d.After(p[1])
		return s
	})
	c.isStop = func() bool { return c.own.Get() && c.date.Get() == r.stop.Get() }
	c.disabledFn, c.hideFn = c.disabled.Get, c.hidden.Get
	r.cells = append(r.cells, c)
	cx.Cleanup(func() { r.cells = slices.DeleteFunc(r.cells, func(x *dayCell) bool { return x == c }) })
	return c
}

// StateOf returns the day of the Grid.Day that cx renders, tracked: it
// changes as the months turn and the value changes. Nil outside one.
func StateOf(cx *core.Scope) func() DayState {
	if c := cellKey.Use(cx); c != nil {
		return c.state.Get
	}
	return nil
}

// Day is a day of a Grid, a button labelled by its full date in Locale
// that picks it when pressed. A View with no children shows the day's
// number. A day of the months around is "outside"; unless
// Root.ShowOutsideDays it shows nothing and is hidden.
type Day struct {
	View core.View
}

// Render implements core.Node.
func (d Day) Render(cx *core.Scope) core.Node {
	r := use(cx, "Day")
	c := cellKey.Use(cx)
	if c == nil {
		panic("calendar.Day must be rendered by a calendar.Grid")
	}
	v := d.View
	children := v.Children
	if len(children) == 0 {
		children = []core.Node{core.Text{ContentFunc: func() string { return r.dayNumber(c.date.Get()) }}}
	}
	if !r.cfg.ShowOutsideDays {
		v.Children = []core.Node{core.Show{When: func() bool { return !c.hidden.Get() },
			Then: func(*core.Scope) core.Node { return core.Group(children) }}}
	} else {
		v.Children = children
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelFunc = func() string {
			if c.hidden.Get() {
				return "" // hidden: it names no day
			}
			return r.dayLabel(c.date.Get())
		}
	}
	v.OnMouseEnter = primitive.Chain(func(core.MouseEvent) {
		if !c.disabled.GetUntracked() {
			r.hover.Set(c.date.GetUntracked())
		}
	}, v.OnMouseEnter)
	v.OnMouseLeave = primitive.Chain(func(core.MouseEvent) {
		if r.hover.GetUntracked() == c.date.GetUntracked() {
			r.hover.Set(date.ISODate{})
		}
	}, v.OnMouseLeave)
	v.OnFocus = primitive.Chain0(func() { r.cursor.Set(c.date.GetUntracked()) }, v.OnFocus)
	// A press picks the day and leaves the focus where it is, as the Tab
	// stop stays on the selected day.
	v = r.grid.Bind(cx, v, behavior.GridCell{Row: c.pos.Row, Col: c.pos.Col, Current: c.isStop, Disabled: c.disabledFn})
	v = primitive.Part{
		Slot:     primitive.Slot("calendar", "day"),
		Scope:    cx,
		Role:     core.RoleButton,
		Selected: func() bool { return c.state.Get().Selected },
		Disabled: c.disabledFn,
		Hidden:   c.hideFn,
		PartStates: primitive.DataStates(func() []string {
			s := c.state.Get()
			var data []string
			for _, f := range []struct {
				on   bool
				name string
			}{{s.Selected, primitive.DataSelected}, {s.Disabled, primitive.DataDisabled}, {s.RangeStart, DataRangeStart},
				{s.RangeEnd, DataRangeEnd}, {s.RangeMiddle, DataRangeMiddle}, {s.Today, DataToday}, {s.Outside, DataOutside},
				{s.Unavailable, DataUnavailable}, {s.Preview, DataPreview}} {
				if f.on {
					data = append(data, f.name)
				}
			}
			return data
		}),
		OnPress: func(core.PressEvent) { r.pickDay(c.date.GetUntracked(), behavior.ReasonItemPress) },
	}.Bind(v)
	return primitive.Pressable(v)
}
