package convert

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTime(t *testing.T) {
	want := time.Date(2026, 12, 26, 9, 30, 0, 0, time.UTC)
	for _, v := range []any{want, &want, "2026-12-26T09:30:00Z", "2026-12-26 09:30:00", "2026-12-26T09:30", " 2026-12-26 09:30 "} {
		if got, ok := Time(v); !ok || !got.Equal(want) {
			t.Errorf("Time(%v) = %v, %v", v, got, ok)
		}
	}
	for _, v := range []any{nil, "", "tomorrow", time.Time{}, (*time.Time)(nil), 42} {
		if got, ok := Time(v); ok {
			t.Errorf("Time(%v) = %v, want no result", v, got)
		}
	}
}

func TestFloat(t *testing.T) {
	for _, v := range []any{12.5, float32(12.5), "12.5", " 12.5 ", json.Number("12.5")} {
		if got, ok := Float(v); !ok || got != 12.5 {
			t.Errorf("Float(%v) = %v, %v", v, got, ok)
		}
	}
	for _, v := range []any{nil, "", "NaN", "Inf", "abc", true} {
		if got, ok := Float(v); ok {
			t.Errorf("Float(%v) = %v, want no result", v, got)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, tc := range []struct{ got, want string }{
		{FormatNumber(1234567.891, 2), "1,234,567.89"},
		{FormatNumber(1234.5, -1), "1,234.5"},
		{FormatNumber(-999, 0), "-999"},
		{FormatNumber(-0.001, 2), "0.00"},
		{FormatMoney("£", -125000, 100), "-£1,250.00"},
		{FormatMoney("£", -0.4, 100), "£0.00"},
		{Display(nil), ""},
		{Display(3), "3"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}
