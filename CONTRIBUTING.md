# Contributing to Rate Limiter

Thank you for your interest in contributing to this project! This is a Go-based rate limiting service that demonstrates multiple rate limiting algorithms.

## Development Setup

1. **Install Go**: Ensure you have Go 1.22 or higher installed
2. **Clone the repository**:
   ```bash
   git clone https://github.com/zhenhongtee/go-rate-limiter.git
   cd go-rate-limiter
   ```
3. **Run the service**:
   ```bash
   go run ./cmd/server
   ```
4. **Run tests**:
   ```bash
   go test ./...
   go test -race ./...
   ```

## Project Structure

- `cmd/server/` - HTTP server implementation
- `cmd/loadgen/` - Concurrent load generator for testing
- `internal/limiter/` - Rate limiting algorithm implementations
- `internal/httpapi/` - HTTP API handlers
- `README.md` - Project documentation and usage guide

## Code Style

- Follow standard Go conventions (`gofmt`)
- Use meaningful variable and function names
- Add comments for complex logic
- Keep functions focused and single-purpose

## Testing

- Unit tests are included in the algorithm packages
- Run tests with `go test ./...`
- Run race detector with `go test -race ./...`
- Add tests for new algorithms or edge cases

## Project Scope

This service demonstrates four rate limiting algorithms:
- Fixed window counter
- Sliding window log
- Token bucket
- Leaky bucket

Current implementation uses in-memory storage with mutex protection. Redis integration is planned as a future milestone.

## Suggested Contributions

Good areas for contribution:
- Redis backend implementation
- Additional rate limiting algorithms
- Metrics and observability
- Performance benchmarks
- Load testing improvements
- Integration with load balancers

## Submitting Changes

1. Fork the repository
2. Create a feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

## Questions?

Feel free to open an issue for questions or discussion about potential contributions.
