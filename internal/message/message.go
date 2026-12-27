// Package message fills ":name" placeholders in translated messages.
package message

import (
	"cmp"
	"slices"
	"strings"

	"github.com/itbm-labs/filago/internal/convert"
)

// Format replaces each ":name" placeholder in tmpl with its value from params in a
// single pass. The longest name wins, so ":minutes" is not read as ":min", and
// placeholders inside a replaced value are left as they are.
func Format(tmpl string, params map[string]any) string {
	if len(params) == 0 {
		return tmpl
	}
	names := make([]string, 0, len(params))
	for name := range params {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b))
	})
	pairs := make([]string, 0, 2*len(names))
	for _, name := range names {
		pairs = append(pairs, ":"+name, convert.Display(params[name]))
	}
	return strings.NewReplacer(pairs...).Replace(tmpl)
}
