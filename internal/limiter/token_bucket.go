package limiter

import (
	"math"
	"sync"
	"time"
)

type tokenBucketState struct {
	tokens     float64
	lastRefill time.Time
}

type TokenBucketLimiter struct {
	mu    sync.Mutex
	state map[string]tokenBucketState
}

func NewTokenBucketLimiter() *TokenBucketLimiter {
	return &TokenBucketLimiter{state: make(map[string]tokenBucketState)}
}

func (l *TokenBucketLimiter) Allow(key string, rule Rule, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()

	capacity := float64(rule.Burst)
	refillPerSecond := float64(rule.Limit) / rule.Window.Seconds()
	state := l.state[key]
	if state.lastRefill.IsZero() {
		state = tokenBucketState{tokens: capacity, lastRefill: now}
	}

	elapsed := now.Sub(state.lastRefill).Seconds()
	if elapsed > 0 {
		state.tokens = math.Min(capacity, state.tokens+elapsed*refillPerSecond)
		state.lastRefill = now
	}

	allowed := state.tokens >= 1
	if allowed {
		state.tokens--
	}
	l.state[key] = state

	retryAfter := time.Duration(0)
	if !allowed {
		retryAfter = time.Duration((1-state.tokens)/refillPerSecond*float64(time.Second) + 0.5)
	}

	return Decision{
		Allowed:    allowed,
		Remaining:  int(math.Floor(state.tokens)),
		RetryAfter: retryAfterDuration(retryAfter),
		ResetAt:    now.Add(retryAfterDuration(retryAfter)),
		Algorithm:  rule.Algorithm,
		Limit:      rule.Limit,
	}
}
