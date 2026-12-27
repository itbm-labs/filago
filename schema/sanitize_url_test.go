package schema_test

import (
	"testing"

	"github.com/itbm-labs/filago/schema"
)

func TestSafeURL(t *testing.T) {
	t.Parallel()

	for _, url := range []string{"/orders", "orders?a=b:c", "#top", "https://a.test", "mailto:a@b.test", "tel:+44123", ""} {
		if got := schema.SafeURL(url); got != url {
			t.Errorf("SafeURL(%q) = %q, want no change", url, got)
		}
	}
	for _, url := range []string{"javascript:alert(1)", " JavaScript:alert(1)", "java\tscript:alert(1)", "\x01javascript:alert(1)", "data:text/html,x", "vbscript:x"} {
		if got := schema.SafeURL(url); got != "" {
			t.Errorf("SafeURL(%q) = %q, want an empty string", url, got)
		}
	}
}

func TestHiddenEntryDoesNotSendItsValue(t *testing.T) {
	t.Parallel()

	bp := schema.NewBlueprint(schema.TextEntry("salary").Hidden(), schema.TextEntry("note").Placeholder("No note"))
	ec := schema.NewEvalContext(t.Context())
	ec.State = map[string]any{"salary": 90000, "note": ""}
	payload, err := schema.Evaluate(bp, ec, "tok", 1)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if node := payload.Nodes[0]; node.Visible || node.Props != nil {
		t.Errorf("hidden entry has props: %+v", node)
	}
	if got := payload.Nodes[1].Props["formatted"]; got != "No note" {
		t.Errorf("formatted = %v, want the placeholder", got)
	}
}

func TestSanitizeHTMLRemovesActiveElements(t *testing.T) {
	for input, want := range map[string]string{
		`<p>a</p><embed src="x"><p>b</p>`:                            `<p>a</p><p>b</p>`,
		`a<script/>alert(1)</script>b`:                               `ab`,
		`<svg><script>1</script></svg>c`:                             `c`,
		`<a href=" https://a.test " target="_blank">x</a>`:           `<a href="https://a.test" target="_blank" rel="noopener noreferrer">x</a>`,
		`<a href="tel:+44123" onclick="x()">call</a>`:                `<a href="tel:+44123">call</a>`,
		`<img src="data:image/svg+xml,x" alt="a"><img src="/b.png">`: `<img alt="a" /><img src="/b.png" />`,
	} {
		if got := schema.SanitizeHTML(input); got != want {
			t.Errorf("SanitizeHTML(%q) = %q, want %q", input, got, want)
		}
	}
}
