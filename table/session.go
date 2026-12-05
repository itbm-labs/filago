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
	return p, ok
}

func (m *MemorySessionStore) Save(key string, prefs Preferences) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.store[key] = prefs
}

// MergeSessionPreferences merges incoming request parameters with persisted preferences
// and writes the merged state back to store when bp.PersistSession() is enabled.
func MergeSessionPreferences(bp *Blueprint, store SessionStore, scopeKey string, params RequestParams, explicitQuery bool) RequestParams {
	if bp == nil || !bp.PersistSession() || store == nil {
		return params
	}
	fullKey := fmt.Sprintf("%s:%s", scopeKey, bp.ID())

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
				params.Filters = saved.Filters
			}
			if params.GroupBy == "" {
				params.GroupBy = saved.GroupBy
			}
			if params.PerPage == 0 {
				params.PerPage = saved.PerPage
			}
			if len(params.HiddenColumns) == 0 && len(saved.HiddenColumns) > 0 {
				params.HiddenColumns = saved.HiddenColumns
			}
		}
		return params
	}

	store.Save(fullKey, Preferences{
		Tab:           params.Tab,
		Search:        params.Search,
		SortColumn:    params.SortColumn,
		SortDirection: params.SortDirection,
		Filters:       params.Filters,
		GroupBy:       params.GroupBy,
		PerPage:       params.PerPage,
		HiddenColumns: params.HiddenColumns,
	})
	return params
}
