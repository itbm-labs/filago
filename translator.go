package filago

import (
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/itbm-labs/filago/internal/message"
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
	maps.Copy(t.locales[norm], messages)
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
	return message.Format(tmpl, params), true
}

// Catalog returns a flat merged map of UI translation keys for locale suitable for
// sending in wire.PanelConfig.Translations to @filago/react.
func (t *MapTranslator) Catalog(locale string) map[string]string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]string)
	for _, candidate := range slices.Backward(localeFallbackChain(locale)) {
		maps.Copy(out, t.locales[candidate])
	}
	return out
}

func (t *MapTranslator) lookupLocked(locale, key string) (string, bool) {
	for _, candidate := range localeFallbackChain(locale) {
		if text, ok := t.locales[candidate][key]; ok {
			return text, true
		}
	}
	return "", false
}

func normalizeLocale(locale string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(locale, "_", "-")))
}

// localeFallbackChain returns the locales to look for a text in, for example "de-AT", "de",
// and "en".
func localeFallbackChain(locale string) []string {
	norm := normalizeLocale(locale)
	language, _, _ := strings.Cut(norm, "-")
	return slices.Compact([]string{norm, language, "en"})
}

func defaultEnglishMessages() map[string]string {
	messages := englishInterfaceTexts()
	maps.Copy(messages, map[string]string{
		// The rules in the schema package have the other validation messages.
		"validation.invalid":      "The :attribute value is not valid.",
		"validation.out_of_range": "The :attribute value is out of range.",
		"validation.integer":      "The :attribute field must be a whole number.",

		// Sign-in, registration, and profile messages
		"auth.failed":                    "These credentials do not match our records.",
		"auth.throttled":                 "Too many attempts. Please try again in :seconds seconds.",
		"auth.password_wrong":            "The provided password does not match our records.",
		"auth.password_min":              "Password must be at least :min characters.",
		"auth.password_max":              "Password is too long.",
		"auth.password_confirmation":     "Password confirmation does not match.",
		"auth.token_invalid":             "This password reset token is invalid or expired.",
		"auth.code_invalid":              "The verification code is not valid.",
		"auth.setup_expired":             "The setup has expired. Start the setup again.",
		"auth.email_required":            "Email is required.",
		"auth.password_required":         "Password is required.",
		"auth.name_required":             "Name is required.",
		"auth.email_invalid":             "A valid email address is required.",
		"auth.registration_failed":       "Unable to complete registration. Please verify your details and try again.",
		"auth.email_not_verified":        "Your email address is not verified.",
		"auth.mfa_verification_required": "Two-factor verification is required.",
		"auth.mfa_already_enabled":       "Two-factor authentication is already on. Turn it off first.",
		"auth.code_required":             "Verification code is required.",
		"auth.profile_failed":            "Unable to update profile.",
		"auth.password_failed":           "Unable to update password.",
		"auth.current_password_required": "Current password is required.",

		// Messages from the server
		"messages.reset_link_sent":   "If an account exists for that email, a password reset link has been sent.",
		"messages.password_reset":    "Password has been reset",
		"messages.verification_sent": "Verification email sent",
		"messages.email_verified":    "Email verified",
		"messages.profile_updated":   "Profile updated",
		"messages.password_updated":  "Password updated",
		"messages.saved":             "Saved successfully",
		"messages.created":           "Created successfully",
		"messages.changes_saved":     "Saved changes",
		"messages.deleted":           "Deleted successfully",
		"messages.tenant_created":    "Workspace created",
		"messages.tenant_saved":      "Workspace settings saved",
	})
	return messages
}

// englishMessages holds the text of every message that Filago itself sends.
var englishMessages = defaultEnglishMessages()

// message returns the built-in message for key in the locale of the panel. It is safe to
// call on a nil Panel.
func (p *Panel) message(key string, params map[string]any) string {
	return p.translate(key, englishMessages[key], params)
}

// recordMessage returns the message for key with the name of a record, for example
// "Edit Order". The label is English text.
func (p *Panel) recordMessage(key, label string) string {
	return p.message(key, map[string]any{"label": p.text(label)})
}

// text returns an English label in the language of the panel. The label is the key, as with
// schema.EvalContext.Text. It is safe to call on a nil Panel.
func (p *Panel) text(label string) string {
	if label == "" {
		return ""
	}
	return p.translate(label, label, nil)
}

func (p *Panel) translate(key, fallback string, params map[string]any) string {
	if p != nil && p.translator != nil {
		if msg, ok := p.translator.Translate(p.locale, key, params); ok && msg != "" {
			return msg
		}
	}
	return message.Format(fallback, params)
}

func (p *Panel) translateFunc() schema.TranslateFunc {
	if p == nil || p.translator == nil {
		return nil
	}
	return func(key, fallback string, params map[string]any) string {
		return p.translate(key, fallback, params)
	}
}

// uiTranslations returns the texts that the client shows, by their keys without "ui.".
func (p *Panel) uiTranslations() map[string]string {
	if p == nil || p.translator == nil {
		return nil
	}
	texts := make(map[string]string)
	for key, text := range p.translator.Catalog(p.locale) {
		if name, ok := strings.CutPrefix(key, "ui."); ok {
			texts[name] = text
		}
	}
	return texts
}
