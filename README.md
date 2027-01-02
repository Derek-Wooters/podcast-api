# podcast-api

Self-hosted podcast search that answers with the same field names as Apple's podcast search. It is
built from the [Podcast Index](https://podcastindex.org) database download, and was written for the
Easy Radio app. It finds shows, not episodes.

## Requirements

To install it as a service:

- Debian or Ubuntu with systemd, on 64-bit x86 or ARM (`amd64` or `arm64`)
- A normal user account that can use `sudo`, and `git`
- About 20 GB of free disk
- For public access only: [Tailscale](https://tailscale.com/download/linux), signed in, on an
  account that can use Funnel

The first setup downloads about 2 GB and builds a database of about 5 GB. Building 4.4 million
shows took 10 minutes on a Beelink mini PC and peaked around 1.25 GiB of memory (measured in
Docker).

## Install

    sudo apt-get install -y git
    git clone https://github.com/Derek-Wooters/podcast-api.git ~/podcast-api
    ~/podcast-api/deploy/setup.sh            # answers on this machine only
    ~/podcast-api/deploy/setup.sh --public   # or: also publish it to the internet

Run setup as your normal user, not with `sudo`. It installs Go in `~/.local/go` if it is not there,
builds the server and the database, and starts the server on port 8090 with a weekly data update,
both as systemd user units. It is safe to run again.

The clone can live elsewhere, as long as its path has only letters, digits, `/ . _ -`. The commands
below assume `~/podcast-api`. If you move it, run `deploy/deploy.sh` from the new place.

Check that it works:

    curl "http://127.0.0.1:8090/health"
    curl "http://127.0.0.1:8090/search?term=against+the+rules&limit=3"

There is also an experimental [Docker setup](DOCKER.md).

## Who can reach it

By default only the machine itself can. Pick one of these to open it up.

**The internet**, with [Tailscale Funnel](https://tailscale.com/kb/1223/funnel). Run
`setup.sh --public`. Callers do not need Tailscale, and anyone who has the address can search.
`tailscale funnel status` shows the address, which looks like
`https://your-machine.your-tailnet.ts.net:8443`. If Funnel is not enabled for your account,
Tailscale says how to enable it at the end of setup; run setup again if it stopped there. Only
port 8090 is forwarded. To take it off the internet:

    sudo tailscale funnel --https=8443 off

Running `setup.sh` again without `--public` does not turn Funnel off.

**Your tailnet only**:

    sudo tailscale serve --bg --https=8443 http://127.0.0.1:8090

**Your local network**. Run `systemctl --user edit podcast-api`, add these lines, then run
`systemctl --user restart podcast-api`. Use your clone's path if it is not `~/podcast-api`.

    [Service]
    ExecStart=
    ExecStart=%h/podcast-api/bin/server -db %h/podcast-api/data/shows.db -addr 0.0.0.0:8090

This serves plain HTTP to anything that can reach port 8090.

**Your own reverse proxy**. Run it on the same machine, forward to `127.0.0.1:8090`, and have it
set `X-Forwarded-For`. The server trusts that header only from the same machine. Without it, or
with a proxy in a container or on another host, every caller shares one rate limit and they can be
banned together.

## API

### `GET /search?term=&limit=`

`limit` defaults to 50 and is capped at 200. `term` may be at most 200 bytes, and its last word may
be incomplete. Other parameters are ignored.

    {
      "resultCount": 1,
      "results": [
        {
          "collectionName": "Against the Rules: Blockers Companion Podcast",
          "artistName": "Pushkin Industries",
          "artworkUrl600": "https://example.com/image.jpg",
          "feedUrl": "https://example.com/podcast.rss"
        }
      ]
    }

These four fields are the only ones returned for a show. An app that needs others from Apple's API,
such as `collectionId`, will not work without changes. `artworkUrl600` is whatever image the feed
gives, so it may not be 600 pixels. There are no CORS headers, so a web page on another domain
cannot read the results.

Shows that Podcast Index lists with an `http://` address are left out, unless their host is known to
serve feeds over `https` too. Those hosts are listed in `importer/hosts.go`.

Errors are JSON with a `message`:

| Status | Meaning |
| ------ | ------- |
| 400 | `term` is too long, or `limit` is not a positive number |
| 429 | Too many searches. While banned, `Retry-After` gives the seconds left |
| 500 | The search failed; see the logs |
| 503 | Too many searches are running at once, or the search took longer than 3 seconds |

### `GET /health`

    {"shows": 4430285, "status": "ok", "updated": "2027-01-03T09:30:00Z"}

`updated` is when the database in use was built. It is rebuilt only when the download has changed,
but a date several weeks old suggests that updates are failing. It answers 503 if the database
cannot be read. It is not rate limited.

## Limits

Each address (each `/64` for IPv6) may search 5 times a second, with bursts of 20. An address that
keeps going is banned for 1 minute, then 10 minutes, 1 hour and 24 hours. Bans are logged, and
restarting the server clears them. At most 8 searches run at once. To change these, edit the
constants in `routes/limit.go`.

## Isolation

The service cannot gain privileges, and may use at most 1 GB of memory. Where the system allows it,
the server also sees nothing of your home folder except its own `bin` and `data`, and cannot write
to any file. `deploy.sh` tries this first, and warns if it has to leave it out because users may
not create namespaces, as on some Ubuntu systems. To see whether it is on:

    systemctl --user show podcast-api -p ProtectHome

`tmpfs` means it is. This covers the server only, not the weekly update, which needs to write.

## Logs and privacy

The server logs each request with the caller's address, but not what they searched for. To log
search terms too, add `-log-terms` to the server's command with `systemctl --user edit`, as shown
for the local network above. Bans are logged with the address.

## Update

To install newer code:

    ~/podcast-api/deploy/deploy.sh          # code changes
    ~/podcast-api/deploy/deploy.sh --data   # also fetch new data and rebuild the database

`deploy.sh` pulls, tests, builds and restarts. If the new code needs a different database format, it
rebuilds the database first, while the old server keeps running. If the new version is not healthy,
the previous version and database are put back.

New data is fetched every Sunday at 03:00. The database it replaces is kept as
`data/shows.db.prev` until the next rebuild, and is put back if the server does not work with the
new one.

## Troubleshooting

    systemctl --user status podcast-api
    journalctl --user -u podcast-api -u podcast-api-update

- **`something else is already using port 8090`**: stop the other program. The port is fixed in the
  deploy scripts.
- **`database has format N but this version needs M`**: run `deploy/deploy.sh`, which rebuilds it.
- **The build stops partway**: check free disk space with `df -h ~`, then run setup again.
- **`only N shows, need at least 3000000`**: the download was incomplete or the data changed. The
  old database is kept.

## Uninstall

If you shared it over Tailscale, turn that off first, with `funnel` or `serve` to match:

    sudo tailscale funnel --https=8443 off

Then remove the services and the files, including the database. If the [Docker setup](DOCKER.md)
uses this clone's `data` folder (`PODCAST_DATA` in its `.env`), skip the last line or move the
folder first.

    systemctl --user disable --now podcast-api podcast-api-update.timer
    rm -r ~/.config/systemd/user/podcast-api*
    systemctl --user daemon-reload
    rm -rf ~/podcast-api

Setup may also have installed Go in `~/.local/go` and turned on lingering for your user. Remove
those only if nothing else uses them: `rm -rf ~/.local/go` and `sudo loginctl disable-linger $USER`.

## Develop

Needs Go 1.21 or newer, which fetches the toolchain named in `go.mod`.

    go run ./cmd/importer     # download and build data/shows.db
    go run ./cmd/server       # listen on 127.0.0.1:8090
    go run ./cmd/search dan barreir

    go test ./...
    PODCAST_DB=$PWD/data/shows.db go test -v -run TestQuality ./search   # real searches

Restart the server after the importer replaces the database. After changing what the importer
writes, raise `Version` in `format/format.go`, so that deploys rebuild the database.

GitHub Actions can run these checks, but only if you turn them on. In your repository, add a
variable named `CI_ENABLED` with the value `true` under Settings, Secrets and variables, Actions,
Variables. It then runs on pushes, pull requests and every Monday. Without it, you can still start
a run by hand from the Actions tab. Installing and updating a server do not depend on it.

## License and data

The code is under the [MIT License](LICENSE). The show data comes from
[Podcast Index](https://podcastindex.org) and is not covered by that license; check their terms
before you redistribute it.
