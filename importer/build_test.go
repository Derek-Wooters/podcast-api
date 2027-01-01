package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type row struct {
	url, title, description string
	episodes, status        int
	duplicateOf             any
}

func writeDump(t *testing.T, rows []row) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "dump.db")
	db, err := sql.Open("sqlite", path)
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
	for _, r := range rows {
		_, err = db.Exec(`INSERT INTO podcasts (url, title, itunesAuthor, itunesOwnerName, imageUrl,
			description, popularityScore, episodeCount, newestItemPubdate, language, itunesId,
			lastHttpStatus, dead, duplicateOf) VALUES (?, ?, 'a', 'o', '', ?, 5, ?, 100, 'en', '', ?, 0, ?)`,
			r.url, r.title, r.description, r.episodes, r.status, r.duplicateOf)
		if err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func good(url string) row {
	return row{url: url, title: "Show", description: "d", episodes: 3, status: 200, duplicateOf: ""}
}

func count(t *testing.T, path, query string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestBuildKeepsOnlyUsableShows(t *testing.T) {
	httpOnly := good("http://example.com/a")
	noTitle := good("https://example.com/b")
	noTitle.title = "   "
	noEpisodes := good("https://example.com/c")
	noEpisodes.episodes = 0
	gone := good("https://example.com/d")
	gone.status = 404
	duplicate := good("https://example.com/e")
	duplicate.duplicateOf = 1
	long := good("https://example.com/f")
	long.description = strings.Repeat("é", maxDescription+50)
	nullDuplicate := good("https://example.com/g")
	nullDuplicate.duplicateOf = nil

	dump := writeDump(t, []row{good("https://example.com/ok"), httpOnly, noTitle, noEpisodes, gone, duplicate, long, nullDuplicate})
	out := filepath.Join(t.TempDir(), "shows.db")

	n, err := Build(context.Background(), dump, out, 1)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("kept %d shows, want 3", n)
	}
	if got := count(t, out, "SELECT max(length(description)) FROM shows"); got != maxDescription {
		t.Errorf("description length = %d, want %d", got, maxDescription)
	}
	if got := count(t, out, "SELECT sum(itunes_id) FROM shows"); got != 0 {
		t.Errorf("empty itunesId should become 0, got sum %d", got)
	}
}

func TestBuildKeepsExistingDatabaseWhenTooFewShows(t *testing.T) {
	dump := writeDump(t, []row{good("https://example.com/ok")})
	out := filepath.Join(t.TempDir(), "shows.db")
	if err := os.WriteFile(out, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Build(context.Background(), dump, out, 2); err == nil {
		t.Fatal("want error for too few shows")
	}
	if b, _ := os.ReadFile(out); string(b) != "previous" {
		t.Error("existing database was replaced")
	}
	if _, err := os.Stat(out + ".tmp"); !os.IsNotExist(err) {
		t.Error("temporary database was left behind")
	}
}

func TestBuildReplacesExistingDatabase(t *testing.T) {
	dump := writeDump(t, []row{good("https://example.com/ok")})
	out := filepath.Join(t.TempDir(), "shows.db")
	for range 2 {
		if _, err := Build(context.Background(), dump, out, 1); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuildFailsWhenDumpIsMissing(t *testing.T) {
	dir := t.TempDir()
	if _, err := Build(context.Background(), filepath.Join(dir, "none.db"), filepath.Join(dir, "shows.db"), 0); err == nil {
		t.Fatal("want error for missing dump")
	}
}
