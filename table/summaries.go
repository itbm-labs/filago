package table

import (
	"fmt"

	"github.com/itbm-labs/filago/internal/convert"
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

// format returns the footer text for the aggregates of one column. It returns an empty
// string when there is nothing to summarize, for example the average of no rows.
func (s *Summarizer) format(aggregates map[string]any) string {
	if s.key == "range" {
		minVal, maxVal := aggregates["min"], aggregates["max"]
		if minVal == nil || maxVal == nil {
			return ""
		}
		if s.rangeFmt != nil {
			return s.rangeFmt(minVal, maxVal)
		}
		return fmt.Sprintf("%v – %v", minVal, maxVal)
	}
	val := aggregates[s.key]
	if val == nil {
		return ""
	}
	if s.formatFn != nil {
		return s.formatFn(val)
	}
	return fmt.Sprint(val)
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
			formatted := s.format(colData)
			if formatted == "" {
				continue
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
	if n, ok := convert.Float(val); ok {
		return convert.FormatMoney(symbol, n, divideBy)
	}
	return convert.Display(val)
}
