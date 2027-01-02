package search

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"

	"podcast_api/importer"
)

var now = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

type fixture struct {
	title, author, description string
	popularity, episodes       int
	age                        time.Duration
}

const day = 24 * time.Hour

var fixtures = []fixture{
	{"Against the Rules: Blockers Companion Podcast", "Pushkin Industries", "Michael Lewis’s latest book tells a story.", 9, 112, 20 * day},
	{"Against the Rules", "Nobody", "a hobby show", 1, 3, 900 * day},
	{"Rants and Revelations", "Michael Lewis, Stephen Sturz", "rants", 9, 25, 900 * day},
	{"From Is to Ought", "Michael Lewis", "ethics", 9, 14, 1100 * day},
	{"Michael Lewis's show", "Michael Lewis", "", 1, 6, 2600 * day},
	{"Dan Barreiro", "KFAN", "sports and politics", 9, 1000, 10 * day},
	{"Sunday Sermons w/Dan Barreiro", "Dan Barreiro (KFXN)", "sermons", 7, 425, 12 * day},
	{"Barreiro Memes", "Memes", "memes", 1, 3, 400 * day},
	{"Café Crónicas", "Ana", "historias", 4, 40, 30 * day},
}

func open(t *testing.T, shows []fixture) *Searcher {
	t.Helper()
	dir := t.TempDir()
	dump := filepath.Join(dir, "dump.db")
	db, err := sql.Open("sqlite", dump)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE podcasts (id INTEGER PRIMARY KEY, url TEXT, title TEXT,
		itunesAuthor TEXT, itunesOwnerName TEXT, imageUrl TEXT, description TEXT,
		popularityScore INTEGER, episodeCount INTEGER, newestItemPubdate INTEGER,
		language TEXT, itunesId INTEGER, lastHttpStatus INTEGER, dead INTEGER, duplicateOf INTEGER)`)
	if err != nil {
		t.Fatal(err)
	}
	for i, f := range shows {
		_, err = db.Exec(`INSERT INTO podcasts VALUES (?, 'https://example.com/' || ?, ?, ?, '', 'img', ?, ?, ?, ?, 'en', 0, 200, 0, '')`,
			i+1, i, f.title, f.author, f.description, f.popularity, f.episodes, now.Add(-f.age).Unix())
		if err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "shows.db")
	if _, err := importer.Build(context.Background(), dump, out, 1); err != nil {
		t.Fatal(err)
	}
	s, err := Open(out)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	t.Cleanup(func() { s.Close() })
	return s
}

func titles(t *testing.T, s *Searcher, query string, limit int) []string {
	t.Helper()
	shows, err := s.Search(context.Background(), query, limit)
	if err != nil {
		t.Fatalf("search %q: %v", query, err)
	}
	out := make([]string, len(shows))
	for i, sh := range shows {
		out[i] = sh.Title
	}
	return out
}

func TestSearchRanking(t *testing.T) {
	s := open(t, fixtures)
	cases := []struct{ query, first string }{
		{"michael lewis", "Against the Rules: Blockers Companion Podcast"},
		{"against the rules", "Against the Rules: Blockers Companion Podcast"},
		{"dan barreiro", "Dan Barreiro"},
		{"dan barreir", "Dan Barreiro"},
		{"dan b", "Dan Barreiro"},
		{"  DAN, Barreiro! ", "Dan Barreiro"},
		{"dan barriero", "Dan Barreiro"},  // swapped letters
		{"dan barreiroo", "Dan Barreiro"}, // extra letter
		{"dsn barreiro", "Dan Barreiro"},  // wrong letter
		{"cafe cronicas", "Café Crónicas"},
	}
	for _, c := range cases {
		got := titles(t, s, c.query, 10)
		if len(got) == 0 || got[0] != c.first {
			t.Errorf("%q: got %v, want %q first", c.query, got, c.first)
		}
	}
}

// The index has its own rules for splitting text, and a query split differently finds nothing.
func TestSearchFindsEveryScript(t *testing.T) {
	names := []string{
		"꺼림칙한 이야기",
		"ガクの聞いて損はない話",
		"お金の学びラジオ",
		"हिन्दी कहानियाँ",
		"ชีวิตเปี่ยมสุขทุกวัน",
		"مقالات الرأي",
		"Польське радіо для України",
		"Ελληνικά Νέα",
		"Tiếng Việt",
	}
	var shows []fixture
	for _, n := range names {
		shows = append(shows, fixture{n, "A", "", 5, 10, day})
	}
	s := open(t, shows)
	for _, n := range names {
		for form, query := range map[string]string{"composed": norm.NFC.String(n), "decomposed": norm.NFD.String(n)} {
			if got := titles(t, s, query, 10); !slices.Equal(got, []string{n}) {
				t.Errorf("%s %q: got %q", form, n, got)
			}
		}
	}
}

// A common word can be one typo away too ("barriero" to "barrier"); the name must still win.
func TestSearchTriesMoreThanTheCommonestCorrection(t *testing.T) {
	noise := []fixture{
		{"Barrier Breakers", "A", "", 3, 5, 40 * day},
		{"The Barrier", "B", "", 3, 5, 40 * day},
		{"Barrier Talk", "C", "", 3, 5, 40 * day},
		{"Breaking the Barrier", "D", "dan", 3, 5, 40 * day},
		{"Sound Barrier", "E", "", 3, 5, 40 * day},
		{"Barrier Free", "F", "", 3, 5, 40 * day},
	}
	s := open(t, append(noise, fixtures...))
	got := titles(t, s, "dan barriero", 10)
	if len(got) == 0 || got[0] != "Dan Barreiro" {
		t.Errorf("got %v, want Dan Barreiro first", got)
	}
}

func TestSearchLimitAndNoMatches(t *testing.T) {
	s := open(t, fixtures)
	if got := titles(t, s, "michael lewis", 2); len(got) != 2 {
		t.Errorf("limit 2 returned %v", got)
	}
	for _, q := range []string{"", "   ", "!!!", "zzzzzzzz"} {
		if got := titles(t, s, q, 10); len(got) != 0 {
			t.Errorf("%q: got %v, want nothing", q, got)
		}
	}
	if got := titles(t, s, "dan", 0); len(got) != 0 {
		t.Errorf("limit 0 returned %v", got)
	}
}

func TestSearchTreatsQuerySyntaxAsText(t *testing.T) {
	s := open(t, fixtures)
	for _, q := range []string{`"dan`, `dan OR`, `title:dan`, `dan*) (`, `NEAR(dan, 1)`, `'; DROP TABLE shows; --`} {
		titles(t, s, q, 10) // must not fail
	}
}

func TestSearchRemovesRepeatedListings(t *testing.T) {
	same := fixture{"Daily News", "Acme", "news", 5, 10, day}
	s := open(t, []fixture{same, same})
	if got := titles(t, s, "daily news", 10); !slices.Equal(got, []string{"Daily News"}) {
		t.Errorf("got %v", got)
	}
}

func TestSearchPrefersTheTitleToAPassingMention(t *testing.T) {
	shows := []fixture{{"Quiet Harbor", "Jo", "", 0, 1, 2000 * day}}
	for i := range 5 {
		shows = append(shows, fixture{fmt.Sprintf("Big Hit %d", i), "Net",
			"This week we talk about many things and then visit a quiet harbor", 10, 1000, day})
	}
	if got := titles(t, open(t, shows), "quiet harbor", 10); len(got) != 6 || got[0] != "Quiet Harbor" {
		t.Errorf("got %v, want Quiet Harbor first", got)
	}
}

func TestSearchFindsAnExactTitleAmongManyLongerOnes(t *testing.T) {
	shows := []fixture{{"Désign!", "Jo", "", 0, 12, 20 * day}}
	for i := range candidates + 50 {
		shows = append(shows, fixture{fmt.Sprintf("Design Matters %d", i), "Net", "", 1, 10, day})
	}
	if got := titles(t, open(t, shows), "design", 10); len(got) != 10 || got[0] != "Désign!" {
		t.Errorf("got %v, want Désign! first", got)
	}
}

func TestSearchKeepsAnExactTitleNearTheTop(t *testing.T) {
	shows := []fixture{{"News", "Jo", "", 0, 1, 2000 * day}}
	for i := range 60 {
		shows = append(shows, fixture{fmt.Sprintf("News Hour %d", i), "Net", "", 10, 1000, day})
	}
	s := open(t, shows)
	got := titles(t, s, "news", 50)
	if len(got) != 50 || got[exactBy-1] != "News" {
		t.Fatalf("got %v, want News in place %d", got, exactBy)
	}
	seen := map[string]bool{}
	for _, title := range got {
		if seen[title] {
			t.Errorf("%q is listed twice", title)
		}
		seen[title] = true
	}
}

func TestCount(t *testing.T) {
	n, err := open(t, fixtures).Count(context.Background())
	if err != nil || n != len(fixtures) {
		t.Errorf("count = %d, %v; want %d", n, err, len(fixtures))
	}
}

func TestOpenRejectsMissingDatabase(t *testing.T) {
	if _, err := Open(filepath.Join(t.TempDir(), "none.db")); err == nil {
		t.Fatal("want error")
	}
}

func TestOpenRejectsOtherFormats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shows.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// As built before versions were recorded.
	if _, err := db.Exec("CREATE TABLE shows (id INTEGER PRIMARY KEY); CREATE VIRTUAL TABLE shows_fts USING fts5(title)"); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(path); err == nil {
		s.Close()
		t.Error("opened a database in an old format")
	} else if !strings.Contains(err.Error(), "format 0") {
		t.Errorf("unhelpful error: %v", err)
	}
}

func TestBuiltIsWhenTheDatabaseWasWritten(t *testing.T) {
	start := time.Now().Add(-time.Minute)
	s := open(t, fixtures)
	if got := s.Built(); got.Before(start) || got.After(time.Now().Add(time.Minute)) {
		t.Errorf("built = %s", got)
	}
}
