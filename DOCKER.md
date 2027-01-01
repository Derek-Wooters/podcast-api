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

Requests from the host reach the container from the network's gateway, `172.30.90.1`, so the server
is started with `-trusted-proxy 172.30.90.1`. Without it, every caller would share one rate limit.
If that subnet is already in use, change it and the flag together in `compose.yaml`.

## Not done yet

- On Linux, the server and caller addresses have been tried through `tailscale serve`, not Funnel.
- A full database build in a container has not been run, and memory use is not measured.
- Unlike `deploy.sh`, there are no tests before a restart and no automatic rollback.
- Nothing publishes a prebuilt image, and CI does not build one.
