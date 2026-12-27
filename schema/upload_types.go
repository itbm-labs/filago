package schema

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/http"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// uploadExtensions lists the file extensions for each verified MIME type. The first one is
// the default. A type that is not in the list is stored as ".bin".
var uploadExtensions = map[string][]string{
	"image/png":    {".png"},
	"image/jpeg":   {".jpg", ".jpeg"},
	"image/gif":    {".gif"},
	"image/webp":   {".webp"},
	"image/bmp":    {".bmp"},
	"image/x-icon": {".ico"},

	"application/pdf":           {".pdf"},
	"text/plain":                {".txt", ".log", ".md", ".csv", ".tsv"},
	"text/csv":                  {".csv"},
	"text/tab-separated-values": {".tsv"},
	"text/markdown":             {".md", ".markdown"},
	"text/calendar":             {".ics"},
	"application/json":          {".json"},

	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   {".docx"},
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         {".xlsx"},
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": {".pptx"},
	"application/vnd.oasis.opendocument.text":                                   {".odt"},
	"application/vnd.oasis.opendocument.spreadsheet":                            {".ods"},
	"application/vnd.oasis.opendocument.presentation":                           {".odp"},

	"application/zip":              {".zip"},
	"application/x-gzip":           {".gz", ".tgz"},
	"application/x-rar-compressed": {".rar"},

	"audio/mpeg":      {".mp3"},
	"audio/wave":      {".wav"},
	"audio/aiff":      {".aiff", ".aif"},
	"audio/midi":      {".mid", ".midi"},
	"application/ogg": {".ogg", ".oga", ".ogv"},
	"video/mp4":       {".mp4", ".m4v"},
	"video/webm":      {".webm"},
	"video/avi":       {".avi"},

	"text/html":       {".html", ".htm"},
	"text/css":        {".css"},
	"text/xml":        {".xml"},
	"application/xml": {".xml"},
	"image/svg+xml":   {".svg"},
}

// activeUploadTypes can run scripts or change a page when a browser opens the file from
// the site. The stager accepts them only when WithAllowedMIMEs lists them.
var activeUploadTypes = []string{"text/html", "text/css", "text/xml", "application/xml", "image/svg+xml"}

// uploadTypeAliases maps other names that browsers send to the names that
// http.DetectContentType returns.
var uploadTypeAliases = map[string]string{
	"image/jpg":                    "image/jpeg",
	"image/pjpeg":                  "image/jpeg",
	"image/x-ms-bmp":               "image/bmp",
	"image/vnd.microsoft.icon":     "image/x-icon",
	"application/x-zip-compressed": "application/zip",
	"application/gzip":             "application/x-gzip",
	"application/vnd.rar":          "application/x-rar-compressed",
	"audio/mp3":                    "audio/mpeg",
	"audio/wav":                    "audio/wave",
	"audio/x-wav":                  "audio/wave",
	"audio/x-aiff":                 "audio/aiff",
	"audio/ogg":                    "application/ogg",
	"video/ogg":                    "application/ogg",
	"video/x-msvideo":              "video/avi",
}

// normalizeMIME returns the lower-case type without parameters and with aliases resolved.
func normalizeMIME(mime string) string {
	mime, _, _ = strings.Cut(mime, ";")
	mime = strings.ToLower(strings.TrimSpace(mime))
	if canonical, ok := uploadTypeAliases[mime]; ok {
		return canonical
	}
	return mime
}

// isDefaultUploadType reports whether a stager without WithAllowedMIMEs accepts mime.
func isDefaultUploadType(mime string) bool {
	_, known := uploadExtensions[mime]
	return mime == "application/octet-stream" || known && !slices.Contains(activeUploadTypes, mime)
}

// uploadExtension returns the extension for a stored file. It keeps the extension of
// filename only when it belongs to the verified type, so that a file with text content
// cannot be stored as a script.
func uploadExtension(filename, mime string) string {
	extensions := uploadExtensions[normalizeMIME(mime)]
	if len(extensions) == 0 {
		return ".bin"
	}
	if ext := strings.ToLower(filepath.Ext(filename)); slices.Contains(extensions, ext) {
		return ext
	}
	return extensions[0]
}

// officeTypeForExtension returns the OOXML or OpenDocument type for a file extension.
// These documents are ZIP files, so their content alone does not show the type.
func officeTypeForExtension(ext string) (string, bool) {
	for mime, extensions := range uploadExtensions {
		if isOfficeType(mime) && extensions[0] == ext {
			return mime, true
		}
	}
	return "", false
}

func isOfficeType(mime string) bool {
	return strings.HasPrefix(mime, "application/vnd.openxmlformats-officedocument.") ||
		strings.HasPrefix(mime, "application/vnd.oasis.opendocument.")
}

// mimeMatchesList reports whether a file fits one of the types in allowed, such as
// "image/png", "image/*", or ".pdf". Any file fits an empty list.
func mimeMatchesList(mime string, filename string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	m := normalizeMIME(mime)
	ext := strings.ToLower(filepath.Ext(filename))
	for _, entry := range allowed {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if normalizeMIME(rule) == m {
			return true
		}
		if group, ok := strings.CutSuffix(rule, "*"); ok && strings.HasSuffix(group, "/") && strings.HasPrefix(m, group) {
			return true
		}
		if strings.HasPrefix(rule, ".") && rule == ext {
			return true
		}
	}
	return false
}

// resolveVerifiedMIME returns the type of the content in buf. It is an error when the content
// does not fit the type that the client declared, or when it is a program.
func resolveVerifiedMIME(filename, declaredRaw string, buf []byte) (string, error) {
	declared := normalizeMIME(declaredRaw)
	if hasExecutableMagic(buf) {
		return "", ErrUploadDisallowedMIME
	}
	if len(buf) == 0 {
		return cmp.Or(declared, "application/octet-stream"), nil
	}

	sniffed := normalizeMIME(http.DetectContentType(buf))
	ext := strings.ToLower(filepath.Ext(filename))

	if declared == "" || declared == "application/octet-stream" {
		switch {
		case sniffed == "text/plain" && ext == ".csv":
			return "text/csv", nil
		case sniffed == "text/plain" && ext == ".json" && json.Valid(buf):
			return "application/json", nil
		case sniffed == "application/zip":
			if office, ok := officeTypeForExtension(ext); ok {
				return office, nil
			}
		}
		return sniffed, nil
	}
	if sniffed == declared {
		return declared, nil
	}

	switch sniffed {
	case "text/plain":
		switch declared {
		case "text/csv", "text/tab-separated-values", "text/markdown", "text/calendar", "text/css":
			return declared, nil
		case "application/vnd.ms-excel":
			if ext == ".csv" {
				return "text/csv", nil
			}
		case "application/json":
			if json.Valid(buf) {
				return declared, nil
			}
		case "image/svg+xml":
			// An SVG file without an XML declaration looks like plain text.
			if bytes.Contains(buf, []byte("<svg")) {
				return declared, nil
			}
		}
	case "application/zip":
		if isOfficeType(declared) {
			return declared, nil
		}
	case "text/xml":
		if declared == "application/xml" || declared == "image/svg+xml" {
			return declared, nil
		}
	}

	return "", ErrUploadDisallowedMIME
}

// executableMagic has the first bytes of ELF, Mach-O, and universal programs.
var executableMagic = [][]byte{
	{0x7f, 'E', 'L', 'F'},
	{0xfe, 0xed, 0xfa, 0xce},
	{0xce, 0xfa, 0xed, 0xfe},
	{0xfe, 0xed, 0xfa, 0xcf},
	{0xcf, 0xfa, 0xed, 0xfe},
	{0xca, 0xfe, 0xba, 0xbe},
}

func hasExecutableMagic(buf []byte) bool {
	if slices.ContainsFunc(executableMagic, func(magic []byte) bool { return bytes.HasPrefix(buf, magic) }) {
		return true
	}
	// A Windows program starts with "MZ" too, but so can a text. Only the program has bytes that
	// are not text after it.
	return len(buf) >= 4 && bytes.HasPrefix(buf, []byte("MZ")) && bytes.ContainsAny(buf[2:min(len(buf), 64)], "\x00\x90")
}

// sanitizeFilename returns the last part of a path from the client, without control characters.
func sanitizeFilename(name string) string {
	base := path.Base(strings.ReplaceAll(name, "\\", "/"))
	base = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, base))
	if strings.Trim(base, "./") == "" {
		return "upload.bin"
	}
	return base
}
