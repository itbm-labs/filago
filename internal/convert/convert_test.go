package convert

import (
	"encoding/json"
	"slices"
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
		{Display(12345678.0), "12345678"},
		{Display(float32(0.1)), "0.1"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	for ago, want := range map[time.Duration]struct {
		text  string
		count any
	}{
		2 * time.Second:       {"just now", nil},
		time.Minute:           {"1 minute ago", nil},
		90 * time.Minute:      {"1 hour ago", nil},
		10 * 24 * time.Hour:   {"1 week ago", nil},
		800 * 24 * time.Hour:  {":count years ago", 2},
		-3 * 24 * time.Hour:   {"in :count days", 3},
		-59 * 24 * time.Hour:  {"in 1 month", nil},
		-364 * 24 * time.Hour: {"in :count months", 12},
	} {
		text, params := RelativeTime(now.Add(-ago), now)
		if text != want.text || params["count"] != want.count {
			t.Errorf("%v ago = %q %v, want %q %v", ago, text, params, want.text, want.count)
		}
	}
}

func TestLabels(t *testing.T) {
	if labels, ok := Labels([]any{"a", nil, 2.5, ""}); !ok || !slices.Equal(labels, []string{"a", "2.5"}) {
		t.Errorf("Labels = %v, %v", labels, ok)
	}
	if _, ok := Labels([]byte("text")); ok || Display([]byte("text")) != "text" {
		t.Error("bytes are text, not a list")
	}
}
