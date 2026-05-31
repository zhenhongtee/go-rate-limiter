package limiter

import (
	"math"
	"sync"
	"time"
)

type leakyBucketState struct {
	water      float64
	lastLeaked time.Time
}

type LeakyBucketLimiter struct {
	mu    sync.Mutex
	state map[string]leakyBucketState
}

func NewLeakyBucketLimiter() *LeakyBucketLimiter {
	return &LeakyBucketLimiter{state: make(map[string]leakyBucketState)}
}

func (l *LeakyBucketLimiter) Allow(key string, rule Rule, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()

	capacity := float64(rule.Burst)
	leakPerSecond := float64(rule.Limit) / rule.Window.Seconds()
	state := l.state[key]
	if state.lastLeaked.IsZero() {
		state = leakyBucketState{lastLeaked: now}
	}

	elapsed := now.Sub(state.lastLeaked).Seconds()
	if elapsed > 0 {
		state.water = math.Max(0, state.water-elapsed*leakPerSecond)
		state.lastLeaked = now
	}

	allowed := state.water+1 <= capacity
	if allowed {
		state.water++
	}
	l.state[key] = state

	retryAfter := time.Duration(0)
	if !allowed {
		retryAfter = time.Duration((state.water+1-capacity)/leakPerSecond*float64(time.Second) + 0.5)
	}

	remaining := int(math.Floor(capacity - state.water))
	if remaining < 0 {
		remaining = 0
	}

	return Decision{
		Allowed:    allowed,
		Remaining:  remaining,
		RetryAfter: retryAfterDuration(retryAfter),
		ResetAt:    now.Add(retryAfterDuration(retryAfter)),
		Algorithm:  rule.Algorithm,
		Limit:      rule.Limit,
	}
}
