# Running with Docker (experimental)

The deploy script in the [README](README.md) is still the supported way to install. This is a trial
of the same server in containers.

## Start

Needs Docker Engine with Compose and about 20 GB of free disk. Run the `docker` commands with
`sudo` if your user is not in the `docker` group. Membership of that group is as powerful as root.

    cd ~/podcast-api
    ./docker-setup.sh

The script writes `.env`, creates the data folder, builds the image, builds the database if there
is none, and starts the server. It is safe to run again, and keeps an existing `.env`.

## Settings

They are in `.env`, which Compose reads even under `sudo`. [.env.example](.env.example) lists them.

| Setting | Default | Meaning |
| ------- | ------- | ------- |
| `PUID`, `PGID` | `1000` | Owner of the data folder |
| `PODCAST_PORT` | `8090` | Port on this machine |
| `PODCAST_DATA` | `./data` | Database and download folder |

After changing one, run `./docker-setup.sh` again.

The port is open to this machine only. `tailscale funnel` and `tailscale serve` work as described
in the README.

## Update

Code:

    git pull && docker compose up -d --build

Data, every Sunday at 03:00. Add this line with `sudo crontab -e` (or `crontab -e` if your user is
in the `docker` group), with the full path of your clone:

    0 3 * * 0 cd /home/you/podcast-api && (docker compose run --rm -T importer && docker compose restart server) 2>&1 | logger -t podcast-update

Read the results with `journalctl -t podcast-update`. Restarting the server clears any bans.

The importer skips the build when the download has not changed. After a change to indexing or
ordering, update the code as above, then force a rebuild:

    docker compose run --rm importer importer -data /data --force && docker compose restart server

The first `importer` is the Compose service and the second is the program in it.

## Logs

`docker compose logs server` shows them. Docker keeps up to three files of 10 MB and drops the
oldest. A change to this limit applies when the container is recreated.

## Resources

A full build of 4.4 million shows took 10 minutes on a Beelink mini PC, and the importer was seen
to peak around 1.25 GiB of memory. `compose.yaml` limits the importer to 2 GB and the server to
512 MB, so neither can crowd out other containers.

## Alongside or instead of the systemd install

To try it while the systemd service keeps running, use another port, and do not run the Docker
importer on the same data folder:

    PODCAST_PORT=8091 ./docker-setup.sh
    docker compose down                    # when finished

From a second clone, to use the data you already have:

    PODCAST_PORT=8091 PODCAST_DATA=$HOME/podcast-api/data ./docker-setup.sh

These only apply when there is no `.env` yet; after that, edit the file.

The server only reads `data/`. To switch over for good, stop the systemd units first:

    systemctl --user disable --now podcast-api podcast-api-update.timer

## Caller addresses

Requests from the host reach the container from the gateway of its private network, not from
`127.0.0.1`. The server is told to trust that address to say who is really calling. Without that,
every caller would share one rate limit and they could be banned together.

| Value | Default | Where in `compose.yaml` |
| ----- | ------- | ----------------------- |
| Gateway | `172.30.90.1` | `x-gateway`, near the top |
| Subnet | `172.30.90.0/24` | `networks`, at the bottom |

If the subnet clashes with another network, change both, keeping the gateway inside the subnet. For
example, use `172.30.91.1` and `172.30.91.0/24`. Then recreate the network:

    docker compose down && docker compose up -d server

To check it, search once from another device through Tailscale and run
`docker compose logs server`. The line should show that device's address, not the gateway's.

## Not done yet

- On Linux, the server and caller addresses have been tried through `tailscale serve`, not Funnel.
- The weekly update job and the memory limits have not been through a scheduled run.
- Unlike `deploy.sh`, there are no tests before a restart and no automatic rollback.
- Nothing publishes a prebuilt image, and CI does not build one.
