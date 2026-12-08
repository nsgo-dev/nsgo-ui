// Package date holds the pure date math, calendar grids and locale
// formatting and parsing of calendars and date and time inputs.
//
// An ISODate is a calendar date with no time or time zone, written
// YYYY-MM-DD; the functions never read a clock except Today (and ParseDate
// given no reference). AddMonths and AddYears clamp the day to the month's
// last, so January 31 plus a month is February's last day and February 29
// plus a year is February 28. MonthGrid lays a month out in weeks for a
// calendar. TimeOfDay is a wall-clock time, HH:mm or HH:mm:ss, shown in a
// locale's HourCycle.
//
// A locale is a BCP 47 tag such as "en-US", "de" or "zh-Hans", usually
// i18n.Language(cx); "" is a neutral one writing and reading YYYY-MM-DD and
// HH:mm, with weeks starting on Monday.
//
// # Locale data
//
// All locale data come from the Unicode CLDR through nsgo's i18n, which
// holds release 48.2.0: the first day of the week and the hour cycle
// (i18n.RegionalOf), month and weekday names (i18n.MonthNames,
// WeekdayNames), the formats and their parts (i18n.FormatDate,
// FormatDateToParts), the numeric field order and separators of
// DatePattern, day periods (i18n.DayPeriods) and the locale's digits
// (read off i18n.FormatInteger). The package vendors no tables.
//
// Where the app reads the user's own settings, prefer them:
// time.Weekday(i18n.Regional(cx).FirstDayOfWeek % 7) and
// HourCycle(i18n.Regional(cx).HourCycle).
package date
