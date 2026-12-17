# Local Network Music Streaming Multi MPD Service

A Go service that gives a group of people on the same local network (LAN) one shared, read-only music library and, for each client, a private MPD playback instance (worker) in a Docker container. After logging in, each client receives its own control (TCP) and audio stream (HTTP) addresses, its own queues/playlists and state, isolated from other clients. Administration happens over an HTTP API; playback is controlled with any existing MPD client program (e.g. `mpc`, an iOS MPD client).

Main module — the worker manager (`manager.go`): authenticates the client (SQLite + bcrypt), applies the rules (1 active worker per client, max 5 at a time, unique ports, rollback on failed start, release on logout) and orchestrates Docker containers through the `WorkerRuntime` interface. Tests use `FakeRuntime`; real runs use `DockerRuntime`, which creates `mpd-worker` containers with the shared library folder (read-only) and a private per-client state folder.

Part I design document: [`1-etapo-ataskaita.md`](1-etapo-ataskaita.md).

## Requirements

- **Docker** (Engine or Docker Desktop) — to run worker and manager containers. Tested with Docker Desktop 4.99 / Engine 29.9.3 (linux/arm64, macOS).
- **Go 1.27.4** (see `go.mod`) — host (dev) mode and tests only; not needed for compose mode.
- Optional: `curl` (API demo), `mpc` (included in worker container), `sqlite3` CLI (database inspection).

## Quick start (compose)

1. Build the worker image (once, and whenever `worker/` changes):

   ```bash
   docker build -t mpd-worker ./worker
   ```

2. Set absolute host paths (copy the example, edit the values):

   ```bash
   cp .env.example .env
   # .env must contain, e.g.:
   # HOST_LIBRARY_PATH=/Users/you/Music
   # HOST_DATA_DIR=/Users/you/mpd-service/data
   ```

   Note: compose uses `.env` for interpolation in the same directory; alternatively `export HOST_LIBRARY_PATH=... HOST_DATA_DIR=...` in the same terminal (variables live only for that session).

3. Start:

   ```bash
   docker compose up -d --build
   docker compose ps
   docker compose logs manager
   ```

4. Stop (worker containers are removed cleanly via the manager SIGTERM handler):

   ```bash
   docker compose down
   ```

The library (music files) and `data/` (client DB + state) stay on the host — not in images and not in the git repository (see `.gitignore`, `.dockerignore`).

## Running on the host (without compose)

```bash
go run .                                            # fake runtime, DB: ./clients.db
LIBRARY_PATH=library RUNTIME=docker go run .        # real Docker workers
```

## Configuration

All settings are environment variables (defaults shown):

| Variable | Default | Meaning |
|---|---|---|
| `PORT` | `8080` | Manager HTTP API port |
| `RUNTIME` | `fake` | `fake` (simulation/tests) or `docker` (real MPD containers) |
| `WORKER_IMAGE` | `mpd-worker:latest` | Worker image used by `docker run` |
| `DB_PATH` | `clients.db` | SQLite clients DB path (compose: `/app/data/clients.db`) |
| `LIBRARY_PATH` | `/music` | Library path from the manager process's point of view (compose: `/music`; host docker mode: e.g. `library`) |
| `MAX_WORKERS` | `5` | Maximum number of simultaneously active workers |
| `HOST_LIBRARY_PATH` | — | Absolute host music folder for sibling containers (required in compose) |
| `HOST_DATA_DIR` | — | Absolute host data folder for sibling containers (required in compose) |
| `WORKER_DIAL_HOST` | `127.0.0.1` | Host used to dial published worker ports (compose: `host.docker.internal`) |

Example (no real secrets): `PORT=8080 MAX_WORKERS=5 LIBRARY_PATH=library RUNTIME=docker go run .`

## Demo clients

On first startup with an empty database, demo clients are seeded in code (`SeedDemoClients`, `store.go`): passwords are stored only as bcrypt hashes.

| User | Password | Role |
|---|---|---|
| `jonas` | `pass1` | `admin` |
| `ona` | `pass2` | `member` |
| `marius` | `pass3` | `member` |
| `petras` | `pass4` | `member` |
| `laura` | `pass5` | `member` |
| `tomas` | `pass6` | `member` |

Deleting the DB file (`clients.db`, or `data/clients.db` in compose mode) and restarting recreates them.

## API demonstration

```bash
# 1) Login (jonas gets worker 6601/8001, a token and the MPD password)
curl -s -X POST localhost:8080/login -H 'Content-Type: application/json' -d '{"clientId":"jonas","password":"pass1"}'; echo

# 2) Save tokens
TOKEN_ADMIN=$(curl -s -X POST localhost:8080/login -H 'Content-Type: application/json' -d '{"clientId":"jonas","password":"pass1"}' | python3 -c 'import sys,json; print(json.load(sys.stdin)["token"])')
TOKEN_USER=$(curl -s -X POST localhost:8080/login -H 'Content-Type: application/json' -d '{"clientId":"ona","password":"pass2"}' | python3 -c 'import sys,json; print(json.load(sys.stdin)["token"])')

# 3) Without a token — 401
curl -s -w "\n%{http_code}\n" localhost:8080/workers

# 4) Member token — sees only own worker; admin token — sees all
curl -s -H "Authorization: Bearer $TOKEN_USER" localhost:8080/workers; echo
curl -s -H "Authorization: Bearer $TOKEN_ADMIN" localhost:8080/workers; echo

# 5) Member tries to log out another client — 403
curl -s -w "\n%{http_code}\n" -H "Authorization: Bearer $TOKEN_USER" -X POST localhost:8080/logout -H 'Content-Type: application/json' -d '{"clientId":"jonas"}'

# 6) MPD control requires the MPD password (same as the account password)
docker exec mpd-jonas mpc -h 127.0.0.1 status; echo exit=$?
docker exec mpd-jonas mpc -h 127.0.0.1 -P pass1 status

# 7) Logout revokes the token; reusing it — 401
curl -s -H "Authorization: Bearer $TOKEN_USER" -X POST localhost:8080/logout -H 'Content-Type: application/json' -d '{"clientId":"ona"}'; echo
curl -s -w "\n%{http_code}\n" -H "Authorization: Bearer $TOKEN_USER" localhost:8080/workers

curl -s -H "Authorization: Bearer $TOKEN_ADMIN" -X POST localhost:8080/logout -H 'Content-Type: application/json' -d '{"clientId":"jonas"}'; echo
docker ps   # worker containers removed
```

Quota (5 active workers): a sixth distinct client receives `409 {"error":"no free worker slots"}`.

iOS MPD client: on the same LAN Wi-Fi, connect to `<host_IP>:6601` (host IP, e.g. `ipconfig getifaddr en0` on macOS), enter the account password in the server password field; open the audio stream at `http://<host_IP>:8001/` (e.g. in the app's playback or VLC).

## Tests

```bash
go test ./... -v
go vet ./...
```

Tests cover manager rules (normal, quota, error, rollback, logout, isolation, shutdown, tokens), the SQLite store, password fragment generation, host path resolution, and HTTP API authentication. Tests use `FakeRuntime`/in-memory store — Docker is not required.

## Structure

- `manager.go` — main module: authentication, sessions/tokens, worker allocation and rules
- `runtime.go` — `WorkerRuntime` interface, `WorkerSpec`/`Endpoint`, `FakeRuntime`
- `docker.go` — real runtime: `docker run`/`rm`, readiness, authenticated `update`, orphan cleanup, per-client password fragment
- `store.go` — clients: SQLite schema (`id`, `username`, `password_hash`, `role`), bcrypt, demo seeding
- `api.go` — HTTP: `POST /login`, `POST /logout`, `GET /workers` (Bearer tokens, role checks)
- `main.go` — configuration from environment, startup, graceful SIGINT/SIGTERM shutdown
- `worker/Dockerfile`, `worker/mpd.conf` — MPD worker image: FLAC stream (compression 5), `faad` disabled, `default_permissions ""` plus per-client `mpd-password.conf` fragment (generated into `data/<user>/`, mounted read-only)
- `Dockerfile`, `docker-compose.yml`, `.env.example` — manager container and one-command deployment

## Changing worker configuration

Worker settings live in `worker/mpd.conf`, baked into the `mpd-worker` image at build time (`worker/Dockerfile` copies it to `/etc/mpd.conf`). The per-client password fragment is separate — it overlays only the `password`/`default_permissions` lines at container creation, so changing it never requires a rebuild.

To change worker settings (e.g. stream encoder, bitrate/compression, enabled decoders):

1. Edit `worker/mpd.conf`.
2. Rebuild the worker image:

   ```bash
   docker build -t mpd-worker ./worker
   ```

3. Recreate workers — already-running containers keep the old baked config until recreated. Either have users log out and back in (new logins spawn containers from the new image; their `data/<user>/` state, playlists and password fragment are preserved/regenerated), or restart the manager (`docker compose down && docker compose up -d`, or Ctrl+C + rerun in host mode — the SIGTERM handler stops all workers), then log in again.
4. Verify: `docker ps` shows worker containers created after the rebuild, and playback/control work, e.g. `docker exec mpd-<user> mpc -h 127.0.0.1 -P <password> status`. Check `data/<user>/mpd.log` if a worker fails to start.

Manager settings behave differently: env-only changes (ports, `MAX_WORKERS`, paths) need only a manager restart/recreate (`docker compose up -d`), while code changes need `docker compose up -d --build`.

## Data and configuration

- `clients` table (SQLite): `id`, `username` (unique), `password_hash` (bcrypt), `role` (`admin`|`member`)
- `data/<user>/` — private MPD state: `mpd.db` (index), `state` (queue and playback state), `playlists/*.m3u` (saved playlists), `mpd.log`, `mpd-password.conf` (0600 permissions)
- Library mounted read-only (`/music:ro`); MPD never writes to it

## Known limitations

- The HTTP audio stream has no authentication (MPD httpd limitation) — accessible to anyone who knows the URL; the system is intended for a LAN.
- AAC: Alpine `faad`/`ffmpeg` decoders rejected one specific test `.aac` file (valid ADTS LC header, but decoders fail on the first frame); FLAC/MP3/WAV work. `faad` is disabled in config, the ffmpeg decoder is used.
- Running workers see library changes only at startup (`update` on creation); running workers need a manual `mpc update` or re-login.
- Tokens are kept only in manager memory; after a manager restart, clients log in again.
- In compose mode the manager container mounts the host Docker socket (to create sibling containers) — equivalent to root on the host; use only on a local/trusted network.

## Troubleshooting

- `listen tcp :8080: bind: address already in use` — an old manager process: `lsof -iTCP:8080 -sTCP:LISTEN -nP`, stop it with `kill -INT <PID>`.
- Compose interpolation error for missing `HOST_LIBRARY_PATH`/`HOST_DATA_DIR` — set them in `.env` file or `export` in the same terminal.
- Worker does not start (`docker run` error) — check that the `mpd-worker` image is built (`docker build -t mpd-worker ./worker`) and that no old containers with the same name remain (`docker ps`).
