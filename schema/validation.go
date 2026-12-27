package schema

import (
	"encoding/json"
	"math"
	"net/mail"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/itbm-labs/filago/internal/convert"
	"github.com/itbm-labs/filago/internal/dotpath"
	"github.com/itbm-labs/filago/internal/naming"
	"github.com/itbm-labs/filago/internal/report"
)

// Rule validates a single field value and returns a human-readable error message
// (or empty string if valid).
type Rule func(ec *EvalContext, label string, value any) string

// optionalRule returns a rule that accepts an empty value. Only the required rules refuse one.
func optionalRule(rule Rule) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ""
		}
		return rule(ec, label, value)
	}
}

// valueRule returns a rule for a value that is not empty. It uses only the value itself, and
// the message for key when valid refuses the value.
func valueRule(key, text string, params map[string]any, valid func(value any) bool) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		if valid(value) {
			return ""
		}
		return ec.invalid(key, text, label, params)
	})
}

// textRule is a valueRule that uses the value as text.
func textRule(key, text string, params map[string]any, valid func(text string) bool) Rule {
	return valueRule(key, text, params, func(value any) bool { return valid(convert.Display(value)) })
}

// numberRule is a valueRule that uses the value as a number, and refuses all other values.
func numberRule(key, text string, params map[string]any, valid func(n float64) bool) Rule {
	return valueRule(key, text, params, func(value any) bool {
		n, ok := convert.Float(value)
		return ok && valid(n)
	})
}

// requiredRule returns a rule that refuses an empty value when needed returns true.
func requiredRule(key, text string, needed func(ec *EvalContext) bool, params func(ec *EvalContext) map[string]any) Rule {
	return func(ec *EvalContext, label string, value any) string {
		if !isEmptyValue(value) || !needed(ec) {
			return ""
		}
		return ec.invalid(key, text, label, params(ec))
	}
}

// fieldName returns the name of the field at path for a message about another field.
func (ec *EvalContext) fieldName(path string) string {
	return ec.Text(naming.HumanizePath(path[strings.LastIndexByte(path, '/')+1:]))
}

func (ec *EvalContext) fieldNames(paths []string) string {
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = ec.fieldName(path)
	}
	return strings.Join(names, ", ")
}

// Required verifies the value is non-nil and non-empty.
func Required() Rule {
	return func(ec *EvalContext, label string, value any) string {
		if isEmptyValue(value) {
			return ec.invalid("validation.required", "The :attribute field is required.", label, nil)
		}
		return ""
	}
}

// MinLength validates minimum string length (in runes) or slice/map item count.
func MinLength(minLen int) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		params := map[string]any{"min": minLen}
		if n, isList := listLength(value); isList && n < minLen {
			return ec.invalid("validation.min.array", "The :attribute field must have at least :min items.", label, params)
		}
		if s, ok := value.(string); ok && utf8.RuneCountInString(s) < minLen {
			return ec.invalid("validation.min.string", "The :attribute field must be at least :min characters.", label, params)
		}
		return ""
	})
}

// MaxLength validates maximum string length (in runes) or slice/map item count.
func MaxLength(maxLen int) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		params := map[string]any{"max": maxLen}
		if n, isList := listLength(value); isList && n > maxLen {
			return ec.invalid("validation.max.array", "The :attribute field must not have more than :max items.", label, params)
		}
		if s, ok := value.(string); ok && utf8.RuneCountInString(s) > maxLen {
			return ec.invalid("validation.max.string", "The :attribute field must not exceed :max characters.", label, params)
		}
		return ""
	})
}

func listLength(value any) (int, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array, reflect.Map:
		return rv.Len(), true
	default:
		return 0, false
	}
}

// Email validates RFC 5322 email syntax.
func Email() Rule {
	return textRule("validation.email", "The :attribute field must be a valid email address.", nil, func(s string) bool {
		s = strings.TrimSpace(s)
		addr, err := mail.ParseAddress(s)
		return err == nil && addr.Address == s
	})
}

// URL validates that value is an http or https URL with a host.
func URL() Rule {
	return textRule("validation.url", "The :attribute field must be a valid URL.", nil, func(s string) bool {
		u, err := url.Parse(strings.TrimSpace(s))
		return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
	})
}

// Regex validates that value matches the regular expression. It panics when pattern is not
// valid. Filago translates customMessage as it translates labels.
func Regex(pattern string, customMessage ...string) Rule {
	re := regexp.MustCompile(pattern)
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		switch {
		case re.MatchString(convert.Display(value)):
			return ""
		case len(customMessage) > 0 && customMessage[0] != "":
			return ec.Text(customMessage[0], map[string]any{"attribute": label})
		default:
			return ec.invalid("validation.regex", "The :attribute field format is invalid.", label, nil)
		}
	})
}

// Numeric validates that value parses as a finite number.
func Numeric() Rule {
	return numberRule("validation.numeric", "The :attribute field must be a number.", nil,
		func(float64) bool { return true })
}

// Min validates a numeric lower bound.
func Min(minVal float64) Rule {
	return numberRule("validation.min.numeric", "The :attribute field must be at least :min.",
		map[string]any{"min": minVal}, func(n float64) bool { return n >= minVal })
}

// Max validates a numeric upper bound.
func Max(maxVal float64) Rule {
	return numberRule("validation.max.numeric", "The :attribute field must not exceed :max.",
		map[string]any{"max": maxVal}, func(n float64) bool { return n <= maxVal })
}

// Between validates that a numeric value falls inclusively between minVal and maxVal.
func Between(minVal, maxVal float64) Rule {
	return numberRule("validation.between.numeric", "The :attribute field must be between :min and :max.",
		map[string]any{"min": minVal, "max": maxVal}, func(n float64) bool { return n >= minVal && n <= maxVal })
}

// Integer validates that value is an integral number (int, integral float, or base-10 integer string).
func Integer() Rule {
	return valueRule("validation.integer", "The :attribute field must be a whole number.", nil, isIntegerValue)
}

// Boolean validates that value is a boolean (bool, 0/1, "0"/"1", "true"/"false").
func Boolean() Rule {
	return valueRule("validation.boolean", "The :attribute field must be true or false.", nil, func(value any) bool {
		switch v := value.(type) {
		case bool:
			return true
		case string:
			return slices.Contains([]string{"true", "false", "1", "0"}, strings.ToLower(strings.TrimSpace(v)))
		}
		n, ok := convert.Float(value)
		return ok && (n == 0 || n == 1)
	})
}

// Alpha validates that value contains only Unicode letters.
func Alpha() Rule {
	return textRule("validation.alpha", "The :attribute field must only contain letters.", nil, func(s string) bool {
		return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
	})
}

// AlphaNum validates that value contains only Unicode letters and digits.
func AlphaNum() Rule {
	return textRule("validation.alpha_num", "The :attribute field must only contain letters and numbers.", nil, func(s string) bool {
		return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	})
}

// UUID validates that value parses as a valid UUID.
func UUID() Rule {
	return textRule("validation.uuid", "The :attribute field must be a valid UUID.", nil, func(s string) bool {
		return uuid.Validate(strings.TrimSpace(s)) == nil
	})
}

// IP validates that value parses as a valid IPv4 or IPv6 address.
func IP() Rule {
	return textRule("validation.ip", "The :attribute field must be a valid IP address.", nil, func(s string) bool {
		_, err := netip.ParseAddr(strings.TrimSpace(s))
		return err == nil
	})
}

// JSON validates that value is a valid JSON string or byte slice.
func JSON() Rule {
	return valueRule("validation.json", "The :attribute field must be a valid JSON string.", nil, func(value any) bool {
		switch v := value.(type) {
		case string:
			return json.Valid([]byte(v))
		case []byte:
			return json.Valid(v)
		default:
			return false
		}
	})
}

// StartsWith validates that value begins with at least one of the supplied prefixes.
func StartsWith(prefixes ...string) Rule {
	return affixRule("validation.starts_with", "The :attribute field must start with one of the following: :values.",
		prefixes, strings.HasPrefix)
}

// EndsWith validates that value ends with at least one of the supplied suffixes.
func EndsWith(suffixes ...string) Rule {
	return affixRule("validation.ends_with", "The :attribute field must end with one of the following: :values.",
		suffixes, strings.HasSuffix)
}

func affixRule(key, text string, affixes []string, has func(s, affix string) bool) Rule {
	affixes = slices.Clone(affixes)
	return textRule(key, text, map[string]any{"values": strings.Join(affixes, ", ")}, func(s string) bool {
		return len(affixes) == 0 || slices.ContainsFunc(affixes, func(affix string) bool { return has(s, affix) })
	})
}

// In validates that value matches one of the allowed string choices.
func In(allowed ...string) Rule {
	allowed = slices.Clone(allowed)
	return textRule("validation.in", "The selected :attribute is invalid.", nil,
		func(s string) bool { return slices.Contains(allowed, s) })
}

// NotIn validates that value does not match any of the disallowed string choices.
func NotIn(disallowed ...string) Rule {
	disallowed = slices.Clone(disallowed)
	return textRule("validation.not_in", "The selected :attribute is invalid.", nil,
		func(s string) bool { return !slices.Contains(disallowed, s) })
}

// Confirmed verifies that value matches its confirmation field (default "<path>_confirmation",
// or an explicit path supplied via otherPath).
func Confirmed(otherPath ...string) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		target := ec.currentPath + "_confirmation"
		if len(otherPath) > 0 && otherPath[0] != "" {
			target = otherPath[0]
		}
		if valuesEqual(value, ec.Get(target)) {
			return ""
		}
		return ec.invalid("validation.confirmed", "The :attribute confirmation does not match.", label, nil)
	})
}

// Same validates that value matches the value at otherPath in EvalContext.
func Same(otherPath string) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		if valuesEqual(value, ec.Get(otherPath)) {
			return ""
		}
		return ec.invalid("validation.same", "The :attribute field must match :other.", label,
			map[string]any{"other": ec.fieldName(otherPath)})
	})
}

// Different validates that value differs from the value at otherPath in EvalContext.
func Different(otherPath string) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		if !valuesEqual(value, ec.Get(otherPath)) {
			return ""
		}
		return ec.invalid("validation.different", "The :attribute field and :other must be different.", label,
			map[string]any{"other": ec.fieldName(otherPath)})
	})
}

// RequiredIf requires value when ec.Get(otherPath) equals expected.
func RequiredIf(otherPath string, expected any) Rule {
	return requiredRule("validation.required_if", "The :attribute field is required when :other is :value.",
		func(ec *EvalContext) bool { return valuesEqual(ec.Get(otherPath), expected) },
		func(ec *EvalContext) map[string]any {
			return map[string]any{"other": ec.fieldName(otherPath), "value": convert.Label(expected)}
		})
}

// RequiredUnless requires value unless ec.Get(otherPath) equals expected.
func RequiredUnless(otherPath string, expected any) Rule {
	return requiredRule("validation.required_unless", "The :attribute field is required unless :other is :value.",
		func(ec *EvalContext) bool { return !valuesEqual(ec.Get(otherPath), expected) },
		func(ec *EvalContext) map[string]any {
			return map[string]any{"other": ec.fieldName(otherPath), "value": convert.Label(expected)}
		})
}

// RequiredWith requires value when any of paths is present (non-empty) in EvalContext.
func RequiredWith(paths ...string) Rule {
	paths = slices.Clone(paths)
	return requiredRule("validation.required_with", "The :attribute field is required when :values is present.",
		func(ec *EvalContext) bool {
			return slices.ContainsFunc(paths, func(path string) bool { return !isEmptyValue(ec.Get(path)) })
		},
		func(ec *EvalContext) map[string]any { return map[string]any{"values": ec.fieldNames(paths)} })
}

// RequiredWithout requires value when any of paths is empty or missing in EvalContext.
func RequiredWithout(paths ...string) Rule {
	paths = slices.Clone(paths)
	return requiredRule("validation.required_without", "The :attribute field is required when :values is not present.",
		func(ec *EvalContext) bool {
			return slices.ContainsFunc(paths, func(path string) bool { return isEmptyValue(ec.Get(path)) })
		},
		func(ec *EvalContext) map[string]any { return map[string]any{"values": ec.fieldNames(paths)} })
}

// After validates that a date/time value is strictly after target (a date literal,
// "now"/"today"/"tomorrow"/"yesterday", or another field path in EvalContext).
func After(target string) Rule {
	return dateRule("validation.after", "The :attribute field must be a date after :date.", target,
		func(val, ref time.Time) bool { return val.After(ref) })
}

// AfterOrEqual validates that a date/time value is on or after target.
func AfterOrEqual(target string) Rule {
	return dateRule("validation.after_or_equal", "The :attribute field must be a date after or equal to :date.", target,
		func(val, ref time.Time) bool { return !val.Before(ref) })
}

// Before validates that a date/time value is strictly before target.
func Before(target string) Rule {
	return dateRule("validation.before", "The :attribute field must be a date before :date.", target,
		func(val, ref time.Time) bool { return val.Before(ref) })
}

// BeforeOrEqual validates that a date/time value is on or before target.
func BeforeOrEqual(target string) Rule {
	return dateRule("validation.before_or_equal", "The :attribute field must be a date before or equal to :date.", target,
		func(val, ref time.Time) bool { return !val.After(ref) })
}

func dateRule(key, text, target string, valid func(val, ref time.Time) bool) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		date, ok := convert.Time(value)
		if !ok {
			return ec.invalid("validation.date", "The :attribute field must be a valid date.", label, nil)
		}
		// Without a reference date there is nothing to compare, for example when the other
		// field is empty.
		ref, name, ok := ec.referenceDate(target)
		if !ok || valid(date, ref) {
			return ""
		}
		return ec.invalid(key, text, label, map[string]any{"date": name})
	})
}

// referenceDate returns the date for the target of a date rule, and its name in messages.
func (ec *EvalContext) referenceDate(target string) (time.Time, string, bool) {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	switch word := strings.ToLower(strings.TrimSpace(target)); word {
	case "now":
		return now, ec.Text(word), true
	case "today":
		return today, ec.Text(word), true
	case "tomorrow":
		return today.AddDate(0, 0, 1), ec.Text(word), true
	case "yesterday":
		return today.AddDate(0, 0, -1), ec.Text(word), true
	}
	if date, ok := convert.Time(target); ok {
		return date, target, true
	}
	date, ok := convert.Time(ec.Get(target))
	return date, ec.fieldName(target), ok
}

// Distinct validates that a slice/array contains no duplicate items, or (when applied
// to a field inside a Repeater/Builder) that no sibling item shares the same value.
func Distinct() Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		if !hasDuplicate(ec, value) {
			return ""
		}
		return ec.invalid("validation.distinct", "The :attribute field has a duplicate value.", label, nil)
	})
}

func hasDuplicate(ec *EvalContext, value any) bool {
	if rv := reflect.ValueOf(value); rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		seen := make(map[string]struct{}, rv.Len())
		for i := range rv.Len() {
			seen[distinctKey(rv.Index(i).Interface())] = struct{}{}
		}
		return len(seen) < rv.Len()
	}
	if ec.Parent == nil || ec.itemContainerPath == "" || ec.currentPath == "" {
		return false
	}
	matches := 0
	for _, item := range eachItem(ec.Parent.Get(ec.itemContainerPath), itemAsMap) {
		if data, ok := item["data"].(map[string]any); ok {
			item = data
		}
		if other, _ := dotpath.Lookup(item, ec.currentPath); !isEmptyValue(other) && distinctKey(other) == distinctKey(value) {
			matches++
		}
	}
	return matches > 1
}

func distinctKey(v any) string {
	if encoded, err := json.Marshal(v); err == nil {
		return string(encoded)
	}
	return convert.Display(v)
}

// Unique validates uniqueness via a server-side lookup, automatically supplying
// tenantID (when scopedToTenant is true) and recordKey (when ignoreRecord is true).
func Unique(ignoreRecord bool, scopedToTenant bool, check UniqueCheckFunc) Rule {
	return lookupRule("validation.unique", "The :attribute has already been taken.", scopedToTenant,
		func(ec *EvalContext, tenantID string, value any) (bool, error) {
			ignoreKey := ""
			if ignoreRecord {
				ignoreKey = ec.RecordKey
			}
			return check(ec.Ctx, tenantID, ignoreKey, value)
		})
}

// Exists validates foreign key existence via a server-side lookup, optionally scoped to tenant.
func Exists(scopedToTenant bool, check ExistsCheckFunc) Rule {
	return lookupRule("validation.exists", "The selected :attribute is invalid.", scopedToTenant,
		func(ec *EvalContext, tenantID string, value any) (bool, error) { return check(ec.Ctx, tenantID, value) })
}

// lookupRule returns a rule that asks the server about the value. When the lookup fails, the
// rule reports the error and refuses the value.
func lookupRule(key, text string, scopedToTenant bool, check func(ec *EvalContext, tenantID string, value any) (bool, error)) Rule {
	return optionalRule(func(ec *EvalContext, label string, value any) string {
		tenantID := ""
		if scopedToTenant {
			tenantID = ec.TenantID
		}
		ok, err := check(ec, tenantID, value)
		if err != nil {
			report.Error(ec.Ctx, err)
			return ec.Text("The :attribute could not be checked. Try again.", map[string]any{"attribute": label})
		}
		if !ok {
			return ec.invalid(key, text, label, nil)
		}
		return ""
	})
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
	if reflect.DeepEqual(a, b) {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if fa, okA := convert.Float(a); okA {
		if fb, okB := convert.Float(b); okB {
			return fa == fb
		}
	}
	rva, rvb := reflect.ValueOf(a), reflect.ValueOf(b)
	return rva.Kind() == reflect.String && rvb.Kind() == reflect.String && rva.String() == rvb.String()
}
