package routes

import (
	"log"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// The server can be reached from the internet, so searches are limited.
const (
	ratePerClient  = 5    // searches a second from one address
	burstPerClient = 20   // allows for searching while the user types
	maxClients     = 4096 // addresses remembered at once
	maxInFlight    = 8    // searches running at once, from everyone
	maxPerClient   = 2    // searches running at once from one address, so it cannot use them all

	// An address that keeps going after being refused is banned.
	refusalsBeforeBan = 20
	refusalWindow     = time.Minute
	forgiveAfter      = 7 * 24 * time.Hour // without a new ban, the next one is short again
)

// banTimes are how long each successive ban lasts. The last one repeats.
var banTimes = []time.Duration{time.Minute, 10 * time.Minute, time.Hour, 24 * time.Hour}

type client struct {
	limiter     *rate.Limiter
	refused     int
	windowStart time.Time
	bans        int
	bannedUntil time.Time
	running     int
}

type guard struct {
	mu      sync.Mutex
	clients map[string]*client
	now     func() time.Time
}

func newGuard() *guard {
	return &guard{clients: map[string]*client{}, now: time.Now}
}

// check counts a search from key. If it is refused, wait is how much longer a ban lasts, or
// zero when the address is only going too fast.
func (g *guard) check(key string) (ok bool, wait time.Duration) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	c := g.find(key, now)
	if now.Before(c.bannedUntil) {
		return false, c.bannedUntil.Sub(now)
	}
	if c.bans > 0 && now.Sub(c.bannedUntil) > forgiveAfter {
		c.bans = 0
	}
	if c.limiter.AllowN(now, 1) {
		return true, 0
	}
	if now.Sub(c.windowStart) > refusalWindow {
		c.windowStart, c.refused = now, 0
	}
	c.refused++
	if c.refused <= refusalsBeforeBan {
		return false, 0
	}
	wait = banTimes[min(c.bans, len(banTimes)-1)]
	c.bans++
	c.refused = 0
	c.bannedUntil = now.Add(wait)
	log.Printf("banned %s for %s (ban %d)", key, wait, c.bans)
	return false, wait
}

// start reserves one of key's running searches. Call done when the search ends. Being refused here
// does not count towards a ban: a slow server can cause it as easily as the caller.
func (g *guard) start(key string) (done func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	c := g.find(key, g.now())
	if c.running >= maxPerClient {
		return nil, false
	}
	c.running++
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		c.running--
	}, true
}

// find returns the record for key, making room for a new one without lifting bans. If every
// record is a current ban, the new address is limited but not remembered.
func (g *guard) find(key string, now time.Time) *client {
	if c, ok := g.clients[key]; ok {
		return c
	}
	if len(g.clients) >= maxClients {
		g.drop(func(c *client) bool { return c.bans == 0 && c.running == 0 })
	}
	if len(g.clients) >= maxClients {
		g.drop(func(c *client) bool { return !now.Before(c.bannedUntil) && c.running == 0 })
	}
	c := &client{limiter: rate.NewLimiter(ratePerClient, burstPerClient)}
	if len(g.clients) < maxClients {
		g.clients[key] = c
	}
	return c
}

func (g *guard) drop(unwanted func(*client) bool) {
	for key, c := range g.clients {
		if unwanted(c) {
			delete(g.clients, key)
		}
	}
}

// clientKey is what limits are counted against. One IPv6 user usually holds a whole /64, so
// counting single addresses would let them step around a ban.
func clientKey(ip string) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil || addr.Is4() || addr.Is4In6() {
		return ip
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return ip
	}
	return prefix.String()
}

func limitSearches(g *guard) gin.HandlerFunc {
	running := make(chan struct{}, maxInFlight)

	return func(c *gin.Context) {
		key := clientKey(c.ClientIP())
		if ok, wait := g.check(key); !ok {
			if wait > 0 {
				c.Header("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))
			}
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"message": "too many searches"})
			return
		}
		done, ok := g.start(key)
		if !ok {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"message": "too many searches"})
			return
		}
		defer done()
		select {
		case running <- struct{}{}:
			defer func() { <-running }()
			c.Next()
		default:
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"message": "server is busy"})
		}
	}
}
