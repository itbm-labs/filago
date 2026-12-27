package schema

import "testing"

func TestSanitizeFilename(t *testing.T) {
	for input, want := range map[string]string{
		"report.pdf": "report.pdf", `C:\files\a.txt`: "a.txt", "../../etc/passwd": "passwd",
		"..": "upload.bin", "": "upload.bin", "a\r\nb.txt": "ab.txt",
	} {
		if got := sanitizeFilename(input); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}
}
