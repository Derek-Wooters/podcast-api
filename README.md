# podcast-api

Podcast search for the Easy Radio app, built from the
[Podcast Index](https://podcastindex.org) database download. It finds shows, not episodes.

## Run

Needs Go 1.21 or newer, which fetches the toolchain named in `go.mod`.

    go run ./cmd/importer     # download and build data/shows.db (about 20 GB of free disk)
    go run ./cmd/server       # listen on 127.0.0.1:8090
    go run ./cmd/search dan barreir

## API

- `GET /search?term=&limit=` returns the same field names as Apple's podcast search.
  `limit` defaults to 50 and is capped at 200.
- `GET /health` reports whether the database can be read, and how many shows it holds.

Restart the server after the importer replaces the database.

## Test

    go test ./...
    PODCAST_DB=$PWD/data/shows.db go test -v -run TestQuality ./search   # real searches
