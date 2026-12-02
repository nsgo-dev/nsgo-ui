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

var row = core.Style{Direction: core.Row}

// Previous turns the months back by PageBy. Its View renders as a
// base.Button labelled "Previous month", disabled at Min's month.
type Previous struct {
	View core.View
}

// Render implements core.Node.
func (p Previous) Render(cx *core.Scope) core.Node {
	return use(cx, "Previous").turnButton(cx, p.View, -1, "previous", "Previous month")
}

// Next turns the months on by PageBy. Its View renders as a base.Button
// labelled "Next month", disabled at Max's month.
type Next struct {
	View core.View
}

// Render implements core.Node.
func (n Next) Render(cx *core.Scope) core.Node {
	return use(cx, "Next").turnButton(cx, n.View, 1, "next", "Next month")
}

func (r *rootCtx) turnButton(cx *core.Scope, v core.View, dir int, part, label string) core.Node {
	disabled := func() bool { return r.comp.Disabled() || !r.canTurn(dir*r.pageStep()) }
	v = primitive.Part{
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
			r.setMonth(date.AddMonths(core.Untracked(cx, r.page), dir*r.pageStep()), behavior.ReasonItemPress)
		},
	}.Bind(v)
	return primitive.Button(cx, v)
}

// Heading names the month shown at Offset, "November 2026", as a
// RoleHeader; a View with no children shows the name.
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
	v := s.View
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
	return r.pickSelect(v, "month-select", "Month", items,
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
		today := r.today.Get().Year
		if from == 0 {
			from = today - 50
			if !r.cfg.Min.IsZero() {
				from = r.cfg.Min.Year
			}
		}
		if to == 0 {
			to = today + 50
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
		OnChange: func(s *string) {
			if s == nil {
				return
			}
			if n, err := strconv.Atoi(*s); err == nil {
				r.setMonth(month(n), behavior.ReasonSelect)
			}
		},
		Disabled: primitive.Any(r.comp.Disabled, v.Disabled),
		Class:    v.Class, Style: v.Style, StyleFunc: v.StyleFunc,
		Trigger: trigger, Label: v.Label, LabelFunc: v.LabelFunc, TestID: v.TestID,
	}
}

type gridCtx struct {
	month func() date.ISODate
}

var gridKey = core.NewKey[*gridCtx]("nsgo-ui/calendar.Grid", nil)

// Grid is the month shown at Offset as a RoleGrid named by the month. A
// View with no children shows Weekdays and Weeks.
type Grid struct {
	View core.View
	// Offset is the month's, from 0 for the first shown.
	Offset int
}

// Render implements core.Node.
func (g Grid) Render(cx *core.Scope) core.Node {
	r := use(cx, "Grid")
	month := core.NewMemo(cx, func() date.ISODate { return r.monthAt(g.Offset) })
	gridKey.Provide(cx, &gridCtx{month: month.Get})
	v := primitive.Part{
		Slot:            primitive.Slot("calendar", "grid"),
		Role:            core.RoleGrid,
		LabelFunc:       func() string { return r.monthTitle(month.Get()) },
		MultiSelectable: r.cfg.Mode != Single,
	}.Bind(g.View)
	if len(v.Children) == 0 {
		v.Children = []core.Node{Weekdays{}, Weeks{}}
	}
	return v
}

func useGrid(cx *core.Scope, part string) (*rootCtx, *gridCtx) {
	r := use(cx, part)
	g := gridKey.Use(cx)
	if g == nil {
		panic("calendar." + part + " must be rendered inside calendar.Grid")
	}
	return r, g
}

// Weekdays is the row of weekday column headers, from the first day of the
// week; Weekday makes each, a Weekday{Day: day} when nil.
type Weekdays struct {
	View    core.View
	Weekday func(cx *core.Scope, day time.Weekday) core.Node
}

// Render implements core.Node.
func (w Weekdays) Render(cx *core.Scope) core.Node {
	r, _ := useGrid(cx, "Weekdays")
	v := w.View
	if v.StyleFunc == nil && v.Class == "" {
		v.Style = row.Merge(v.Style)
	}
	v = primitive.Part{Slot: primitive.Slot("calendar", "weekdays"), Role: core.RoleRow}.Bind(v)
	v.Children = slices.Clone(v.Children)
	for i := range 7 {
		day := (r.weekStart + time.Weekday(i)) % 7
		var n core.Node = Weekday{Day: day}
		if w.Weekday != nil {
			n = w.Weekday(cx, day)
		}
		v.Children = append(v.Children, n)
	}
	return v
}

// Weekday is a column header naming Day in full for assistive technology;
// a View with no children shows its name as Root.WeekdayFormat says.
type Weekday struct {
	View core.View
	Day  time.Weekday
}

// Render implements core.Node.
func (w Weekday) Render(cx *core.Scope) core.Node {
	r := use(cx, "Weekday")
	v := primitive.Part{
		Slot:  primitive.Slot("calendar", "weekday"),
		Role:  core.RoleColumnHeader,
		Label: date.WeekdayNames(r.locale, date.Wide)[w.Day],
	}.Bind(w.View)
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{Content: date.WeekdayNames(r.locale, r.cfg.WeekdayFormat.width())[w.Day]}}
	}
	return v
}

// Weeks is the grid's weeks, 6 with Root.FixedWeeks and otherwise as many
// as the month spans. Week makes each week's row view, the days going
// after its children (a row when nil); Day makes each day, a
// Day{Date: day} when nil.
type Weeks struct {
	View core.View
	Week func(cx *core.Scope, days [7]date.ISODate) core.View
	Day  func(cx *core.Scope, day date.ISODate) core.Node
}

// Render implements core.Node.
func (w Weeks) Render(cx *core.Scope) core.Node {
	r, g := useGrid(cx, "Weeks")
	weeks := func() [][7]date.ISODate { return date.MonthGrid(g.month(), r.weekStart, r.cfg.FixedWeeks) }
	each := core.Each(weeks, func(days [7]date.ISODate) date.ISODate { return days[0] },
		func(cx *core.Scope, item func() [7]date.ISODate, _ func() int) core.Node {
			days := core.Untracked(cx, item)
			rv := core.View{Style: row}
			if w.Week != nil {
				rv = w.Week(cx, days)
			}
			rv = primitive.Part{Slot: primitive.Slot("calendar", "week"), Role: core.RoleRow}.Bind(rv)
			rv.Children = slices.Clone(rv.Children)
			for _, d := range days {
				var n core.Node = Day{Date: d}
				if w.Day != nil {
					n = w.Day(cx, d)
				}
				rv.Children = append(rv.Children, n)
			}
			return rv
		})
	v := primitive.Part{Slot: primitive.Slot("calendar", "weeks"), Role: core.RoleRowGroup}.Bind(w.View)
	v.Children = append(slices.Clone(v.Children), each)
	return v
}

// Day is one day of a Grid, a base.Button labelled by its full date that
// picks it when pressed. A View with no children shows the day's number.
// A day of the months around is "outside"; unless Root.ShowOutsideDays it
// shows nothing and is hidden.
type Day struct {
	View core.View
	Date date.ISODate
}

// Render implements core.Node.
func (d Day) Render(cx *core.Scope) core.Node {
	r, g := useGrid(cx, "Day")
	day := d.Date
	outside := core.NewMemo(cx, func() bool { return !date.IsSameMonth(day, g.month()) })
	hidden := func() bool { return outside.Get() && !r.cfg.ShowOutsideDays }
	disabled := core.NewMemo(cx, func() bool { return r.comp.Disabled() || !r.inBounds(day) || hidden() })
	blocked := core.NewMemo(cx, func() bool { return !disabled.Get() && r.blocked(day) })
	stop := core.NewMemo(cx, func() bool { return !outside.Get() && !disabled.Get() && r.tabStop.Get() == day })
	selected := func() bool { return !hidden() && r.selected(day) }

	v := d.View
	v.Ref = primitive.RefOr(v.Ref)
	me := v.Ref
	children := v.Children
	if len(children) == 0 {
		children = []core.Node{core.Text{Content: r.dayNumber(day)}}
	}
	v.Children = []core.Node{core.Show{When: func() bool { return !hidden() }, Then: func(*core.Scope) core.Node { return core.Group(children) }}}
	if v.Label == "" && v.LabelFunc == nil {
		v.LabelFunc = func() string { return r.dayLabel(day) }
	}
	v = primitive.Part{
		Slot:     primitive.Slot("calendar", "day"),
		Scope:    cx,
		Selected: selected,
		Hidden:   hidden,
		PartStates: func() core.PartStates {
			var data []string
			on := func(ok bool, name string) {
				if ok {
					data = append(data, name)
				}
			}
			on(selected(), primitive.DataSelected)
			on(day == r.today.Get(), DataToday)
			on(disabled.Get(), primitive.DataDisabled)
			on(blocked.Get(), DataUnavailable)
			on(outside.Get(), DataOutside)
			if !hidden() {
				data = append(data, r.rangeData(day)...)
				on(r.previewed(day), DataPreview)
			}
			return core.PartStates{Data: data, Disabled: blocked.Get()}
		},
		OnPress: func(core.PressEvent) {
			if !r.pick(day, behavior.ReasonItemPress) {
				return
			}
			if core.Untracked(cx, outside.Get) {
				r.reveal(day, behavior.ReasonItemPress)
			}
			r.cursor.Set(day)
		},
		OnKeyDown: func(ev core.KeyEvent) bool { return r.key(cx, day, ev) },
		OnFocus: func() {
			cx.Batch(func() {
				r.cursor.Set(day)
				if r.focusTo.GetUntracked() == day {
					r.focusTo.Set(date.ISODate{})
				}
				if !r.anchor.GetUntracked().IsZero() {
					r.preview.Set(day)
				}
			})
		},
	}.Bind(v)
	v.Disabled = disabled.Get
	v.Focusable = stop.Get
	v.OnMouseEnter = primitive.Chain(func(core.MouseEvent) {
		if !r.anchor.GetUntracked().IsZero() && !core.Untracked(cx, hidden) {
			r.preview.Set(day)
		}
	}, v.OnMouseEnter)
	laidOut := core.NewSignal(cx, false)
	v.OnLayout = primitive.Chain(func(core.Bounds) {
		if !laidOut.GetUntracked() {
			laidOut.Set(true)
		}
	}, v.OnLayout)
	// The keyboard comes here once the day is laid out.
	cx.Effect(func() {
		if !laidOut.Get() || !stop.Get() || r.focusTo.Get() != day {
			return
		}
		cx.Untrack(func() {
			r.focusTo.Set(date.ISODate{})
			me.Focus()
		})
	})
	return primitive.Button(cx, v)
}

// key handles a key on day, and reports whether it took it.
func (r *rootCtx) key(cx *core.Scope, day date.ISODate, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Control || m.Alt || m.Platform {
		return false
	}
	back, fwd := -1, 1
	if cx.Env().RTL() {
		back, fwd = 1, -1
	}
	var to date.ISODate
	switch ev.Key {
	case "left":
		to = date.AddDays(day, back)
	case "right":
		to = date.AddDays(day, fwd)
	case "up":
		to = date.AddDays(day, -7)
	case "down":
		to = date.AddDays(day, 7)
	case "home":
		to = date.StartOfWeek(day, r.weekStart)
	case "end":
		to = date.EndOfWeek(day, r.weekStart)
	case "pageup", "pagedown":
		n := 1
		if ev.Key == "pageup" {
			n = -1
		}
		if m.Shift {
			to = date.AddYears(day, n)
		} else {
			to = date.AddMonths(day, n)
		}
	case "escape":
		return r.cancelDraft()
	default:
		return false
	}
	if m.Shift && ev.Key != "pageup" && ev.Key != "pagedown" {
		return false
	}
	if to = r.clamp(to); to != day {
		r.moveTo(to)
	}
	return true
}
