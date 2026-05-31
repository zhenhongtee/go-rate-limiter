package limiter

import (
	"sync"
	"time"
)

type SlidingWindowLimiter struct {
	mu    sync.Mutex
	state map[string][]time.Time
}

func NewSlidingWindowLimiter() *SlidingWindowLimiter {
	return &SlidingWindowLimiter{state: make(map[string][]time.Time)}
}

func (l *SlidingWindowLimiter) Allow(key string, rule Rule, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := now.Add(-rule.Window)
	events := l.state[key]
	firstLive := 0
	for firstLive < len(events) && !events[firstLive].After(cutoff) {
		firstLive++
	}
	events = events[firstLive:]

	allowed := len(events) < rule.Limit
	if allowed {
		events = append(events, now)
	}
	l.state[key] = events

	resetAt := now.Add(rule.Window)
	retryAfter := time.Duration(0)
	if !allowed && len(events) > 0 {
		resetAt = events[0].Add(rule.Window)
		retryAfter = retryAfterDuration(resetAt.Sub(now))
	}

	remaining := rule.Limit - len(events)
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
