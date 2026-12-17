# MangaHub

MangaHub is a Go manga-library application with a Gin HTTP backend, a separate
gRPC catalog service, and a `tview` terminal client. The backend uses SQLite
for users and reading progress; the catalog service owns its separate manga
database.

## Requirements

- Go 1.25 or newer
- PowerShell on Windows (the commands below also work with small syntax changes
  in other shells)

## Run locally

Start each process in a separate PowerShell window from the repository root.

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
# Window 3: the TUI connects to localhost using the configured default ports.
go run ./cmd/tui
```

Default ports are HTTP/WebSocket `8080`, TCP `9090`, UDP `9091`, and gRPC
`9092`. Override them with `HTTP_ADDR`, `TCP_ADDR`, `UDP_ADDR`,
`CATALOG_ADDR`, and `CATALOG_LISTEN_ADDR`. Database paths are configurable
with `BACKEND_DB` and `CATALOG_DB`. `BACKEND_HOST` controls the host used by
the TUI. `JWT_SECRET` is required by the backend; `ADMIN_USERNAMES` is a
comma-separated list whose members receive admin claims when they log in.

In the TUI, use F2 to browse, Enter to view details, F9 to log in or register,
F4 for My Library, F5 to update reading progress, F6 for discussion, F7 for
notifications, F8 for connection status, and Ctrl+Q to exit. Tab and
Shift+Tab move focus within the Browser, Details, and Discussion screens.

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

`GET /api/health` returns backend liveness and the catalog state. Manga
search/details are public; library and release endpoints require a JWT.
Releasing chapters requires an admin token and broadcasts a best-effort UDP
notification after the catalog update succeeds.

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