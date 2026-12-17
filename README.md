# MangaHub

MangaHub is a Go manga-library application with a Gin HTTP backend, a separate
gRPC catalog service, and a `tview` terminal client. The backend uses SQLite
for users and reading progress; the catalog service owns its separate manga
database. Protocol details are in [`docs/contract.md`](docs/contract.md).

| Program | Role | Protocols |
|---|---|---|
| `cmd/catalog` | Manga catalog, `data/catalog.db`, seeded with 30 demo manga | gRPC server |
| `cmd/backend` | Accounts, library and progress (`data/backend.db`), progress sync, new-chapter alerts, discussion | HTTP (Gin), WebSocket, TCP, UDP; gRPC client |
| `cmd/tui` | Terminal client | HTTP, WebSocket, TCP, UDP |

## Requirements

- Go 1.25 or newer
- PowerShell on Windows (the commands below also work with small syntax changes
  in other shells)
- No C compiler, database server or Docker: SQLite is the pure-Go
  `modernc.org/sqlite` driver.

## Configuration

All settings are environment variables. The programs do **not** read a `.env`
file; `.env.example` only lists the variables and their defaults. Set them in
the window that starts the program (`$env:NAME = "value"` lasts until that
window is closed).

| Variable | Used by | Default | Meaning |
|---|---|---|---|
| `JWT_SECRET` | backend | *(none, required)* | Key that signs login tokens; the backend refuses to start without it |
| `ADMIN_USERNAMES` | backend | *(empty)* | Comma-separated users who get admin claims at login (release endpoint) |
| `HTTP_ADDR` | backend, tui | `:8080` | HTTP REST API and WebSocket `/ws` |
| `TCP_ADDR` | backend, tui | `:9090` | TCP progress sync |
| `UDP_ADDR` | backend, tui | `:9091` | UDP new-chapter alerts |
| `CATALOG_LISTEN_ADDR` | catalog | `:9092` | Address the gRPC catalog listens on |
| `CATALOG_ADDR` | backend | `localhost:9092` | Address the backend dials; must match the one above |
| `BACKEND_DB` | backend | `data/backend.db` | Users and libraries |
| `CATALOG_DB` | catalog | `data/catalog.db` | Manga catalog |
| `BACKEND_HOST` | tui | `localhost` | Backend host; the TUI takes the ports from `HTTP_ADDR`, `TCP_ADDR`, `UDP_ADDR` |

## Run locally

Start each process in a separate PowerShell window from the repository root,
in this order.

```powershell
# Window 1: the gRPC catalog creates and seeds data/catalog.db on first run.
go run ./cmd/catalog
```

```powershell
# Window 2: the Gin backend requires a JWT secret.
$env:JWT_SECRET = "replace-with-a-local-development-secret"
$env:ADMIN_USERNAMES = "teacher"
go run ./cmd/backend
```

```powershell
# Window 3 (and 4 for a two-session sync demo): the TUI connects to localhost
# using the configured default ports.
go run ./cmd/tui
```

The backend also starts if the catalog is not running: catalog-dependent
requests return `503` and `GET /api/health` reports `"catalog":"down"` until
the catalog is back.

In the TUI, use F2 to browse, Enter to view details, F9 to log in or register,
F4 for My Library, F5 to update reading progress, F6 for discussion, F7 for
notifications, F8 for connection status, F1 for help, and Ctrl+Q to exit. Tab
and Shift+Tab move focus within the Browser, Details, and Discussion screens.

To start again with empty data, stop all programs and delete the `data/` folder.

## Demo accounts

No accounts are created automatically; `data/backend.db` starts empty. Register
them in the TUI (F9) or with `POST /api/auth/register`:

- `teacher`: admin, because `ADMIN_USERNAMES=teacher` above; needed to release chapters.
- `alice`, `bob`: normal users.

Usernames are 3–32 characters (letters, digits, `_`); passwords are 6–72 characters.

## HTTP examples

Register and log in:

```powershell
$credentials = @{ username = "alice"; password = "secret123" } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/auth/register `
  -ContentType "application/json" -Body $credentials
$login = Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/auth/login `
  -ContentType "application/json" -Body $credentials
$headers = @{ Authorization = "Bearer $($login.token)" }
```

Add a manga and update reading progress:

```powershell
$body = @{ manga_id = "one-piece" } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/library `
  -Headers $headers -ContentType "application/json" -Body $body
$body = @{ current_chapter = 25; status = "reading" } | ConvertTo-Json
Invoke-RestMethod -Method Put `
  -Uri http://localhost:8080/api/library/one-piece/progress `
  -Headers $headers -ContentType "application/json" -Body $body
```

Release a new chapter (log in as `teacher` first, as above). `chapter` is the
new total and must be higher than the current one:

```powershell
$body = @{ chapter = 1101 } | ConvertTo-Json
Invoke-RestMethod -Method Post `
  -Uri http://localhost:8080/api/admin/manga/one-piece/release `
  -Headers $headers -ContentType "application/json" -Body $body
```

`GET /api/health` returns backend liveness and the catalog state. Manga
search/details are public; library and release endpoints require a JWT.
Releasing chapters requires an admin token and broadcasts a best-effort UDP
notification after the catalog update succeeds; the response's `notified`
field counts datagrams sent, not delivered.

TCP progress synchronization uses newline-delimited JSON over one TCP stream.
The authenticated session ID is sent with HTTP progress updates to suppress
an echo to the originating session. UDP uses one client socket for both
subscription and alerts; datagram delivery is best effort.

## Validate

```powershell
go test -count=1 ./...
go build ./cmd/catalog ./cmd/backend ./cmd/tui
go vet ./...
```

## Known limitations

- **UDP is best effort.** Alerts are not acknowledged or resent; a client that
  is offline misses them. A subscription expires after 10 minutes without a new
  `subscribe`; the TUI re-subscribes every 5 minutes while logged in.
- **No `.env` loading.** Variables must be set in the shell (see Configuration).
- **Library list speed.** `GET /api/library` asks the catalog for each entry one
  after another (2 s timeout each), so a large library with a slow catalog can
  exceed the TUI's 5 s HTTP timeout.
- **Catalog health check.** The catalog has no health RPC; `/api/health`
  treats any gRPC reply to a small search as "up".
- **No Redis.** The optional cache (F07) is not implemented; `REDIS_ADDR` is unused.
- **Race detector.** `go test -race ./...` needs cgo and a C compiler, which the
  Windows development machine does not have.
