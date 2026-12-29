# Go Rate Limiter — Portfolio Overview

A local HTTP rate-limiting service in Go implementing four classic algorithms —
fixed window, sliding window log, token bucket, and leaky bucket — behind a
single `Limiter` interface, with mutex-safe in-memory storage, an HTTP decision
API, rate-limit response headers, a demo endpoint, and a concurrent load
generator. Architecture is deliberately shaped for a later Redis-backed store.

## Architecture

```mermaid
flowchart LR
    subgraph Service["rate-limiter (:8080)"]
        API[HTTP API<br/>/check · /limited · /healthz]
        SVC[Service<br/>normalize rule → dispatch]
        LIM[Limiter interface<br/>Allow(key, rule, now)]
        subgraph Algorithms
            FW[Fixed window]
            SW[Sliding window log]
            TB[Token bucket]
            LB[Leaky bucket]
        end
        STORE[(in-memory store<br/>mutex-guarded)]
    end

    LG[cmd/loadgen<br/>concurrent client] --> API
    API --> SVC --> LIM
    LIM --> FW & SW & TB & LB
    FW & SW & TB & LB --> STORE
```

## Decision Flow

```mermaid
sequenceDiagram
    participant C as Client
    participant API as HTTP API
    participant S as Service
    participant A as Algorithm

    C->>API: POST /check {key, algorithm, limit, window_ms, burst}
    API->>S: NormalizeRule (defaults burst=limit)
    S->>A: Allow(key, rule, now)
    A->>A: update per-key state under mutex
    A-->>S: Decision{allowed, remaining, retry_after, reset_at}
    S-->>API: decision
    API-->>C: 200 + JSON + X-RateLimit-* headers
    Note over API,C: /limited demo endpoint returns 429<br/>with Retry-After when denied
```

## Algorithm Tradeoffs

| Algorithm | Behavior | Tradeoff |
|---|---|---|
| Fixed window | Counter per time bucket | Simple + O(1); allows 2× burst at window boundaries |
| Sliding window log | Timestamped request log per key | Precise; memory grows with request rate |
| Token bucket | Tokens refill continuously, burst = bucket size | Smooth + burst-tolerant; two params to tune |
| Leaky bucket | Water level rises per request, drains at fixed rate, overflow dropped | No queue here: drop-on-overflow meter; with no queue it is functionally close to token bucket (both allow `Burst` immediately) |

All four share one `Decision` shape (`allowed`, `remaining`, `retry_after`,
`reset_at`) so callers get consistent semantics regardless of algorithm.

## Design Decisions

| Decision | Choice | Rationale / tradeoff |
|---|---|---|
| Storage | In-memory + `sync.Mutex` | Zero deps, deterministic tests; Redis swap is a store-interface change, not a rewrite |
| API shape | `Allow(key, rule, now)` — `now` injected | Time is a parameter, so boundary tests don't sleep or flake |
| Boundary correctness | Time-injected boundary tests (e.g. fixed window resets at exactly `window`) | Off-by-one errors in rate limiters only show up at boundaries |
| Concurrency | `go test -race` + `cmd/loadgen` | Proves counter updates are atomic under contention |

## Current Status

**Implemented:** all four algorithms; rule normalization; HTTP API with
`X-RateLimit-*` headers and `429` + `Retry-After` on the demo endpoint;
in-memory store; boundary + concurrency tests; race-detector clean;
concurrent load generator.

**Limitations:** in-memory single-process state only; per-key state is never
evicted; rules are supplied per request and state is not namespaced by rule;
no HTTP handler tests or benchmarks yet.

**Roadmap:** Redis-backed store via atomic Lua scripts
(`go-redis`), sidecar `/check` or embedded middleware integration with the
load balancer project, HTTP handler tests, benchmarks, metrics for
allowed/denied counts and decision latency.

## Run It

```sh
go run ./cmd/server
curl -s localhost:8080/check -d '{"key":"user-1","algorithm":"token_bucket","limit":5,"window_ms":1000,"burst":5}'
curl -i "localhost:8080/limited?key=demo&algorithm=leaky_bucket&limit=2&window_ms=10000"
go run ./cmd/loadgen -url http://localhost:8080/limited -algorithm token_bucket -requests 1000 -concurrency 50 -limit 100 -window 10s
```

Verified 2026-12-29: `go test ./...`, `go test -race ./...`, and
`go vet ./...` pass (Go 1.22.2, macOS arm64); `GET /limited?limit=3`
returned `200 200 200 429`; loadgen with 12 requests, concurrency 3, limit 5
reported `allowed=5 denied=7 failed=0 duration=2ms` and
`status_counts=map[200:5 429:7]`.

## Interview Talking Points

- "Fixed window is cheapest but lets you burst 2× at the boundary — that's why
  sliding-window log exists; the tradeoff is memory per key."
- "`now` is injected into `Allow` so window-edge tests are deterministic —
  no sleeping in tests."
- "In this lab, leaky bucket is a drop-on-overflow meter (no queue), so it
  behaves close to token bucket; a real leaky bucket queue would smooth
  departure rate instead of rejecting bursts."
- "The interface boundary is the Redis migration seam: same `Decision` contract,
  atomic Lua scripts replace mutexes."
