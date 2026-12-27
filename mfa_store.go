package filago

import (
	"context"
	"slices"
	"sync"
)

// MFARecord stores persisted TOTP and recovery-code state for a user.
type MFARecord struct {
	TOTPSecret         string
	Enabled            bool
	Required           bool
	RecoveryCodeHashes []string
}

// MFAStore persists per-user MFA configuration (TOTP secret + hashed recovery codes).
type MFAStore interface {
	LoadMFA(ctx context.Context, userID string) (MFARecord, error)
	SaveMFA(ctx context.Context, userID string, rec MFARecord) error
	DeleteMFA(ctx context.Context, userID string) error
}

// MemoryMFAStore is a thread-safe in-memory MFAStore suitable for tests and prototyping.
type MemoryMFAStore struct {
	mu      sync.RWMutex
	records map[string]MFARecord
}

// NewMemoryMFAStore creates an empty thread-safe MemoryMFAStore.
func NewMemoryMFAStore() *MemoryMFAStore {
	return &MemoryMFAStore{records: make(map[string]MFARecord)}
}

func (s *MemoryMFAStore) LoadMFA(_ context.Context, userID string) (MFARecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.records[userID]
	rec.RecoveryCodeHashes = slices.Clone(rec.RecoveryCodeHashes)
	return rec, nil
}

func (s *MemoryMFAStore) SaveMFA(_ context.Context, userID string, rec MFARecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec.RecoveryCodeHashes = slices.Clone(rec.RecoveryCodeHashes)
	s.records[userID] = rec
	return nil
}

func (s *MemoryMFAStore) DeleteMFA(_ context.Context, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.records, userID)
	return nil
}
