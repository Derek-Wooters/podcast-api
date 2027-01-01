# Running with Docker (experimental)

The deploy script in the [README](README.md) is still the supported way to install. This is a trial
of the same server in containers.

## Start

Needs Docker Engine with Compose and about 20 GB of free disk. Run the `docker` commands with
`sudo` if your user is not in the `docker` group. Membership of that group is as powerful as root.

    cd ~/podcast-api
    mkdir -p data                          # or Docker creates it owned by root
    printf 'PUID=%s\nPGID=%s\n' "$(id -u)" "$(id -g)" > .env
    docker compose build
    docker compose run --rm importer       # downloads and builds the database
    docker compose up -d

    curl http://127.0.0.1:8090/health

The port is open to this machine only. `tailscale funnel` and `tailscale serve` work as described
in the README.

## Update

Code:

    git pull && docker compose up -d --build

Data, for example from `crontab -e` every Sunday at 03:00:

    0 3 * * 0 cd $HOME/podcast-api && docker compose run --rm importer && docker compose restart server

## Alongside or instead of the systemd install

To try it while the systemd service keeps running, use another port, and do not run the Docker
importer on the same data folder:

    echo PODCAST_PORT=8091 >> .env
    docker compose up -d --build server
    docker compose down                    # when finished

To try it from a second clone using the data you already have, also add
`PODCAST_DATA=/home/you/podcast-api/data` to `.env`. Settings go in `.env` because `sudo` drops
variables set in your shell.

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
- A full database build in a container has not been run, and memory use is not measured.
- Unlike `deploy.sh`, there are no tests before a restart and no automatic rollback.
- Nothing publishes a prebuilt image, and CI does not build one.
