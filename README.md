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

## Server (Debian, Tailscale Funnel)

Clone into your home folder and run the setup once. The services expect `~/podcast-api`.

    git clone https://github.com/Derek-Wooters/podcast-api.git ~/podcast-api
    ~/podcast-api/deploy/setup.sh

Setup publishes the API with [Tailscale Funnel](https://tailscale.com/kb/1223/funnel), so callers
do not need Tailscale. Anyone who has the address can search; each address is limited to 5
searches a second. An address that keeps going is banned for 1 minute, then 10 minutes, 1 hour and
24 hours. Bans are logged, and restarting the server clears them. Only port 8090 is forwarded. To take it off the internet:

    sudo tailscale funnel --https=8443 off

After pushing a change, rebuild on the server:

    ~/podcast-api/deploy/deploy.sh          # code changes
    ~/podcast-api/deploy/deploy.sh --data   # also rebuild the database

New data is fetched every Sunday at 03:00. Logs:

    journalctl --user -u podcast-api -u podcast-api-update

## Test

    go test ./...
    PODCAST_DB=$PWD/data/shows.db go test -v -run TestQuality ./search   # real searches
