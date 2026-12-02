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
// The locale data come from the Unicode CLDR, release 48.2.0 (cldr-json):
//
//   - Month and weekday names, the formats FormatDate, FormatDateToParts
//     and FormatDateRange write, the numeric field order, separators and
//     digits DatePattern and ParseDate read, and the hour cycle and day
//     periods of FormatTime and ParseTime are read off what nsgo's
//     i18n.FormatDate and i18n.FormatInteger write by CLDR's data.
//   - The first day of the week, FirstDayOfWeek, comes from CLDR's
//     supplemental weekData and likelySubtags, in a small table generated
//     by go generate in internal/weekdata from the cldr-core package at a
//     pinned version and checksum, as i18n gives it only for the locale an
//     app runs in (i18n.Regional). The table goes once i18n reads it for
//     any locale.
//
// Where the app reads the user's own settings, prefer them:
// time.Weekday(i18n.Regional(cx).FirstDayOfWeek % 7) and
// HourCycle(i18n.Regional(cx).HourCycle).
package date
