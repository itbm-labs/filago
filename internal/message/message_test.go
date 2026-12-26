package message

import "testing"

func TestFormat(t *testing.T) {
	got := Format("Between :min and :minutes minutes, :other", map[string]any{"min": ":minutes", "minutes": 5})
	if want := "Between :minutes and 5 minutes, :other"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
