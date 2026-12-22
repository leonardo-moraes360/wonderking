package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

const (
	// SessionTicketByteLen is the CSPRNG entropy length for one-time Login->Channel handoff tickets (32 bytes = 64 hex chars).
	SessionTicketByteLen = 32
	// SessionTicketHexLen is the encoded hex string length of a session ticket.
	SessionTicketHexLen = SessionTicketByteLen * 2
	// DefaultTicketTTL is the default lifetime for a one-time session ticket (docs/25 §7.2).
	DefaultTicketTTL = 30 * time.Second
)

// SessionTicket stores metadata associated with a single-use Login->Channel handoff ticket.
type SessionTicket struct {
	Token     string
	AccountID int
	CharName  string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// GenerateSessionTicket generates a cryptographically secure random 32-byte token encoded as 64 lowercase hex characters.
func GenerateSessionTicket() (string, error) {
	buf := make([]byte, SessionTicketByteLen)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate session ticket: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// TicketStore manages thread-safe, single-use, TTL-bound session tickets.
type TicketStore struct {
	mu      sync.Mutex
	ttl     time.Duration
	nowFn   func() time.Time
	tickets map[string]SessionTicket
}

// NewTicketStore creates a new TicketStore with the given TTL (defaults to DefaultTicketTTL if ttl <= 0).
func NewTicketStore(ttl time.Duration) *TicketStore {
	if ttl <= 0 {
		ttl = DefaultTicketTTL
	}
	return &TicketStore{
		ttl:     ttl,
		nowFn:   time.Now,
		tickets: make(map[string]SessionTicket),
	}
}

// Issue creates and registers a new single-use session ticket for (accountID, charName).
func (s *TicketStore) Issue(accountID int, charName string) (string, error) {
	token, err := GenerateSessionTicket()
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	s.pruneExpiredLocked(now)
	s.tickets[token] = SessionTicket{
		Token:     token,
		AccountID: accountID,
		CharName:  charName,
		IssuedAt:  now,
		ExpiresAt: now.Add(s.ttl),
	}
	return token, nil
}

// Consume atomically validates and invalidates a single-use session ticket.
// Returns (ticket, true) only once before expiration; otherwise returns (zero, false).
func (s *TicketStore) Consume(ticket string) (SessionTicket, bool) {
	if len(ticket) != SessionTicketHexLen {
		return SessionTicket{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	s.pruneExpiredLocked(now)

	entry, ok := s.tickets[ticket]
	if !ok {
		return SessionTicket{}, false
	}
	delete(s.tickets, ticket)
	if !now.Before(entry.ExpiresAt) {
		return SessionTicket{}, false
	}
	return entry, true
}

// PruneExpired removes all expired tickets and returns the number of entries removed.
func (s *TicketStore) PruneExpired() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pruneExpiredLocked(s.nowFn())
}

// Len returns the number of currently active (unexpired) tickets.
func (s *TicketStore) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneExpiredLocked(s.nowFn())
	return len(s.tickets)
}

func (s *TicketStore) pruneExpiredLocked(now time.Time) int {
	removed := 0
	for k, v := range s.tickets {
		if !now.Before(v.ExpiresAt) {
			delete(s.tickets, k)
			removed++
		}
	}
	return removed
}
