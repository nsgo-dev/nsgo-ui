package date

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFirstDayOfWeek(t *testing.T) {
	for _, tc := range []struct {
		locale string
		want   time.Weekday
	}{
		{"", time.Monday},
		{"en", time.Sunday},
		{"en-US", time.Sunday},
		{"en-GB", time.Monday},
		{"en_GB", time.Monday},
		{"de", time.Monday},
		{"fr-CA", time.Sunday},
		{"ja", time.Sunday},
		{"ko-KR", time.Sunday},
		{"zh", time.Monday},
		{"zh-Hans", time.Monday},
		{"zh-Hant", time.Sunday},
		{"zh-Hant-HK", time.Sunday},
		{"pt", time.Sunday},
		{"pt-PT", time.Sunday},
		{"ar", time.Saturday},
		{"ar-EG", time.Saturday},
		{"ar-SA", time.Sunday},
		{"fa", time.Saturday},
		{"dv-MV", time.Friday},
		{"he", time.Sunday},
		{"en-001", time.Monday},
		{"en-US-u-fw-mon", time.Monday},
		{"de-u-ca-gregory-fw-sun", time.Sunday},
		{"xx", time.Monday},
	} {
		if got := FirstDayOfWeek(tc.locale); got != tc.want {
			t.Errorf("FirstDayOfWeek(%q) = %v, want %v", tc.locale, got, tc.want)
		}
	}
}

func TestNames(t *testing.T) {
	for _, tc := range []struct {
		locale        string
		width         Width
		january, last string
		sunday        string
	}{
		{"en", Wide, "January", "December", "Sunday"},
		{"en", Abbreviated, "Jan", "Dec", "Sun"},
		{"en", Narrow, "J", "D", "S"},
		{"", Wide, "January", "December", "Sunday"},
		{"de", Wide, "Januar", "Dezember", "Sonntag"},
		{"fr", Wide, "janvier", "décembre", "dimanche"},
		{"zh-Hans", Wide, "一月", "十二月", "星期日"},
		{"ja", Wide, "1月", "12月", "日曜日"},
		{"ru", Wide, "январь", "декабрь", "воскресенье"},
		{"ar-EG", Wide, "يناير", "ديسمبر", "الأحد"},
	} {
		months, days := MonthNames(tc.locale, tc.width), WeekdayNames(tc.locale, tc.width)
		if months[0] != tc.january || months[11] != tc.last || days[time.Sunday] != tc.sunday {
			t.Errorf("%q %v: %s … %s, %s; want %s … %s, %s", tc.locale, tc.width, months[0], months[11], days[0], tc.january, tc.last, tc.sunday)
		}
	}
	if got := WeekdayNames("en", Wide)[time.Wednesday]; got != "Wednesday" {
		t.Errorf("WeekdayNames(en)[Wednesday] = %q", got)
	}
}

func TestTokens(t *testing.T) {
	for in, want := range map[string]string{
		"Nov 25, 2026":   "Nov| |25|, |2026",
		"25 nov. 2026":   "25| |nov.| |2026",
		"2026年11月25日":    "2026|年|11|月|25|日",
		"25.11.2026":     "25|.|11|.|2026",
		"٢٥‏/١١":         "٢٥|‏/|١١",
		"2026. 11. 25.":  "2026|. |11|. |25|.",
		"quarta-feira, ": "quarta|-|feira|, ",
	} {
		if got := strings.Join(tokens(in), "|"); got != want {
			t.Errorf("tokens(%q) = %q, want %q", in, got, want)
		}
	}
	if got := changed([]string{"11", "/", "11", "/", "2026"}, []string{"11", "/", "18", "/", "2026"}); !slices.Equal(got, []bool{false, false, true, false, false}) {
		t.Errorf("changed = %v", got)
	}
}
