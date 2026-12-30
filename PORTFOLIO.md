# go-rate-limiter

A local HTTP rate-limiting service in Go — four classic algorithms
(fixed window, sliding window log, token bucket, leaky bucket) behind
one `Limiter` interface, an in-memory store, a decision API with
`X-RateLimit-*` headers, a browser demo page, and a concurrent load
generator. ~950 lines, standard library only.

Rate limiting looks trivial until you try to get the edges right —
window boundaries, bursts at the seam, what `Retry-After` should even
mean per algorithm. I wanted the algorithms themselves rather than a
wrapper around someone else's library, so I implemented all four and made
them comparable behind the same `Decision` shape.

## How it fits together

```mermaid
flowchart LR
    subgraph Service["rate-limiter (:8080)"]
        direction TB
        API["HTTP API<br/>/check · /limited · /healthz"]
        SVC["Service<br/>normalize rule → dispatch"]
        LIM["Limiter interface<br/>Allow(key, rule, now)"]
        FW["Fixed window"]
        SW["Sliding window log"]
        TB["Token bucket"]
        LB["Leaky bucket"]
        STORE[("in-memory store<br/>mutex-guarded")]
        API --> SVC --> LIM
        LIM --> FW & SW & TB & LB
        FW & SW & TB & LB --> STORE
    end

    LG["cmd/loadgen<br/>concurrent client"] --> API
```

`Allow` takes `now` as a parameter instead of reading the clock itself —
that's what makes the window-boundary tests deterministic instead of
timing-dependent. `NormalizeRule` fills in defaults (`burst = limit` when
unset) and rejects non-positive limits before any state is touched. Each
algorithm keeps its own per-key map under a `sync.Mutex`; `go test -race`
is clean and `cmd/loadgen` hammers `/limited` from N goroutines to prove
the counters hold up under contention.

The HTTP layer is deliberately thin: `POST /check` takes a JSON rule and
returns the raw `Decision`, `GET /limited` is the same decision wired to
a real status code — `200` plus `X-RateLimit-*` headers when allowed,
`429` plus `Retry-After` when denied. The browser demo at `/` fires all
four algorithms side by side so you can watch fixed window's boundary
burst vs. token bucket's smooth refill.

## What I traded away

- In-memory `sync.Mutex` store, keyed by client key only — no eviction,
  no TTL, single process. The rule isn't part of the key either, so two
  callers sharing a key and algorithm share a bucket even with different
  limits. Redis + atomic Lua is the intended swap; the `Decision`
  contract stays the same.
- Leaky bucket has no queue — it's a drop-on-overflow meter, which makes
  it functionally close to token bucket here. A real leaky bucket would
  smooth the *departure* rate instead of rejecting bursts; that's a
  different (and arguably more useful) algorithm.
- Sliding window log stores every request timestamp per key — precise,
  but memory grows with request rate. Fixed window is O(1) and lets you
  burst 2× at the boundary; that's the trade the table below is about.
- No HTTP handler tests yet — the algorithms are covered, including
  boundary cases, but `/check` and `/limited` header/status behavior is
  only verified by hand.

## Does it actually work?

```text
go test ./...        # algorithm + concurrency tests
go test -race ./...  # clean
go vet ./...         # clean
```

Verified 2026-12-29 (Go 1.22.2, macOS arm64):

```text
GET /limited (limit=3) x4 -> 200 200 200 429
GET /limited (limit=1, 2nd request) -> 429, Retry-After: 10, X-RateLimit-Remaining: 0
loadgen: algorithm=fixed_window requests=12 concurrency=3 limit=5 window=5s
         allowed=5 denied=7 failed=0 status_counts=map[200:5 429:7]
```

## What's missing

A real store (Redis via Lua scripts), middleware or sidecar integration
— the load balancer project is the obvious consumer — benchmarks,
allowed/denied metrics, and handler tests. If I were continuing this,
the Redis swap comes first since it's the whole point of the
`Limiter`/`Decision` split, then wiring `/check` into
rust-load-balancer as a per-request gate.
