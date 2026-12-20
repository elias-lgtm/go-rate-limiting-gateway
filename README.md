# Go Rate-Limiting API Gateway

[![Go CI](https://github.com/elias-lgtm/go-rate-limiting-gateway/workflows/Go%20CI/badge.svg)](https://github.com/elias-lgtm/go-rate-limiting-gateway/actions/workflows/tests.yml)

A small concurrent HTTP gateway demonstrating per-client token-bucket rate limiting using only the Go standard library.

## Features
- Per-API-key or client-IP token buckets
- Configurable bucket capacity and refill rate
- Thread-safe shared state
- HTTP 429 responses and Retry-After header
- Health endpoint excluded from throttling
- Unit tests with a controllable clock

## Run
Requires Go 1.23+.

```bash
go test ./...
go run .
```

Environment:
- `ADDR` default `:8080`
- `RATE_LIMIT_CAPACITY` default `10`
- `RATE_LIMIT_REFILL_PER_SECOND` default `2`

Try:
```bash
curl http://localhost:8080/api/resource
curl -H "X-API-Key: demo-client" http://localhost:8080/api/resource
```

## Scope
This implementation is a single-process gateway demonstration. Buckets are in-memory and do not coordinate between replicas. A production gateway should use a distributed limiter, trusted identity/authentication, bounded key storage, metrics, and proxy hardening. Do not trust arbitrary forwarded IP headers without a trusted proxy configuration.

## Author
Elias Abdu — https://github.com/elias-lgtm
