package main

import (
	"encoding/json"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

const (
	maxBuckets    = 10000
	bucketIdleTTL = 10 * time.Minute
)

type bucket struct {
	tokens     float64
	lastRefill time.Time
	lastSeen   time.Time
}

type limiter struct {
	mu         sync.Mutex
	buckets    map[string]*bucket
	capacity   float64
	refillRate float64
	now        func() time.Time
}

func newLimiter(capacity, refillRate float64) *limiter {
	return &limiter{
		buckets:    make(map[string]*bucket),
		capacity:   capacity,
		refillRate: refillRate,
		now:        time.Now,
	}
}

// allow returns whether the request is permitted and, when denied, the
// duration until the next token is expected to become available.
func (l *limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b, exists := l.buckets[key]
	if !exists {
		if len(l.buckets) >= maxBuckets {
			for existingKey, existing := range l.buckets {
				if now.Sub(existing.lastSeen) >= bucketIdleTTL {
					delete(l.buckets, existingKey)
				}
			}
		}
		if len(l.buckets) >= maxBuckets {
			// Never evict an active client's bucket: doing so would reset its
			// rate limit and let high-cardinality traffic bypass enforcement.
			// Tell new clients when the earliest bucket could become reclaimable.
			var earliestExpiry time.Time
			for _, existing := range l.buckets {
				expiresAt := existing.lastSeen.Add(bucketIdleTTL)
				if earliestExpiry.IsZero() || expiresAt.Before(earliestExpiry) {
					earliestExpiry = expiresAt
				}
			}
			wait := earliestExpiry.Sub(now)
			if wait < time.Second {
				wait = time.Second
			}
			return false, wait
		}
		b = &bucket{tokens: l.capacity, lastRefill: now, lastSeen: now}
		l.buckets[key] = b
	}

	elapsed := now.Sub(b.lastRefill).Seconds()
	if elapsed > 0 {
		b.tokens += elapsed * l.refillRate
		if b.tokens > l.capacity {
			b.tokens = l.capacity
		}
		b.lastRefill = now
	}
	b.lastSeen = now

	if b.tokens < 1 {
		wait := time.Duration(math.Ceil((1 - b.tokens) / l.refillRate * float64(time.Second)))
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}
	b.tokens--
	return true, 0
}

func clientKey(r *http.Request) string {
	if key := r.Header.Get("X-API-Key"); key != "" {
		return "key:" + key
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return "ip:" + host
	}
	return "ip:" + r.RemoteAddr
}

func rateLimit(l *limiter, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		allowed, retryAfter := l.allow(clientKey(r))
		if !allowed {
			seconds := int(math.Ceil(retryAfter.Seconds()))
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.Itoa(seconds))
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "rate limit exceeded"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	capacity, err := strconv.ParseFloat(envOr("RATE_LIMIT_CAPACITY", "10"), 64)
	if err != nil || math.IsNaN(capacity) || math.IsInf(capacity, 0) || capacity < 1 {
		log.Fatal("RATE_LIMIT_CAPACITY must be a finite number >= 1")
	}
	refill, err := strconv.ParseFloat(envOr("RATE_LIMIT_REFILL_PER_SECOND", "2"), 64)
	if err != nil || math.IsNaN(refill) || math.IsInf(refill, 0) || refill <= 0 {
		log.Fatal("RATE_LIMIT_REFILL_PER_SECOND must be a finite number > 0")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/resource", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"message": "request accepted",
			"client":  clientKey(r),
			"time":    time.Now().UTC().Format(time.RFC3339),
		})
	})

	addr := envOr("ADDR", ":8080")
	log.Printf("rate limiting gateway listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, rateLimit(newLimiter(capacity, refill), mux)))
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
