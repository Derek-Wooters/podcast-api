package routes

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"podcast_api/search"
)

type fake struct {
	shows []search.Show
	err   error
	query string
	limit int
}

func (f *fake) Search(_ context.Context, query string, limit int) ([]search.Show, error) {
	f.query, f.limit = query, limit
	return f.shows, f.err
}

func (f *fake) Count(context.Context) (int, error) { return 42, f.err }

var built = time.Date(2027, 1, 3, 9, 30, 0, 0, time.UTC)

func (f *fake) Built() time.Time { return built }

func get(f *fake, url string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	New(f, false).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
	return rec
}

func TestSearchUsesApplesResponseShape(t *testing.T) {
	f := &fake{shows: []search.Show{{
		Title: "Dan Barreiro", Author: "KFAN", ImageURL: "https://img", FeedURL: "https://feed",
	}}}
	// The same request the app sends today.
	rec := get(f, "/search?term=dan+barreir&media=podcast&limit=50")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	want := `{"resultCount":1,"results":[{"collectionName":"Dan Barreiro","artistName":"KFAN","artworkUrl600":"https://img","feedUrl":"https://feed"}]}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body = %s", got)
	}
	if f.query != "dan barreir" || f.limit != 50 {
		t.Errorf("searched %q limit %d", f.query, f.limit)
	}
}

func TestSearchWithoutMatchesReturnsEmptyList(t *testing.T) {
	for _, url := range []string{"/search?term=zzz", "/search?term=", "/search"} {
		rec := get(&fake{}, url)
		if rec.Code != http.StatusOK || rec.Body.String() != `{"resultCount":0,"results":[]}` {
			t.Errorf("%s: %d %s", url, rec.Code, rec.Body)
		}
	}
}

func TestSearchLimit(t *testing.T) {
	cases := map[string]int{"": defaultLimit, "&limit=7": 7, "&limit=100000": maxLimit}
	for param, want := range cases {
		f := &fake{}
		get(f, "/search?term=a"+param)
		if f.limit != want {
			t.Errorf("%q: limit = %d, want %d", param, f.limit, want)
		}
	}
}

func TestSearchRejectsBadRequests(t *testing.T) {
	for _, url := range []string{
		"/search?term=a&limit=abc",
		"/search?term=a&limit=0",
		"/search?term=a&limit=-1",
		"/search?term=" + strings.Repeat("a", maxTermLength+1),
	} {
		if rec := get(&fake{}, url); rec.Code != http.StatusBadRequest {
			t.Errorf("%.40s: status = %d", url, rec.Code)
		}
	}
}

func TestErrorsAreNotShownToClients(t *testing.T) {
	for _, url := range []string{"/search?term=a", "/health"} {
		rec := get(&fake{err: errors.New("secret /var/lib path")}, url)
		if rec.Code < 500 || strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("%s: %d %s", url, rec.Code, rec.Body)
		}
	}
}

func TestHealth(t *testing.T) {
	rec := get(&fake{}, "/health")
	var body struct {
		Status  string
		Shows   int
		Updated string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || body.Status != "ok" || body.Shows != 42 || body.Updated != "2027-01-03T09:30:00Z" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

// logged returns what the server writes to its log while answering url.
func logged(t *testing.T, f *fake, logTerms bool, url string) string {
	t.Helper()
	var out strings.Builder
	writer := gin.DefaultWriter
	gin.DefaultWriter = &out
	log.SetOutput(&out)
	defer func() {
		gin.DefaultWriter = writer
		log.SetOutput(os.Stderr)
	}()
	New(f, logTerms).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, url, nil))
	return out.String()
}

func TestSearchTermsAreLoggedOnlyWhenAsked(t *testing.T) {
	for _, f := range []*fake{{}, {err: errors.New("broken")}} {
		if got := logged(t, f, false, "/search?term=private"); strings.Contains(got, "private") || !strings.Contains(got, "/search") {
			t.Errorf("default log = %q", got)
		}
		if got := logged(t, f, true, "/search?term=private"); !strings.Contains(got, "private") {
			t.Errorf("log with terms = %q", got)
		}
	}
}
