package routes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"podcast_api/search"
)

func from(h http.Handler, remote, forwarded, url string) int {
	req := httptest.NewRequest(http.MethodGet, url, nil)
	req.RemoteAddr = remote
	if forwarded != "" {
		req.Header.Set("X-Forwarded-For", forwarded)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// exhaust searches until the caller is refused, and reports whether that happened.
func exhaust(h http.Handler, remote, forwarded string) bool {
	for range burstPerClient * 2 {
		if from(h, remote, forwarded, "/search?term=a") == http.StatusTooManyRequests {
			return true
		}
	}
	return false
}

func TestSearchesAreLimitedPerClient(t *testing.T) {
	h := New(&fake{}, false)
	// Tailscale connects from this machine and names the real caller in the header.
	if !exhaust(h, "127.0.0.1:1000", "203.0.113.1") {
		t.Fatal("never limited")
	}
	if code := from(h, "127.0.0.1:1000", "203.0.113.2", "/search?term=a"); code != http.StatusOK {
		t.Errorf("another client: status = %d", code)
	}
	if code := from(h, "127.0.0.1:1000", "203.0.113.1", "/health"); code != http.StatusOK {
		t.Errorf("health: status = %d", code)
	}
}

func TestForwardedAddressIsOnlyTrustedFromThisMachine(t *testing.T) {
	h := New(&fake{}, false)
	if !exhaust(h, "198.51.100.9:1000", "203.0.113.1") {
		t.Fatal("never limited")
	}
	if code := from(h, "198.51.100.9:1000", "203.0.113.2", "/search?term=a"); code != http.StatusTooManyRequests {
		t.Errorf("changing the header escaped the limit: status = %d", code)
	}
}

type blocked struct {
	entered, release chan struct{}
}

func (b blocked) Search(context.Context, string, int) ([]search.Show, error) {
	b.entered <- struct{}{}
	<-b.release
	return nil, nil
}

func (b blocked) Count(context.Context) (int, error) { return 0, nil }

func (b blocked) Built() time.Time { return built }

func TestSearchesRunningAtOnceAreLimited(t *testing.T) {
	b := blocked{make(chan struct{}), make(chan struct{})}
	h := New(b, false)
	done := make(chan int)
	for i := range maxInFlight {
		go func() { done <- from(h, fmt.Sprintf("203.0.113.%d:1000", i), "", "/search?term=a") }()
		<-b.entered
	}
	if code := from(h, "198.51.100.1:1000", "", "/search?term=a"); code != http.StatusServiceUnavailable {
		t.Errorf("status = %d", code)
	}
	close(b.release)
	for range maxInFlight {
		if code := <-done; code != http.StatusOK {
			t.Errorf("running search: status = %d", code)
		}
	}
}

func TestOneAddressCannotUseEverySearch(t *testing.T) {
	b := blocked{make(chan struct{}), make(chan struct{})}
	h := New(b, false)
	done := make(chan int)
	search := func(remote string) {
		go func() { done <- from(h, remote, "", "/search?term=a") }()
		<-b.entered
	}
	for range maxPerClient {
		search("203.0.113.1:1000")
	}
	if code := from(h, "203.0.113.1:1000", "", "/search?term=a"); code != http.StatusTooManyRequests {
		t.Errorf("one more from the same address: status = %d", code)
	}
	search("203.0.113.2:1000") // another address still gets in
	close(b.release)
	for range maxPerClient + 1 {
		if code := <-done; code != http.StatusOK {
			t.Errorf("running search: status = %d", code)
		}
	}

	// Finished searches make room again.
	go func() { <-b.entered }()
	if code := from(h, "203.0.113.1:1000", "", "/search?term=a"); code != http.StatusOK {
		t.Errorf("after the others finished: status = %d", code)
	}
}

type stuck struct{ fake }

func (*stuck) Search(ctx context.Context, _ string, _ int) ([]search.Show, error) {
	<-ctx.Done()
	return nil, fmt.Errorf("search index: %w", ctx.Err())
}

func TestSlowSearchesAreStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // its clock skips ahead, so this does not really wait
		start := time.Now()
		code := from(New(&stuck{}, false), "127.0.0.1:1000", "", "/search?term=a")
		if code != http.StatusServiceUnavailable {
			t.Errorf("status = %d", code)
		}
		if took := time.Since(start); took != searchTimeout {
			t.Errorf("stopped after %s, want %s", took, searchTimeout)
		}
	})
}

func TestAnExtraProxyMayNameTheCaller(t *testing.T) {
	// In a container, Tailscale's requests arrive from Docker's gateway.
	h := New(&fake{}, false, "172.30.90.1")
	if !exhaust(h, "172.30.90.1:1000", "203.0.113.1") {
		t.Fatal("never limited")
	}
	if code := from(h, "172.30.90.1:1000", "203.0.113.2", "/search?term=a"); code != http.StatusOK {
		t.Errorf("another client: status = %d", code)
	}
}
