package date

import (
	"testing"
	"time"
)

func d(s string) ISODate { return MustParseISO(s) }

func TestParseISO(t *testing.T) {
	for _, tc := range []struct {
		in   string
		ok   bool
		want ISODate
	}{
		{"2026-11-25", true, ISODate{2026, time.November, 25}},
		{"2024-02-29", true, ISODate{2024, time.February, 29}},
		{"0000-01-01", true, ISODate{0, time.January, 1}},
		{"9999-12-31", true, ISODate{9999, time.December, 31}},
		{"2026-02-29", false, ISODate{}},
		{"1900-02-29", false, ISODate{}},
		{"2000-02-29", true, ISODate{2000, time.February, 29}},
		{"2026-13-01", false, ISODate{}},
		{"2026-00-10", false, ISODate{}},
		{"2026-04-31", false, ISODate{}},
		{"2026-1-5", false, ISODate{}},
		{"2026/11/25", false, ISODate{}},
		{"+026-11-25", false, ISODate{}},
		{"2026-+1-25", false, ISODate{}},
		{"", false, ISODate{}},
	} {
		got, err := ParseISO(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("ParseISO(%q) = %v, %v; want %v, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
		if IsValidISO(tc.in) != tc.ok {
			t.Errorf("IsValidISO(%q) = %v", tc.in, !tc.ok)
		}
		if tc.ok && got.String() != tc.in {
			t.Errorf("%q round-trips as %q", tc.in, got.String())
		}
	}
	if s := (ISODate{}).String(); s != "" {
		t.Errorf("zero ISODate writes %q", s)
	}
	if _, ok := New(2026, time.February, 30); ok {
		t.Error("New(2026, February, 30) is valid")
	}
	if got := FromTime(time.Date(2026, 11, 25, 23, 30, 0, 0, time.FixedZone("x", 8*3600))); got != d("2026-11-25") {
		t.Errorf("FromTime = %v", got)
	}
}

func TestDaysInMonth(t *testing.T) {
	for _, tc := range []struct {
		year  int
		month time.Month
		want  int
	}{
		{2026, time.January, 31}, {2026, time.February, 28}, {2024, time.February, 29},
		{2000, time.February, 29}, {1900, time.February, 28}, {2100, time.February, 28},
		{2026, time.April, 30}, {2026, time.June, 30}, {2026, time.September, 30},
		{2026, time.November, 30}, {2026, time.December, 31}, {2026, time.July, 31},
	} {
		if got := DaysInMonth(tc.year, tc.month); got != tc.want {
			t.Errorf("DaysInMonth(%d, %v) = %d, want %d", tc.year, tc.month, got, tc.want)
		}
	}
}

func TestArithmetic(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  ISODate
		want string
	}{
		{"AddDays across a month", AddDays(d("2026-11-25"), 7), "2026-12-02"},
		{"AddDays across a year", AddDays(d("2026-12-31"), 1), "2027-01-01"},
		{"AddDays back", AddDays(d("2026-03-01"), -1), "2026-02-28"},
		{"AddDays leap day", AddDays(d("2024-02-28"), 1), "2024-02-29"},
		{"AddDays far", AddDays(d("0001-01-01"), 3652058), "9999-12-31"},
		{"AddMonths clamps", AddMonths(d("2026-01-31"), 1), "2026-02-28"},
		{"AddMonths clamps in a leap year", AddMonths(d("2024-01-31"), 1), "2024-02-29"},
		{"AddMonths to 30 days", AddMonths(d("2026-03-31"), 1), "2026-04-30"},
		{"AddMonths across years", AddMonths(d("2026-11-30"), 3), "2027-02-28"},
		{"AddMonths back across years", AddMonths(d("2026-01-15"), -13), "2024-12-15"},
		{"AddMonths back to February", AddMonths(d("2026-03-31"), -1), "2026-02-28"},
		{"AddYears from February 29", AddYears(d("2024-02-29"), 1), "2025-02-28"},
		{"AddYears to a leap year", AddYears(d("2024-02-29"), 4), "2028-02-29"},
		{"AddYears back", AddYears(d("2024-02-29"), -1), "2023-02-28"},
		{"StartOfMonth", StartOfMonth(d("2026-11-25")), "2026-11-01"},
		{"EndOfMonth", EndOfMonth(d("2026-11-25")), "2026-11-30"},
		{"EndOfMonth February", EndOfMonth(d("2024-02-10")), "2024-02-29"},
		{"StartOfWeek Sunday", StartOfWeek(d("2026-11-25"), time.Sunday), "2026-11-22"},
		{"StartOfWeek Monday", StartOfWeek(d("2026-11-25"), time.Monday), "2026-11-23"},
		{"StartOfWeek Saturday", StartOfWeek(d("2026-11-25"), time.Saturday), "2026-11-21"},
		{"StartOfWeek on its day", StartOfWeek(d("2026-11-23"), time.Monday), "2026-11-23"},
		{"StartOfWeek across a year", StartOfWeek(d("2027-01-01"), time.Monday), "2026-12-28"},
		{"EndOfWeek Sunday", EndOfWeek(d("2026-11-25"), time.Sunday), "2026-11-28"},
		{"EndOfWeek Monday", EndOfWeek(d("2026-11-29"), time.Monday), "2026-11-29"},
		{"ClampDate below", ClampDate(d("2026-01-01"), d("2026-02-01"), d("2026-03-01")), "2026-02-01"},
		{"ClampDate above", ClampDate(d("2026-04-01"), d("2026-02-01"), d("2026-03-01")), "2026-03-01"},
		{"ClampDate inside", ClampDate(d("2026-02-10"), d("2026-02-01"), d("2026-03-01")), "2026-02-10"},
		{"ClampDate open", ClampDate(d("1990-02-10"), ISODate{}, d("2026-03-01")), "1990-02-10"},
		{"ClampDate crossed bounds", ClampDate(d("2026-02-10"), d("2026-03-01"), d("2026-02-01")), "2026-03-01"},
	} {
		if tc.got.String() != tc.want {
			t.Errorf("%s = %v, want %s", tc.name, tc.got, tc.want)
		}
	}
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2026-11-25", "2026-11-25", 0}, {"2026-11-25", "2026-12-25", 30},
		{"2026-12-25", "2026-11-25", -30}, {"2024-01-01", "2025-01-01", 366},
		{"1970-01-01", "2026-11-25", 20782}, {"0001-01-01", "9999-12-31", 3652058},
	} {
		if got := DaysBetween(d(tc.a), d(tc.b)); got != tc.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	for _, s := range []string{"1970-01-01", "2026-11-25", "2000-02-29", "1600-03-01", "0001-01-01", "9999-12-31"} {
		if got, want := Weekday(d(s)), d(s).Time(nil).Weekday(); got != want {
			t.Errorf("Weekday(%s) = %v, want %v", s, got, want)
		}
	}
	if !IsSameMonth(d("2026-11-01"), d("2026-11-30")) || IsSameMonth(d("2026-11-01"), d("2025-11-01")) {
		t.Error("IsSameMonth")
	}
	if !d("2026-11-24").Before(d("2026-11-25")) || !d("2027-01-01").After(d("2026-12-31")) || d("2026-11-25").Compare(d("2026-11-25")) != 0 {
		t.Error("Compare")
	}
}

func TestMonthGrid(t *testing.T) {
	for _, tc := range []struct {
		month       string
		start       time.Weekday
		fixed       bool
		weeks       int
		first, last string
	}{
		// November 2026 starts on a Sunday and has 30 days.
		{"2026-11-25", time.Sunday, true, 6, "2026-11-01", "2026-12-12"},
		{"2026-11-25", time.Sunday, false, 5, "2026-11-01", "2026-12-05"},
		{"2026-11-25", time.Monday, true, 6, "2026-10-26", "2026-12-06"},
		{"2026-11-25", time.Monday, false, 6, "2026-10-26", "2026-12-06"},
		{"2026-11-25", time.Saturday, false, 5, "2026-10-31", "2026-12-04"},
		// February 2026 starts on a Sunday: exactly four weeks.
		{"2026-02-14", time.Sunday, false, 4, "2026-02-01", "2026-02-28"},
		{"2026-02-14", time.Sunday, true, 6, "2026-02-01", "2026-03-14"},
		// February 2024, a leap year, starts on a Thursday.
		{"2024-02-29", time.Monday, false, 5, "2024-01-29", "2024-03-03"},
	} {
		grid := MonthGrid(d(tc.month), tc.start, tc.fixed)
		if len(grid) != tc.weeks || grid[0][0].String() != tc.first || grid[len(grid)-1][6].String() != tc.last {
			t.Errorf("MonthGrid(%s, %v, %v): %d weeks %v … %v; want %d weeks %s … %s", tc.month, tc.start, tc.fixed,
				len(grid), grid[0][0], grid[len(grid)-1][6], tc.weeks, tc.first, tc.last)
			continue
		}
		prev := AddDays(grid[0][0], -1)
		for _, week := range grid {
			if Weekday(week[0]) != tc.start {
				t.Errorf("MonthGrid(%s): a week starts on %v", tc.month, Weekday(week[0]))
			}
			for _, day := range week {
				if DaysBetween(prev, day) != 1 {
					t.Errorf("MonthGrid(%s): %v follows %v", tc.month, day, prev)
				}
				prev = day
			}
		}
	}
}

func TestToday(t *testing.T) {
	defer func(f func() time.Time) { now = f }(now)
	now = func() time.Time { return time.Date(2026, 11, 25, 20, 0, 0, 0, time.UTC) }
	for zone, want := range map[string]string{"UTC": "2026-11-25", "Asia/Shanghai": "2026-11-26", "America/Los_Angeles": "2026-11-25"} {
		got, err := Today(zone)
		if err != nil || got.String() != want {
			t.Errorf("Today(%q) = %v, %v; want %s", zone, got, err, want)
		}
	}
	if _, err := Today("Nowhere/City"); err == nil {
		t.Error("Today takes an unknown time zone")
	}
}
