package auth

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

var (
	benchAuthBoolSink bool
	benchAuthDurSink  time.Duration
)

func BenchmarkLoginRateLimiter_Allow(b *testing.B) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	rl := NewLoginRateLimiter(RateLimitConfig{
		MaxAttemptsPerIP:   DefaultMaxAttemptsPerIP,
		MaxAttemptsPerUser: DefaultMaxAttemptsPerUser,
		Window:             DefaultWindow,
		Lockout:            DefaultLockout,
		CleanupInterval:    time.Hour,
		Now:                func() time.Time { return now },
	})

	const numClients = 64
	ips := make([]string, numClients)
	users := make([]string, numClients)
	for i := 0; i < numClients; i++ {
		ips[i] = fmt.Sprintf("192.168.10.%d:54%03d", (i%200)+1, i)
		users[i] = fmt.Sprintf("Player_%03d", i)
		// Seed half of the buckets with realistic prior failures below lockout threshold.
		if i%2 == 0 {
			rl.RecordFailure(ips[i], users[i])
			rl.RecordFailure(ips[i], users[i])
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	var ok bool
	var retry time.Duration
	for i := 0; i < b.N; i++ {
		idx := i & (numClients - 1)
		ok, retry = rl.Allow(ips[idx], users[idx])
	}
	benchAuthBoolSink = ok
	benchAuthDurSink = retry
}

func BenchmarkLoginRateLimiter_Parallel(b *testing.B) {
	base := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	rl := NewLoginRateLimiter(RateLimitConfig{
		MaxAttemptsPerIP:   DefaultMaxAttemptsPerIP,
		MaxAttemptsPerUser: DefaultMaxAttemptsPerUser,
		Window:             DefaultWindow,
		Lockout:            DefaultLockout,
		CleanupInterval:    time.Hour,
		Now:                func() time.Time { return base },
	})

	const numClients = 256
	ips := make([]string, numClients)
	users := make([]string, numClients)
	for i := 0; i < numClients; i++ {
		ips[i] = fmt.Sprintf("10.0.%d.%d:42000", i/64, (i%64)+1)
		users[i] = fmt.Sprintf("Hero_%03d", i)
		if i%4 == 0 {
			rl.RecordFailure(ips[i], users[i])
		}
	}

	var workerSeq atomic.Int64
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		wid := int(workerSeq.Add(1) - 1)
		i := wid * 17
		for pb.Next() {
			idx := i & (numClients - 1)
			i++
			ok, _ := rl.Allow(ips[idx], users[idx])
			if !ok && idx%8 == 0 {
				rl.RecordSuccess(ips[idx], users[idx])
			}
		}
	})
}
