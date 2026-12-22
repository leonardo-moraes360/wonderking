package auth

import (
	"encoding/hex"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	salt, err := GenerateSalt()
	if err != nil {
		t.Fatalf("GenerateSalt failed: %v", err)
	}
	if len(salt) != 32 {
		t.Fatalf("expected 32 hex chars salt, got %d", len(salt))
	}

	hash := HashPassword("wk3r", salt)
	if len(hash) != 32 {
		t.Fatalf("expected 32 hex chars (16 bytes) hash, got %d (%q)", len(hash), hash)
	}

	if !VerifyPassword("wk3r", salt, hash) {
		t.Fatalf("expected VerifyPassword to succeed for valid password")
	}
	if !VerifyPassword("wk3r", salt, strings.ToUpper(hash)) {
		t.Fatalf("expected VerifyPassword to succeed for uppercase hex hash")
	}
	if VerifyPassword("wrong", salt, hash) {
		t.Fatalf("expected VerifyPassword to fail for wrong password")
	}
	if VerifyPassword("wk3r", salt+"x", hash) {
		t.Fatalf("expected VerifyPassword to fail for wrong salt")
	}
}

func TestVerifyPasswordRejectsEmptyAndMalformedHashes(t *testing.T) {
	salt := "fixed-salt-test"
	cases := []struct {
		name     string
		password string
		hash     string
	}{
		{"empty_hash_nonempty_pass", "wk3r", ""},
		{"empty_hash_empty_pass", "", ""},
		{"whitespace_hash", "wk3r", "   \t\n  "},
		{"short_hex", "wk3r", "deadbeef"},
		{"long_hex", "wk3r", strings.Repeat("a", 34)},
		{"odd_len_hex", "wk3r", strings.Repeat("a", 31)},
		{"invalid_hex_32_chars", "wk3r", strings.Repeat("z", 32)},
		{"invalid_hex_mixed", "wk3r", "0123456789abcdef0123456789abcdeg"},
		{"null_bytes_32_chars", "", strings.Repeat("\x00", 32)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if VerifyPassword(tc.password, salt, tc.hash) {
				t.Fatalf("expected VerifyPassword to reject malformed/empty hash %q", tc.hash)
			}
		})
	}
}

func TestDeterministicArgon2i(t *testing.T) {
	h1 := HashPassword("dummy", "fixed-salt-test")
	h2 := HashPassword("dummy", "fixed-salt-test")
	if h1 != h2 {
		t.Fatalf("expected deterministic hash, got %q != %q", h1, h2)
	}
}

func TestGenerateSessionTicket(t *testing.T) {
	seen := make(map[string]struct{}, 32)
	for i := 0; i < 32; i++ {
		tok, err := GenerateSessionTicket()
		if err != nil {
			t.Fatalf("GenerateSessionTicket failed: %v", err)
		}
		if len(tok) != SessionTicketHexLen {
			t.Fatalf("expected %d hex chars, got %d (%q)", SessionTicketHexLen, len(tok), tok)
		}
		decoded, err := hex.DecodeString(tok)
		if err != nil || len(decoded) != SessionTicketByteLen {
			t.Fatalf("invalid hex ticket %q: err=%v len=%d", tok, err, len(decoded))
		}
		if _, dup := seen[tok]; dup {
			t.Fatalf("duplicate ticket generated: %q", tok)
		}
		seen[tok] = struct{}{}
	}
}

func TestTicketStoreSingleUseAndExpiration(t *testing.T) {
	baseTime := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	curTime := baseTime

	ts := NewTicketStore(0) // should default to DefaultTicketTTL (30s)
	if ts.ttl != DefaultTicketTTL {
		t.Fatalf("expected default TTL %v, got %v", DefaultTicketTTL, ts.ttl)
	}
	ts.nowFn = func() time.Time { return curTime }

	// Issue and consume once.
	tok, err := ts.Issue(42, "HeroiUm")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}
	if ts.Len() != 1 {
		t.Fatalf("expected 1 active ticket, got %d", ts.Len())
	}

	got, ok := ts.Consume(tok)
	if !ok {
		t.Fatalf("expected first Consume to succeed")
	}
	if got.AccountID != 42 || got.CharName != "HeroiUm" || got.Token != tok {
		t.Fatalf("unexpected consumed ticket: %+v", got)
	}
	if ts.Len() != 0 {
		t.Fatalf("expected 0 active tickets after consume, got %d", ts.Len())
	}

	// Second consume must fail (single-use).
	if _, ok := ts.Consume(tok); ok {
		t.Fatalf("expected second Consume of same ticket to fail")
	}

	// Empty / malformed / unknown tickets must fail.
	if _, ok := ts.Consume(""); ok {
		t.Fatalf("expected empty ticket to fail")
	}
	if _, ok := ts.Consume("short"); ok {
		t.Fatalf("expected short ticket to fail")
	}
	if _, ok := ts.Consume(strings.Repeat("0", SessionTicketHexLen)); ok {
		t.Fatalf("expected unknown ticket to fail")
	}

	// Expiration test: issue t1 at t=0, advance 20s, issue t2 at t=20s, advance to t=30s -> t1 expired, t2 valid.
	t1, err := ts.Issue(1, "Char1")
	if err != nil {
		t.Fatalf("Issue t1 failed: %v", err)
	}
	curTime = baseTime.Add(20 * time.Second)
	t2, err := ts.Issue(2, "Char2")
	if err != nil {
		t.Fatalf("Issue t2 failed: %v", err)
	}

	curTime = baseTime.Add(30 * time.Second)
	if pruned := ts.PruneExpired(); pruned != 1 {
		t.Fatalf("expected 1 pruned expired ticket, got %d", pruned)
	}
	if _, ok := ts.Consume(t1); ok {
		t.Fatalf("expected expired ticket t1 to be rejected")
	}
	if got2, ok := ts.Consume(t2); !ok || got2.AccountID != 2 || got2.CharName != "Char2" {
		t.Fatalf("expected valid ticket t2 to succeed, got ok=%v entry=%+v", ok, got2)
	}
}

func TestTicketStoreConcurrentSingleUse(t *testing.T) {
	ts := NewTicketStore(5 * time.Second)
	tok, err := ts.Issue(7, "RaceChar")
	if err != nil {
		t.Fatalf("Issue failed: %v", err)
	}

	const workers = 32
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-start
			// Also interleave Issue calls to exercise map concurrency under -race.
			if id%4 == 0 {
				if extra, err := ts.Issue(100+id, "Extra"); err == nil {
					_, _ = ts.Consume(extra)
				}
			}
			if _, ok := ts.Consume(tok); ok {
				wins.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 {
		t.Fatalf("expected exactly 1 goroutine to consume single-use ticket, got %d", wins.Load())
	}
}
