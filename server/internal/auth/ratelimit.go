package auth

import (
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultMaxAttemptsPerIP is the maximum failed login attempts allowed per IP within DefaultWindow.
	DefaultMaxAttemptsPerIP = 30
	// DefaultMaxAttemptsPerUser is the maximum failed login attempts allowed per username within DefaultWindow.
	DefaultMaxAttemptsPerUser = 10
	// DefaultWindow is the sliding window duration for counting failed login attempts.
	DefaultWindow = time.Minute
	// DefaultLockout is the cooldown duration enforced once a bucket exceeds its failure threshold.
	DefaultLockout = 30 * time.Second

	rateLimiterShards = 64
	rateLimiterMask   = rateLimiterShards - 1
)

// RateLimitConfig configures a LoginRateLimiter. Zero or negative values fall back to safe defaults.
type RateLimitConfig struct {
	MaxAttemptsPerIP   int
	MaxAttemptsPerUser int
	Window             time.Duration
	Lockout            time.Duration
	CleanupInterval    time.Duration
	Now                func() time.Time
}

type rateBucket struct {
	failures    []time.Time
	lockedUntil time.Time
	lastSeen    time.Time
}

type rateShard struct {
	mu sync.RWMutex
	m  map[string]*rateBucket
	_  [24]byte // cache-line padding to prevent false sharing across shards
}

// LoginRateLimiter provides thread-safe sliding-window + lockout rate limiting per IP
// and per normalized lowercase username to protect Argon2i VerifyPassword from brute-force/DoS.
// Expired entries are cleaned up lazily without spawning background goroutines (zero goroutine leaks).
type LoginRateLimiter struct {
	maxAttemptsPerIP   int
	maxAttemptsPerUser int
	window             time.Duration
	lockout            time.Duration
	cleanupInterval    time.Duration
	nowFn              func() time.Time
	lastCleanupNano    atomic.Int64
	ipShards           [rateLimiterShards]rateShard
	userShards         [rateLimiterShards]rateShard
}

// NewLoginRateLimiter constructs a LoginRateLimiter applying defaults for any unset config fields.
func NewLoginRateLimiter(cfg RateLimitConfig) *LoginRateLimiter {
	maxIP := cfg.MaxAttemptsPerIP
	if maxIP <= 0 {
		maxIP = DefaultMaxAttemptsPerIP
	}
	maxUser := cfg.MaxAttemptsPerUser
	if maxUser <= 0 {
		maxUser = DefaultMaxAttemptsPerUser
	}
	window := cfg.Window
	if window <= 0 {
		window = DefaultWindow
	}
	lockout := cfg.Lockout
	if lockout <= 0 {
		lockout = DefaultLockout
	}
	cleanupInterval := cfg.CleanupInterval
	if cleanupInterval <= 0 {
		cleanupInterval = window
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	rl := &LoginRateLimiter{
		maxAttemptsPerIP:   maxIP,
		maxAttemptsPerUser: maxUser,
		window:             window,
		lockout:            lockout,
		cleanupInterval:    cleanupInterval,
		nowFn:              nowFn,
	}
	rl.lastCleanupNano.Store(nowFn().UnixNano())
	for i := range rl.ipShards {
		rl.ipShards[i].m = make(map[string]*rateBucket)
		rl.userShards[i].m = make(map[string]*rateBucket)
	}
	return rl
}

// Allow checks whether a login attempt for (ip, username) may proceed BEFORE executing Argon2i VerifyPassword.
// Returns (true, 0) if allowed, or (false, retryAfter) if rate-limited or locked out.
func (l *LoginRateLimiter) Allow(ip, username string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}

	var ipBuf [64]byte
	ipStr, ipBytes, ipUseBytes := normalizeRateLimitIPBuf(ip, &ipBuf)

	var userBuf [64]byte
	userStr, userBytes, userUseBytes := normalizeRateLimitUserBuf(username, &userBuf)

	now := l.nowFn()
	l.maybeCleanup(now)

	var maxRetry time.Duration
	blocked := false

	if ipUseBytes {
		if len(ipBytes) > 0 {
			sh := &l.ipShards[fnv1aBytes(ipBytes)&rateLimiterMask]
			if retry, ok := l.checkShardBytes(sh, ipBytes, l.maxAttemptsPerIP, now); !ok {
				blocked = true
				if retry > maxRetry {
					maxRetry = retry
				}
			}
		}
	} else if ipStr != "" {
		sh := &l.ipShards[fnv1aString(ipStr)&rateLimiterMask]
		if retry, ok := l.checkShardString(sh, ipStr, l.maxAttemptsPerIP, now); !ok {
			blocked = true
			if retry > maxRetry {
				maxRetry = retry
			}
		}
	}

	if userUseBytes {
		if len(userBytes) > 0 {
			sh := &l.userShards[fnv1aBytes(userBytes)&rateLimiterMask]
			if retry, ok := l.checkShardBytes(sh, userBytes, l.maxAttemptsPerUser, now); !ok {
				blocked = true
				if retry > maxRetry {
					maxRetry = retry
				}
			}
		}
	} else if userStr != "" {
		sh := &l.userShards[fnv1aString(userStr)&rateLimiterMask]
		if retry, ok := l.checkShardString(sh, userStr, l.maxAttemptsPerUser, now); !ok {
			blocked = true
			if retry > maxRetry {
				maxRetry = retry
			}
		}
	}

	if blocked {
		if maxRetry <= 0 {
			maxRetry = time.Millisecond
		}
		return false, maxRetry
	}
	return true, 0
}

// RecordFailure records a failed authentication attempt for (ip, username) and activates lockout
// if either bucket has reached its configured sliding-window limit.
func (l *LoginRateLimiter) RecordFailure(ip, username string) {
	if l == nil {
		return
	}

	normIP := normalizeRateLimitIP(ip)
	normUser := normalizeRateLimitUser(username)

	now := l.nowFn()
	l.maybeCleanup(now)

	if normIP != "" {
		sh := &l.ipShards[fnv1aString(normIP)&rateLimiterMask]
		sh.mu.Lock()
		l.recordBucketFailureLocked(sh.m, normIP, l.maxAttemptsPerIP, now)
		sh.mu.Unlock()
	}
	if normUser != "" {
		sh := &l.userShards[fnv1aString(normUser)&rateLimiterMask]
		sh.mu.Lock()
		l.recordBucketFailureLocked(sh.m, normUser, l.maxAttemptsPerUser, now)
		sh.mu.Unlock()
	}
}

// RecordSuccess clears failure history and lockout for the authenticated username
// so legitimate users are never penalized after isolated typos, while preserving
// IP-level abuse tracking against credential stuffing across other accounts.
func (l *LoginRateLimiter) RecordSuccess(ip, username string) {
	if l == nil {
		return
	}

	var userBuf [64]byte
	userStr, userBytes, userUseBytes := normalizeRateLimitUserBuf(username, &userBuf)

	now := l.nowFn()
	l.maybeCleanup(now)

	if userUseBytes {
		if len(userBytes) > 0 {
			sh := &l.userShards[fnv1aBytes(userBytes)&rateLimiterMask]
			sh.mu.Lock()
			delete(sh.m, string(userBytes))
			sh.mu.Unlock()
		}
		return
	}
	if userStr != "" {
		sh := &l.userShards[fnv1aString(userStr)&rateLimiterMask]
		sh.mu.Lock()
		delete(sh.m, userStr)
		sh.mu.Unlock()
	}
}

// PruneExpired removes all stale IP and username buckets and returns the number of entries removed.
func (l *LoginRateLimiter) PruneExpired() int {
	if l == nil {
		return 0
	}
	now := l.nowFn()
	l.lastCleanupNano.Store(now.UnixNano())
	return l.pruneAllShards(now)
}

// BucketCounts returns the current number of tracked IP and username buckets (useful for metrics/tests).
func (l *LoginRateLimiter) BucketCounts() (ipBuckets, userBuckets int) {
	if l == nil {
		return 0, 0
	}
	for i := range l.ipShards {
		l.ipShards[i].mu.RLock()
		ipBuckets += len(l.ipShards[i].m)
		l.ipShards[i].mu.RUnlock()
	}
	for i := range l.userShards {
		l.userShards[i].mu.RLock()
		userBuckets += len(l.userShards[i].m)
		l.userShards[i].mu.RUnlock()
	}
	return ipBuckets, userBuckets
}

func (l *LoginRateLimiter) checkShardString(sh *rateShard, key string, limit int, now time.Time) (time.Duration, bool) {
	sh.mu.RLock()
	b, ok := sh.m[key]
	if !ok {
		sh.mu.RUnlock()
		return 0, true
	}
	if now.Before(b.lockedUntil) {
		retry := b.lockedUntil.Sub(now)
		sh.mu.RUnlock()
		return retry, false
	}
	cutoff := now.Add(-l.window)
	if len(b.failures) > 0 && b.failures[0].After(cutoff) {
		if len(b.failures) >= limit {
			retry := b.failures[0].Add(l.window).Sub(now)
			if retry <= 0 {
				retry = l.lockout
			}
			sh.mu.RUnlock()
			return retry, false
		}
		sh.mu.RUnlock()
		return 0, true
	}
	sh.mu.RUnlock()

	// Slow path: bucket has expired timestamps or is empty and ready for eager eviction.
	sh.mu.Lock()
	retry, allowed := l.checkBucketLocked(sh.m, key, limit, now)
	sh.mu.Unlock()
	return retry, allowed
}

func (l *LoginRateLimiter) checkShardBytes(sh *rateShard, key []byte, limit int, now time.Time) (time.Duration, bool) {
	sh.mu.RLock()
	b, ok := sh.m[string(key)]
	if !ok {
		sh.mu.RUnlock()
		return 0, true
	}
	if now.Before(b.lockedUntil) {
		retry := b.lockedUntil.Sub(now)
		sh.mu.RUnlock()
		return retry, false
	}
	cutoff := now.Add(-l.window)
	if len(b.failures) > 0 && b.failures[0].After(cutoff) {
		if len(b.failures) >= limit {
			retry := b.failures[0].Add(l.window).Sub(now)
			if retry <= 0 {
				retry = l.lockout
			}
			sh.mu.RUnlock()
			return retry, false
		}
		sh.mu.RUnlock()
		return 0, true
	}
	sh.mu.RUnlock()

	// Slow path: bucket has expired timestamps or is empty and ready for eager eviction.
	sh.mu.Lock()
	retry, allowed := l.checkBucketLocked(sh.m, string(key), limit, now)
	sh.mu.Unlock()
	return retry, allowed
}

func (l *LoginRateLimiter) checkBucketLocked(m map[string]*rateBucket, key string, limit int, now time.Time) (time.Duration, bool) {
	b, ok := m[key]
	if !ok {
		return 0, true
	}

	// Active lockout takes precedence.
	if now.Before(b.lockedUntil) {
		return b.lockedUntil.Sub(now), false
	}

	// Prune timestamps outside the sliding window.
	cutoff := now.Add(-l.window)
	b.failures = pruneTimestamps(b.failures, cutoff)

	if len(b.failures) >= limit {
		retry := b.failures[0].Add(l.window).Sub(now)
		if retry <= 0 {
			retry = l.lockout
		}
		return retry, false
	}

	// If lockout has expired and no recent failures remain, reclaim entry eagerly.
	if len(b.failures) == 0 && !now.Before(b.lockedUntil) {
		delete(m, key)
	}
	return 0, true
}

func (l *LoginRateLimiter) recordBucketFailureLocked(m map[string]*rateBucket, key string, limit int, now time.Time) {
	b, ok := m[key]
	if !ok {
		b = &rateBucket{}
		m[key] = b
	}
	cutoff := now.Add(-l.window)
	b.failures = pruneTimestamps(b.failures, cutoff)
	b.failures = append(b.failures, now)
	b.lastSeen = now
	if len(b.failures) >= limit {
		until := now.Add(l.lockout)
		if until.After(b.lockedUntil) {
			b.lockedUntil = until
		}
	}
}

func (l *LoginRateLimiter) maybeCleanup(now time.Time) {
	nowNano := now.UnixNano()
	last := l.lastCleanupNano.Load()
	if nowNano-last < int64(l.cleanupInterval) {
		return
	}
	if !l.lastCleanupNano.CompareAndSwap(last, nowNano) {
		return
	}
	l.pruneAllShards(now)
}

func (l *LoginRateLimiter) pruneAllShards(now time.Time) int {
	removed := 0
	for i := range l.ipShards {
		sh := &l.ipShards[i]
		sh.mu.Lock()
		if len(sh.m) > 0 {
			removed += l.pruneMapLocked(sh.m, now)
		}
		sh.mu.Unlock()
	}
	for i := range l.userShards {
		sh := &l.userShards[i]
		sh.mu.Lock()
		if len(sh.m) > 0 {
			removed += l.pruneMapLocked(sh.m, now)
		}
		sh.mu.Unlock()
	}
	return removed
}

func (l *LoginRateLimiter) pruneMapLocked(m map[string]*rateBucket, now time.Time) int {
	cutoff := now.Add(-l.window)
	removed := 0
	for k, b := range m {
		b.failures = pruneTimestamps(b.failures, cutoff)
		if len(b.failures) == 0 && !now.Before(b.lockedUntil) {
			delete(m, k)
			removed++
		}
	}
	return removed
}

func pruneTimestamps(ts []time.Time, cutoff time.Time) []time.Time {
	if len(ts) == 0 {
		return ts
	}
	idx := 0
	for idx < len(ts) && !ts[idx].After(cutoff) {
		idx++
	}
	if idx == 0 {
		return ts
	}
	if idx == len(ts) {
		return ts[:0]
	}
	copy(ts, ts[idx:])
	return ts[:len(ts)-idx]
}

func fnv1aString(s string) uint64 {
	var h uint64 = 14695981039346656037
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= 1099511628211
	}
	return h
}

func fnv1aBytes(b []byte) uint64 {
	var h uint64 = 14695981039346656037
	for _, c := range b {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return h
}

func trimASCIISpace(s string) (string, bool) {
	start := 0
	end := len(s)
	for start < end {
		c := s[start]
		if c >= 0x80 {
			return s, false
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			start++
			continue
		}
		break
	}
	for end > start {
		c := s[end-1]
		if c >= 0x80 {
			return s, false
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			end--
			continue
		}
		break
	}
	return s[start:end], true
}

func normalizeLowerASCIIBuf(s string, buf *[64]byte) (string, []byte, bool) {
	trimmed, asciiEdge := trimASCIISpace(s)
	if !asciiEdge {
		return strings.ToLower(strings.TrimSpace(s)), nil, false
	}
	if len(trimmed) == 0 {
		return "", nil, false
	}
	hasUpper := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c >= 0x80 {
			return strings.ToLower(strings.TrimSpace(s)), nil, false
		}
		if c >= 'A' && c <= 'Z' {
			hasUpper = true
		}
	}
	if !hasUpper {
		return trimmed, nil, false
	}
	if len(trimmed) <= len(buf) {
		for i := 0; i < len(trimmed); i++ {
			c := trimmed[i]
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			buf[i] = c
		}
		return "", buf[:len(trimmed)], true
	}
	return strings.ToLower(trimmed), nil, false
}

func normalizeRateLimitUserBuf(username string, buf *[64]byte) (string, []byte, bool) {
	return normalizeLowerASCIIBuf(username, buf)
}

func normalizeRateLimitIPBuf(ip string, buf *[64]byte) (string, []byte, bool) {
	trimmed, asciiEdge := trimASCIISpace(ip)
	if !asciiEdge {
		return normalizeRateLimitIP(ip), nil, false
	}
	if len(trimmed) == 0 {
		return "", nil, false
	}

	// Fast path for IPv4 / hostnames with optional single ":port" (avoids net.SplitHostPort).
	firstColon := -1
	multiColon := false
	hasBracket := false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == '[' || c == ']' {
			hasBracket = true
			break
		}
		if c == ':' {
			if firstColon == -1 {
				firstColon = i
			} else {
				multiColon = true
				break
			}
		}
	}
	if hasBracket {
		if host, _, err := net.SplitHostPort(trimmed); err == nil && host != "" {
			trimmed = host
		}
	} else if firstColon > 0 && !multiColon {
		trimmed = trimmed[:firstColon]
	}

	return normalizeLowerASCIIBuf(trimmed, buf)
}

func normalizeRateLimitUser(username string) string {
	var buf [64]byte
	s, b, useBytes := normalizeRateLimitUserBuf(username, &buf)
	if useBytes {
		return string(b)
	}
	return s
}

func normalizeRateLimitIP(ip string) string {
	var buf [64]byte
	s, b, useBytes := normalizeRateLimitIPBuf(ip, &buf)
	if useBytes {
		return string(b)
	}
	return s
}
