// Package routes serves the search API over HTTP.
package routes

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"podcast_api/search"
)

const (
	defaultLimit  = 50 // Apple's default
	maxLimit      = 200
	maxTermLength = 200
	searchTimeout = 3 * time.Second
)

// Searcher is what the routes need from the search database.
type Searcher interface {
	Search(ctx context.Context, query string, limit int) ([]search.Show, error)
	Count(ctx context.Context) (int, error)
	Built() time.Time
}

// result and response copy the field names of Apple's search API, so the app can switch by
// changing only its base URL.
type result struct {
	CollectionName string `json:"collectionName"`
	ArtistName     string `json:"artistName"`
	ArtworkURL     string `json:"artworkUrl600"`
	FeedURL        string `json:"feedUrl"`
}

type response struct {
	ResultCount int      `json:"resultCount"`
	Results     []result `json:"results"`
}

// New returns the API's handler. The log names each caller's address, so what they searched for
// is left out unless logTerms is set. proxies are trusted, besides this machine, to name the caller.
func New(s Searcher, logTerms bool, proxies ...string) http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Only Tailscale, on this machine, and the named proxies may say who the caller is.
	if err := r.SetTrustedProxies(append([]string{"127.0.0.1", "::1"}, proxies...)); err != nil {
		panic(err) // main checks the list, so this is a programming mistake
	}
	r.Use(gin.LoggerWithConfig(gin.LoggerConfig{SkipQueryString: !logTerms}), gin.Recovery())
	r.GET("/search", limitSearches(newGuard()), searchShows(s, logTerms))
	r.GET("/health", health(s))
	return r
}

func searchShows(s Searcher, logTerms bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		term := c.Query("term")
		if len(term) > maxTermLength {
			c.JSON(http.StatusBadRequest, gin.H{"message": "term is too long"})
			return
		}
		limit := defaultLimit
		if raw, ok := c.GetQuery("limit"); ok {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 {
				c.JSON(http.StatusBadRequest, gin.H{"message": "limit must be a positive number"})
				return
			}
			limit = min(n, maxLimit)
		}

		ctx, cancel := context.WithTimeout(c.Request.Context(), searchTimeout)
		defer cancel()
		shows, err := s.Search(ctx, term, limit)
		if err != nil {
			if logTerms {
				log.Printf("search %q: %v", term, err)
			} else {
				log.Printf("search failed: %v", err)
			}
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"message": "search took too long"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"message": "search failed"})
			return
		}
		results := make([]result, len(shows))
		for i, sh := range shows {
			results[i] = result{sh.Title, sh.Author, sh.ImageURL, sh.FeedURL}
		}
		c.JSON(http.StatusOK, response{ResultCount: len(results), Results: results})
	}
}

func health(s Searcher) gin.HandlerFunc {
	return func(c *gin.Context) {
		n, err := s.Count(c.Request.Context())
		if err != nil {
			log.Printf("health check: %v", err)
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok", "shows": n, "updated": s.Built().UTC().Format(time.RFC3339)})
	}
}
