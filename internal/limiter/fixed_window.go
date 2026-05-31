package limiter

import (
	"sync"
	"time"
)

type fixedWindowState struct {
	windowStart time.Time
	count       int
}

type FixedWindowLimiter struct {
	mu    sync.Mutex
	state map[string]fixedWindowState
}

func NewFixedWindowLimiter() *FixedWindowLimiter {
	return &FixedWindowLimiter{state: make(map[string]fixedWindowState)}
}

func (l *FixedWindowLimiter) Allow(key string, rule Rule, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()

	state := l.state[key]
	if state.windowStart.IsZero() || now.Sub(state.windowStart) >= rule.Window {
		state = fixedWindowState{windowStart: now}
	}

	allowed := state.count < rule.Limit
	if allowed {
		state.count++
	}
	l.state[key] = state

	resetAt := state.windowStart.Add(rule.Window)
	retryAfter := time.Duration(0)
	if !allowed {
		retryAfter = retryAfterDuration(resetAt.Sub(now))
	}
	remaining := rule.Limit - state.count
	if remaining < 0 {
		remaining = 0
	}

	return Decision{
		Allowed:    allowed,
		Remaining:  remaining,
		RetryAfter: retryAfter,
		ResetAt:    resetAt,
		Algorithm:  rule.Algorithm,
		Limit:      rule.Limit,
	}
}
