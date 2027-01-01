// Command importer downloads the Podcast Index dump and rebuilds the search database.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"podcast_api/format"
	"podcast_api/importer"
)

func main() {
	dir := flag.String("data", "data", "directory for the download and the database")
	minShows := flag.Int("min-shows", 3_000_000, "refuse to replace the database with fewer shows than this")
	skipDownload := flag.Bool("skip-download", false, "use the archive already in the data directory")
	force := flag.Bool("force", false, "rebuild even if the download has not changed")
	check := flag.Bool("check", false, "only report whether the database exists and has the format this version needs")
	flag.Parse()

	if *check {
		if err := format.CheckFile(filepath.Join(*dir, "shows.db")); err != nil {
			log.Fatal(err)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()

	if err := run(ctx, *dir, *minShows, *skipDownload, *force); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, dir string, minShows int, skipDownload, force bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	archive := filepath.Join(dir, "podcastindex_feeds.db.tgz")
	dump := filepath.Join(dir, "podcastindex_feeds.db")
	out := filepath.Join(dir, "shows.db")

	if !skipDownload {
		log.Print("downloading")
		if err := importer.Download(ctx, http.DefaultClient, importer.DumpURL, archive); err != nil {
			return err
		}
	}
	if !force && importer.Current(out, archive) {
		log.Print("database is already up to date")
		return nil
	}
	log.Print("unpacking")
	if err := importer.Extract(archive, dump); err != nil {
		return err
	}
	defer os.Remove(dump) // 5 GB, and rebuilt from the archive next time

	log.Print("building")
	n, err := importer.Build(ctx, dump, out, minShows)
	if err != nil {
		return err
	}
	log.Printf("wrote %d shows to %s", n, out)
	return nil
}
