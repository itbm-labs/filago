// Package naming turns identifiers such as slugs, field paths, and column keys
// into display labels.
package naming

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// UpperFirst returns s with its first letter in upper case.
func UpperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}

// Humanize splits s at each rune in separators and joins the words with spaces,
// each with its first letter in upper case.
func Humanize(s, separators string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(separators, r) })
	for i, w := range words {
		words[i] = UpperFirst(w)
	}
	return strings.Join(words, " ")
}

// HumanizePath humanizes the last segment of a dot-notation path, for example
// "customer.first_name" becomes "First Name".
func HumanizePath(path string) string {
	return Humanize(path[strings.LastIndexByte(path, '.')+1:], "_")
}
