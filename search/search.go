// Package search finds shows in the database built by the importer.
package search

import (
	"cmp"
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"podcast_api/format"
	"podcast_api/text"
)

const (
	candidates = 200 // best-quality matches read from each field before ranking
	maxWords   = 10
	fewResults = 5 // fewer than this and misspellings are corrected
	guesses    = 5 // corrections tried for each unusual word
	poolSize   = 4 // database connections
)

// Show is one podcast in the search results.
type Show struct {
	FeedURL     string
	Title       string
	Author      string
	ImageURL    string
	Description string
	Popularity  int
	Episodes    int
	NewestItem  time.Time
}

// Searcher searches one database. It is safe for concurrent use.
type Searcher struct {
	db    *sql.DB
	built time.Time
	now   func() time.Time
}

// Open opens the database at path for reading.
func Open(path string) (*Searcher, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := connect(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s is not a search database: %w", path, err)
	}
	if err := format.Check(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &Searcher{db: db, built: info.ModTime(), now: time.Now}, nil
}

// connect opens every connection now and keeps them. A rebuild replaces the database file, and a
// connection opened later would read the new file while the others still read the old one.
func connect(db *sql.DB) error {
	db.SetMaxOpenConns(poolSize)
	db.SetMaxIdleConns(poolSize)
	conns := make([]*sql.Conn, 0, poolSize)
	defer func() {
		for _, c := range conns {
			c.Close() // returns it to the pool
		}
	}()
	for range poolSize {
		c, err := db.Conn(context.Background())
		if err != nil {
			return err
		}
		conns = append(conns, c)
		if _, err := c.ExecContext(context.Background(), "SELECT 1 FROM shows_fts LIMIT 0"); err != nil {
			return err
		}
	}
	return nil
}

// Built returns when the open database was written.
func (s *Searcher) Built() time.Time { return s.built }

// Count returns the number of shows in the database.
func (s *Searcher) Count(ctx context.Context) (int, error) {
	var n int
	// Ids run from 1 without gaps, and the largest is far quicker to find than a count.
	if err := s.db.QueryRowContext(ctx, "SELECT coalesce(max(id), 0) FROM shows").Scan(&n); err != nil {
		return 0, fmt.Errorf("count shows: %w", err)
	}
	return n, nil
}

// Close closes the database.
func (s *Searcher) Close() error { return s.db.Close() }

// Search returns up to limit shows for query, best first. The last word may be incomplete.
func (s *Searcher) Search(ctx context.Context, query string, limit int) ([]Show, error) {
	words := text.Split(query)
	if len(words) == 0 || limit <= 0 {
		return nil, nil
	}
	if len(words) > maxWords {
		words = words[:maxWords]
	}

	found, err := s.find(ctx, words)
	if err != nil {
		return nil, err
	}
	shows := unique(byScore(found))
	if len(shows) < min(limit, fewResults) {
		variants, err := s.correct(ctx, words)
		if err != nil {
			return nil, err
		}
		var guessed []scored
		for _, v := range variants {
			more, err := s.find(ctx, v)
			if err != nil {
				return nil, err
			}
			guessed = append(guessed, more...)
		}
		// What was actually typed stays ahead of the guesses.
		shows = unique(append(shows, byScore(guessed)...))
	}
	raiseExact(shows, strings.Join(words, " "))
	return shows[:min(limit, len(shows))], nil
}

// exactBy is the lowest place for the best show whose title is the query.
const exactBy = 5

// raiseExact moves the best show titled exactly name up to place exactBy, if it is lower. For a
// common word, hundreds of better known shows have titles that only start with it.
func raiseExact(shows []Show, name string) {
	at := slices.IndexFunc(shows, func(sh Show) bool { return text.Key(sh.Title) == name })
	if at < exactBy {
		return
	}
	exact := shows[at]
	copy(shows[exactBy:at+1], shows[exactBy-1:at])
	shows[exactBy-1] = exact
}

type scored struct {
	show  Show
	score float64
}

// find returns the candidates for words, each scored against those words.
func (s *Searcher) find(ctx context.Context, words []string) ([]scored, error) {
	ids, err := s.match(ctx, words)
	if err != nil || len(ids) == 0 {
		return nil, err
	}
	shows, err := s.load(ctx, ids)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]scored, len(shows))
	for i, sh := range shows {
		out[i] = scored{sh, score(sh, words, now)}
	}
	return out, nil
}

// byScore orders candidates best first.
func byScore(found []scored) []Show {
	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	shows := make([]Show, len(found))
	for i, f := range found {
		shows[i] = f.show
	}
	return shows
}

// match collects candidate ids. Each field is queried separately so that a common word in
// descriptions cannot crowd out title and author matches, and whole titles are looked up so that
// better known shows whose titles only start with the words cannot crowd out an exact match.
func (s *Searcher) match(ctx context.Context, words []string) ([]any, error) {
	// words hold only letters and digits, so quoting them is enough to stop them being
	// read as query syntax.
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = `"` + w + `"`
	}
	all := "(" + strings.Join(quoted, " AND ") + "*)"
	queries := []string{
		"title : ^ " + strings.Join(quoted, " + ") + " *",
		"title : " + all,
		"{author owner} : " + all,
		all,
	}

	seen := map[int64]bool{}
	var ids []any
	collect := func(query, arg string) error {
		rows, err := s.db.QueryContext(ctx, query, arg, candidates)
		if err != nil {
			return fmt.Errorf("search index: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return fmt.Errorf("read match: %w", err)
			}
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		return rows.Err()
	}
	if err := collect("SELECT show FROM titles WHERE name = ? ORDER BY show LIMIT ?", strings.Join(words, " ")); err != nil {
		return nil, err
	}
	for _, q := range queries {
		if err := collect("SELECT rowid FROM shows_fts WHERE shows_fts MATCH ? ORDER BY rowid LIMIT ?", q); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

func (s *Searcher) load(ctx context.Context, ids []any) ([]Show, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT feed_url, title, author, image_url, description,
		popularity, episodes, newest_item FROM shows WHERE id IN (`+placeholders(len(ids))+`) ORDER BY id`, ids...)
	if err != nil {
		return nil, fmt.Errorf("load shows: %w", err)
	}
	defer rows.Close()
	shows := make([]Show, 0, len(ids))
	for rows.Next() {
		var sh Show
		var newest int64
		if err := rows.Scan(&sh.FeedURL, &sh.Title, &sh.Author, &sh.ImageURL, &sh.Description,
			&sh.Popularity, &sh.Episodes, &newest); err != nil {
			return nil, fmt.Errorf("read show: %w", err)
		}
		sh.NewestItem = time.Unix(newest, 0)
		shows = append(shows, sh)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read shows: %w", err)
	}
	return shows, nil
}

// unique drops repeated listings: shows with the same title and author as an earlier one.
func unique(shows []Show) []Show {
	seen := map[string]bool{}
	out := shows[:0]
	for _, sh := range shows {
		key := text.Key(sh.Title) + "\x00" + text.Key(sh.Author)
		if !seen[key] {
			seen[key] = true
			out = append(out, sh)
		}
	}
	return out
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
