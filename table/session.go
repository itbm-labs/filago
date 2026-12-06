package table

import (
	"encoding/json"
	"fmt"
	"sync"

	"go.laravel.com/web"
)

// Preferences holds persisted per-user table query preferences (filters, sort, search,
// tab, perPage, hidden columns).
type Preferences struct {
	Tab           string          `json:"tab,omitempty"`
	Search        string          `json:"search,omitempty"`
	SortColumn    string          `json:"sort_column,omitempty"`
	SortDirection string          `json:"sort_direction,omitempty"`
	Filters       map[string]any  `json:"filters,omitempty"`
	GroupBy       string          `json:"group_by,omitempty"`
	PerPage       int             `json:"per_page,omitempty"`
	HiddenColumns map[string]bool `json:"hidden_columns,omitempty"`
}

// SessionStore persists and loads table preferences keyed by tableID.
type SessionStore interface {
	Load(key string) (Preferences, bool)
	Save(key string, prefs Preferences)
}

// RequestSessionStore persists table preferences inside a Laravel Go web.Request session.
type RequestSessionStore struct {
	req *web.Request
}

// NewRequestSessionStore wraps a Laravel Go web.Request's session for table persistence.
func NewRequestSessionStore(r *web.Request) *RequestSessionStore {
	return &RequestSessionStore{req: r}
}

func (s *RequestSessionStore) Load(key string) (Preferences, bool) {
	if s.req == nil || !s.req.HasSession() {
		return Preferences{}, false
	}
	raw, ok := s.req.Session().Get("filago_table:" + key).(string)
	if !ok || raw == "" {
		return Preferences{}, false
	}
	var prefs Preferences
	if err := json.Unmarshal([]byte(raw), &prefs); err != nil {
		return Preferences{}, false
	}
	return prefs, true
}

func (s *RequestSessionStore) Save(key string, prefs Preferences) {
	if s.req == nil || !s.req.HasSession() {
		return
	}
	if data, err := json.Marshal(prefs); err == nil {
		s.req.Session().Put("filago_table:"+key, string(data))
	}
}

// Delete removes persisted table preferences for key from the session.
func (s *RequestSessionStore) Delete(key string) {
	if s.req == nil || !s.req.HasSession() {
		return
	}
	s.req.Session().Forget("filago_table:" + key)
}

// MemorySessionStore is a thread-safe in-memory SessionStore for testing or standalone use.
type MemorySessionStore struct {
	mu    sync.RWMutex
	store map[string]Preferences
}

// NewMemorySessionStore creates an empty MemorySessionStore.
func NewMemorySessionStore() *MemorySessionStore {
	return &MemorySessionStore{store: make(map[string]Preferences)}
}

func (m *MemorySessionStore) Load(key string) (Preferences, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.store[key]
	if !ok {
		return Preferences{}, false
	}
	return clonePreferences(p), true
}

func (m *MemorySessionStore) Save(key string, prefs Preferences) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store[key] = clonePreferences(prefs)
}

// Delete removes persisted table preferences for key from memory.
func (m *MemorySessionStore) Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.store, key)
}

// MergeSessionPreferences merges incoming request parameters with persisted preferences
// and writes the merged state back to store when bp.PersistSession() is enabled.
//
// When params.ResetSession is true, persisted preferences for this table are cleared.
// When explicitQuery is true and params.ExplicitKeys is non-empty, only keys present
// in params.ExplicitKeys overwrite the previously saved Preferences; omitted keys
// (such as filters/sort/search/hidden_columns on a ?page=2 request) are preserved.
func MergeSessionPreferences(bp *Blueprint, store SessionStore, scopeKey string, params RequestParams, explicitQuery bool) RequestParams {
	if bp == nil || !bp.PersistSession() || store == nil {
		return params
	}
	fullKey := fmt.Sprintf("%s:%s", scopeKey, bp.ID())

	if params.ResetSession {
		if deleter, ok := store.(interface{ Delete(string) }); ok {
			deleter.Delete(fullKey)
		} else {
			store.Save(fullKey, Preferences{})
		}
		return params
	}

	if !explicitQuery {
		if saved, ok := store.Load(fullKey); ok {
			if params.Tab == "" {
				params.Tab = saved.Tab
			}
			if params.Search == "" {
				params.Search = saved.Search
			}
			if params.SortColumn == "" {
				params.SortColumn = saved.SortColumn
				params.SortDirection = saved.SortDirection
			}
			if len(params.Filters) == 0 && len(saved.Filters) > 0 {
				params.Filters = cloneAnyMap(saved.Filters)
			}
			if params.GroupBy == "" {
				params.GroupBy = saved.GroupBy
			}
			if params.PerPage == 0 {
				params.PerPage = saved.PerPage
			}
			if len(params.HiddenColumns) == 0 && len(saved.HiddenColumns) > 0 {
				params.HiddenColumns = cloneBoolMap(saved.HiddenColumns)
			}
		}
		return params
	}

	// Selective merge when caller reports which query keys were explicitly provided.
	if len(params.ExplicitKeys) > 0 {
		saved, _ := store.Load(fullKey)
		merged := clonePreferences(saved)
		ek := params.ExplicitKeys

		if hasExplicitKey(ek, "tab") {
			merged.Tab = params.Tab
		} else {
			params.Tab = saved.Tab
		}

		if hasExplicitKey(ek, "search") {
			merged.Search = params.Search
		} else {
			params.Search = saved.Search
		}

		sortExplicit := hasExplicitKey(ek, "sort", "sort_column")
		dirExplicit := hasExplicitKey(ek, "dir", "sort_direction")
		if sortExplicit {
			merged.SortColumn = params.SortColumn
			if dirExplicit || params.SortDirection != "" || params.SortColumn == "" {
				merged.SortDirection = params.SortDirection
			} else {
				merged.SortDirection = saved.SortDirection
				params.SortDirection = saved.SortDirection
			}
		} else if dirExplicit {
			merged.SortColumn = saved.SortColumn
			params.SortColumn = saved.SortColumn
			merged.SortDirection = params.SortDirection
		} else {
			params.SortColumn = saved.SortColumn
			params.SortDirection = saved.SortDirection
		}

		if hasExplicitKey(ek, "filters") {
			merged.Filters = cloneAnyMap(params.Filters)
		} else if len(saved.Filters) > 0 {
			params.Filters = cloneAnyMap(saved.Filters)
		}

		if hasExplicitKey(ek, "group_by") {
			merged.GroupBy = params.GroupBy
		} else {
			params.GroupBy = saved.GroupBy
		}

		if hasExplicitKey(ek, "per_page") {
			merged.PerPage = params.PerPage
		} else {
			params.PerPage = saved.PerPage
		}

		if hasExplicitKey(ek, "hidden_columns", "hidden") {
			merged.HiddenColumns = cloneBoolMap(params.HiddenColumns)
		} else if len(saved.HiddenColumns) > 0 {
			params.HiddenColumns = cloneBoolMap(saved.HiddenColumns)
		}

		store.Save(fullKey, merged)
		return params
	}

	// Backwards-compatible full replace when ExplicitKeys is nil/empty.
	store.Save(fullKey, Preferences{
		Tab:           params.Tab,
		Search:        params.Search,
		SortColumn:    params.SortColumn,
		SortDirection: params.SortDirection,
		Filters:       cloneAnyMap(params.Filters),
		GroupBy:       params.GroupBy,
		PerPage:       params.PerPage,
		HiddenColumns: cloneBoolMap(params.HiddenColumns),
	})
	return params
}

func hasExplicitKey(keys map[string]bool, names ...string) bool {
	for _, n := range names {
		if keys[n] {
			return true
		}
	}
	return false
}

func clonePreferences(p Preferences) Preferences {
	p.Filters = cloneAnyMap(p.Filters)
	p.HiddenColumns = cloneBoolMap(p.HiddenColumns)
	return p
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		if sub, ok := v.(map[string]any); ok {
			dst[k] = cloneAnyMap(sub)
		} else {
			dst[k] = v
		}
	}
	return dst
}

func cloneBoolMap(src map[string]bool) map[string]bool {
	if src == nil {
		return nil
	}
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
