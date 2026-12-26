// Package convert parses loosely typed record and form values, and formats them for
// display. The schema, table, and data packages share it so that they agree on what is
// a number and what is a date.
package convert

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	time.DateOnly,
}

// Time converts a time.Time, *time.Time, or date string. The result is false for a zero
// time and for any value that is not a date.
func Time(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		return t, !t.IsZero()
	case *time.Time:
		if t == nil {
			return time.Time{}, false
		}
		return *t, !t.IsZero()
	case string:
		s := strings.TrimSpace(t)
		for _, layout := range timeLayouts {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
	}
	return time.Time{}, false
}

// Float converts any Go number, json.Number, or numeric string to a finite float64.
func Float(v any) (float64, bool) {
	var f float64
	switch n := v.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	case int:
		f = float64(n)
	case int8:
		f = float64(n)
	case int16:
		f = float64(n)
	case int32:
		f = float64(n)
	case int64:
		f = float64(n)
	case uint:
		f = float64(n)
	case uint8:
		f = float64(n)
	case uint16:
		f = float64(n)
	case uint32:
		f = float64(n)
	case uint64:
		f = float64(n)
	case json.Number:
		parsed, err := n.Float64()
		if err != nil {
			return 0, false
		}
		f = parsed
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil {
			return 0, false
		}
		f = parsed
	default:
		return 0, false
	}
	return f, !math.IsNaN(f) && !math.IsInf(f, 0)
}

// FormatNumber formats n with thousands separators. A negative number of decimals keeps
// as many as n needs. A value that rounds to zero has no minus sign.
func FormatNumber(n float64, decimals int) string {
	raw := strconv.FormatFloat(math.Abs(n), 'f', decimals, 64)
	intPart, fraction, hasFraction := strings.Cut(raw, ".")

	var b strings.Builder
	if n < 0 && strings.Trim(raw, "0.") != "" {
		b.WriteByte('-')
	}
	for i, digit := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(digit)
	}
	if hasFraction {
		b.WriteByte('.')
		b.WriteString(fraction)
	}
	return b.String()
}

// FormatMoney formats n divided by divideBy with two decimals and a currency symbol, for
// example "-£1,250.00".
func FormatMoney(symbol string, n, divideBy float64) string {
	amount := FormatNumber(n/divideBy, 2)
	if rest, negative := strings.CutPrefix(amount, "-"); negative {
		return "-" + symbol + rest
	}
	return symbol + amount
}

// Display returns the text for v, with an empty string for nil in place of "<nil>".
func Display(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
