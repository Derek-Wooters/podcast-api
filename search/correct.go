package search

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// correct suggests other readings of words. The commonest word one typo away is often not the
// one meant, so each of a few is tried in turn, followed by all the commonest ones together. Every
// reading is a search of its own, so there are at most maxGuesses, shared evenly between the words.
func (s *Searcher) correct(ctx context.Context, words []string) ([][]string, error) {
	better := make([][]string, len(words))
	best := slices.Clone(words)
	changed := 0
	for i, w := range words {
		var err error
		if better[i], err = s.alternatives(ctx, w); err != nil {
			return nil, err
		}
		if len(better[i]) > 0 {
			best[i] = better[i][0]
			changed++
		}
	}
	var variants [][]string
	for n := range guesses {
		for i := range words {
			if n < len(better[i]) {
				v := slices.Clone(words)
				v[i] = better[i][n]
				variants = append(variants, v)
			}
		}
	}
	variants = variants[:min(len(variants), maxGuesses-1)]
	if changed > 1 {
		variants = append(variants, best)
	}
	return variants, nil
}

// alternatives lists known words one typo away from word, commonest first.
func (s *Searcher) alternatives(ctx context.Context, word string) ([]string, error) {
	if n := len([]rune(word)); n < 3 || n > 24 {
		return nil, nil
	}
	var docs int
	err := s.db.QueryRowContext(ctx, "SELECT docs FROM words WHERE term = ?", word).Scan(&docs)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("look up word: %w", err)
	}

	var args []any
	for _, e := range edits(word) {
		args = append(args, e)
	}
	query := "SELECT term FROM words WHERE term IN (" + placeholders(len(args)) +
		") AND docs > ? ORDER BY docs DESC, term LIMIT ?"
	// A known word is only replaced by one that is far more common.
	rows, err := s.db.QueryContext(ctx, query, append(args, docs*20, guesses)...)
	if err != nil {
		return nil, fmt.Errorf("find corrections: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var term string
		if err := rows.Scan(&term); err != nil {
			return nil, fmt.Errorf("read correction: %w", err)
		}
		out = append(out, term)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read corrections: %w", err)
	}
	return out, nil
}

// edits lists the strings one deletion, swap, replacement or insertion away from word.
func edits(word string) []string {
	r := []rune(word)
	seen := map[string]bool{word: true}
	var out []string
	add := func(parts ...[]rune) {
		if e := string(slices.Concat(parts...)); !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	for i := 0; i <= len(r); i++ {
		head := r[:i]
		for _, c := range alphabet {
			add(head, []rune{c}, r[i:])
		}
		if i == len(r) {
			break
		}
		add(head, r[i+1:])
		for _, c := range alphabet {
			add(head, []rune{c}, r[i+1:])
		}
		if i+1 < len(r) {
			add(head, []rune{r[i+1], r[i]}, r[i+2:])
		}
	}
	return out
}
