// Command search runs one search from the terminal, for trying out the ranking.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"podcast_api/search"
)

func main() {
	path := flag.String("db", "data/shows.db", "search database")
	limit := flag.Int("limit", 10, "number of results")
	flag.Parse()

	s, err := search.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()

	start := time.Now()
	shows, err := s.Search(context.Background(), strings.Join(flag.Args(), " "), *limit)
	if err != nil {
		log.Fatal(err)
	}
	for i, sh := range shows {
		fmt.Printf("%2d. %s | %s | %s\n", i+1, sh.Title, sh.Author, sh.FeedURL)
	}
	fmt.Printf("%d results in %s\n", len(shows), time.Since(start).Round(time.Millisecond))
}
