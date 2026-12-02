package date

import (
	"strings"
	"testing"
)

func partsString(parts []Part) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteString(" ")
		}
		b.WriteString(string(p.Type) + "=" + p.Value)
	}
	return b.String()
}

func TestFormatDate(t *testing.T) {
	day := d("2026-11-25")
	for _, tc := range []struct {
		locale string
		o      FormatOptions
		want   string
	}{
		{"", FormatOptions{Style: Full}, "2026-11-25"},
		{"en", FormatOptions{}, "Nov 25, 2026"},
		{"en", FormatOptions{Style: Short}, "11/25/26"},
		{"en", FormatOptions{Style: Long}, "November 25, 2026"},
		{"en", FormatOptions{Style: Full}, "Wednesday, November 25, 2026"},
		{"en", FormatOptions{Skeleton: "MMMMy"}, "November 2026"},
		{"en-GB", FormatOptions{}, "25 Nov 2026"},
		{"de", FormatOptions{}, "25.11.2026"},
		{"de", FormatOptions{Style: Long}, "25. November 2026"},
		{"fr", FormatOptions{}, "25 nov. 2026"},
		{"zh-Hans", FormatOptions{}, "2026年11月25日"},
		{"ja", FormatOptions{Style: Full}, "2026年11月25日水曜日"},
		{"ko", FormatOptions{Style: Long}, "2026년 11월 25일"},
		{"ar-EG", FormatOptions{Style: Long}, "٢٥ نوفمبر ٢٠٢٦"},
	} {
		if got := FormatDate(day, tc.locale, tc.o); got != tc.want {
			t.Errorf("FormatDate(%q, %+v) = %q, want %q", tc.locale, tc.o, got, tc.want)
		}
	}
}

func TestFormatDateToParts(t *testing.T) {
	for _, tc := range []struct {
		date, locale string
		o            FormatOptions
		want         string
	}{
		{"2026-11-25", "", FormatOptions{}, "year=2026 literal=- month=11 literal=- day=25"},
		{"2026-11-25", "en", FormatOptions{}, "month=Nov literal=  day=25 literal=,  year=2026"},
		{"2026-11-25", "en", FormatOptions{Style: Full}, "weekday=Wednesday literal=,  month=November literal=  day=25 literal=,  year=2026"},
		// Day and month the same number.
		{"2026-11-11", "en", FormatOptions{Style: Short}, "month=11 literal=/ day=11 literal=/ year=26"},
		{"2026-01-01", "de", FormatOptions{}, "day=01 literal=. month=01 literal=. year=2026"},
		{"2026-11-25", "fr", FormatOptions{}, "day=25 literal=  month=nov. literal=  year=2026"},
		{"2026-05-25", "fr", FormatOptions{}, "day=25 literal=  month=mai literal=  year=2026"},
		{"2026-11-25", "pt-BR", FormatOptions{Style: Long}, "day=25 literal= de  month=novembro literal= de  year=2026"},
		{"2026-11-25", "zh-Hans", FormatOptions{Style: Full}, "year=2026 literal=年 month=11 literal=月 day=25 literal=日 weekday=星期三"},
		{"2026-11-25", "ko", FormatOptions{Style: Full}, "year=2026 literal=년  month=11월 literal=  day=25 literal=일  weekday=수요일"},
		{"2026-11-25", "ar-EG", FormatOptions{}, "day=٢٥ literal=‏/ month=١١ literal=‏/ year=٢٠٢٦"},
		{"2024-02-29", "en", FormatOptions{Style: Full}, "weekday=Thursday literal=,  month=February literal=  day=29 literal=,  year=2024"},
		{"2026-12-31", "ru", FormatOptions{Style: Long}, "day=31 literal=  month=декабря literal=  year=2026 literal= г."},
	} {
		parts := FormatDateToParts(d(tc.date), tc.locale, tc.o)
		if got := partsString(parts); got != tc.want {
			t.Errorf("FormatDateToParts(%s, %q, %+v) =\n  %s\nwant\n  %s", tc.date, tc.locale, tc.o, got, tc.want)
		}
		var joined strings.Builder
		for _, p := range parts {
			joined.WriteString(p.Value)
		}
		if joined.String() != FormatDate(d(tc.date), tc.locale, tc.o) {
			t.Errorf("FormatDateToParts(%s, %q) joins as %q", tc.date, tc.locale, joined.String())
		}
	}
}

func TestFormatDateRange(t *testing.T) {
	for _, tc := range []struct {
		start, end, locale string
		o                  FormatOptions
		want               string
	}{
		{"2026-11-25", "2026-11-25", "en", FormatOptions{}, "Nov 25, 2026"},
		{"2026-11-25", "2026-11-28", "en", FormatOptions{}, "Nov 25 – 28, 2026"},
		{"2026-11-25", "2026-12-02", "en", FormatOptions{}, "Nov 25 – Dec 2, 2026"},
		{"2026-11-25", "2026-12-25", "en", FormatOptions{}, "Nov 25 – Dec 25, 2026"},
		{"2026-11-25", "2027-01-02", "en", FormatOptions{}, "Nov 25, 2026 – Jan 2, 2027"},
		{"2026-11-25", "2026-11-28", "en", FormatOptions{Style: Short}, "11/25/26 – 11/28/26"},
		{"2026-11-25", "2026-12-02", "en", FormatOptions{Style: Full}, "Wednesday, November 25 – Wednesday, December 2, 2026"},
		{"2026-11-25", "2026-11-28", "", FormatOptions{}, "2026-11-25 – 2026-11-28"},
		{"2026-11-25", "2026-11-28", "de", FormatOptions{}, "25.11.2026 – 28.11.2026"},
		{"2026-11-25", "2026-11-28", "de", FormatOptions{Style: Long}, "25. – 28. November 2026"},
		{"2026-11-25", "2026-12-02", "de", FormatOptions{Style: Long}, "25. November – 2. Dezember 2026"},
		{"2026-11-25", "2026-12-02", "fr", FormatOptions{}, "25 nov. – 2 déc. 2026"},
		{"2026-11-25", "2026-11-28", "zh-Hans", FormatOptions{}, "2026年11月25日 – 28日"},
		{"2026-11-25", "2026-12-02", "zh-Hans", FormatOptions{Style: Full}, "2026年11月25日星期三 – 12月2日星期三"},
		{"2026-11-25", "2026-11-28", "ja", FormatOptions{}, "2026/11/25 – 2026/11/28"},
		{"2026-11-25", "2026-11-28", "ru", FormatOptions{Style: Long}, "25 – 28 ноября 2026 г."},
	} {
		if got := FormatDateRange(d(tc.start), d(tc.end), tc.locale, tc.o); got != tc.want {
			t.Errorf("FormatDateRange(%s, %s, %q, %+v) = %q, want %q", tc.start, tc.end, tc.locale, tc.o, got, tc.want)
		}
	}
}
