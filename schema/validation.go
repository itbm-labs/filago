package schema

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// Rule validates a single field value and returns a human-readable error message
// (or empty string if valid).
type Rule func(ec *EvalContext, label string, value any) string

// Required verifies the value is non-nil and non-empty.
func Required() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ec.T("validation.required", fmt.Sprintf("The %s field is required.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// MinLength validates minimum string length (in runes) or slice/map item count.
func MinLength(min int) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		switch v := value.(type) {
		case string:
			if len([]rune(v)) < min {
				return ec.T("validation.min.string", fmt.Sprintf("The %s field must be at least %d characters.", label, min), map[string]any{"attribute": label, "min": min})
			}
		default:
			rv := reflect.ValueOf(value)
			if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
				if rv.Len() < min {
					return ec.T("validation.min.array", fmt.Sprintf("The %s field must have at least %d items.", label, min), map[string]any{"attribute": label, "min": min})
				}
			}
		}
		return ""
	}
}

// MaxLength validates maximum string length (in runes) or slice/map item count.
func MaxLength(max int) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		switch v := value.(type) {
		case string:
			if len([]rune(v)) > max {
				return ec.T("validation.max.string", fmt.Sprintf("The %s field must not exceed %d characters.", label, max), map[string]any{"attribute": label, "max": max})
			}
		default:
			rv := reflect.ValueOf(value)
			if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Map {
				if rv.Len() > max {
					return ec.T("validation.max.array", fmt.Sprintf("The %s field must not have more than %d items.", label, max), map[string]any{"attribute": label, "max": max})
				}
			}
		}
		return ""
	}
}

// Email validates RFC 5322 email syntax.
func Email() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		s := strings.TrimSpace(fmt.Sprint(value))
		addr, err := mail.ParseAddress(s)
		if err != nil || addr.Address != s || !strings.Contains(s, "@") {
			return ec.T("validation.email", fmt.Sprintf("The %s field must be a valid email address.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// URL validates that value is an http or https URL with a host.
func URL() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		u, err := url.Parse(strings.TrimSpace(fmt.Sprint(value)))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return ec.T("validation.url", fmt.Sprintf("The %s field must be a valid URL.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Regex validates that value matches the compiled regular expression.
func Regex(pattern string, customMessage ...string) Rule {
	re := regexp.MustCompile(pattern)
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if !re.MatchString(fmt.Sprint(value)) {
			if len(customMessage) > 0 && customMessage[0] != "" {
				return customMessage[0]
			}
			return ec.T("validation.regex", fmt.Sprintf("The %s field format is invalid.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Numeric validates that value parses as a finite number.
func Numeric() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, ok := asFloat(value); !ok {
			return ec.T("validation.numeric", fmt.Sprintf("The %s field must be a number.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Min validates a numeric lower bound.
func Min(minVal float64) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		n, ok := asFloat(value)
		if !ok || n < minVal {
			return ec.T("validation.min.numeric", fmt.Sprintf("The %s field must be at least %g.", label, minVal), map[string]any{"attribute": label, "min": minVal})
		}
		return ""
	}
}

// Max validates a numeric upper bound.
func Max(maxVal float64) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		n, ok := asFloat(value)
		if !ok || n > maxVal {
			return ec.T("validation.max.numeric", fmt.Sprintf("The %s field must not be greater than %g.", label, maxVal), map[string]any{"attribute": label, "max": maxVal})
		}
		return ""
	}
}

// Between validates that a numeric value falls inclusively between min and max.
func Between(min, max float64) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		n, ok := asFloat(value)
		if !ok || n < min || n > max {
			return ec.T("validation.between.numeric", fmt.Sprintf("The %s field must be between %g and %g.", label, min, max), map[string]any{"attribute": label, "min": min, "max": max})
		}
		return ""
	}
}

// Integer validates that value is an integral number (int, integral float, or base-10 integer string).
func Integer() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if !isIntegerValue(value) {
			return ec.T("validation.integer", fmt.Sprintf("The %s field must be an integer.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Boolean validates that value is a boolean (bool, 0/1, "0"/"1", "true"/"false").
func Boolean() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if value == nil {
			return ""
		}
		if s, ok := value.(string); ok && strings.TrimSpace(s) == "" {
			return ""
		}
		switch v := value.(type) {
		case bool:
			return ""
		case int:
			if v == 0 || v == 1 {
				return ""
			}
		case int64:
			if v == 0 || v == 1 {
				return ""
			}
		case int32:
			if v == 0 || v == 1 {
				return ""
			}
		case uint:
			if v == 0 || v == 1 {
				return ""
			}
		case uint64:
			if v == 0 || v == 1 {
				return ""
			}
		case float64:
			if v == 0 || v == 1 {
				return ""
			}
		case float32:
			if v == 0 || v == 1 {
				return ""
			}
		case string:
			switch strings.ToLower(strings.TrimSpace(v)) {
			case "true", "false", "1", "0":
				return ""
			}
		}
		return ec.T("validation.boolean", fmt.Sprintf("The %s field must be true or false.", label), map[string]any{"attribute": label})
	}
}

// Alpha validates that value contains only Unicode letters.
func Alpha() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		s := fmt.Sprint(value)
		for _, r := range s {
			if !unicode.IsLetter(r) {
				return ec.T("validation.alpha", fmt.Sprintf("The %s field must only contain letters.", label), map[string]any{"attribute": label})
			}
		}
		return ""
	}
}

// AlphaNum validates that value contains only Unicode letters and digits.
func AlphaNum() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		s := fmt.Sprint(value)
		for _, r := range s {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return ec.T("validation.alpha_num", fmt.Sprintf("The %s field must only contain letters and numbers.", label), map[string]any{"attribute": label})
			}
		}
		return ""
	}
}

// UUID validates that value parses as a valid UUID.
func UUID() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, err := uuid.Parse(strings.TrimSpace(fmt.Sprint(value))); err != nil {
			return ec.T("validation.uuid", fmt.Sprintf("The %s field must be a valid UUID.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// IP validates that value parses as a valid IPv4 or IPv6 address.
func IP() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if net.ParseIP(strings.TrimSpace(fmt.Sprint(value))) == nil {
			return ec.T("validation.ip", fmt.Sprintf("The %s field must be a valid IP address.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// JSON validates that value is a valid JSON string or byte slice.
func JSON() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		switch v := value.(type) {
		case string:
			if json.Valid([]byte(v)) {
				return ""
			}
		case []byte:
			if json.Valid(v) {
				return ""
			}
		}
		return ec.T("validation.json", fmt.Sprintf("The %s field must be a valid JSON string.", label), map[string]any{"attribute": label})
	}
}

// StartsWith validates that value begins with at least one of the supplied prefixes.
func StartsWith(prefixes ...string) Rule {
	list := append([]string(nil), prefixes...)
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) || len(list) == 0 {
			return ""
		}
		s := fmt.Sprint(value)
		for _, p := range list {
			if strings.HasPrefix(s, p) {
				return ""
			}
		}
		vals := strings.Join(list, ", ")
		return ec.T("validation.starts_with", fmt.Sprintf("The %s field must start with one of the following: %s.", label, vals), map[string]any{"attribute": label, "values": vals})
	}
}

// EndsWith validates that value ends with at least one of the supplied suffixes.
func EndsWith(suffixes ...string) Rule {
	list := append([]string(nil), suffixes...)
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) || len(list) == 0 {
			return ""
		}
		s := fmt.Sprint(value)
		for _, suf := range list {
			if strings.HasSuffix(s, suf) {
				return ""
			}
		}
		vals := strings.Join(list, ", ")
		return ec.T("validation.ends_with", fmt.Sprintf("The %s field must end with one of the following: %s.", label, vals), map[string]any{"attribute": label, "values": vals})
	}
}

// In validates that value matches one of the allowed string choices.
func In(allowed ...string) Rule {
	set := make(map[string]struct{}, len(allowed))
	for _, a := range allowed {
		set[a] = struct{}{}
	}
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, ok := set[fmt.Sprint(value)]; !ok {
			return ec.T("validation.in", fmt.Sprintf("The selected %s is invalid.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// NotIn validates that value does not match any of the disallowed string choices.
func NotIn(disallowed ...string) Rule {
	set := make(map[string]struct{}, len(disallowed))
	for _, d := range disallowed {
		set[d] = struct{}{}
	}
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if _, banned := set[fmt.Sprint(value)]; banned {
			return ec.T("validation.not_in", fmt.Sprintf("The selected %s is invalid.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Confirmed verifies that value matches its confirmation field (default "<path>_confirmation",
// or an explicit path supplied via otherPath).
func Confirmed(otherPath ...string) Rule {
	explicit := ""
	if len(otherPath) > 0 {
		explicit = otherPath[0]
	}
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		target := explicit
		if target == "" {
			if ec != nil && ec.currentPath != "" {
				target = ec.currentPath + "_confirmation"
			} else {
				target = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(label), " ", "_")) + "_confirmation"
			}
		}
		if ec == nil {
			return fmt.Sprintf("The %s field confirmation does not match.", label)
		}
		other := ec.Get(target)
		if other == nil || !valuesEqual(value, other) {
			return ec.T("validation.confirmed", fmt.Sprintf("The %s field confirmation does not match.", label), map[string]any{"attribute": label})
		}
		return ""
	}
}

// Same validates that value matches the value at otherPath in EvalContext.
func Same(otherPath string) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		if ec == nil || !valuesEqual(value, ec.Get(otherPath)) {
			return ec.T("validation.same", fmt.Sprintf("The %s field must match %s.", label, otherPath), map[string]any{"attribute": label, "other": otherPath})
		}
		return ""
	}
}

// Different validates that value differs from the value at otherPath in EvalContext.
func Different(otherPath string) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) || ec == nil {
			return ""
		}
		other := ec.Get(otherPath)
		if !isEmptyValue(other) && valuesEqual(value, other) {
			return ec.T("validation.different", fmt.Sprintf("The %s field and %s must be different.", label, otherPath), map[string]any{"attribute": label, "other": otherPath})
		}
		return ""
	}
}

// RequiredIf requires value when ec.Get(otherPath) equals expected.
func RequiredIf(otherPath string, expected any) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if ec != nil && valuesEqual(ec.Get(otherPath), expected) && isEmptyValue(value) {
			return ec.T("validation.required_if", fmt.Sprintf("The %s field is required when %s is %v.", label, otherPath, expected), map[string]any{"attribute": label, "other": otherPath, "value": expected})
		}
		return ""
	}
}

// RequiredUnless requires value unless ec.Get(otherPath) equals expected.
func RequiredUnless(otherPath string, expected any) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if (ec == nil || !valuesEqual(ec.Get(otherPath), expected)) && isEmptyValue(value) {
			return ec.T("validation.required_unless", fmt.Sprintf("The %s field is required unless %s is %v.", label, otherPath, expected), map[string]any{"attribute": label, "other": otherPath, "values": expected})
		}
		return ""
	}
}

// RequiredWith requires value when any of paths is present (non-empty) in EvalContext.
func RequiredWith(paths ...string) Rule {
	list := append([]string(nil), paths...)
	return func(ec *EvalContext, label string, value any) string {
		if !isEmptyValue(value) || ec == nil {
			return ""
		}
		for _, p := range list {
			if !isEmptyValue(ec.Get(p)) {
				vals := strings.Join(list, ", ")
				return ec.T("validation.required_with", fmt.Sprintf("The %s field is required when %s is present.", label, vals), map[string]any{"attribute": label, "values": vals})
			}
		}
		return ""
	}
}

// RequiredWithout requires value when any of paths is empty or missing in EvalContext.
func RequiredWithout(paths ...string) Rule {
	list := append([]string(nil), paths...)
	return func(ec *EvalContext, label string, value any) string {
		if !isEmptyValue(value) {
			return ""
		}
		for _, p := range list {
			if ec == nil || isEmptyValue(ec.Get(p)) {
				vals := strings.Join(list, ", ")
				return ec.T("validation.required_without", fmt.Sprintf("The %s field is required when %s is not present.", label, vals), map[string]any{"attribute": label, "values": vals})
			}
		}
		return ""
	}
}

// After validates that a date/time value is strictly after target (a date literal,
// "now"/"today"/"tomorrow"/"yesterday", or another field path in EvalContext).
func After(target string) Rule {
	return compareDateRule(target, func(val, ref time.Time) bool { return val.After(ref) }, "after")
}

// AfterOrEqual validates that a date/time value is on or after target.
func AfterOrEqual(target string) Rule {
	return compareDateRule(target, func(val, ref time.Time) bool { return !val.Before(ref) }, "after or equal to")
}

// Before validates that a date/time value is strictly before target.
func Before(target string) Rule {
	return compareDateRule(target, func(val, ref time.Time) bool { return val.Before(ref) }, "before")
}

// BeforeOrEqual validates that a date/time value is on or before target.
func BeforeOrEqual(target string) Rule {
	return compareDateRule(target, func(val, ref time.Time) bool { return !val.After(ref) }, "before or equal to")
}

func compareDateRule(target string, cmp func(val, ref time.Time) bool, desc string) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		valTime, ok := parseDateTime(value)
		if !ok {
			return ec.T("validation.date", fmt.Sprintf("The %s field must be a valid date.", label), map[string]any{"attribute": label})
		}
		refTime, ok := resolveTargetDateTime(ec, target)
		if !ok {
			return ""
		}
		if !cmp(valTime, refTime) {
			return ec.T("validation.date_compare", fmt.Sprintf("The %s field must be a date %s %s.", label, desc, target), map[string]any{"attribute": label, "comparison": desc, "date": target})
		}
		return ""
	}
}

// Distinct validates that a slice/array contains no duplicate items, or (when applied
// to a field inside a Repeater/Builder) that no sibling item shares the same value.
func Distinct() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		rv := reflect.ValueOf(value)
		if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			seen := make(map[string]struct{}, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				key := canonicalDistinctKey(rv.Index(i).Interface())
				if _, dup := seen[key]; dup {
					return ec.T("validation.distinct", fmt.Sprintf("The %s field has a duplicate value.", label), map[string]any{"attribute": label})
				}
				seen[key] = struct{}{}
			}
			return ""
		}

		// Repeater / Builder sibling check when evaluated inside an item EvalContext.
		if ec != nil && ec.Parent != nil && ec.itemContainerPath != "" && ec.currentPath != "" {
			container := ec.Parent.Get(ec.itemContainerPath)
			targetKey := canonicalDistinctKey(value)
			matches := 0
			checkItem := func(raw any) {
				m, ok := raw.(map[string]any)
				if !ok {
					return
				}
				src := m
				if dataMap, hasData := m["data"].(map[string]any); hasData {
					src = dataMap
				}
				itemEC := &EvalContext{State: src}
				v := itemEC.Get(ec.currentPath)
				if !isEmptyValue(v) && canonicalDistinctKey(v) == targetKey {
					matches++
				}
			}
			switch items := container.(type) {
			case map[string]any:
				for _, item := range items {
					checkItem(item)
				}
			case []any:
				for _, item := range items {
					checkItem(item)
				}
			}
			if matches > 1 {
				return ec.T("validation.distinct", fmt.Sprintf("The %s field has a duplicate value.", label), map[string]any{"attribute": label})
			}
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
			return ec.T("validation.unique", fmt.Sprintf("The %s has already been taken.", label), map[string]any{"attribute": label})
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
			return ec.T("validation.exists", fmt.Sprintf("The selected %s does not exist.", label), map[string]any{"attribute": label})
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
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	case float32:
		f := float64(n)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(n), 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func isIntegerValue(v any) bool {
	switch n := v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return true
	case float64:
		return !math.IsNaN(n) && !math.IsInf(n, 0) && math.Trunc(n) == n
	case float32:
		f := float64(n)
		return !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f
	case string:
		_, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return err == nil
	default:
		return false
	}
}

func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if reflect.DeepEqual(a, b) {
		return true
	}
	if fa, okA := asFloat(a); okA {
		if fb, okB := asFloat(b); okB {
			return fa == fb
		}
	}
	rva := reflect.ValueOf(a)
	rvb := reflect.ValueOf(b)
	if rva.Kind() == reflect.String && rvb.Kind() == reflect.String {
		return rva.String() == rvb.String()
	}
	return false
}

var dateTimeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02T15:04",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006-01-02",
}

func parseDateTime(v any) (time.Time, bool) {
	switch t := v.(type) {
	case time.Time:
		if t.IsZero() {
			return time.Time{}, false
		}
		return t, true
	case *time.Time:
		if t == nil || t.IsZero() {
			return time.Time{}, false
		}
		return *t, true
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return time.Time{}, false
		}
		for _, layout := range dateTimeLayouts {
			if parsed, err := time.Parse(layout, s); err == nil {
				return parsed, true
			}
		}
		return time.Time{}, false
	default:
		return time.Time{}, false
	}
}

func resolveTargetDateTime(ec *EvalContext, target string) (time.Time, bool) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "now":
		return now, true
	case "today":
		return today, true
	case "tomorrow":
		return today.AddDate(0, 0, 1), true
	case "yesterday":
		return today.AddDate(0, 0, -1), true
	}
	if parsed, ok := parseDateTime(target); ok {
		return parsed, true
	}
	if ec != nil {
		return parseDateTime(ec.Get(target))
	}
	return time.Time{}, false
}

func canonicalDistinctKey(v any) string {
	if encoded, err := json.Marshal(v); err == nil {
		return string(encoded)
	}
	return fmt.Sprint(v)
}
