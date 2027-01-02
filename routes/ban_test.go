package routes

import (
	"fmt"
	"testing"
	"time"
)

func testGuard() (*guard, *time.Time) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	g := newGuard()
	g.now = func() time.Time { return now }
	return g, &now
}

// flood searches until the address is banned and returns how long for.
func flood(t *testing.T, g *guard, key string) time.Duration {
	t.Helper()
	for range burstPerClient + refusalsBeforeBan + 1 {
		if _, wait := g.check(key); wait > 0 {
			return wait
		}
	}
	t.Fatal("never banned")
	return 0
}

func TestBansGetLonger(t *testing.T) {
	g, now := testGuard()
	want := append(append([]time.Duration{}, banTimes...), banTimes[len(banTimes)-1])
	for i, w := range want {
		if got := flood(t, g, "a"); got != w {
			t.Fatalf("ban %d lasted %s, want %s", i+1, got, w)
		}
		*now = now.Add(w - time.Second)
		if ok, wait := g.check("a"); ok || wait != time.Second {
			t.Fatalf("ban %d ended early: ok=%v wait=%s", i+1, ok, wait)
		}
		*now = now.Add(time.Second)
		if ok, _ := g.check("a"); !ok {
			t.Fatalf("still refused after ban %d", i+1)
		}
		*now = now.Add(time.Minute) // refill the allowance
	}
}

func TestOldBansAreForgiven(t *testing.T) {
	g, now := testGuard()
	flood(t, g, "a")
	*now = now.Add(banTimes[0] + forgiveAfter + time.Second)
	if got := flood(t, g, "a"); got != banTimes[0] {
		t.Errorf("ban lasted %s", got)
	}
}

func TestBriefBurstsAreNotBanned(t *testing.T) {
	g, now := testGuard()
	for range 10 {
		for range burstPerClient + refusalsBeforeBan {
			if _, wait := g.check("a"); wait > 0 {
				t.Fatal("banned")
			}
		}
		*now = now.Add(refusalWindow + time.Second)
	}
}

func TestNewAddressesDoNotLiftBans(t *testing.T) {
	g, _ := testGuard()
	flood(t, g, "a")
	for i := range maxClients * 2 {
		g.check(fmt.Sprint(i))
	}
	if ok, _ := g.check("a"); ok {
		t.Error("ban was lifted")
	}
	if len(g.clients) > maxClients {
		t.Errorf("remembering %d addresses", len(g.clients))
	}
}

func TestNewAddressesDoNotResetRunningSearches(t *testing.T) {
	g, _ := testGuard()
	for range maxPerClient {
		if _, ok := g.start("a"); !ok {
			t.Fatal("refused too early")
		}
	}
	for i := range maxClients * 2 {
		g.check(fmt.Sprint(i))
	}
	if _, ok := g.start("a"); ok {
		t.Error("running searches were forgotten")
	}
}

func TestIPv6AddressesShareTheirNetworksLimit(t *testing.T) {
	if clientKey("2001:db8:1:2::1") != clientKey("2001:db8:1:2:ffff::9") {
		t.Error("same /64 counted separately")
	}
	if clientKey("2001:db8:1:2::1") == clientKey("2001:db8:1:3::1") {
		t.Error("different networks counted together")
	}
	if got := clientKey("203.0.113.1"); got != "203.0.113.1" {
		t.Errorf("IPv4 key = %s", got)
	}
}
