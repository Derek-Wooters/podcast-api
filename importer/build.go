// Package importer turns the Podcast Index dump into the smaller database the API searches.
package importer

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"log"
	"os"
	"time"

	"modernc.org/sqlite"

	"podcast_api/format"
	"podcast_api/text"
)

// maxDescription is how many characters of each description are kept for searching.
const maxDescription = 600

// speedPragmas trade crash safety for speed. That is safe because the database is built under a
// temporary name, and flushed to disk before it replaces the old one.
var speedPragmas = []string{
	"PRAGMA journal_mode = OFF",
	"PRAGMA synchronous = OFF",
	"PRAGMA cache_size = -262144", // 256 MB
}

const schema = `CREATE TABLE shows (
	id          INTEGER PRIMARY KEY,
	feed_url    TEXT NOT NULL,
	title       TEXT NOT NULL,
	author      TEXT NOT NULL,
	owner       TEXT NOT NULL,
	image_url   TEXT NOT NULL,
	description TEXT NOT NULL,
	popularity  INTEGER NOT NULL,
	episodes    INTEGER NOT NULL,
	newest_item INTEGER NOT NULL,
	language    TEXT NOT NULL,
	itunes_id   INTEGER NOT NULL
)`

// Shows are numbered from best to worst. Search reads matches in id order, so a broad query can
// stop after the best few hundred instead of sorting every match.
//
// The dump marks "not a duplicate" with an empty string and stores some itunesId values as text.
//
// An http:// address is kept only for httpsHosts, and only if the show is not also listed with https.
var copyShows = `INSERT INTO shows
SELECT NULL, iif(url LIKE 'http://%', 'https://' || substr(url, 8), url), trim(title), trim(itunesAuthor), trim(itunesOwnerName), imageUrl,
	substr(description, 1, ?), coalesce(popularityScore, 0), episodeCount,
	coalesce(newestItemPubdate, 0), language, CAST(coalesce(itunesId, 0) AS INTEGER)
FROM dump.podcasts AS p
WHERE (url LIKE 'https://%' OR url LIKE 'http://%'
		AND lower(substr(url, 8, instr(substr(url, 8), '/') - 1)) IN (` + quotedHosts() + `)
		AND NOT EXISTS (SELECT 1 FROM dump.podcasts WHERE url = 'https://' || substr(p.url, 8)))
	AND trim(title) <> ''
	AND episodeCount > 0
	AND dead = 0
	AND coalesce(duplicateOf, '') = ''
	AND lastHttpStatus NOT IN (404, 410)
ORDER BY coalesce(popularityScore, 0) DESC,
	coalesce(newestItemPubdate, 0) > unixepoch('now', '-1 year') DESC,
	episodeCount DESC,
	id`

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("title_key", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			title, _ := args[0].(string)
			return text.Key(title), nil
		})
}

// indexStatements build the text index, the word list used to correct misspellings, and the list
// of whole titles. The text index cannot tell a title that is exactly the query from one that only
// starts with it.
var indexStatements = []string{
	`CREATE VIRTUAL TABLE shows_fts USING fts5(title, author, owner, description,
		content='shows', content_rowid='id',
		tokenize='unicode61 remove_diacritics 2', prefix='1 2 3 4')`,
	`INSERT INTO shows_fts(shows_fts) VALUES ('rebuild')`,
	`CREATE VIRTUAL TABLE temp.vocab USING fts5vocab(main, shows_fts, col)`,
	`CREATE TABLE words (term TEXT PRIMARY KEY, docs INTEGER NOT NULL) WITHOUT ROWID`,
	`INSERT INTO words SELECT term, sum(doc) FROM temp.vocab
		WHERE col IN ('title', 'author') GROUP BY term HAVING sum(doc) >= 2`,
	`CREATE TABLE titles (name TEXT NOT NULL, show INTEGER NOT NULL, PRIMARY KEY (name, show)) WITHOUT ROWID`,
	`INSERT INTO titles SELECT title_key(title) AS name, id FROM shows WHERE name <> '' ORDER BY name, id`,
}

// Build writes the search database to outPath from the dump at dumpPath and returns the number
// of shows kept. It replaces outPath only if at least minShows were kept, and then keeps the old
// database as PreviousPath(outPath).
func Build(ctx context.Context, dumpPath, outPath string, minShows int) (int, error) {
	// ATTACH would silently create an empty database for a missing file.
	if _, err := os.Stat(dumpPath); err != nil {
		return 0, fmt.Errorf("open dump: %w", err)
	}
	tmp := outPath + ".tmp"
	if err := os.Remove(tmp); err != nil && !os.IsNotExist(err) {
		return 0, fmt.Errorf("remove stale temporary database: %w", err)
	}
	defer os.Remove(tmp) // no-op once renamed

	// The one from before last is not needed any more, and a build needs the space.
	if err := os.Remove(PreviousPath(outPath)); err != nil && !os.IsNotExist(err) {
		return 0, fmt.Errorf("remove old backup: %w", err)
	}

	n, err := fill(ctx, dumpPath, tmp)
	if err != nil {
		return 0, err
	}
	if n < minShows {
		return 0, fmt.Errorf("only %d shows, need at least %d; keeping the existing database", n, minShows)
	}
	if err := flush(tmp); err != nil {
		return 0, fmt.Errorf("flush database: %w", err)
	}
	if err := keepPrevious(outPath); err != nil {
		return 0, fmt.Errorf("keep previous database: %w", err)
	}
	if err := os.Rename(tmp, outPath); err != nil {
		return 0, fmt.Errorf("replace database: %w", err)
	}
	return n, nil
}

// PreviousPath is where the database that a build replaced is kept. The deploy scripts put it back
// if the server does not work with the new one.
func PreviousPath(outPath string) string { return outPath + ".prev" }

// keepPrevious gives the database at path a second name, so that replacing it does not delete it.
func keepPrevious(path string) error {
	prev := PreviousPath(path)
	err := os.Link(path, prev)
	if err == nil || os.IsNotExist(err) {
		return nil
	}
	// Some file systems have no links. Moving it leaves a moment without a database.
	return os.Rename(path, prev)
}

func fill(ctx context.Context, dumpPath, outPath string) (int, error) {
	db, err := sql.Open("sqlite", outPath)
	if err != nil {
		return 0, fmt.Errorf("create database: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // ATTACH applies to a single connection

	for _, pragma := range speedPragmas {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			return 0, fmt.Errorf("configure database: %w", err)
		}
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return 0, fmt.Errorf("create table: %w", err)
	}
	if _, err := db.ExecContext(ctx, "ATTACH DATABASE ? AS dump", dumpPath); err != nil {
		return 0, fmt.Errorf("attach dump: %w", err)
	}
	start := time.Now()
	res, err := db.ExecContext(ctx, copyShows, maxDescription)
	if err != nil {
		return 0, fmt.Errorf("copy shows: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("count shows: %w", err)
	}
	log.Printf("copied %d shows in %s", n, time.Since(start).Round(time.Second))
	for i, stmt := range indexStatements {
		start = time.Now()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return 0, fmt.Errorf("build search index: %w", err)
		}
		log.Printf("index step %d of %d took %s", i+1, len(indexStatements), time.Since(start).Round(time.Second))
	}
	if err := format.Mark(db); err != nil {
		return 0, fmt.Errorf("mark database format: %w", err)
	}
	if err := db.Close(); err != nil {
		return 0, fmt.Errorf("close database: %w", err)
	}
	return int(n), nil
}

// flush forces path to disk. It opens for writing because Windows cannot flush a read-only file.
func flush(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return err
	}
	return f.Close()
}
