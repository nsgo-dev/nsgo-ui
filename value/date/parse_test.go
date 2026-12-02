package date

import (
	"testing"
)

func TestDatePattern(t *testing.T) {
	for _, tc := range []struct {
		locale                          string
		fields                          [3]PartType
		separator, placeholder, example string
	}{
		{"", [3]PartType{PartYear, PartMonth, PartDay}, "-", "YYYY-MM-DD", "2026-11-25"},
		{"en", [3]PartType{PartMonth, PartDay, PartYear}, "/", "MM/DD/YYYY", "11/25/2026"},
		{"en-GB", [3]PartType{PartDay, PartMonth, PartYear}, "/", "DD/MM/YYYY", "25/11/2026"},
		{"de", [3]PartType{PartDay, PartMonth, PartYear}, ".", "DD.MM.YYYY", "25.11.2026"},
		{"nl", [3]PartType{PartDay, PartMonth, PartYear}, "-", "DD-MM-YYYY", "25-11-2026"},
		{"zh-Hans", [3]PartType{PartYear, PartMonth, PartDay}, "/", "YYYY/MM/DD", "2026/11/25"},
		{"ko", [3]PartType{PartYear, PartMonth, PartDay}, ". ", "YYYY. MM. DD.", "2026. 11. 25."},
		{"bg", [3]PartType{PartDay, PartMonth, PartYear}, ".", "DD.MM.YYYY г.", "25.11.2026 г."},
		{"ar-EG", [3]PartType{PartDay, PartMonth, PartYear}, "/", "DD/MM/YYYY", "٢٥‏/١١‏/٢٠٢٦"},
		{"fa", [3]PartType{PartYear, PartMonth, PartDay}, "/", "YYYY/MM/DD", "۲۰۲۶/۱۱/۲۵"},
	} {
		p := DatePattern(tc.locale)
		if p.Fields != tc.fields || p.Separator != tc.separator || p.Placeholder != tc.placeholder || p.Example != tc.example {
			t.Errorf("DatePattern(%q) = %v %q %q %q; want %v %q %q %q", tc.locale, p.Fields, p.Separator, p.Placeholder, p.Example,
				tc.fields, tc.separator, tc.placeholder, tc.example)
		}
	}
}

func TestParseDate(t *testing.T) {
	ref := d("2026-11-25")
	for _, tc := range []struct {
		text, locale string
		want         string // "" for none
	}{
		{"2026-03-04", "en", "2026-03-04"},
		{"2026-03-04", "de", "2026-03-04"},
		{"  2026-03-04 ", "", "2026-03-04"},
		{"03042026", "en", "2026-03-04"},
		{"030426", "en", "2026-03-04"},
		{"04032026", "de", "2026-03-04"},
		{"20260304", "en", "2026-03-04"},
		{"20260304", "zh-Hans", "2026-03-04"},
		{"13042026", "en", ""},
		{"0304", "en", ""},
		{"3/4/2026", "en", "2026-03-04"},
		{"3/4/2026", "en-GB", "2026-04-03"},
		{"04.03.2026", "de", "2026-03-04"},
		{"4-3-2026", "nl", "2026-03-04"},
		{"2026/3/4", "en", "2026-03-04"},
		{"2026/3/4", "zh-Hans", "2026-03-04"},
		{"2026. 3. 4.", "ko", "2026-03-04"},
		{"٤/٣/٢٠٢٦", "ar-EG", "2026-03-04"},
		{"۲۰۲۶/۳/۴", "fa", "2026-03-04"},
		{"4.3.2026 г.", "bg", "2026-03-04"},
		// Missing years take the reference's.
		{"3/4", "en", "2026-03-04"},
		{"4.3.", "de", "2026-03-04"},
		{"12/31", "en", "2026-12-31"},
		// Two-digit years: 80 years before to 19 after the reference.
		{"3/4/26", "en", "2026-03-04"},
		{"3/4/45", "en", "2045-03-04"},
		{"3/4/46", "en", "1946-03-04"},
		{"3/4/99", "en", "1999-03-04"},
		{"3/4/00", "en", "2000-03-04"},
		{"3/4/0026", "en", "0026-03-04"},
		// Month names, in the locale or English, with or without a year.
		{"Mar 4, 2026", "en", "2026-03-04"},
		{"march 4", "en", "2026-03-04"},
		{"4 March 2026", "en-GB", "2026-03-04"},
		{"Sept 4 2026", "en", "2026-09-04"},
		{"Wednesday, November 25, 2026", "en", "2026-11-25"},
		{"25. November 2026", "de", "2026-11-25"},
		{"4. März", "de", "2026-03-04"},
		{"4 mars 2026", "fr", "2026-03-04"},
		{"25 nov. 2026", "fr", "2026-11-25"},
		{"4 March 2026", "fr", "2026-03-04"},
		{"25 de novembro de 2026", "pt-BR", "2026-11-25"},
		{"2026年11月25日", "zh-Hans", "2026-11-25"},
		{"11月25日", "zh-Hans", "2026-11-25"},
		{"十一月25日", "zh-Hans", "2026-11-25"},
		{"2026年1月5日", "ja", "2026-01-05"},
		{"2026년 11월 25일", "ko", "2026-11-25"},
		{"25 ноября 2026 г.", "ru", "2026-11-25"},
		{"2026 Nov 25", "en", "2026-11-25"},
		{"Feb 29 2024", "en", "2024-02-29"},
		// Not dates.
		{"2/30", "en", ""},
		{"2/29/2026", "en", ""},
		{"13/1/2026", "en", ""},
		{"0/1/2026", "en", ""},
		{"31/4/2026", "en-GB", ""},
		{"", "en", ""},
		{"hello", "en", ""},
		{"1/2/3/4", "en", ""},
		{"2026", "en", ""},
		{"Mar 2026", "en", ""},
		{"2026/11", "en", ""},
	} {
		got, ok := ParseDate(tc.text, tc.locale, ref)
		if tc.want == "" {
			if ok {
				t.Errorf("ParseDate(%q, %q) = %v, want none", tc.text, tc.locale, got)
			}
			continue
		}
		if !ok || got.String() != tc.want {
			t.Errorf("ParseDate(%q, %q) = %v, %v; want %s", tc.text, tc.locale, got, ok, tc.want)
		}
	}
}

func TestParseDateRoundTrip(t *testing.T) {
	ref := d("2026-11-25")
	for _, locale := range []string{"", "en", "en-GB", "de", "fr", "es", "pt-BR", "ru", "zh-Hans", "zh-Hant", "ja", "ko", "ar-EG", "fa", "he", "hu", "bg", "fi", "nl", "pl", "tr", "hi", "th"} {
		for _, s := range []string{"2026-01-05", "2026-11-25", "2024-02-29", "2026-12-31", "1999-07-04"} {
			for _, o := range []FormatOptions{{Style: Short}, {Style: Medium}, {Style: Long}, {Style: Full}} {
				text := FormatDate(d(s), locale, o)
				got, ok := ParseDate(text, locale, ref)
				if !ok || got.String() != s {
					t.Errorf("ParseDate(%q, %q) = %v, %v; want %s", text, locale, got, ok, s)
				}
			}
		}
	}
}

func TestWindowYear(t *testing.T) {
	for _, tc := range []struct{ yy, ref, want int }{
		{26, 2026, 2026}, {45, 2026, 2045}, {46, 2026, 1946}, {0, 2026, 2000},
		{99, 2000, 1999}, {19, 2000, 2019}, {20, 2000, 1920}, {80, 2080, 2080},
	} {
		if got := windowYear(tc.yy, tc.ref); got != tc.want {
			t.Errorf("windowYear(%d, %d) = %d, want %d", tc.yy, tc.ref, got, tc.want)
		}
	}
}
