package schema

import (
	"context"
	"strings"

	"github.com/itbm-labs/filago/internal/message"
	"github.com/itbm-labs/filago/wire"
)

// TranslateFunc looks up a localized message by key with optional placeholder substitutions
// (e.g. ":attribute", ":min") and returns fallback when no translation matches.
type TranslateFunc func(key, fallback string, params map[string]any) string

// RelationshipOptionsFunc resolves selectable options for a Field.Relationship(name, titleAttr)
// field dynamically against the host Panel or repository layer.
type RelationshipOptionsFunc func(ec *EvalContext, relation, titleAttr, search string, limit int) ([]wire.SelectOption, error)

// EvalContext is allocated per HTTP request and passed to every dynamic closure.
// Never store or share EvalContext across concurrent requests.
type EvalContext struct {
	Ctx                     context.Context
	Operation               string // Full mounted chain, e.g., "edit", "create", "edit.createOption"
	PanelID                 string
	TenantID                string
	UserID                  string
	RecordKey               string
	Locale                  string
	Record                  any // Typed record accessible via schema.RecordAs[T](ec)
	State                   map[string]any
	Dirty                   map[string]struct{}
	Mutations               map[string]any // Captures ec.Set(...) calls to compute reactive state_patch
	Parent                  *EvalContext   // Enclosing EvalContext for repeater/builder/infolist items (enables "../" paths)
	UploadStager            TempUploadStager
	Translate               TranslateFunc
	LoadRelationshipOptions RelationshipOptionsFunc

	currentPath       string
	itemContainerPath string
}

// T resolves a localized message via ec.Translate (falling back to fallback with :param replacement).
func (ec *EvalContext) T(key, fallback string, params map[string]any) string {
	if ec != nil && ec.Translate != nil {
		if translated := ec.Translate(key, fallback, params); translated != "" {
			return translated
		}
	}
	return message.Format(fallback, params)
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

// itemContext returns a child EvalContext for one repeater, builder, or infolist item
// held in the container at containerPath.
func (ec *EvalContext) itemContext(state map[string]any, containerPath string) *EvalContext {
	child := NewEvalContext(ec.Ctx)
	child.Operation = ec.Operation
	child.PanelID = ec.PanelID
	child.TenantID = ec.TenantID
	child.UserID = ec.UserID
	child.RecordKey = ec.RecordKey
	child.Locale = ec.Locale
	child.Record = ec.Record
	child.UploadStager = ec.UploadStager
	child.Translate = ec.Translate
	child.LoadRelationshipOptions = ec.LoadRelationshipOptions
	child.Parent = ec
	child.itemContainerPath = containerPath
	child.State = state
	return child
}

func (ec *EvalContext) resolveRelative(path string) (*EvalContext, string, bool) {
	curr := ec
	rem := path
	for strings.HasPrefix(rem, "../") {
		if curr == nil || curr.Parent == nil {
			return nil, "", false
		}
		curr = curr.Parent
		rem = strings.TrimPrefix(rem, "../")
	}
	if curr == nil || rem == "" {
		return nil, "", false
	}
	return curr, rem, true
}

// Get reads a value from ec.State using dot-notation (e.g., "shipping.city" or "items.{uuid}.qty")
// and supports "../" relative parent path prefixes when Parent is set.
func (ec *EvalContext) Get(path string) any {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok || target.State == nil {
		return nil
	}
	if v, exists := target.State[resolved]; exists {
		return v
	}
	parts := strings.Split(resolved, ".")
	var curr any = target.State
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

// Set mutates a dot-notation value in ec.State (supporting "../" parent prefixes)
// and records it in Mutations so reactive /_schema/evaluate calls emit targeted state_patch deltas.
func (ec *EvalContext) Set(path string, value any) {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok {
		return
	}
	if target.State == nil {
		target.State = make(map[string]any)
	}
	if target.Mutations == nil {
		target.Mutations = make(map[string]any)
	}

	parts := strings.Split(resolved, ".")
	if len(parts) == 1 {
		target.State[resolved] = value
	} else {
		_, flatExists := target.State[resolved]
		if flatExists {
			target.State[resolved] = value
		}
		_, hasRootMap := target.State[parts[0]].(map[string]any)
		if !flatExists || hasRootMap {
			curr := target.State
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
	}
	target.Mutations[resolved] = value
}

// IsDirty reports whether path was modified by the user in the current reactive dispatch.
func (ec *EvalContext) IsDirty(path string) bool {
	target, resolved, ok := ec.resolveRelative(path)
	if !ok || target.Dirty == nil {
		return false
	}
	_, exists := target.Dirty[resolved]
	return exists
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
