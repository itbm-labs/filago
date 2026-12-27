package naming

import (
	"cmp"
	"reflect"
	"strings"
	"unicode"
)

// FieldPath returns the state key of an exported struct field. The name comes from the
// filago, json, or db tag, or from the name of the field. The result is false for a field
// with the tag "-".
func FieldPath(field reflect.StructField) (string, bool) {
	tag := cmp.Or(field.Tag.Get("filago"), field.Tag.Get("json"), field.Tag.Get("db"))
	name, _, _ := strings.Cut(tag, ",")
	if name == "-" {
		return "", false
	}
	return cmp.Or(name, SnakeCase(field.Name)), true
}

// SnakeCase converts a Go identifier to a state key, for example "HTTPStatusCode" to
// "http_status_code".
func SnakeCase(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		if i > 0 && unicode.IsUpper(r) {
			prev := runes[i-1]
			startsWord := unicode.IsUpper(prev) && i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || startsWord {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
