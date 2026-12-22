package auth

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoginRateLimiterDefaultsAndUserLockout(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	rl := NewLoginRateLimiter(RateLimitConfig{
		Now: func() time.Time { return now },
	})

	if rl.maxAttemptsPerIP != DefaultMaxAttemptsPerIP {
		t.Fatalf("expected DefaultMaxAttemptsPerIP=%d, got %d", DefaultMaxAttemptsPerIP, rl.maxAttemptsPerIP)
	}
	if rl.maxAttemptsPerUser != DefaultMaxAttemptsPerUser {
		t.Fatalf("expected DefaultMaxAttemptsPerUser=%d, got %d", DefaultMaxAttemptsPerUser, rl.maxAttemptsPerUser)
	}
	if rl.window != DefaultWindow {
		t.Fatalf("expected DefaultWindow=%v, got %v", DefaultWindow, rl.window)
	}
	if rl.lockout != DefaultLockout {
		t.Fatalf("expected DefaultLockout=%v, got %v", DefaultLockout, rl.lockout)
	}

	// Up to DefaultMaxAttemptsPerUser-1 failures remain allowed.
	for i := 0; i < DefaultMaxAttemptsPerUser-1; i++ {
		allowed, retry := rl.Allow("10.0.0.1:45000", "HeroUser")
		if !allowed || retry != 0 {
			t.Fatalf("attempt %d should be allowed, got allowed=%v retry=%v", i, allowed, retry)
		}
		rl.RecordFailure("10.0.0.1:45000", "HeroUser")
	}

	// 10th failure triggers user lockout.
	rl.RecordFailure("10.0.0.1:45001", "  herouser  ") // case-insensitive + whitespace + different port on same IP

	allowed, retry := rl.Allow("10.0.0.2", "HEROUSER")
	if allowed {
		t.Fatalf("expected username to be locked out across IPs after %d failures", DefaultMaxAttemptsPerUser)
	}
	if retry != DefaultLockout {
		t.Fatalf("expected retryAfter=%v, got %v", DefaultLockout, retry)
	}

	// Another user from another IP is unaffected.
	if ok, r := rl.Allow("10.0.0.2", "other_player"); !ok || r != 0 {
		t.Fatalf("unrelated user should be allowed, got ok=%v retry=%v", ok, r)
	}

	// Advance half lockout -> still blocked with remaining duration.
	now = now.Add(10 * time.Second)
	allowed, retry = rl.Allow("10.0.0.2", "herouser")
	if allowed || retry != 20*time.Second {
		t.Fatalf("expected still locked with 20s remaining, got allowed=%v retry=%v", allowed, retry)
	}

	// Advance past full sliding window -> allowed again.
	now = now.Add(51 * time.Second)
	allowed, retry = rl.Allow("10.0.0.2", "herouser")
	if !allowed || retry != 0 {
		t.Fatalf("expected allowed after window+lockout expired, got allowed=%v retry=%v", allowed, retry)
	}
}

func TestLoginRateLimiterIPDoSProtectionAndSuccessReset(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	rl := NewLoginRateLimiter(RateLimitConfig{
		MaxAttemptsPerIP:   5,
		MaxAttemptsPerUser: 3,
		Window:             time.Minute,
		Lockout:            20 * time.Second,
		Now:                func() time.Time { return now },
	})

	// Legitimate user fails twice, then succeeds -> user counter resets.
	rl.RecordFailure("192.168.1.50:1111", "Alice")
	rl.RecordFailure("192.168.1.50:2222", "alice")
	rl.RecordSuccess("192.168.1.50:3333", "ALICE")

	// Alice can fail 2 more times from another IP without triggering user lockout (limit=3).
	rl.RecordFailure("192.168.1.99", "alice")
	rl.RecordFailure("192.168.1.99", "alice")
	if ok, _ := rl.Allow("192.168.1.99", "alice"); !ok {
		t.Fatalf("expected alice to still be allowed after RecordSuccess reset")
	}

	// Credential stuffing from 192.168.1.50 across distinct users still hits IP limit (already had 2 failures, add 3 more = 5).
	for i := 0; i < 3; i++ {
		rl.RecordFailure("192.168.1.50:9999", fmt.Sprintf("victim_%d", i))
	}

	// IP is now blocked even for a brand-new username BEFORE Argon2i VerifyPassword runs.
	allowed, retry := rl.Allow("192.168.1.50:5555", "fresh_user")
	if allowed {
		t.Fatalf("expected IP 192.168.1.50 to be blocked after reaching MaxAttemptsPerIP")
	}
	if retry != 20*time.Second {
		t.Fatalf("expected lockout retryAfter=20s, got %v", retry)
	}

	// Verify Argon2i gate pattern: VerifyPassword is NOT invoked when Allow returns false.
	verifyCalls := 0
	attemptLogin := func(ip, user, pass, salt, hash string) bool {
		if ok, _ := rl.Allow(ip, user); !ok {
			return false
		}
		verifyCalls++
		if !VerifyPassword(pass, salt, hash) {
			rl.RecordFailure(ip, user)
			return false
		}
		rl.RecordSuccess(ip, user)
		return true
	}

	salt := "rate-limit-test-salt"
	hash := HashPassword("correct", salt)
	for i := 0; i < 10; i++ {
		if attemptLogin("192.168.1.50", "victim_extra", "wrong", salt, hash) {
			t.Fatalf("blocked IP must not authenticate")
		}
	}
	if verifyCalls != 0 {
		t.Fatalf("expected 0 Argon2i VerifyPassword calls while IP is rate-limited, got %d", verifyCalls)
	}
}

func TestLoginRateLimiterPeriodicCleanupNoLeak(t *testing.T) {
	now := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	rl := NewLoginRateLimiter(RateLimitConfig{
		MaxAttemptsPerIP:   30,
		MaxAttemptsPerUser: 10,
		Window:             time.Minute,
		Lockout:            30 * time.Second,
		CleanupInterval:    time.Minute,
		Now:                func() time.Time { return now },
	})

	for i := 0; i < 50; i++ {
		rl.RecordFailure(fmt.Sprintf("10.0.0.%d", i), fmt.Sprintf("user_%d", i))
	}
	ipN, userN := rl.BucketCounts()
	if ipN != 50 || userN != 50 {
		t.Fatalf("expected 50 IP and 50 user buckets, got ip=%d user=%d", ipN, userN)
	}

	// Advance past window+cleanupInterval and trigger a single Allow call.
	now = now.Add(2 * time.Minute)
	if ok, _ := rl.Allow("10.9.9.9", "clean_user"); !ok {
		t.Fatalf("expected clean user allowed")
	}

	ipN, userN = rl.BucketCounts()
	if ipN != 0 || userN != 0 {
		t.Fatalf("expected lazy cleanup to reclaim all expired buckets, got ip=%d user=%d", ipN, userN)
	}

	// Explicit PruneExpired also works cleanly.
	rl.RecordFailure("10.1.1.1", "temp")
	now = now.Add(2 * time.Minute)
	if pruned := rl.PruneExpired(); pruned != 2 {
		t.Fatalf("expected 2 pruned buckets, got %d", pruned)
	}
}

func TestLoginRateLimiterConcurrentRaceSafety(t *testing.T) {
	rl := NewLoginRateLimiter(RateLimitConfig{
		MaxAttemptsPerIP:   25,
		MaxAttemptsPerUser: 10,
		Window:             time.Minute,
		Lockout:            30 * time.Second,
	})

	var (
		wg      sync.WaitGroup
		blocked atomic.Int64
	)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			ip := fmt.Sprintf("10.10.0.%d:1234", id%4)
			user := fmt.Sprintf("player_%d", id%3)
			for i := 0; i < 40; i++ {
				ok, retry := rl.Allow(ip, user)
				if !ok {
					if retry <= 0 {
						t.Errorf("expected positive retryAfter when blocked")
					}
					blocked.Add(1)
					continue
				}
				if i%7 == 0 {
					rl.RecordSuccess(ip, user)
				} else {
					rl.RecordFailure(ip, user)
				}
			}
		}(g)
	}
	wg.Wait()

	if blocked.Load() == 0 {
		t.Fatalf("expected concurrent brute-force storm to trigger rate limiting")
	}
}
