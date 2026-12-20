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

## Architecture

The HTTP middleware checks each request before it reaches the route handler. The health endpoint bypasses rate limiting; other requests are identified by API key or client IP and checked against the shared in-memory token-bucket limiter.

```mermaid
flowchart TD
    A[Incoming HTTP request] --> B[Rate-limit middleware]
    B --> C{Path is /health?}
    C -- Yes --> H[Health handler]
    H --> I[JSON health response]
    C -- No --> D[Identify client<br/>API key or remote IP]
    D --> E[Token-bucket limiter]
    E <--> F[(Per-client buckets)]
    E --> G{Token available?}
    G -- Yes --> J[Route handler]
    J --> K[JSON resource response]
    G -- No --> L[HTTP 429<br/>Retry-After header]
```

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
