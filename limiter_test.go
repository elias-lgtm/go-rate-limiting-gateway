package main

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTokenBucketLimitsAndRefills(t *testing.T) {
	l := newLimiter(2, 1)
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }

	if allowed, _ := l.allow("client"); !allowed {
		t.Fatal("first request should be allowed")
	}
	if allowed, _ := l.allow("client"); !allowed {
		t.Fatal("second request should be allowed")
	}
	if allowed, wait := l.allow("client"); allowed || wait < time.Second {
		t.Fatalf("third request should be limited with a retry delay, got allowed=%v wait=%v", allowed, wait)
	}

	now = now.Add(time.Second)
	if allowed, _ := l.allow("client"); !allowed {
		t.Fatal("one token should refill after one second")
	}
}

func TestMiddlewareReturns429AndRetryAfter(t *testing.T) {
	l := newLimiter(1, 0.01)
	handler := rateLimit(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if i == 0 && res.Code != http.StatusOK {
			t.Fatalf("first request status = %d", res.Code)
		}
		if i == 1 {
			if res.Code != http.StatusTooManyRequests {
				t.Fatalf("second request status = %d", res.Code)
			}
			if res.Header().Get("Retry-After") != "100" {
				t.Fatalf("Retry-After = %q, want 100", res.Header().Get("Retry-After"))
			}
		}
	}
}

func TestClientsHaveIndependentBuckets(t *testing.T) {
	l := newLimiter(1, 0.01)
	if allowed, _ := l.allow("client-a"); !allowed {
		t.Fatal("first client request should be allowed")
	}
	if allowed, _ := l.allow("client-a"); allowed {
		t.Fatal("second request from same client should be limited")
	}
	if allowed, _ := l.allow("client-b"); !allowed {
		t.Fatal("different client should have an independent bucket")
	}
}

func TestHealthEndpointIsNotRateLimited(t *testing.T) {
	l := newLimiter(1, 0.01)
	handler := rateLimit(l, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("health request %d status = %d, want 200", i+1, res.Code)
		}
	}
}

func TestAPIKeySeparatesClients(t *testing.T) {
	reqA := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	reqA.RemoteAddr = "192.0.2.1:1234"
	reqA.Header.Set("X-API-Key", "alpha")
	reqB := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
	reqB.RemoteAddr = "192.0.2.1:1234"
	reqB.Header.Set("X-API-Key", "beta")

	if clientKey(reqA) == clientKey(reqB) {
		t.Fatal("different API keys should identify different clients")
	}
}

func TestLimiterIsSafeUnderConcurrentRequests(t *testing.T) {
	const capacity = 10
	const requests = 100
	l := newLimiter(capacity, 0.01)

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.allow("shared-client"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	if got := allowed.Load(); got != capacity {
		t.Fatalf("allowed %s requests, want %d", strconv.FormatInt(int64(got), 10), capacity)
	}
}

func TestLimiterBoundsStoredBuckets(t *testing.T) {
	l := newLimiter(1, 1)
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }
	for i := 0; i < maxBuckets+1; i++ {
		l.allow("client-" + strconv.Itoa(i))
	}
	if got := len(l.buckets); got > maxBuckets {
		t.Fatalf("stored %d buckets, maximum is %d", got, maxBuckets)
	}
}

func TestLimiterDoesNotEvictActiveBucketsAtCapacity(t *testing.T) {
	l := newLimiter(1, 1)
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }

	for i := 0; i < maxBuckets; i++ {
		if allowed, _ := l.allow("client-" + strconv.Itoa(i)); !allowed {
			t.Fatalf("initial request for client-%d should be allowed", i)
		}
	}

	if allowed, wait := l.allow("new-client"); allowed || wait <= 0 {
		t.Fatalf("new client should be rejected with a retry delay, got allowed=%v wait=%v", allowed, wait)
	}

	if allowed, _ := l.allow("client-0"); allowed {
		t.Fatal("active client's exhausted bucket must not be evicted")
	}
	if got := len(l.buckets); got != maxBuckets {
		t.Fatalf("stored %d buckets, want exactly %d", got, maxBuckets)
	}
}

func TestLimiterReclaimsExpiredBucketsAtCapacity(t *testing.T) {
	l := newLimiter(1, 1)
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }

	for i := 0; i < maxBuckets; i++ {
		l.allow("client-" + strconv.Itoa(i))
	}

	now = now.Add(bucketIdleTTL)
	if allowed, _ := l.allow("new-client"); !allowed {
		t.Fatal("new client should be admitted after expired buckets are reclaimed")
	}
	if got := len(l.buckets); got != 1 {
		t.Fatalf("stored %d buckets after cleanup, want 1", got)
	}
}
