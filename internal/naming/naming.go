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

// singularEndings holds the plural endings of English nouns and their singular forms. The
// first ending that matches applies.
var singularEndings = []struct{ plural, singular string }{
	{"people", "person"}, {"children", "child"},
	{"series", "series"}, {"species", "species"}, {"news", "news"},
	{"movies", "movie"}, {"cookies", "cookie"}, {"ies", "y"},
	{"caches", "cache"}, {"ches", "ch"}, {"shes", "sh"}, {"xes", "x"}, {"zzes", "zz"}, {"sses", "ss"},
	{"ouses", "ouse"}, {"auses", "ause"}, {"uses", "us"}, {"aliases", "alias"}, {"analyses", "analysis"},
	{"ss", "ss"}, {"us", "us"}, {"is", "is"}, {"s", ""},
}

// Singular returns the singular form of an English plural noun, for example "Company" for
// "Companies". It knows the regular endings and a few common exceptions, and it returns any
// other text as it is.
func Singular(plural string) string {
	lower := strings.ToLower(plural)
	for _, ending := range singularEndings {
		stem, ok := strings.CutSuffix(lower, ending.plural)
		if !ok || len(lower) != len(plural) || (stem == "" && ending.singular == "") {
			continue
		}
		result := plural[:len(stem)] + ending.singular
		if stem == "" {
			// The ending is the full word, so it has the first letter of the word.
			return plural[:1] + result[1:]
		}
		return result
	}
	return plural
}
