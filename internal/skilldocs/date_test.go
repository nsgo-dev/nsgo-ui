package skilldocs_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
)

// MonthHeadings returns a calendar's title and weekday columns for the
// month of day, in the week the locale starts on, and its weeks of dates.
func MonthHeadings(day date.ISODate, locale string) (string, []string, [][7]date.ISODate) {
	start := date.FirstDayOfWeek(locale)
	names := date.WeekdayNames(locale, date.Narrow)
	var columns []string
	for i := range 7 {
		columns = append(columns, names[(int(start)+i)%7])
	}
	title := date.FormatDate(day, locale, date.FormatOptions{Skeleton: "MMMMy"})
	return title, columns, date.MonthGrid(day, start, true)
}

// Typed reads what someone typed into a date field, keeping it in the
// range the field allows, and writes it back the locale's way.
func Typed(text, locale string, lo, hi date.ISODate) (string, bool) {
	today, _ := date.Today("")
	d, ok := date.ParseDate(text, locale, today)
	if !ok {
		return date.DatePattern(locale).Placeholder, false
	}
	return date.FormatDate(date.ClampDate(d, lo, hi), locale, date.FormatOptions{Style: date.Long}), true
}

func TestDateSnippets(t *testing.T) {
	title, columns, weeks := MonthHeadings(date.MustParseISO("2026-11-25"), "en-US")
	if title != "November 2026" || strings.Join(columns, "") != "SMTWTFS" || len(weeks) != 6 || weeks[0][0].String() != "2026-11-01" {
		t.Fatalf("en-US: %q %v %v", title, columns, weeks[0])
	}
	_, columns, weeks = MonthHeadings(date.MustParseISO("2026-11-25"), "de")
	if columns[0] != "M" || date.Weekday(weeks[0][0]) != time.Monday {
		t.Fatalf("de: %v %v", columns, weeks[0])
	}
	lo, hi := date.MustParseISO("2026-01-01"), date.MustParseISO("2026-12-31")
	if got, ok := Typed("25.11.2026", "de", lo, hi); !ok || got != "25. November 2026" {
		t.Fatalf("Typed(de) = %q, %v", got, ok)
	}
	if got, ok := Typed("3/4/2030", "en", lo, hi); !ok || got != "December 31, 2026" {
		t.Fatalf("Typed(en) = %q, %v", got, ok)
	}
	if got, ok := Typed("31/31", "en-GB", lo, hi); ok || got != "DD/MM/YYYY" {
		t.Fatalf("Typed(en-GB) = %q, %v", got, ok)
	}
}
