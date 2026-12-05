package schema

import (
	"fmt"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// Rule validates a single field value and returns a human-readable error message
// (or empty string if valid).
type Rule func(ec *EvalContext, label string, value any) string

// Required verifies the value is non-nil and non-empty.
func Required() Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return fmt.Sprintf("The %s field is required.", label)
		}
		return ""
	}
}

// MinLength validates minimum string length (in runes) or slice/map item count.
func MinLength(min int) Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		switch v := value.(type) {
		case string:
			if len([]rune(v)) < min {
				return fmt.Sprintf("The %s field must be at least %d characters.", label, min)
			}
		default:
			rv := reflect.ValueOf(value)
			if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
				if rv.Len() < min {
					return fmt.Sprintf("The %s field must have at least %d items.", label, min)
				}
			}
		}
		return ""
	}
}

// MaxLength validates maximum string length (in runes) or slice/map item count.
func MaxLength(max int) Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		switch v := value.(type) {
		case string:
			if len([]rune(v)) > max {
				return fmt.Sprintf("The %s field must not exceed %d characters.", label, max)
			}
		default:
			rv := reflect.ValueOf(value)
			if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
				if rv.Len() > max {
					return fmt.Sprintf("The %s field must not have more than %d items.", label, max)
				}
			}
		}
		return ""
	}
}

// Email validates RFC 5322 email syntax.
func Email() Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		s := strings.TrimSpace(fmt.Sprint(value))
		addr, err := mail.ParseAddress(s)
		if err != nil || addr.Address != s || !strings.Contains(s, "@") {
			return fmt.Sprintf("The %s field must be a valid email address.", label)
		}
		return ""
	}
}

// URL validates that value is an http or https URL with a host.
func URL() Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		u, err := url.Parse(strings.TrimSpace(fmt.Sprint(value)))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Sprintf("The %s field must be a valid URL.", label)
		}
		return ""
	}
}

// Regex validates that value matches the compiled regular expression.
func Regex(pattern string, customMessage ...string) Rule {
	re := regexp.MustCompile(pattern)
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if !re.MatchString(fmt.Sprint(value)) {
			if len(customMessage) > 0 && customMessage[0] != "" {
				return customMessage[0]
			}
			return fmt.Sprintf("The %s field format is invalid.", label)
		}
		return ""
	}
}

// Numeric validates that value parses as a finite number.
func Numeric() Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, ok := asFloat(value); !ok {
			return fmt.Sprintf("The %s field must be a number.", label)
		}
		return ""
	}
}

// Min validates a numeric lower bound.
func Min(minVal float64) Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		n, ok := asFloat(value)
		if !ok || n < minVal {
			return fmt.Sprintf("The %s field must be at least %g.", label, minVal)
		}
		return ""
	}
}

// Max validates a numeric upper bound.
func Max(maxVal float64) Rule {
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		n, ok := asFloat(value)
		if !ok || n > maxVal {
			return fmt.Sprintf("The %s field must not be greater than %g.", label, maxVal)
		}
		return ""
	}
}

// In validates that value matches one of the allowed string choices.
func In(allowed ...string) Rule {
	set := make(map[string]struct{}, len(allowed))
	for _, a := range allowed {
		set[a] = struct{}{}
	}
	return func(_ *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, ok := set[fmt.Sprint(value)]; !ok {
			return fmt.Sprintf("The selected %s is invalid.", label)
		}
		return ""
	}
}

// Unique validates uniqueness via a server-side lookup, automatically supplying
// tenantID (when scopedToTenant is true) and recordKey (when ignoreRecord is true).
func Unique(ignoreRecord bool, scopedToTenant bool, check UniqueCheckFunc) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) || check == nil {
			return ""
		}
		tenantID := ""
		if scopedToTenant && ec != nil {
			tenantID = ec.TenantID
		}
		ignoreKey := ""
		if ignoreRecord && ec != nil {
			ignoreKey = ec.RecordKey
		}
		ctx := ec.Ctx
		ok, err := check(ctx, tenantID, ignoreKey, value)
		if err != nil {
			return fmt.Sprintf("Unable to verify uniqueness for %s.", label)
		}
		if !ok {
			return fmt.Sprintf("The %s has already been taken.", label)
		}
		return ""
	}
}

// Exists validates foreign key existence via a server-side lookup, optionally scoped to tenant.
func Exists(scopedToTenant bool, check ExistsCheckFunc) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) || check == nil {
			return ""
		}
		tenantID := ""
		if scopedToTenant && ec != nil {
			tenantID = ec.TenantID
		}
		ok, err := check(ec.Ctx, tenantID, value)
		if err != nil || !ok {
			return fmt.Sprintf("The selected %s does not exist.", label)
		}
		return ""
	}
}

// Custom wraps an arbitrary validation closure.
func Custom(fn Rule) Rule {
	return fn
}

func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val) == ""
	case bool:
		return false
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Slice, reflect.Map, reflect.Array:
		return rv.Len() == 0
	case reflect.Pointer, reflect.Interface:
		return rv.IsNil()
	}
	return false
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
