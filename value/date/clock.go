package date

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/i18n"
)

// TimeOfDay is a wall-clock time with no date or time zone, written HH:mm
// or HH:mm:ss, Hour 0 through 23.
type TimeOfDay struct {
	Hour, Minute, Second int
}

// TimeOf returns the time of day of t in its location.
func TimeOf(t time.Time) TimeOfDay {
	h, m, s := t.Clock()
	return TimeOfDay{h, m, s}
}

// ParseTimeOfDay reads a time written HH:mm or HH:mm:ss, as String writes
// it.
func ParseTimeOfDay(s string) (TimeOfDay, error) {
	bad := fmt.Errorf("date: %q is not HH:mm or HH:mm:ss", s)
	if len(s) != 5 && len(s) != 8 || s[2] != ':' || len(s) == 8 && s[5] != ':' {
		return TimeOfDay{}, bad
	}
	var t TimeOfDay
	for i, p := range []*int{&t.Hour, &t.Minute, &t.Second}[:(len(s)+1)/3] {
		a, b := s[3*i], s[3*i+1]
		if a < '0' || a > '9' || b < '0' || b > '9' {
			return TimeOfDay{}, bad
		}
		*p = int(a-'0')*10 + int(b-'0')
	}
	if !t.IsValid() {
		return TimeOfDay{}, bad
	}
	return t, nil
}

// IsValid reports whether t is a time of day: 00:00:00 through 23:59:59.
func (t TimeOfDay) IsValid() bool {
	return t.Hour >= 0 && t.Hour < 24 && t.Minute >= 0 && t.Minute < 60 && t.Second >= 0 && t.Second < 60
}

// String writes t as HH:mm, or HH:mm:ss when it has seconds.
func (t TimeOfDay) String() string { return t.ISO(t.Second != 0) }

// ISO writes t as HH:mm, or HH:mm:ss with seconds.
func (t TimeOfDay) ISO(seconds bool) string {
	if seconds {
		return fmt.Sprintf("%02d:%02d:%02d", t.Hour, t.Minute, t.Second)
	}
	return fmt.Sprintf("%02d:%02d", t.Hour, t.Minute)
}

// On returns t on date d in loc, UTC when loc is nil.
func (t TimeOfDay) On(d ISODate, loc *time.Location) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	return time.Date(d.Year, d.Month, d.Day, t.Hour, t.Minute, t.Second, 0, loc)
}

// HourCycle is how a clock numbers the hours, in CLDR's and Intl's names.
type HourCycle string

const (
	// H11 is 0 through 11, with AM and PM.
	H11 HourCycle = "h11"
	// H12 is 12, 1 through 11, with AM and PM.
	H12 HourCycle = "h12"
	// H23 is 0 through 23.
	H23 HourCycle = "h23"
	// H24 is 24, 1 through 23.
	H24 HourCycle = "h24"
)

// Is12Hour reports whether c writes AM and PM.
func (c HourCycle) Is12Hour() bool { return c == H11 || c == H12 }

var cycles sync.Map // locale → HourCycle

// HourCycleOf returns the hour cycle locale writes times in: what its
// -u-hc- extension sets, else its own, by CLDR's data; H23 for "". Pass
// the user's own setting, HourCycle(i18n.Regional(cx).HourCycle), where
// the app reads it.
func HourCycleOf(locale string) HourCycle {
	if locale == "" {
		return H23
	}
	if c, ok := cycles.Load(locale); ok {
		return c.(HourCycle)
	}
	digits := digitsOf(locale)
	hour := func(h int) int {
		for _, t := range tokens(i18n.FormatDate(locale, time.Date(2026, 1, 1, h, 30, 0, 0, time.UTC), i18n.DateOptions{Skeleton: "jm"})) {
			if v, ok := number(t, digits); ok {
				return v
			}
		}
		return -1
	}
	c := H23
	switch at13, at0 := hour(13), hour(0); {
	case at13 == 1 && at0 == 0:
		c = H11
	case at13 == 1:
		c = H12
	case at0 == 24:
		c = H24
	}
	cycles.Store(locale, c)
	return c
}

// DisplayHour returns how a clock of cycle c shows hour, 0 through 23, and
// whether it is past noon: 13 is 1 PM in H12, 0 is 12 AM in H12 and 0 AM
// in H11, and 0 is 24 in H24.
func DisplayHour(hour int, c HourCycle) (h int, pm bool) {
	pm = hour >= 12
	switch c {
	case H11:
		return hour % 12, pm
	case H12:
		if hour%12 == 0 {
			return 12, pm
		}
		return hour % 12, pm
	case H24:
		if hour == 0 {
			return 24, pm
		}
	}
	return hour, pm
}

// HourFrom returns the hour, 0 through 23, a clock of cycle c shows as h,
// past noon when pm in a 12-hour cycle.
func HourFrom(h int, pm bool, c HourCycle) int {
	switch c {
	case H11, H12:
		h %= 12
		if pm {
			h += 12
		}
	case H24:
		h %= 24
	}
	return h
}

// TimeOptions are how FormatTime writes a time.
type TimeOptions struct {
	// Seconds writes the seconds too.
	Seconds bool
	// HourCycle overrides the locale's, as the user's own setting.
	HourCycle HourCycle
}

// FormatTime writes t the way locale does, in its digits, hour cycle and
// day period names: "1:04 PM" in American English, "13:04" in German,
// "下午1:04" in Chinese with H12. Locale "" writes HH:mm or HH:mm:ss.
func FormatTime(t TimeOfDay, locale string, o TimeOptions) string {
	if locale == "" {
		return t.ISO(o.Seconds)
	}
	switch {
	case o.HourCycle == "" || strings.Contains(locale, "-hc-"):
	case strings.Contains(locale, "-u-"):
		locale += "-hc-" + string(o.HourCycle)
	default:
		locale += "-u-hc-" + string(o.HourCycle)
	}
	skeleton := "jm"
	if o.Seconds {
		skeleton = "jms"
	}
	return i18n.FormatDate(locale, t.On(ISODate{2026, 1, 1}, nil), i18n.DateOptions{Skeleton: skeleton})
}

var periods sync.Map // locale → map[string]bool

// dayPeriods returns the lower-cased names locale gives the hours of the
// morning (false) and of the afternoon and evening (true): AM and PM, and
// the flexible periods some locales write, as 中午 and 晚上.
func dayPeriods(locale string) map[string]bool {
	if p, ok := periods.Load(locale); ok {
		return p.(map[string]bool)
	}
	p := map[string]bool{}
	both := map[string]bool{}
	for _, loc := range []string{locale, locale + "-u-hc-h12"} {
		for h := range 24 {
			var b strings.Builder
			for _, r := range i18n.FormatDate(loc, time.Date(2026, 1, 1, h, 30, 0, 0, time.UTC), i18n.DateOptions{Skeleton: "jm"}) {
				if k := kindOf(r); k == tokenWord || k == tokenIdeograph || r == '.' || r == ' ' && b.Len() > 0 {
					b.WriteRune(r)
				}
			}
			name := strings.TrimSpace(strings.ToLower(b.String()))
			if name == "" {
				continue
			}
			if pm, ok := p[name]; ok && pm != (h >= 12) {
				both[name] = true
			}
			p[name] = h >= 12
		}
	}
	for name := range both {
		delete(p, name)
	}
	periods.Store(locale, p)
	return p
}

// ParseTime reads a time typed in locale's way, or in 24-hour or AM/PM
// English: "13:04", "1:04 pm", "1:04:05 PM", "1 p", "下午1:04", "13.04".
// An hour with AM or PM runs 1 through 12 (0 is accepted as 12 AM); without
// one, 0 through 23.
func ParseTime(text, locale string) (TimeOfDay, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if t, err := ParseTimeOfDay(text); err == nil {
		return t, true
	}
	names := map[string]bool{"a.m.": false, "p.m.": true, "am": false, "pm": true, "a": false, "p": true}
	if locale != "" {
		for name, pm := range dayPeriods(locale) {
			names[name] = pm
		}
	}
	best, at, pm := "", -1, false
	for name, isPM := range names {
		if len(name) <= len(best) {
			continue
		}
		if j := indexWord(text, name); j >= 0 {
			best, at, pm = name, j, isPM
		}
	}
	marked := at >= 0
	if marked {
		text = text[:at] + " " + text[at+len(best):]
	}
	var nums []int
	digits := digitsOf(locale)
	for _, t := range tokens(text) {
		switch kindOf([]rune(t)[0]) {
		case tokenDigits:
			v, ok := number(t, digits)
			if !ok || len([]rune(t)) > 2 {
				return TimeOfDay{}, false
			}
			nums = append(nums, v)
		case tokenOther:
			if strings.Trim(t, " :.h  ") != "" {
				return TimeOfDay{}, false
			}
		default:
			return TimeOfDay{}, false
		}
	}
	if len(nums) == 0 || len(nums) > 3 {
		return TimeOfDay{}, false
	}
	nums = append(nums, 0, 0)
	t := TimeOfDay{nums[0], nums[1], nums[2]}
	if marked {
		if t.Hour > 12 {
			return TimeOfDay{}, false
		}
		t.Hour = HourFrom(t.Hour, pm, H12)
	}
	return t, t.IsValid()
}
