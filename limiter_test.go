package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTokenBucketLimitsAndRefills(t *testing.T) {
	l := newLimiter(2, 1)
	now := time.Unix(100, 0)
	l.now = func() time.Time { return now }

	if !l.allow("client") || !l.allow("client") {
		t.Fatal("first two requests should be allowed")
	}
	if l.allow("client") {
		t.Fatal("third request should be limited")
	}

	now = now.Add(time.Second)
	if !l.allow("client") {
		t.Fatal("one token should refill after one second")
	}
}

func TestMiddlewareReturns429(t *testing.T) {
	l := newLimiter(1, 0.01)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := rateLimit(l, next)

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/resource", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if i == 0 && res.Code != http.StatusOK {
			t.Fatalf("first request status = %d", res.Code)
		}
		if i == 1 && res.Code != http.StatusTooManyRequests {
			t.Fatalf("second request status = %d", res.Code)
		}
	}
}
