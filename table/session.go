package table

import (
	"encoding/json"
	"fmt"
	"maps"
	"sync"

	"go.laravel.com/web"

	"github.com/itbm-labs/filago/internal/report"
	"github.com/itbm-labs/filago/schema"
)

// Preferences holds persisted per-user table query preferences (filters, sort, search,
// tab, perPage, hidden columns).
type Preferences struct {
	Tab           string          `json:"tab,omitempty"`
	Search        string          `json:"search,omitempty"`
	SortColumn    string          `json:"sort_column,omitempty"`
	SortDirection string          `json:"sort_direction,omitempty"`
	Filters       map[string]any  `json:"filters,omitzero"`
	GroupBy       string          `json:"group_by,omitempty"`
	PerPage       int             `json:"per_page,omitempty"`
	HiddenColumns map[string]bool `json:"hidden_columns,omitzero"`
}

// SessionStore persists and loads table preferences keyed by tableID.
type SessionStore interface {
	Load(key string) (Preferences, bool)
	Save(key string, prefs Preferences)
	Delete(key string)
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
	encoded, err := json.Marshal(prefs)
	if err != nil {
		report.Error(s.req.Context(), fmt.Errorf("filago/table: save preferences of %q: %w", key, err))
		return
	}
	s.req.Session().Put("filago_table:"+key, string(encoded))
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
	prefs, ok := m.store[key]
	return clonePreferences(prefs), ok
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

// MergeSessionPreferences returns params with the saved preferences for each value that the
// request does not contain, and saves the result. The request contains the values that
// params.ExplicitKeys names. It does nothing when the table does not persist its state, and
// params.ResetSession deletes the saved preferences.
func MergeSessionPreferences(bp *Blueprint, store SessionStore, scopeKey string, params RequestParams) RequestParams {
	if bp == nil || !bp.PersistSession() || store == nil {
		return params
	}
	key := scopeKey + ":" + bp.ID()
	if params.ResetSession {
		store.Delete(key)
		return params
	}

	saved, _ := store.Load(key)
	explicit := params.ExplicitKeys
	keep(explicit["tab"], &params.Tab, saved.Tab)
	keep(explicit["search"], &params.Search, saved.Search)
	keep(explicit["sort"], &params.SortColumn, saved.SortColumn)
	keep(explicit["sort"] || explicit["dir"], &params.SortDirection, saved.SortDirection)
	keep(explicit["group_by"], &params.GroupBy, saved.GroupBy)
	keep(explicit["per_page"], &params.PerPage, saved.PerPage)
	if !explicit["hidden_columns"] && saved.HiddenColumns != nil {
		params.HiddenColumns = maps.Clone(saved.HiddenColumns)
	}
	if !explicit["filters"] && saved.Filters != nil {
		params.Filters = schema.CloneState(saved.Filters)
		// The user can also have cleared the default filters.
		params.ExplicitKeys = maps.Clone(explicit)
		if params.ExplicitKeys == nil {
			params.ExplicitKeys = make(map[string]bool, 1)
		}
		params.ExplicitKeys["filters"] = true
	}

	if len(explicit) > 0 {
		store.Save(key, Preferences{
			Tab:           params.Tab,
			Search:        params.Search,
			SortColumn:    params.SortColumn,
			SortDirection: params.SortDirection,
			Filters:       params.Filters,
			GroupBy:       params.GroupBy,
			PerPage:       params.PerPage,
			HiddenColumns: params.HiddenColumns,
		})
	}
	return params
}

// keep sets value to the saved value when the request does not contain it.
func keep[V comparable](explicit bool, value *V, saved V) {
	var zero V
	if !explicit && saved != zero {
		*value = saved
	}
}

func clonePreferences(p Preferences) Preferences {
	if p.Filters != nil {
		p.Filters = schema.CloneState(p.Filters)
	}
	p.HiddenColumns = maps.Clone(p.HiddenColumns)
	return p
}
