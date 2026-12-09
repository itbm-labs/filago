package filago

import (
	"fmt"
	"strings"
	"sync"

	"github.com/itbm-labs/filago/schema"
)

// Translator resolves localized UI chrome and validation messages for a Panel locale.
type Translator interface {
	Translate(locale, key string, params map[string]any) (string, bool)
	Catalog(locale string) map[string]string
}

// MapTranslator is a thread-safe in-memory Translator supporting locale fallback
// (e.g., "en-GB" -> "en") and Laravel-style :placeholder substitution.
type MapTranslator struct {
	mu      sync.RWMutex
	locales map[string]map[string]string
}

// NewMapTranslator constructs a MapTranslator seeded with default English messages.
func NewMapTranslator() *MapTranslator {
	t := &MapTranslator{
		locales: make(map[string]map[string]string),
	}
	t.Add("en", defaultEnglishMessages())
	return t
}

// Add merges message key/template pairs into the given locale (case-insensitive).
func (t *MapTranslator) Add(locale string, messages map[string]string) *MapTranslator {
	norm := normalizeLocale(locale)
	if norm == "" || len(messages) == 0 {
		return t
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.locales[norm] == nil {
		t.locales[norm] = make(map[string]string, len(messages))
	}
	for k, v := range messages {
		t.locales[norm][k] = v
	}
	return t
}

// Translate resolves key for locale (falling back from region-specific "xx-YY" to "xx", then "en")
// and substitutes any :placeholder parameters.
func (t *MapTranslator) Translate(locale, key string, params map[string]any) (string, bool) {
	t.mu.RLock()
	tmpl, ok := t.lookupLocked(locale, key)
	t.mu.RUnlock()
	if !ok {
		return "", false
	}
	return applyMessageParams(tmpl, params), true
}

// Catalog returns a flat merged map of UI translation keys for locale suitable for
// sending in wire.PanelConfig.Translations to @filago/react.
func (t *MapTranslator) Catalog(locale string) map[string]string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]string)
	for _, cand := range localeFallbackChain(locale) {
		if m, ok := t.locales[cand]; ok {
			for k, v := range m {
				if _, exists := out[k]; !exists {
					out[k] = v
				}
			}
		}
	}
	return out
}

func (t *MapTranslator) lookupLocked(locale, key string) (string, bool) {
	for _, cand := range localeFallbackChain(locale) {
		if m, ok := t.locales[cand]; ok {
			if val, found := m[key]; found {
				return val, true
			}
		}
	}
	return "", false
}

func normalizeLocale(locale string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(locale, "_", "-")))
}

func localeFallbackChain(locale string) []string {
	norm := normalizeLocale(locale)
	chain := make([]string, 0, 3)
	if norm != "" {
		chain = append(chain, norm)
		if idx := strings.IndexByte(norm, '-'); idx > 0 {
			chain = append(chain, norm[:idx])
		}
	}
	if norm != "en" && !strings.HasPrefix(norm, "en-") {
		chain = append(chain, "en")
	}
	return chain
}

func applyMessageParams(tmpl string, params map[string]any) string {
	out := tmpl
	for k, v := range params {
		out = strings.ReplaceAll(out, ":"+k, fmt.Sprint(v))
	}
	return out
}

func defaultEnglishMessages() map[string]string {
	return map[string]string{
		// Validation messages
		"validation.required":       "The :attribute field is required.",
		"validation.min.string":     "The :attribute field must be at least :min characters.",
		"validation.min.array":      "The :attribute field must have at least :min items.",
		"validation.min.numeric":    "The :attribute field must be at least :min.",
		"validation.max.string":     "The :attribute field must not exceed :max characters.",
		"validation.max.array":      "The :attribute field must not have more than :max items.",
		"validation.max.numeric":    "The :attribute field must not exceed :max.",
		"validation.email":          "The :attribute field must be a valid email address.",
		"validation.url":            "The :attribute field must be a valid URL.",
		"validation.numeric":        "The :attribute field must be a number.",
		"validation.regex":          "The :attribute field format is invalid.",
		"validation.in":             "The selected :attribute is invalid.",
		"validation.not_in":         "The selected :attribute is invalid.",
		"validation.confirmed":      "The :attribute confirmation does not match.",
		"validation.unique":         "The :attribute has already been taken.",
		"validation.exists":         "The selected :attribute is invalid.",
		"validation.date":           "The :attribute field must be a valid date.",
		"validation.disabled_date":  "The selected :attribute date is unavailable.",
		"validation.upload_invalid": "The :attribute field contains an invalid or unauthorized file reference.",

		// Common UI chrome strings consumed by @filago/react
		"ui.search":                  "Search",
		"ui.search_placeholder":      "Search…",
		"ui.filters":                 "Filters",
		"ui.apply_filters":           "Apply filters",
		"ui.reset_filters":           "Reset",
		"ui.columns":                 "Columns",
		"ui.no_records":              "No records found",
		"ui.previous":                "Previous",
		"ui.next":                    "Next",
		"ui.cancel":                  "Cancel",
		"ui.submit":                  "Submit",
		"ui.submitting":              "Submitting…",
		"ui.confirm":                 "Confirm",
		"ui.close":                   "Close",
		"ui.save":                    "Save changes",
		"ui.create":                  "Create",
		"ui.create_another":          "Create & create another",
		"ui.delete":                  "Delete",
		"ui.edit":                    "Edit",
		"ui.view":                    "View",
		"ui.profile":                 "Profile",
		"ui.sign_out":                "Sign out",
		"ui.notifications":           "Notifications",
		"ui.mark_all_read":           "Mark all as read",
		"ui.clear_all":               "Clear all",
		"ui.unsaved_changes_confirm": "You have unsaved changes. Are you sure you want to leave this page?",
		"ui.select_option":           "Select an option",
		"ui.loading":                 "Loading…",
	}
}

func (p *Panel) translate(key, fallback string, params map[string]any) string {
	if p != nil && p.translator != nil {
		if msg, ok := p.translator.Translate(p.locale, key, params); ok && msg != "" {
			return msg
		}
	}
	return applyMessageParams(fallback, params)
}

func (p *Panel) translateFunc() schema.TranslateFunc {
	if p == nil || p.translator == nil {
		return nil
	}
	return func(key, fallback string, params map[string]any) string {
		return p.translate(key, fallback, params)
	}
}

func (p *Panel) uiTranslations() map[string]string {
	if p == nil || p.translator == nil {
		return nil
	}
	cat := p.translator.Catalog(p.locale)
	if len(cat) == 0 {
		return nil
	}
	out := make(map[string]string)
	for k, v := range cat {
		if strings.HasPrefix(k, "ui.") {
			out[strings.TrimPrefix(k, "ui.")] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
