package limiter

import (
	"sync"
	"testing"
	"time"
)

func TestFixedWindowAllowsLimitThenResets(t *testing.T) {
	l := NewFixedWindowLimiter()
	rule := Rule{Algorithm: FixedWindow, Limit: 2, Window: time.Second}
	now := time.Unix(100, 0)

	if !l.Allow("a", rule, now).Allowed {
		t.Fatal("first request should be allowed")
	}
	if !l.Allow("a", rule, now.Add(100*time.Millisecond)).Allowed {
		t.Fatal("second request should be allowed")
	}
	if l.Allow("a", rule, now.Add(200*time.Millisecond)).Allowed {
		t.Fatal("third request should be denied")
	}
	if !l.Allow("a", rule, now.Add(time.Second)).Allowed {
		t.Fatal("request in next window should be allowed")
	}
}

func TestSlidingWindowExpiresOldEvents(t *testing.T) {
	l := NewSlidingWindowLimiter()
	rule := Rule{Algorithm: SlidingWindow, Limit: 2, Window: time.Second}
	now := time.Unix(100, 0)

	l.Allow("a", rule, now)
	l.Allow("a", rule, now.Add(100*time.Millisecond))

	if l.Allow("a", rule, now.Add(500*time.Millisecond)).Allowed {
		t.Fatal("request within full sliding window should be denied")
	}
	if !l.Allow("a", rule, now.Add(1100*time.Millisecond)).Allowed {
		t.Fatal("request after oldest event expires should be allowed")
	}
}

func TestTokenBucketRefills(t *testing.T) {
	l := NewTokenBucketLimiter()
	rule := Rule{Algorithm: TokenBucket, Limit: 2, Window: time.Second, Burst: 2}
	now := time.Unix(100, 0)

	if !l.Allow("a", rule, now).Allowed || !l.Allow("a", rule, now).Allowed {
		t.Fatal("initial burst should be allowed")
	}
	if l.Allow("a", rule, now).Allowed {
		t.Fatal("empty bucket should deny")
	}
	if !l.Allow("a", rule, now.Add(500*time.Millisecond)).Allowed {
		t.Fatal("half-second refill at 2/s should allow one request")
	}
}

func TestLeakyBucketLeaksOverTime(t *testing.T) {
	l := NewLeakyBucketLimiter()
	rule := Rule{Algorithm: LeakyBucket, Limit: 2, Window: time.Second, Burst: 2}
	now := time.Unix(100, 0)

	if !l.Allow("a", rule, now).Allowed || !l.Allow("a", rule, now).Allowed {
		t.Fatal("bucket capacity should allow initial requests")
	}
	if l.Allow("a", rule, now).Allowed {
		t.Fatal("full bucket should deny")
	}
	if !l.Allow("a", rule, now.Add(500*time.Millisecond)).Allowed {
		t.Fatal("leak after half second at 2/s should allow one request")
	}
}

func TestConcurrentFixedWindowDoesNotOverAllow(t *testing.T) {
	service := NewService()
	rule := Rule{Algorithm: FixedWindow, Limit: 10, Window: time.Minute}
	now := time.Unix(100, 0)

	var allowed int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			decision, err := service.Allow("same-key", rule, now)
			if err != nil {
				t.Errorf("allow failed: %v", err)
				return
			}
			if decision.Allowed {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowed != rule.Limit {
		t.Fatalf("allowed = %d, want %d", allowed, rule.Limit)
	}
}
