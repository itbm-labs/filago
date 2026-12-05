package schema

import (
	"context"
	"strings"
)

// EvalContext is allocated per HTTP request and passed to every dynamic closure.
// Never store or share EvalContext across concurrent requests.
type EvalContext struct {
	Ctx       context.Context
	Operation string // Full mounted chain, e.g., "edit", "create", "edit.createOption"
	PanelID   string
	TenantID  string
	UserID    string
	RecordKey string
	Locale    string
	Record    any // Typed record accessible via schema.RecordAs[T](ec)
	State     map[string]any
	Dirty     map[string]struct{}
	Mutations map[string]any // Captures ec.Set(...) calls to compute reactive state_patch
}

// NewEvalContext initializes a per-request EvalContext with non-nil maps.
func NewEvalContext(ctx context.Context) *EvalContext {
	if ctx == nil {
		ctx = context.Background()
	}
	return &EvalContext{
		Ctx:       ctx,
		State:     make(map[string]any),
		Dirty:     make(map[string]struct{}),
		Mutations: make(map[string]any),
	}
}

// Get reads a value from ec.State using dot-notation (e.g., "shipping.city" or "items.{uuid}.qty").
func (ec *EvalContext) Get(path string) any {
	if ec == nil || ec.State == nil || path == "" {
		return nil
	}
	if v, ok := ec.State[path]; ok {
		return v
	}
	parts := strings.Split(path, ".")
	var curr any = ec.State
	for _, seg := range parts {
		m, ok := curr.(map[string]any)
		if !ok {
			return nil
		}
		v, exists := m[seg]
		if !exists {
			return nil
		}
		curr = v
	}
	return curr
}

// Set mutates a dot-notation value in ec.State and records it in ec.Mutations
// so reactive /_schema/evaluate calls emit targeted state_patch deltas.
func (ec *EvalContext) Set(path string, value any) {
	if ec == nil || path == "" {
		return
	}
	if ec.State == nil {
		ec.State = make(map[string]any)
	}
	if ec.Mutations == nil {
		ec.Mutations = make(map[string]any)
	}

	parts := strings.Split(path, ".")
	if len(parts) == 1 {
		ec.State[path] = value
	} else {
		curr := ec.State
		for i := 0; i < len(parts)-1; i++ {
			seg := parts[i]
			next, ok := curr[seg].(map[string]any)
			if !ok {
				next = make(map[string]any)
				curr[seg] = next
			}
			curr = next
		}
		curr[parts[len(parts)-1]] = value
	}
	ec.Mutations[path] = value
}

// IsDirty reports whether path was modified by the user in the current reactive dispatch.
func (ec *EvalContext) IsDirty(path string) bool {
	if ec == nil || ec.Dirty == nil {
		return false
	}
	_, ok := ec.Dirty[path]
	return ok
}

// RecordAs extracts the typed record T from EvalContext, handling both T and *T transparently.
func RecordAs[T any](ec *EvalContext) (T, bool) {
	var zero T
	if ec == nil || ec.Record == nil {
		return zero, false
	}
	if v, ok := ec.Record.(T); ok {
		return v, true
	}
	if ptr, ok := ec.Record.(*T); ok && ptr != nil {
		return *ptr, true
	}
	return zero, false
}

// CloneState returns a deep copy of a JSON-compatible state map.
func CloneState(src map[string]any) map[string]any {
	if src == nil {
		return make(map[string]any)
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = cloneAny(v)
	}
	return dst
}

func cloneAny(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return CloneState(val)
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = cloneAny(item)
		}
		return out
	default:
		return val
	}
}
