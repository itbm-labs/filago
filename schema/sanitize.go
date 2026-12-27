package schema

import (
	"bytes"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/net/html"
)

var allowedHTMLTags = map[string]map[string]bool{
	"p":          {},
	"br":         {},
	"hr":         {},
	"strong":     {},
	"b":          {},
	"em":         {},
	"i":          {},
	"u":          {},
	"s":          {},
	"del":        {},
	"mark":       {},
	"sub":        {},
	"sup":        {},
	"code":       {"class": true},
	"pre":        {"class": true},
	"blockquote": {},
	"ul":         {},
	"ol":         {"start": true},
	"li":         {},
	"h1":         {},
	"h2":         {},
	"h3":         {},
	"h4":         {},
	"h5":         {},
	"h6":         {},
	"a":          {"href": true, "title": true, "target": true, "rel": true},
	"img":        {"src": true, "alt": true, "title": true, "width": true, "height": true},
	"table":      {},
	"thead":      {},
	"tbody":      {},
	"tr":         {},
	"th":         {"colspan": true, "rowspan": true},
	"td":         {"colspan": true, "rowspan": true},
	"span":       {"data-merge-tag": true},
	"div":        {"data-block-type": true},
}

var dropSubtreeTags = map[string]bool{
	"script":   true,
	"style":    true,
	"iframe":   true,
	"object":   true,
	"svg":      true,
	"math":     true,
	"template": true,
	"noscript": true,
}

// SanitizeHTML parses raw HTML via golang.org/x/net/html and emits only strict
// allow-listed RichEditor markup, stripping scripts, event handlers, and unsafe URLs.
func SanitizeHTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	z := html.NewTokenizer(strings.NewReader(raw))
	var buf bytes.Buffer
	skipDepth := 0

	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			return buf.String()

		case html.TextToken:
			if skipDepth == 0 {
				buf.WriteString(html.EscapeString(string(z.Text())))
			}

		case html.StartTagToken, html.SelfClosingTagToken:
			nameBytes, hasAttr := z.TagName()
			tag := strings.ToLower(string(nameBytes))

			if skipDepth > 0 {
				if tt == html.StartTagToken && dropSubtreeTags[tag] {
					skipDepth++
				}
				continue
			}
			if dropSubtreeTags[tag] {
				// HTML parsers ignore the "/" at the end of a tag such as <script/>.
				if tt == html.StartTagToken || tag != "svg" && tag != "math" {
					skipDepth = 1
				}
				continue
			}

			allowedAttrs, ok := allowedHTMLTags[tag]
			if !ok {
				continue
			}

			buf.WriteByte('<')
			buf.WriteString(tag)

			rel := ""
			targetBlank := false
			for hasAttr {
				keyBytes, valBytes, more := z.TagAttr()
				hasAttr = more
				key := strings.ToLower(string(keyBytes))
				val := string(valBytes)

				if !allowedAttrs[key] {
					continue
				}
				switch key {
				case "href", "src":
					if val = SafeURL(val); val == "" {
						continue
					}
				case "target":
					if val != "_blank" && val != "_self" {
						continue
					}
					targetBlank = val == "_blank"
				case "rel":
					rel = val
					continue
				}
				buf.WriteByte(' ')
				buf.WriteString(key)
				buf.WriteString(`="`)
				buf.WriteString(html.EscapeString(val))
				buf.WriteByte('"')
			}
			if tag == "a" && targetBlank {
				rel = withRelTokens(rel, "noopener", "noreferrer")
			}
			if rel != "" {
				buf.WriteString(` rel="`)
				buf.WriteString(html.EscapeString(rel))
				buf.WriteByte('"')
			}

			if tt == html.SelfClosingTagToken || tag == "br" || tag == "hr" || tag == "img" {
				buf.WriteString(" />")
			} else {
				buf.WriteByte('>')
			}

		case html.EndTagToken:
			nameBytes, _ := z.TagName()
			tag := strings.ToLower(string(nameBytes))
			if skipDepth > 0 {
				if dropSubtreeTags[tag] {
					skipDepth--
				}
				continue
			}
			if _, ok := allowedHTMLTags[tag]; ok && tag != "br" && tag != "hr" && tag != "img" {
				buf.WriteString("</")
				buf.WriteString(tag)
				buf.WriteByte('>')
			}
		}
	}
}

// linkSchemes are the URL schemes that a link in the panel can use.
var linkSchemes = []string{"http", "https", "mailto", "tel", "sms"}

// SafeURL returns raw without surrounding spaces when it is safe as the target of a link,
// or an empty string when it is not. A safe URL is relative or uses the http, https,
// mailto, tel, or sms scheme. Use it for URLs that contain record data, because a
// "javascript:" URL runs code in the browser of the user who opens it.
func SafeURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	// Browsers ignore some control characters, so "java\nscript:" is also a script URL.
	if strings.ContainsFunc(trimmed, unicode.IsControl) {
		return ""
	}
	if end := strings.IndexAny(trimmed, ":/?#"); end >= 0 && trimmed[end] == ':' {
		if !slices.Contains(linkSchemes, strings.ToLower(trimmed[:end])) {
			return ""
		}
	}
	return trimmed
}

// withRelTokens adds each missing token to a space-separated rel attribute value.
func withRelTokens(rel string, tokens ...string) string {
	have := strings.Fields(rel)
	for _, token := range tokens {
		if !slices.ContainsFunc(have, func(h string) bool { return strings.EqualFold(h, token) }) {
			have = append(have, token)
		}
	}
	return strings.Join(have, " ")
}
