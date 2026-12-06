package table

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/itbm-labs/filago/wire"
)

// Summarizer defines a column footer aggregation (Sum, Average, Count, or Range).
type Summarizer struct {
	key      string // "sum" | "avg" | "count" | "range"
	label    string
	formatFn func(val any) string
	rangeFmt func(minVal, maxVal any) string
}

// Sum computes the sum of a numeric column.
func Sum() *Summarizer {
	return &Summarizer{key: "sum", label: "Sum"}
}

// Average computes the arithmetic mean of a numeric column.
func Average() *Summarizer {
	return &Summarizer{key: "avg", label: "Average"}
}

// Count counts matching rows.
func Count() *Summarizer {
	return &Summarizer{key: "count", label: "Count"}
}

// Range computes min and max values for a column.
func Range() *Summarizer {
	return &Summarizer{key: "range", label: "Range"}
}

func (s *Summarizer) Label(label string) *Summarizer {
	s.label = label
	return s
}

func (s *Summarizer) Format(fn func(val any) string) *Summarizer {
	s.formatFn = fn
	return s
}

func (s *Summarizer) Money(symbol string, divideBy float64) *Summarizer {
	if divideBy <= 0 {
		divideBy = 100
	}
	s.formatFn = func(val any) string {
		return formatMoney(symbol, val, divideBy)
	}
	s.rangeFmt = func(minVal, maxVal any) string {
		return formatMoney(symbol, minVal, divideBy) + " – " + formatMoney(symbol, maxVal, divideBy)
	}
	return s
}

func (s *Summarizer) aggregateFuncs() []string {
	if s.key == "range" {
		return []string{"min", "max"}
	}
	return []string{s.key}
}

func formatSummaries(bp *Blueprint, raw map[string]map[string]any) map[string][]wire.SummaryItem {
	if len(raw) == 0 || bp == nil {
		return nil
	}
	out := make(map[string][]wire.SummaryItem)
	bp.walkColumns(func(col *Column) {
		if len(col.summaries) == 0 {
			return
		}
		colData := raw[col.key]
		if colData == nil {
			return
		}
		for _, s := range col.summaries {
			var formatted string
			if s.key == "range" {
				minVal := colData["min"]
				maxVal := colData["max"]
				if s.rangeFmt != nil {
					formatted = s.rangeFmt(minVal, maxVal)
				} else {
					formatted = fmt.Sprintf("%v – %v", minVal, maxVal)
				}
			} else {
				val := colData[s.key]
				if s.formatFn != nil {
					formatted = s.formatFn(val)
				} else {
					formatted = fmt.Sprint(val)
				}
			}
			out[col.key] = append(out[col.key], wire.SummaryItem{
				Key:       s.key,
				Label:     s.label,
				Formatted: formatted,
			})
		}
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

func formatMoney(symbol string, val any, divideBy float64) string {
	var f float64
	switch n := val.(type) {
	case float64:
		f = n
	case float32:
		f = float64(n)
	case int:
		f = float64(n)
	case int64:
		f = float64(n)
	case int32:
		f = float64(n)
	case uint64:
		f = float64(n)
	default:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(fmt.Sprint(val)), 64)
		if err != nil {
			return fmt.Sprint(val)
		}
		f = parsed
	}
	amount := f / divideBy
	neg := amount < 0
	if neg {
		amount = -amount
	}
	formatted := formatCommas(fmt.Sprintf("%.2f", amount))
	if neg {
		return "-" + symbol + formatted
	}
	return symbol + formatted
}

func formatCommas(num string) string {
	parts := strings.SplitN(num, ".", 2)
	intPart := parts[0]
	n := len(intPart)
	if n <= 3 {
		return num
	}
	var b strings.Builder
	rem := n % 3
	if rem > 0 {
		b.WriteString(intPart[:rem])
		if n > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < n; i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(intPart[i : i+3])
	}
	if len(parts) == 2 {
		b.WriteByte('.')
		b.WriteString(parts[1])
	}
	return b.String()
}
