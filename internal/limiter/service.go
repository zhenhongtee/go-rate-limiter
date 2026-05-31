package limiter

import (
	"fmt"
	"time"
)

type Service struct {
	fixed   *FixedWindowLimiter
	sliding *SlidingWindowLimiter
	token   *TokenBucketLimiter
	leaky   *LeakyBucketLimiter
}

func NewService() *Service {
	return &Service{
		fixed:   NewFixedWindowLimiter(),
		sliding: NewSlidingWindowLimiter(),
		token:   NewTokenBucketLimiter(),
		leaky:   NewLeakyBucketLimiter(),
	}
}

func (s *Service) Allow(key string, rule Rule, now time.Time) (Decision, error) {
	rule, err := NormalizeRule(rule)
	if err != nil {
		return Decision{}, err
	}

	switch rule.Algorithm {
	case FixedWindow:
		return s.fixed.Allow(key, rule, now), nil
	case SlidingWindow:
		return s.sliding.Allow(key, rule, now), nil
	case TokenBucket:
		return s.token.Allow(key, rule, now), nil
	case LeakyBucket:
		return s.leaky.Allow(key, rule, now), nil
	default:
		return Decision{}, fmt.Errorf("unsupported algorithm %q", rule.Algorithm)
	}
}
