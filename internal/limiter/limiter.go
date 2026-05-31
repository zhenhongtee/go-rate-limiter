package limiter

import (
	"errors"
	"time"
)

type Algorithm string

const (
	FixedWindow   Algorithm = "fixed_window"
	SlidingWindow Algorithm = "sliding_window"
	TokenBucket   Algorithm = "token_bucket"
	LeakyBucket   Algorithm = "leaky_bucket"
)

type Rule struct {
	Algorithm Algorithm
	Limit     int
	Window    time.Duration
	Burst     int
}

type Decision struct {
	Allowed    bool `json:"allowed"`
	Remaining  int  `json:"remaining"`
	RetryAfter time.Duration
	ResetAt    time.Time `json:"reset_at"`
	Algorithm  Algorithm `json:"algorithm"`
	Limit      int       `json:"limit"`
}

type Limiter interface {
	Allow(key string, rule Rule, now time.Time) Decision
}

func NormalizeRule(rule Rule) (Rule, error) {
	if rule.Limit <= 0 {
		return rule, errors.New("limit must be greater than zero")
	}
	if rule.Window <= 0 {
		return rule, errors.New("window must be greater than zero")
	}
	if rule.Burst <= 0 {
		rule.Burst = rule.Limit
	}
	return rule, nil
}

func retryAfterDuration(d time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	return d
}
