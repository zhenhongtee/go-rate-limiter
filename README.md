# Rate Limiter

> **Portfolio overview with architecture diagrams:** [PORTFOLIO.md](PORTFOLIO.md)

[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Go](https://img.shields.io/badge/Go-1.22%2B-blue.svg)](https://golang.org)

A local HTTP rate limiting service implemented in Go, featuring four algorithms — fixed window, sliding window log, token bucket, and leaky bucket — with in-memory storage and a concurrent load generator.

## Features

- Fixed window counter
- Sliding window log
- Token bucket
- Leaky bucket
- In-memory storage with mutex protection
- Concurrent load testing support
- HTTP API for rate limit decisions
- Configurable limits and time windows

## Installation

### Prerequisites

- Go 1.22 or higher

### Build from Source

```bash
git clone https://github.com/zhenhongtee/go-rate-limiter.git
cd go-rate-limiter
go build -o bin/rate-limiter ./cmd/server
```

The binary will be available at `bin/rate-limiter`.

### Run Development Version

```bash
go run ./cmd/server
```

## Usage

### Start the Server

```sh
go run ./cmd/server
```

The server listens on `:8080` by default. Override with:

```sh
PORT=9090 go run ./cmd/server
```

## API

Open the browser demo:

```sh
open http://localhost:8080/
```

### `POST /check`

```sh
curl -s localhost:8080/check \
  -d '{"key":"user:123","algorithm":"token_bucket","limit":5,"window_ms":1000,"burst":5}'
```

Response:

```json
{
  "allowed": true,
  "remaining": 4,
  "retry_after_ms": 0,
  "reset_at": "2026-12-29T09:57:39.505446+08:00",
  "algorithm": "token_bucket",
  "limit": 5
}
```

### `GET /limited`

Demo endpoint protected by the limiter:

```sh
curl -i 'localhost:8080/limited?key=demo&algorithm=fixed_window&limit=3&window_ms=10000'
```

Supported algorithms:

- `fixed_window`
- `sliding_window`
- `token_bucket`
- `leaky_bucket`

## Concurrent Demo

```sh
go run ./cmd/loadgen -algorithm token_bucket -requests 40 -concurrency 8 -limit 10 -window 2s
```

## Verify

```sh
go test ./...
go test -race ./...
```

Verified 2026-12-29 (Go 1.22.2, macOS arm64):

```text
$ go test ./...
?   	rate-limiter/cmd/loadgen	[no test files]
?   	rate-limiter/cmd/server	[no test files]
?   	rate-limiter/internal/httpapi	[no test files]
ok  	rate-limiter/internal/limiter	0.352s

$ go test -race ./...
ok  	rate-limiter/internal/limiter	1.431s

$ go vet ./...
(no output)
```

Live demo check against a local server:

```text
POST /check -> 200 {"allowed":true,"remaining":4,"retry_after_ms":0,"reset_at":"...","algorithm":"token_bucket","limit":5}
GET /limited (limit=3) x4 -> 200 200 200 429
GET /limited (limit=1, 2nd request) -> 429, Retry-After: 10, X-RateLimit-Remaining: 0
loadgen: algorithm=fixed_window requests=12 concurrency=3 limit=5 window=5s burst=5
         allowed=5 denied=7 failed=0 duration=2ms
         status_counts=map[200:5 429:7]
```

Tests cover the four algorithms, window-boundary behavior, a concurrent
fixed-window check, and the HTTP handlers (`/check`, `/limited`,
`/healthz`, header/status assertions). Benchmarks are not included yet.

## Architecture

### Rate Limiting Flow

```mermaid
flowchart TD
    A[Client Request] --> B[HTTP Handler]
    B --> C{Algorithm Selected?}
    C -->|Fixed Window| D[Fixed Window Counter]
    C -->|Sliding Window| E[Sliding Window Log]
    C -->|Token Bucket| F[Token Bucket]
    C -->|Leaky Bucket| G[Leaky Bucket]
    D --> H{Within Limit?}
    E --> H
    F --> H
    G --> H
    H -->|Yes| I[Allow Request]
    H -->|No| J[Rate Limit Exceeded]
    I --> K[Return 200 with Headers]
    J --> L[Return 429 with Retry-After]
```

### Algorithm Comparison

```mermaid
flowchart LR
    subgraph Fixed Window
        A1[Simple Counter]
        A2[Reset on Window Boundary]
        A3[Burst at Window Edge]
    end
    
    subgraph Sliding Window
        B1[Request Timestamps]
        B2[Count in Rolling Window]
        B3[Smooth Distribution]
    end
    
    subgraph Token Bucket
        C1[Refill Tokens]
        C2[Burst Allowance]
        C3[Rate Limiting]
    end
    
    subgraph Leaky Bucket
        D1[Fixed Drain Rate]
        D2[Overflow Dropped]
        D3[Bounded Arrival Rate]
    end
```

### Concurrent Load Testing

```mermaid
flowchart TD
    A[Load Generator] --> B[Spawn N Goroutines]
    B --> C[Concurrent Requests]
    C --> D[Rate Limiter Service]
    D --> E{Algorithm Check}
    E -->|Allowed| F[Record Success]
    E -->|Denied| G[Record Denial]
    F --> H[Aggregate Metrics]
    G --> H
    H --> I[Generate Report]
```
