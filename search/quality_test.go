package search

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestQuality runs the real searches that failed with Apple against a real database.
// It is skipped unless PODCAST_DB names one, so builds do not need the full download.
func TestQuality(t *testing.T) {
	path := os.Getenv("PODCAST_DB")
	if path == "" {
		t.Skip("set PODCAST_DB to run against a real database")
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cases := []struct{ query, title string }{
		{"michael lewis", "Against the Rules"},
		{"against the rules", "Against the Rules"},
		{"dan barreiro", "Dan Barreiro"},
		{"dan barreir", "Dan Barreiro"},
		{"dan barriero", "Dan Barreiro"},
	}
	for _, c := range cases {
		start := time.Now()
		shows, err := s.Search(context.Background(), c.query, 3)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%q took %s", c.query, time.Since(start))
		found := false
		for _, sh := range shows {
			found = found || strings.HasPrefix(sh.Title, c.title)
			t.Logf("    %s | %s", sh.Title, sh.Author)
		}
		if !found {
			t.Errorf("%q: %q is not in the top 3", c.query, c.title)
		}
	}
}
