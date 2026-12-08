package date

import "testing"

func TestTimeOfDay(t *testing.T) {
	for _, tc := range []struct {
		in   string
		ok   bool
		want TimeOfDay
	}{
		{"00:00", true, TimeOfDay{}},
		{"13:04", true, TimeOfDay{13, 4, 0}},
		{"23:59:59", true, TimeOfDay{23, 59, 59}},
		{"24:00", false, TimeOfDay{}},
		{"12:60", false, TimeOfDay{}},
		{"12:00:60", false, TimeOfDay{}},
		{"1:04", false, TimeOfDay{}},
		{"13-04", false, TimeOfDay{}},
		{"13:04:", false, TimeOfDay{}},
		{"", false, TimeOfDay{}},
	} {
		got, err := ParseTimeOfDay(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("ParseTimeOfDay(%q) = %v, %v; want %v, ok %v", tc.in, got, err, tc.want, tc.ok)
		}
	}
	if s := (TimeOfDay{13, 4, 0}).String(); s != "13:04" {
		t.Errorf("String = %q", s)
	}
	if s := (TimeOfDay{13, 4, 5}).String(); s != "13:04:05" {
		t.Errorf("String = %q", s)
	}
	if s := (TimeOfDay{9, 4, 0}).ISO(true); s != "09:04:00" {
		t.Errorf("ISO(true) = %q", s)
	}
}

func TestHourCycle(t *testing.T) {
	for _, tc := range []struct {
		locale string
		want   HourCycle
	}{
		{"", H23}, {"en", H12}, {"en-US", H12}, {"en-GB", H23}, {"de", H23}, {"fr", H23},
		{"ko", H12}, {"ar-EG", H12}, {"zh-Hans", H23}, {"ja", H23},
		{"en-US-u-hc-h23", H23}, {"de-u-hc-h12", H12}, {"ja-u-hc-h11", H11},
	} {
		if got := HourCycleOf(tc.locale); got != tc.want {
			t.Errorf("HourCycleOf(%q) = %v, want %v", tc.locale, got, tc.want)
		}
	}
	for _, tc := range []struct {
		hour  int
		cycle HourCycle
		shown int
		pm    bool
	}{
		{0, H12, 12, false}, {1, H12, 1, false}, {11, H12, 11, false}, {12, H12, 12, true}, {13, H12, 1, true}, {23, H12, 11, true},
		{0, H11, 0, false}, {12, H11, 0, true}, {23, H11, 11, true},
		{0, H23, 0, false}, {23, H23, 23, true},
		{0, H24, 24, false}, {13, H24, 13, true},
	} {
		shown, pm := DisplayHour(tc.hour, tc.cycle)
		if shown != tc.shown || pm != tc.pm {
			t.Errorf("DisplayHour(%d, %v) = %d, %v; want %d, %v", tc.hour, tc.cycle, shown, pm, tc.shown, tc.pm)
		}
		if back := HourFrom(shown, pm, tc.cycle); back != tc.hour {
			t.Errorf("HourFrom(%d, %v, %v) = %d, want %d", shown, pm, tc.cycle, back, tc.hour)
		}
	}
}

func TestFormatTime(t *testing.T) {
	afternoon := TimeOfDay{13, 4, 5}
	for _, tc := range []struct {
		t      TimeOfDay
		locale string
		o      TimeOptions
		want   string
	}{
		{afternoon, "", TimeOptions{}, "13:04"},
		{afternoon, "", TimeOptions{Seconds: true}, "13:04:05"},
		{afternoon, "en", TimeOptions{}, "1:04 PM"},
		{afternoon, "en", TimeOptions{Seconds: true}, "1:04:05 PM"},
		{afternoon, "en", TimeOptions{HourCycle: H23}, "13:04"},
		{afternoon, "de", TimeOptions{}, "13:04"},
		{afternoon, "de", TimeOptions{HourCycle: H12}, "1:04 PM"},
		{afternoon, "ko", TimeOptions{}, "오후 1:04"},
		{TimeOfDay{0, 4, 0}, "en", TimeOptions{}, "12:04 AM"},
		{afternoon, "fi", TimeOptions{}, "13.04"},
	} {
		if got := FormatTime(tc.t, tc.locale, tc.o); got != tc.want {
			t.Errorf("FormatTime(%v, %q, %+v) = %q, want %q", tc.t, tc.locale, tc.o, got, tc.want)
		}
	}
}

func TestParseTime(t *testing.T) {
	for _, tc := range []struct {
		text, locale string
		ok           bool
		want         TimeOfDay
	}{
		{"13:04", "", true, TimeOfDay{13, 4, 0}},
		{"13:04:05", "en", true, TimeOfDay{13, 4, 5}},
		{"9:30", "de", true, TimeOfDay{9, 30, 0}},
		{"9", "de", true, TimeOfDay{9, 0, 0}},
		{"1:04 PM", "en", true, TimeOfDay{13, 4, 0}},
		{"1:04:05 pm", "en", true, TimeOfDay{13, 4, 5}},
		{"12:15 am", "en", true, TimeOfDay{0, 15, 0}},
		{"12:15 PM", "en", true, TimeOfDay{12, 15, 0}},
		{"1 p", "en", true, TimeOfDay{13, 0, 0}},
		{"11 a.m.", "en", true, TimeOfDay{11, 0, 0}},
		{"0:30 am", "en", true, TimeOfDay{0, 30, 0}},
		{"1:04 PM", "de", true, TimeOfDay{13, 4, 0}},
		{"13.04", "fi", true, TimeOfDay{13, 4, 0}},
		{"오후 1:04", "ko", true, TimeOfDay{13, 4, 0}},
		{"下午1:04", "zh-Hans", true, TimeOfDay{13, 4, 0}},
		{"١:٠٤ م", "ar-EG", true, TimeOfDay{13, 4, 0}},
		{"13:04 pm", "en", false, TimeOfDay{}},
		{"24:00", "en", false, TimeOfDay{}},
		{"12:61", "en", false, TimeOfDay{}},
		{"1:2:3:4", "en", false, TimeOfDay{}},
		{"lunch", "en", false, TimeOfDay{}},
		{"", "en", false, TimeOfDay{}},
		{"130", "en", false, TimeOfDay{}},
	} {
		got, ok := ParseTime(tc.text, tc.locale)
		if ok != tc.ok || ok && got != tc.want {
			t.Errorf("ParseTime(%q, %q) = %v, %v; want %v, %v", tc.text, tc.locale, got, ok, tc.want, tc.ok)
		}
	}
	// What FormatTime writes reads back.
	for _, locale := range []string{"", "en", "en-GB", "de", "fr", "ko", "ja", "zh-Hans", "zh-Hant", "ar-EG", "fa", "fi", "hi", "es"} {
		for _, tm := range []TimeOfDay{{0, 5, 0}, {9, 30, 0}, {12, 0, 0}, {13, 4, 5}, {23, 59, 59}} {
			text := FormatTime(tm, locale, TimeOptions{Seconds: true})
			if got, ok := ParseTime(text, locale); !ok || got != tm {
				t.Errorf("ParseTime(%q, %q) = %v, %v; want %v", text, locale, got, ok, tm)
			}
		}
	}
}

func TestParseTimeFlexiblePeriods(t *testing.T) {
	for _, tc := range []struct {
		text, locale string
		want         TimeOfDay
	}{
		{"晚上11:59", "zh-Hant", TimeOfDay{23, 59, 0}},
		{"凌晨1:05", "zh-Hant", TimeOfDay{1, 5, 0}},
		{"中午12:00", "zh-Hant", TimeOfDay{12, 0, 0}},
		{"下午3:15", "zh-Hant", TimeOfDay{15, 15, 0}},
		{"夜11:00", "ja", TimeOfDay{23, 0, 0}},
	} {
		if got, ok := ParseTime(tc.text, tc.locale); !ok || got != tc.want {
			t.Errorf("ParseTime(%q, %q) = %v, %v; want %v", tc.text, tc.locale, got, ok, tc.want)
		}
	}
}
