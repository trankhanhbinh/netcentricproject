# MangaHub — Interface Contract (A ↔ B)

Status: **DRAFT** — every item below must be agreed by both A and B before code depends on it.
Source of truth for requirements: `docs/spec.pdf` (v3.0). This file only pins down what the spec leaves open.

How to use: for each item, fill **Decision** and initials. "Proposed" is A's suggested default, not a decision.

Owner legend: **A** = Person A (auth, library, TCP, UDP, admin release) · **B** = Person B (gRPC catalog, search/details, WS chat, TUI shell) · **A+B** = shared.

---

## 1. gRPC catalog boundary (B owns `.proto`, A is a consumer)

### 1.1 Manga ID format — A+B
- Proposed: string slug, lowercase, `[a-z0-9-]+` (e.g. `one-piece`), matching the spec examples. Used as-is in HTTP paths, SQLite `user_library.manga_id`, TCP and UDP messages.
- Decision: ______

### 1.2 `UpdateChapters` shape — B (A calls it from the release endpoint)
- Proposed request: `{ manga_id, total_chapters }` (absolute new total, not "+1").
- Proposed response: the updated `Manga` (so A can broadcast the new total).
- Proposed errors: unknown ID → `NotFound`; new total ≤ current total or < 0 → `InvalidArgument`.
- Decision: ______

### 1.3 Shared gRPC client in Gin — A+B
- A needs `GetManga` too: to validate `0 ≤ current_chapter ≤ total_chapters` and to 404 on `POST /api/library` for unknown manga.
- Proposed: one package `internal/catalogclient` (owner: B) wrapping the generated client; one connection created in `cmd/backend`, injected into both A's and B's handlers.
- Proposed deadline: **2 s** per call, set via `context.WithTimeout` inside the wrapper.
- Decision: ______

### 1.4 gRPC status → HTTP status mapping — A+B (one shared helper)
| gRPC | HTTP |
|---|---|
| `NotFound` | 404 |
| `InvalidArgument` | 400 |
| `Unavailable`, `DeadlineExceeded` | 503 |
| anything else | 500 |
- Decision: ______

### 1.5 Library list needs titles — A+B
- `user_library` stores only `manga_id`. My Library screen needs title + total chapters.
- Options: (a) backend calls `GetManga` per row (N calls); (b) B adds a batch RPC, e.g. `GetMangaBatch(ids)`; (c) TUI fetches details itself.
- Proposed: (a) for now (library sizes are small); if catalog is down, return rows with `title` empty rather than failing the whole list. Revisit (b) later if time allows.
- Decision: ______

### 1.6 Redis invalidation (only if B implements F07) — A+B
- After `UpdateChapters` succeeds in A's release handler, the `manga:<id>` cache key must be deleted.
- Proposed: B's `catalogclient` (or cache wrapper) exposes `UpdateChapters` that invalidates internally, so A's handler doesn't know Redis exists.
- Decision: ______

---

## 2. Auth shared by HTTP, TCP, UDP, WS — A

### 2.1 JWT
- Proposed: HS256, secret from env `JWT_SECRET` (required at startup, no hardcoded default in code; `.env.example` holds a dummy). Claims: `sub` = user id (string), `username`, `exp` = now + **24 h**, `iat`.
- Admin flag: see 4.1.
- Decision: ______

### 2.2 How each channel carries the token
| Channel | Proposed |
|---|---|
| HTTP | `Authorization: Bearer <jwt>` |
| WebSocket `/ws` (B) | `Authorization: Bearer <jwt>` header on the upgrade request (Gorilla `Dialer.Dial` accepts headers); reuse A's middleware |
| TCP | first line `{"type":"auth","token":"<jwt>"}` |
| UDP | `token` field in every subscribe/unsubscribe datagram |
- Decision: ______

### 2.3 Shared validation function — A
- Implemented in PR #2. The parser is a method, not a free function, because it needs the secret:
  - `tokens := auth.NewTokens(secret, ttl)` — created once in `cmd/backend`, passed to whoever verifies tokens.
  - `tokens.Parse(raw string) (auth.Identity, error)` — HS256 only, expiry required; any failure wraps `auth.ErrInvalidToken`. Use this from TCP, UDP and WS (no Gin needed).
  - `auth.RequireAuth(tokens)` Gin middleware (401), `auth.RequireAdmin()` (403, after `RequireAuth`), `auth.CurrentUser(c) auth.Identity`.
  - `auth.Identity{UserID int64, Username string, Admin bool}` — the only source of the user's identity.
- Decision: done (A) — B please confirm `/ws` will use `RequireAuth` / `CurrentUser`: ______

---

## 3. HTTP bodies — A+B (one style for all endpoints)

### 3.1 Error body
- Proposed: `{"error": "<short human-readable message>"}` for every 4xx/5xx.
- Decision: ______

### 3.2 Register / login — A
- `POST /api/auth/register` body `{"username","password"}` → `201 {"id","username"}`; duplicate → 409.
- `POST /api/auth/login` same body → `200 {"token","username"}`; wrong credentials → 401 (same message for unknown user and wrong password).
- Proposed validation: username 3–32 chars `[a-zA-Z0-9_]`; password ≥ 6 chars. Violations → 400.
- Decision: ______

### 3.3 Library — A
- `GET /api/library` → `200 [{"manga_id","title","total_chapters","status","current_chapter","version","updated_at"}]`.
- `POST /api/library` body `{"manga_id","status"?}` → `201` entry; default status `plan-to-read`, chapter 0, **version 1**. Already in library → 409. Unknown manga → 404.
- `PUT /api/library/:mangaId/progress` body `{"current_chapter"?, "status"?}` (at least one) → `200` updated entry. Not in library → 404. Out of range / bad status → 400.
- Open: auto-set `completed` when `current_chapter == total_chapters`? Proposed: **no**, user sets status explicitly (keeps behaviour predictable in demo).
- Decision: ______

### 3.4 Health — A
- `GET /api/health` → `200 {"status":"ok","catalog":"up"|"down"}` (catalog checked with a short-deadline gRPC call). Backend itself always 200 if it can answer.
- Decision: ______

---

## 4. Admin release — A

### 4.1 Who is admin
- Options: (a) `role` column in `users`; (b) env `ADMIN_USERNAMES=alice,teacher`, copied into JWT claim `admin: true` at login; (c) separate admin key header.
- Proposed: (b) — no schema change, still JWT-protected, non-admin → 403.
- Decision: ______

### 4.2 Request
- `POST /api/admin/manga/:id/release` body `{"chapter": 26}` (new total) → gRPC `UpdateChapters` → on success UDP broadcast → `200 {"manga_id","total_chapters","notified": <count of datagrams sent>}`.
- `notified` counts datagrams *sent*, not delivered (UDP is best effort).
- Trigger from: curl / a small script (proposed). TUI admin screen not required by spec.
- Decision: ______

---

## 5. TCP progress sync (port 9090) — A

Framing: one JSON object per line, `\n`-terminated, UTF-8.

| Direction | Message |
|---|---|
| C → S | `{"type":"auth","token":"<jwt>"}` (must be first; server closes if not received within 5 s) |
| S → C | `{"type":"auth_ok","session_id":"<id>"}` or `{"type":"auth_error","error":"..."}` then close |
| S → C | `{"type":"progress_updated","manga_id":"one-piece","chapter":25,"status":"reading","version":2}` |
| C → S | `{"type":"ping"}` (optional) → S → C `{"type":"pong"}` |

### 5.1 "Only OTHER sessions" — the PUT is HTTP, so the server doesn't know which TCP session sent it
- Option (a): TUI sends header `X-Session-ID: <session_id from auth_ok>` with the PUT; server skips that session.
- Option (b): push to all sessions of the user; each client ignores events with `version ≤` the version it already shows.
- Proposed: **(a) + (b)** — (a) matches the spec wording, (b) is a cheap safety net. Missing/unknown header → push to all.
- Decision: ______

### 5.2 Disconnects
- Read error / EOF → remove session from the hub; write error during push → remove that session, continue with others. Never crash.
- Proposed write deadline per push: 2 s, so one stuck client can't block the others.
- Decision: ______

---

## 6. UDP new-chapter alerts (port 9091) — A

One JSON object per datagram. Client uses **one** UDP socket (ephemeral local port) for both sending subscribe and receiving alerts, so the server's recorded source address is reachable.

| Direction | Message |
|---|---|
| C → S | `{"type":"subscribe","token":"<jwt>"}` |
| C → S | `{"type":"unsubscribe","token":"<jwt>"}` |
| S → C | `{"type":"subscribed"}` / `{"type":"unsubscribed"}` / `{"type":"error","error":"..."}` (ack, may also be lost) |
| S → C | `{"type":"new_chapter","manga_id":"one-piece","title":"One Piece","chapter":26}` |

### 6.1 Who receives a broadcast
- Option (a): every subscriber. Option (b): only subscribers whose library contains that manga.
- Proposed: **(a)** for the core demo (spec says "broadcast to subscribers"); (b) is an easy extension to mention in the report.
- Decision: ______

### 6.2 Stale addresses
- Proposed: subscription expires after 10 min without a re-subscribe; TUI re-sends subscribe every 60 s while logged in (also re-registers after a server restart). Send errors are logged and ignored.
- Decision: ______

---

## 7. TUI integration — A+B (B owns the shell)

### 7.1 Page names in `tview.Pages`
- Proposed: `login`, `browser`, `details`, `library`, `update-chapter`, `discussion`, `notifications`, `status`. Each screen is a constructor `NewXxxPage(app *App) tview.Primitive`.
- Decision: ______

### 7.2 Shared client state
- Proposed: struct `App` (owner: B) holds `*tview.Application`, `*tview.Pages`, `*apiclient.Client`, `Token`, `Username`, `TCPSessionID`, and methods `Navigate(page)`, `Notify(msg)`.
- Decision: ______

### 7.3 Background network goroutines → screens
- Proposed: A writes the clients inside `internal/tcpsync` and `internal/udpnotify` (sharing message structs with the server side), started after login. They take callbacks (`OnProgress(event)`, `OnNewChapter(event)`) supplied by the screens; callbacks always wrap widget changes in `app.QueueUpdateDraw`.
- Connection state (TCP connected / UDP subscribed / WS connected) exposed for the status screen.
- Decision: ______

### 7.4 Connection Status / Help screen (required by spec)
- Proposed owner: **A** (A already owns the TCP/UDP clients that produce most of the state).
- Shows: backend HTTP reachability (`GET /api/health`, incl. catalog up/down), TCP connected + session id, UDP subscribed, WS connected, logged-in username, configured addresses/ports, key shortcuts.
- Needs from B: the WS client exposes its connection state the same way as 7.3 (a getter or an `OnStateChange` callback).
- Decision: ______

### 7.5 `internal/apiclient`
- "Add to Library" lives on B's Details screen but calls A's endpoint.
- Proposed: one package, each person writes the methods for their own endpoints (`Register/Login/Library/AddToLibrary/UpdateProgress` = A; `Search/GetManga` = B). Shared `do()` helper + error type carrying the HTTP status (owner: A).
- Decision: ______

---

## 8. Process wiring and config — A+B

### 8.1 `cmd/backend/main.go`
- Proposed owner: A. Creates DB, catalog client, Gin router; calls `RegisterRoutes` from each package (`auth`, `library`, `admin` = A; `manga`, `ws` = B); starts TCP and UDP listeners; graceful shutdown on Ctrl+C.
- Decision: ______

### 8.2 Environment variables (one `internal/config` package, owner: A)
| Var | Default |
|---|---|
| `HTTP_ADDR` | `:8080` |
| `TCP_ADDR` | `:9090` |
| `UDP_ADDR` | `:9091` |
| `CATALOG_ADDR` | `localhost:9092` |
| `REDIS_ADDR` | `localhost:6379` |
| `BACKEND_DB` | `data/backend.db` |
| `CATALOG_DB` | `data/catalog.db` |
| `JWT_SECRET` | *(required)* |
| `ADMIN_USERNAMES` | *(empty)* |
| `BACKEND_HOST` (TUI) | `localhost` |
- Decision: ______

---

## 9. Environment — A+B

- **Go version:** `go.mod` currently says `go 1.27.1`. Both machines must have that toolchain, or lower to `go 1.25` (spec minimum). Decision: ______
- **`go test -race`:** needs cgo (gcc) on Windows. A avoids cgo. Proposed: run `-race` on whichever machine has gcc (or WSL) and record the limitation honestly in the report. Decision: ______
- **SQLite driver:** both use `modernc.org/sqlite` (pure Go). Catalog DB and backend DB are separate files; Gin never opens the catalog DB. Decision: ______

---

## Decision log

| Date | Item | Decision | A | B |
|---|---|---|---|---|
| | | | | |
