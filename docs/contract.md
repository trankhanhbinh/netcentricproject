# MangaHub — Interface Contract (A ↔ B)

Status: **PARTIALLY DECIDED** — last updated 2026-12-17 (Phase 1: contract finalization).

- Items marked `DECIDED_BY_PERSON_B` are final design decisions made by Person B in Phase 1. They are **not approved by Person A**. Where a decision touches Person A's code or interfaces it carries the note *"Requires Person A review before integration."*
- Items marked **Proposed** are earlier suggestions (mostly from A) that nobody has decided.
- Items marked **Not decided** had no decision in Phase 1. They are listed in §10 (Open issues) when something is still missing.
- No item is `APPROVED_BY_BOTH`. The original rule still applies: code must not depend on an item until both A and B have agreed to it.

Source of truth for requirements: `docs/spec.pdf` (v3.0). This file only pins down what the spec leaves open.

Owner legend: **A** = Person A (auth, library, TCP, UDP, admin release) · **B** = Person B (gRPC catalog, search/details, WS chat, TUI shell) · **A+B** = shared.

Names: **A** = Phong · **B** = Bình (GitHub `@trankhanhbinh`).

Text changed in Phase 1 is tagged **[Changed in Phase 1]** and is listed in §11 (Change record).

---

## 1. gRPC catalog boundary (B owns `.proto`, A is a consumer)

### 1.1 Manga ID format — A+B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:** manga IDs are lowercase slugs. Validation rule: `^[a-z0-9-]{1,64}$`. Examples: `one-piece`, `naruto`, `attack-on-titan`.
- An ID is stable after creation (it is never renamed or reused). It is used as-is in HTTP paths, in SQLite `user_library.manga_id`, and in TCP and UDP messages.
- Compatibility: Person A's existing validation (`mangaIDRe` in `internal/library/handler.go`, exposed as `library.ValidMangaID`) uses the identical expression. No change to A's code is needed.
- Consequence for B: every ID in the catalog seed must match this rule.
- **[Changed in Phase 1]** The earlier proposal `[a-z0-9-]+` had no length limit; the `{1,64}` bound is now part of the rule.
- B validates every incoming manga ID independently in `internal/catalog` using `^[a-z0-9-]{1,64}$`; `catalogclient` does not import `internal/library`. For `GET /api/manga/:id`, malformed IDs return HTTP 400; valid-format IDs that do not exist return HTTP 404.

### 1.2 `UpdateChapters` shape — B (A calls it from the release endpoint)
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:** `UpdateChapters` sets an **absolute** chapter count. It is not an increment.
- Request: `manga_id` (string), `total_chapters` (int32).
- Response: the updated `Manga` object defined in §1.2.1.
- Errors:

  | Condition | gRPC status |
  |---|---|
  | Manga does not exist | `NotFound` |
  | `total_chapters < 0` | `InvalidArgument` |
  | `total_chapters <=` current `total_chapters` | `InvalidArgument` |
  | Success | the updated `Manga` |

- Why the response carries the title: A's admin release handler (`internal/admin/handler.go`) reads the returned manga's ID, title and total chapters for the UDP `new_chapter` broadcast and its HTTP reply.
- The adapter maps gRPC `InvalidArgument` to `ErrInvalidChapters`, and the admin handler maps that sentinel to HTTP 400, matching §1.4. A's HTTP body field `chapter` (§4.2) is the new absolute total and corresponds to the RPC's `total_chapters`.
- Consistency notes for A's adapter: A's handler pre-validates `chapter >= 1` before calling the catalog, and A's code uses Go `int` while the RPC uses `int32` (see O-12).
- Person A approved the adapter integration on 2026-12-17; the `int` to `int32` range check is recorded under O-12.

### 1.2.1 Manga message and Catalog RPC contract — B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**
- `Manga` fields: `id` (string), `title` (string), `author` (string), `genres` (repeated string), `status` (`MangaStatus` enum), `total_chapters` (int32), and `description` (string).
- `MangaStatus` values: `MANGA_STATUS_UNSPECIFIED`, `MANGA_STATUS_ONGOING`, `MANGA_STATUS_COMPLETED`, `MANGA_STATUS_HIATUS`, `MANGA_STATUS_CANCELLED`.
- `SearchManga` accepts `query` (string) and `limit` (int32). It searches title and author using case-insensitive substring matching. An empty query returns all manga. A zero limit uses the default 20; values above 100 are capped at 100. Results are sorted by title ascending, case-insensitively. No offset or cursor pagination is included. No matches return an empty list, not an error.
- `SearchMangaResponse` contains `items` (repeated `Manga`) and `count` (int32). `count` is the number of returned items after applying the limit.
- `GetManga` accepts `id` (string) and returns one `Manga`. A malformed ID returns gRPC `InvalidArgument`; a valid-format ID that does not exist returns `NotFound`.
- `UpdateChapters` accepts `manga_id` (string) and `total_chapters` (int32), and returns the updated `Manga`; update validation is defined in §1.2.
- Proto source: `proto/manga.proto`; package: `mangahub.catalog.v1`; Go package: `mangahub/gen/catalog/v1;catalogv1`.
- Generated files: `gen/catalog/v1/manga.pb.go` and `gen/catalog/v1/manga_grpc.pb.go`.
- Service: `MangaCatalog` with RPCs `SearchManga`, `GetManga`, and `UpdateChapters`.
- Each RPC uses the 2-second deadline defined in §1.3.
- Requires Person A review before integration only where a shared consumer interface is affected.

### 1.3 Catalog client ownership and shared gRPC client in Gin — A+B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**
  - **Person B owns:** `proto/manga.proto`; the generated Go protobuf code; the generated gRPC client and server code; the Catalog gRPC server (`cmd/catalog`); the catalog SQLite database and its seed data; the `internal/catalogclient` gRPC wrapper.
  - **Person A owns:** the adapter from B's catalog client to A's existing `library.Catalog` interface, and the adapter from B's catalog client to A's existing `admin.ChapterUpdater` interface.
  - `internal/catalogclient` **must not import** Person A's `internal/library` or `internal/admin` packages. It returns its own typed errors.
  - A's adapters translate catalog client results and typed errors into A's interfaces and sentinel errors.
  - The gRPC request deadline is **2 seconds**.
- Why A is a consumer: A needs `GetManga` to validate `0 ≤ current_chapter ≤ total_chapters` and to answer 404 on `POST /api/library` for an unknown manga (A's library handlers already do this through `library.Catalog`).
- Dependency direction:

  ```
  cmd/backend ── A: adapters ──implement──> library.Catalog, admin.ChapterUpdater
                     │ call
                     ▼
                 B: internal/catalogclient ──gRPC / Protobuf──> cmd/catalog (separate process) ──> catalog SQLite
  ```

- What A's interfaces expect today (existing code, verified):
  - `library.Catalog`: `GetManga(ctx, id) (library.Manga, error)`, where `library.Manga` is `{ID, Title, TotalChapters}`.
  - `admin.ChapterUpdater`: `UpdateChapters(ctx, id, total int) (library.Manga, error)`.
  - Sentinel errors in package `library`: `ErrMangaNotFound`, `ErrCatalogUnavailable`, `ErrInvalidChapters`. The comments in `internal/library/catalog.go` say NotFound → `ErrMangaNotFound`, Unavailable/DeadlineExceeded → `ErrCatalogUnavailable`, and `InvalidArgument` from a release → `ErrInvalidChapters`.
- Carried over from the earlier proposal (not restated in the decision): one connection is created in `cmd/backend` and injected where needed. The 2 s deadline is applied per call inside `catalogclient` with `context.WithTimeout`, because A's handlers pass the HTTP request context with no deadline of their own.
- The adapters live in `internal/catalogadapter`; they translate B's typed catalog errors into A's library sentinels. `StaticCatalog` remains a test fixture; `cmd/backend` uses the gRPC adapter.
- **Decision (Person A, 2026-12-17):** the adapter rejects an `int` chapter count outside the non-negative `int32` range before calling gRPC; overflow is never truncated and maps to `ErrInvalidChapters`.
- Person A approved this adapter boundary on 2026-12-17.

### 1.4 gRPC status → HTTP status mapping — A+B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**

  | gRPC status | HTTP status |
  |---|---|
  | `NotFound` | 404 |
  | `InvalidArgument` | 400 |
  | `Unavailable` | 503 |
  | `DeadlineExceeded` | 503 |
  | Other errors | 500 |

- The HTTP body follows §3.1.
- Consistency with existing code: `library.catalogError` and the admin release handler already produce 404, 503, 500 and (admin only) 400 for the corresponding sentinel errors.
- **[Changed in Phase 1]** The earlier proposal of "one shared helper" is no longer defined. With the new ownership there are two places that map errors: B's Manga handlers map `catalogclient` typed errors to HTTP using this table; A's handlers keep mapping A's sentinel errors, after A's adapter has translated the typed errors. Both follow this table; this integration resolved O-13.
- Person A approved the adapter's error mapping on 2026-12-17.

### 1.5 Library list needs titles — A+B
- `user_library` stores only `manga_id`. My Library needs title and total chapters.
- Options: (a) backend calls `GetManga` per row (N calls); (b) B adds a batch RPC, e.g. `GetMangaBatch(ids)`; (c) TUI fetches details itself.
- Proposed: (a) for now (library sizes are small); if the catalog is down, return rows with an empty `title` rather than failing the whole list. This is what A's handler does today. Revisit (b) later if time allows.
- Consequence of the 2 s deadline (§1.3): a library with N rows can take up to N × 2 s in the worst case, because A's handler calls the catalog sequentially. `apiclient` times out after 5 s (see O-15).
- Decision: Not decided in Phase 1.

### 1.6 Redis invalidation (only if B implements F07) — A+B
- After `UpdateChapters` succeeds in A's release handler, the `manga:<id>` cache key must be deleted.
- Proposed: B's `catalogclient` (or cache wrapper) exposes `UpdateChapters` that invalidates internally, so A's handler and adapter do not know Redis exists.
- Decision: Not decided in Phase 1. Redis stays optional (§8.2).

---

## 2. Auth shared by HTTP, TCP, UDP, WS — A

### 2.1 JWT
- Proposed: HS256, secret from env `JWT_SECRET` (required at startup, no hardcoded default in code; `.env.example` holds a dummy). Claims: `sub` = user id (string), `username`, `exp` = now + **24 h**, `iat`.
- Admin flag: see 4.1.
- Decision: Not decided in Phase 1. Implemented by A in PR #2.

### 2.2 How each channel carries the token
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`** for the WebSocket row:

  | Channel | Token transport |
  |---|---|
  | HTTP | `Authorization: Bearer <jwt>` |
  | WebSocket `/ws` (B) | **Decided:** `Authorization: Bearer <jwt>` header on the HTTP upgrade request |
  | TCP | Proposed: first line `{"type":"auth","token":"<jwt>"}` |
  | UDP | Proposed: `token` field in every subscribe/unsubscribe datagram |

- Requirements for `/ws`:
  - Reject a request without a valid JWT; no WebSocket connection is established for it.
  - A Gorilla client can send the header on the upgrade request (`Dialer.Dial` accepts request headers).
  - Reuse A's existing JWT validation logic. No second authentication system.
  - WebSocket connections are available only to authenticated users.
  - JWTs are **never** placed in query parameters.
- Existing behavior to be aware of: `auth.RequireAuth` answers 401 with a human-readable body (`missing bearer token` / `invalid or expired token`), not a §3.1 error code (see O-02).
- Implemented in M3 using `auth.RequireAuth(tokens)` on the `/ws` upgrade route and `auth.CurrentUser(c)` to obtain the username.

### 2.3 Shared validation function — A
- Implemented in PR #2. The parser is a method, not a free function, because it needs the secret:
  - `tokens := auth.NewTokens(secret, ttl)` — created once in `cmd/backend`, passed to whoever verifies tokens.
  - `tokens.Parse(raw string) (auth.Identity, error)` — HS256 only, expiry required; any failure wraps `auth.ErrInvalidToken`. Use this from TCP, UDP and WS (no Gin needed).
  - `auth.RequireAuth(tokens)` Gin middleware (401), `auth.RequireAdmin()` (403, after `RequireAuth`), `auth.CurrentUser(c) auth.Identity`.
  - `auth.Identity{UserID int64, Username string, Admin bool}` — the only source of the user's identity.
- B's confirmation: **Person B decided that `/ws` reuses A's existing JWT validation** (§2.2). The implementation uses `RequireAuth` / `CurrentUser`. Status: `DECIDED_BY_PERSON_B`; integration is recorded in M3.

### 2.4 WebSocket discussion contract — B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B` (O-11):**
  - Endpoint: `GET /ws` on the existing HTTP port. The client sends `Authorization: Bearer <jwt>` on the upgrade request. JWTs in query parameters are rejected. Only authenticated users can connect.
  - Client frames are JSON text messages: `{"type":"join","room":"..."}`, `{"type":"leave","room":"..."}`, or `{"type":"message","room":"...","text":"..."}`. A client cannot supply its sender identity.
  - Rooms are `general` or a manga slug matching `^[a-z0-9-]{1,64}$`. Every authenticated user may join any valid room. Each connection is in at most one room; joining another room leaves the previous room first.
  - Server frames are `joined` and `left` acknowledgements, `message` broadcasts (`type`, `room`, authenticated `sender`, trimmed `text`, and UTC RFC3339 `timestamp`), or `error` frames (`type`, `code`, `message`).
  - Error codes: `invalid_json`, `unknown_type`, `invalid_room`, `not_in_room`, `room_mismatch`, `invalid_message`, and `message_too_long`. Invalid requests receive an error frame and do not close the connection.
  - Frames are limited to 4096 bytes; message text is trimmed, must not be empty, and is limited to 1000 Unicode code points.
  - The in-memory Hub has a 32-frame outbound buffer per client. A slow client whose buffer fills is disconnected so it cannot block other room members. Ping is sent every 54 seconds; a missing Pong within 60 seconds closes the connection.
  - Discussion messages are broadcast only to current members of the selected room; there is no persistence or history in this contract.
- `cmd/backend` runs the Hub in the same process and stops it when the existing signal context is canceled.

---

## 3. HTTP bodies — A+B (one style for all endpoints)

### 3.1 Error body
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:** error responses are JSON of the form `{"error":"error_code"}`.
  - `error` contains a **stable, machine-readable error code**.
  - The HTTP status represents the error category.
  - Responses never expose stack traces or internal debugging information.
  - The format is applied consistently to the **Manga HTTP endpoints** (`GET /api/manga`, `GET /api/manga/:id`).
- **[Changed in Phase 1]** The earlier proposal used the same `error` key but with a short human-readable message for every 4xx/5xx.
- Manga endpoint codes are defined in §3.5. Whether A's endpoints adopt codes remains open under O-02. A's handlers and `RequireAuth` currently return human-readable strings (for example `unknown manga`, `catalog unavailable`, `invalid username or password`). `apiclient.APIError` carries the `error` string either way, so the TUI must be able to show both kinds.
- M2 implements the Manga error-code contract; A-owned handlers remain unchanged.

### 3.2 Register / login — A
- `POST /api/auth/register` body `{"username","password"}` → `201 {"id","username"}`; duplicate → 409.
- `POST /api/auth/login` same body → `200 {"token","username"}`; wrong credentials → 401 (same message for unknown user and wrong password).
- Proposed validation: username 3–32 chars `[a-zA-Z0-9_]`; password ≥ 6 chars. Violations → 400.
- Decision: Not decided in Phase 1 (A-owned; implemented in PR #2).

### 3.3 Library — A
- `GET /api/library` → `200 [{"manga_id","title","total_chapters","status","current_chapter","version","updated_at"}]`.
- `POST /api/library` body `{"manga_id","status"?}` → `201` entry; default status `plan-to-read`, chapter 0, **version 1**. Already in library → 409. Unknown manga → 404.
- `PUT /api/library/:mangaId/progress` body `{"current_chapter"?, "status"?}` (at least one) → `200` updated entry. Not in library → 404. Out of range / bad status → 400.
- Open: auto-set `completed` when `current_chapter == total_chapters`? Proposed: **no**, user sets status explicitly (keeps behaviour predictable in demo).
- Decision: Not decided in Phase 1 (A-owned; implemented in PR #4).

### 3.4 Health — A
- `GET /api/health` → `200 {"status":"ok","catalog":"up"|"down"}`. The health handler calls the adapter's `Ping`, which checks the catalog with `SearchManga("", 1)` under a 1-second deadline. Backend health remains 200 when Gin can answer, even when the catalog is down.
- **Decision (Person A, 2026-12-17):** implemented by `internal/health/handler.go`; the catalog field reports the result of the bounded gRPC check.

### 3.5 Manga catalog HTTP API — B
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**
- `GET /api/manga?q=one&limit=20` returns `200` with `{"items":[Manga...],"count":1}`. Each item uses the `Manga` JSON fields `id`, `title`, `author`, `genres` (array of strings), `status` (one of `UNSPECIFIED`, `ONGOING`, `COMPLETED`, `HIATUS`, `CANCELLED`; without the `MANGA_STATUS_` prefix), `total_chapters`, and `description`.
- `q` is optional and follows the Catalog search semantics in §1.2.1. Search is an ASCII case-insensitive substring match.
- `limit` is optional; omitted, blank, or `0` uses the default 20. Values above 100 are capped at 100. A negative, non-integer, or int64-overflow value returns `400`.
- Empty search results return `200 {"items":[],"count":0}`. `count` is the number of items returned after applying the limit.
- `GET /api/manga/:id` returns `200` with one `Manga` object using the same fields.
- **Decision (Person A, 2026-12-17) — `DECIDED_BY_PERSON_A`:** Both Manga GET routes are public and do not require a JWT.
- Malformed ID → `400 {"error":"invalid_manga_id"}`; invalid limit → `400 {"error":"invalid_limit"}`; gRPC `InvalidArgument` → `400 {"error":"invalid_request"}`; valid-format ID not found → `404 {"error":"manga_not_found"}`; Catalog unavailable → `503 {"error":"catalog_unavailable"}`; RPC deadline exceeded → `503 {"error":"catalog_timeout"}`; other internal errors → `500 {"error":"internal_error"}`.
- Error bodies use the shape in §3.1. These codes apply only to the Manga endpoints; A-owned endpoints and `RequireAuth` remain open under O-02.
- ID validation happens in the HTTP handler before making a gRPC call. The gRPC server continues to validate independently.


---

## 4. Admin release — A

### 4.1 Who is admin
- Options: (a) `role` column in `users`; (b) env `ADMIN_USERNAMES=alice,teacher`, copied into JWT claim `admin: true` at login; (c) separate admin key header.
- Proposed: (b) — no schema change, still JWT-protected, non-admin → 403.
- Decision: Not decided in Phase 1 (A-owned; (b) is what the code does today).

### 4.2 Request
- `POST /api/admin/manga/:id/release` body `{"chapter": 26}` (new total) → gRPC `UpdateChapters` → on success UDP broadcast → `200 {"manga_id","total_chapters","notified": <count of datagrams sent>}`.
- `notified` counts datagrams *sent*, not delivered (UDP is best effort).
- Trigger from: curl / a small script (proposed). TUI admin screen not required by spec.
- The RPC contract behind this endpoint is fixed in §1.2. The current handler also returns `title` in the response body, which is additional to the shape above.
- Decision: Not decided in Phase 1 (A-owned).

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
- Decision: Not decided in Phase 1 (A-owned).

### 5.2 Disconnects
- Read error / EOF → remove session from the hub; write error during push → remove that session, continue with others. Never crash.
- Proposed write deadline per push: 2 s, so one stuck client can't block the others.
- Decision: Not decided in Phase 1 (A-owned).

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
- Implemented: **(a)**; the UDP server broadcasts to all current subscribers.

### 6.2 Stale addresses
- Subscription expires after 10 min without a re-subscribe. The TUI re-sends subscribe every 5 min while logged in, which also re-registers after a server restart. UDP delivery and acknowledgements remain best effort.

---

## 7. TUI integration — A+B (B owns the shell)

### 7.1 TUI screens and ownership
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**
  - **Person B owns:** Manga Browser, Manga Details, Discussion, Connection Status, Help.
  - **Person A owns:** Login, My Library, Update Chapter, Notifications.
  - Person B provides the shared TUI shell and the screen registration mechanism.
  - Person A's screens integrate into Person B's shared application. A does **not** create an independent TUI application.
- "Add to Library" is an action on B's Manga Details screen that calls A's endpoint (§7.5).
- **[Changed in Phase 1]** Connection Status moved from A (earlier proposal in §7.4) to B. Help is now explicitly B's. The ownership matches the screen split in the project division document (`mangahub.md`) and the screen list in A's `CLAUDE.md`.
- Page names in `tview.Pages`: `login`, `browser`, `details`, `library`, `update-chapter`, `discussion`, `notifications`, `status`, and `help`. All nine pages are registered by `cmd/tui`; Person A reviewed the four A-owned pages during staged integration on 2026-12-17.

### 7.2 Shared App state
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:** Person B owns the shared `App` structure. It manages:
  - `Pages` — the screen collection;
  - `CurrentUser` — authenticated user state;
  - `APIClient` — the shared HTTP API client;
  - `WSClient` — the WebSocket client;
  - `ConnectionStatus` — the HTTP, TCP, UDP, gRPC and WebSocket connection states;
  - `Navigate()` — screen navigation;
  - `Notify()` — application-wide notification mechanism.
- Shell API: `NewApp(Config)`, `Register(Page, tview.Primitive)`, `Navigate(Page)`, `SetFocus(tview.Primitive)`, `SetCurrentUser(username, token)`, `ClearCurrentUser()`, `CurrentUsername()`, `APIClientSnapshot()`, `Notify(string)`, `QueueUpdateDraw(func())`, `ConnectWS(token)`, and `DisconnectWS()`. `Config` carries the backend URL and TCP/UDP client addresses; the WebSocket URL defaults from the backend URL. Page constants are `PageLogin`, `PageBrowser`, `PageDetails`, `PageLibrary`, `PageUpdateChapter`, `PageDiscussion`, `PageNotifications`, `PageStatus`, and `PageHelp`.
- Person A registers its screens in the shared application:
  ```go
  app.Register(tui.PageLogin, loginPrimitive)
  app.Register(tui.PageLibrary, libraryPrimitive)
  app.Register(tui.PageUpdateChapter, updateChapterPrimitive)
  app.Register(tui.PageNotifications, notificationsPrimitive)
  ```
  A never creates a second `tview.Application`.
- After login, A calls `app.SetCurrentUser(username, token)`, starts its TCP and UDP clients, and may call `app.ConnectWS(token)`. Use `APIClientSnapshot()` for each HTTP operation; it returns a copy with the current JWT and TCP session ID, avoiding concurrent reads while login/logout updates shared credentials.
- `ConnectionStatus.SetTCP(connected, sessionID)` stores the TCP state and the session ID in the shared HTTP client, so progress PUTs include `X-Session-ID` and the server can avoid echoing the update to that same TCP session. `SetUDP(subscribed)` stores the UDP state. A's client callbacks run on network goroutines; widget changes from them must go through `app.QueueUpdateDraw(...)`.
- `APIClient` is the existing `apiclient.Client`. It already holds the JWT (`Token`) and the TCP session id (`SessionID`, sent as `X-Session-ID`), so the earlier proposal to add separate `Token` and `TCPSessionID` fields to `App` is dropped. `apiclient.Client` has no locking; use `APIClientSnapshot()` for concurrent HTTP operations.
- `gRPC` in `ConnectionStatus`: the TUI never calls the Catalog Service directly (spec §2). That state can therefore only reflect what the backend reports (see O-09).
- **[Changed in Phase 1]** The earlier proposal listed `*tview.Application`, `Token`, `Username`, `TCPSessionID` and the constructor form `NewXxxPage(app *App) tview.Primitive`; these are replaced by the decision above.
- Person A reviewed and approved the shared-shell integration and the four A-owned screens during staged implementation on 2026-12-17.

### 7.3 Background network goroutines → screens
- Implemented in `cmd/tui/network.go`: after login, the session manager starts the TCP and UDP clients and calls `app.ConnectWS(token)`. It cancels and closes these clients on logout and application exit; UDP unsubscribe is best effort.
- TCP authentication returns the session ID through `ConnectionStatus.SetTCP`; that setter also updates the HTTP client's `SessionID`, which is sent as `X-Session-ID`. TCP progress events update the library only when their version is newer.
- The UDP client uses one socket to subscribe and receive alerts, reports subscribed state on acknowledgement, and re-subscribes every five minutes (the server subscription TTL is ten minutes). New-chapter messages are shown on the Notifications screen. UDP delivery remains best effort.
- TCP/UDP status setters refresh Connection Status. Every screen widget updated from a network callback is changed through `app.QueueUpdateDraw(...)`.

### 7.4 Connection Status / Help screen (required by spec)
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:** Person B owns both the Connection Status screen and the Help screen (§7.1).
- Connection Status displays HTTP reachability, the backend-reported catalog state, TCP connected/session ID, UDP subscription, WebSocket state, logged-in username, configured addresses, and key shortcuts. A's TCP/UDP screens report client state through `ConnectionStatus.SetTCP` and `SetUDP`; their message callbacks must use `app.QueueUpdateDraw` for widget updates.
- `/api/health` now reports `catalog: up|down`; the status screen displays that result. `SetTCP` and `SetUDP` already trigger a status refresh, so no additional `SetSessionID` or redraw method is needed.
- The shell routes F9 to Login. Browser, Details, and Discussion use Tab/Shift+Tab to move focus; Escape is handled by the active screen rather than globally by the shell.
- **[Changed in Phase 1]** The earlier proposal named A as owner.
- Person A reviewed and approved the shared status/help integration on 2026-12-17.

### 7.5 `internal/apiclient`
- "Add to Library" lives on B's Details screen but calls A's endpoint.
- One package; each person writes methods for their endpoints (`Register/Login/Library/AddToLibrary/UpdateProgress` = A; `SearchManga/GetManga/Health` = B). The shared `do()` helper and HTTP-status error type are owned by A.
- B's Manga and health methods use the shared `do()` helper; A's methods and the helper already exist.

---

## 8. Process wiring and config — A+B

### 8.1 `cmd/backend/main.go`
- Proposed owner: A. Creates DB, catalog client, Gin router; calls the route-registration method of each package (`auth`, `library`, `admin` = A; `manga`, `ws` = B); starts TCP and UDP listeners; graceful shutdown on Ctrl+C. (In the current code the method is named `Routes(rg)`.)
- **Decision (Person A, 2026-12-17) — `DECIDED_BY_PERSON_A`:** Person B may modify only the `TODO(B)` area to wire the catalog client, Manga routes, WebSocket route, and Hub lifecycle. The Hub uses the backend signal context for graceful shutdown. Do not change the `TODO(A)` adapters.
- The Catalog Service is a separate process: its entry point `cmd/catalog` belongs to B (§1.3).

### 8.2 Environment variables (one `internal/config` package, owner: A)
- **Decision (Person B, 2026-12-17) — `DECIDED_BY_PERSON_B`:**

  | Variable | Default |
  |---|---|
  | `HTTP_ADDR` | `:8080` |
  | `TCP_ADDR` | `:9090` |
  | `UDP_ADDR` | `:9091` |
  | `CATALOG_LISTEN_ADDR` | `:9092` |
  | `CATALOG_ADDR` | `localhost:9092` |
  | `CATALOG_DB` | `data/catalog.db` |
  | `REDIS_ADDR` | *(empty; optional)* |
  | `JWT_SECRET` | *(required, no default)* |

- Redis remains **optional**. An empty `REDIS_ADDR` means Redis is not configured.
- Backend database ownership is unchanged: the backend SQLite file (`BACKEND_DB`, default `data/backend.db`) owns `users` and `user_library`; the catalog SQLite file (`CATALOG_DB`) owns the `manga` metadata and is owned by the Catalog Service. The two databases are never merged, and the Gin backend never opens `CATALOG_DB`.
- Existing variables that this decision does not change (kept from the earlier table): `BACKEND_DB` = `data/backend.db`, `ADMIN_USERNAMES` = *(empty)*, `BACKEND_HOST` (TUI) = `localhost`.
- Mismatches with the current repository (nothing was changed to hide them):
  - `internal/config/config.go` has no field for `CATALOG_DB` or `REDIS_ADDR`.
  - `.env.example` sets `REDIS_ADDR=localhost:6379`, which contradicts the empty default.
  - `config.go` describes `CATALOG_ADDR` as the backend's dial target. `CATALOG_LISTEN_ADDR` is read by the separate `cmd/catalog` process and does not require changing A's config package.
- **[Changed in Phase 1]** `REDIS_ADDR` default changed from `localhost:6379` to empty.
- Requires Person A review before integration (A owns `internal/config` and `.env.example`).

---

## 9. Environment — A+B

- **Go version — `DECIDED_BY_PERSON_B` (2026-12-17):** minimum Go version is **1.25.0**. `go.mod` stays at `go 1.25.0` (verified). **[Changed in Phase 1]** The earlier text claimed `go.mod` said `go 1.27.1`; that was incorrect and is removed. Dependencies are not upgraded in this phase.
- **Protobuf toolchain — `DECIDED_BY_PERSON_B` (2026-12-17):**

  | Tool | Purpose |
  |---|---|
  | `protoc` | Protocol Buffers compiler; reads `proto/manga.proto` and runs the plugins below |
  | `protoc-gen-go` | Plugin that generates the Go message types |
  | `protoc-gen-go-grpc` | Plugin that generates the Go gRPC client and server code |

  No `.proto` file and no generated code exist yet; none are produced in Phase 1. The runtime module `google.golang.org/grpc` is not yet in `go.mod` (`google.golang.org/protobuf` is present only as an indirect dependency); module changes will be made at F06 implementation, each with a reason.

  **O-16 — Toolchain versions (`DECIDED_BY_PERSON_B`, 2026-12-17):**

  | Component | Approved version |
  |---|---|
  | Minimum Go version | 1.25.0 |
  | `protoc` | 36.2 |
  | `protoc-gen-go` | 1.36.12 |
  | `protoc-gen-go-grpc` | 1.6.2 |

  The developer's local Go version is 1.27.2; this does not change the minimum supported Go version (`go.mod` remains at `go 1.25.0`). Exact versions of `protoc` and both Go plugins must be pinned; do not use `@latest`. gRPC runtime and protobuf runtime dependency versions are deferred to M1 implementation.
- **`go test -race`:** needs cgo (gcc) on Windows. A avoids cgo. Proposed: run `-race` on whichever machine has gcc (or WSL) and record the limitation honestly in the report. Decision: Not decided in Phase 1.
- **SQLite driver:** both use `modernc.org/sqlite` (pure Go). Catalog DB and backend DB are separate files; Gin never opens the catalog DB (consistent with §8.2). Decision: Not decided in Phase 1 (the separation itself is stated in §8.2).

---

## 10. Open issues (not decided; do not assume an answer)

| ID | Issue | Section | Who |
|---|---|---|---|
| O-02 | Whether A's endpoints and `RequireAuth` (also used for `/ws` 401) adopt stable error codes; they currently return human-readable messages. Manga endpoint codes are decided in §3.5. | §3.1, §2.2, §3.5 | A+B |
| O-07 | Behaviour when `REDIS_ADDR` is set but Redis is unreachable (F07 only). `.env.example` shows a non-empty `REDIS_ADDR`. | §8.2 | A+B |
| O-08 | `internal/config` lacks `CATALOG_DB` and `REDIS_ADDR`. A owns the package; who edits it is not decided. | §8.2 | A |
| O-15 | `GET /api/library` calls the catalog once per row, sequentially, with a 2 s deadline each. The worst case is longer than `apiclient`'s 5 s HTTP timeout. | §1.5 | A |
| O-17 | Manga `limit` parsing: negative, non-integer, or int64-overflow values return `400 invalid_limit`; blank/zero defaults to 20; values above 100 are capped; search remains ASCII case-insensitive substring matching. | §3.5 | A |
| O-20 | Manga search and detail endpoints are public and do not require JWT authentication. | §3.5 | A |

Resolved during integration:
- **O-01:** A's adapters are in `internal/catalogadapter`; they map catalog typed errors to the existing `library` sentinels.
- **O-09:** TCP/UDP status reporting and backend catalog health reporting are implemented.
- **O-10:** the four A-owned screens are registered in the shared shell, and their HTTP calls use `APIClientSnapshot()`.
- **O-12:** the adapter validates the chapter count before converting `int` to `int32` and maps invalid values to HTTP 400.
- **O-13:** both HTTP mapping sites preserve the contract's status mapping through the adapter's sentinel translations.

---

## 11. Change record (Phase 1, 2026-12-17)

| § | Before | After |
|---|---|---|
| Header | Status DRAFT | Status PARTIALLY DECIDED; decisions marked `DECIDED_BY_PERSON_B`, none approved by A |
| 1.1 | `[a-z0-9-]+`, no length limit | `^[a-z0-9-]{1,64}$`, IDs stable after creation |
| 1.2, 1.2.1 | Proposed `{manga_id, total_chapters}` with errors "new total ≤ current or < 0 → InvalidArgument" | Decided; absolute int32 update; full Manga schema and RPC semantics recorded |
| 1.3 | `internal/catalogclient` shared, injected into both A's and B's handlers | B owns proto, generated code, server, DB, seed and `catalogclient`; A owns both adapters; `catalogclient` must not import `library` or `admin`; 2 s deadline |
| 1.4 | Mapping with one shared helper; "anything else" → 500 | Mapping decided; `DeadlineExceeded` listed separately; shared helper no longer defined (O-13) |
| 2.2 | WS token header proposed | WS token header decided; query-parameter tokens excluded |
| 2.3 | "B please confirm `/ws` will use `RequireAuth` / `CurrentUser`" | Confirmed as "reuse existing JWT validation" |
| 3.1, 3.5 | `error` = short human-readable message for every 4xx/5xx; Manga API schema open | `error` = stable machine-readable code; Manga JSON shape, search envelope, limits and HTTP status mapping recorded |
| 7.1 | Page names proposed | Recorded page constants including Help; Person A's four screens remain to be registered and reviewed |
| 7.2 | `App` with `*tview.Application`, `Token`, `Username`, `TCPSessionID`, `NewXxxPage` | Added shared shell API, page constants, A screen-registration examples, credential snapshots, and TCP/UDP callback guidance; Person A review is required before merge |
| 7.4 | A owns Connection Status / Help | B owns Connection Status / Help; displayed fields and A's TCP/UDP state update API recorded |
| 8.2 | `REDIS_ADDR` = `localhost:6379`; `BACKEND_DB`, `ADMIN_USERNAMES`, `BACKEND_HOST` in the table | `REDIS_ADDR` empty and optional; the three other variables kept, listed separately |
| 9 | "`go.mod` currently says `go 1.27.1`" | Minimum Go 1.25.0, `go.mod` at `go 1.25.0`; protobuf toolchain documented |
| 8.2 | Catalog listen address unspecified | Added `CATALOG_LISTEN_ADDR=:9092`, distinct from backend dial target `CATALOG_ADDR` |
| 9, Decision log | Protobuf tool versions and installation method undecided | Recorded O-16: minimum Go 1.25.0, `protoc` 36.2, `protoc-gen-go` 1.36.12 and `protoc-gen-go-grpc` 1.6.2; runtime dependency versions deferred to M1 |
| 10, 11 | — | Added (Open issues, Change record) |
| 3.5 | Error vocabulary, `limit` edge cases, and Manga route authentication open | Public Manga routes; stable endpoint-specific error codes; negative/non-integer/overflow limits return 400, zero defaults, values over 100 cap; ASCII case-insensitive substring search |
| 8.1, 10 | Ownership of all TODO(B) wiring open under O-14 | Person A authorized Manga wiring only; `/ws` remains open |
| 10 | — | Added O-17 (limit/search behavior) and O-20 (public Manga routes); narrowed O-02 to A-owned errors and `RequireAuth` |
| 2.4 | WebSocket room, message, validation, and slow-client behavior unspecified (O-11) | Added authenticated WebSocket message contract, validation limits, error codes, keepalive, and in-memory room behavior |
| 8.1, 10 | Person A authorized Manga wiring only; `/ws` wiring open under O-14 | Person A authorized all TODO(B) wiring; `/ws` route and Hub lifecycle implemented; O-11 and O-14 closed |
| 7.2, 7.4, 10 | TUI shell registration/state API unspecified under O-10; TCP/UDP status ownership unresolved under O-09 | Recorded shell API and Person A integration/review steps; O-10 narrowed to A screen integration and O-09 retained for backend catalog health and A client reporting |
| 1.3, 1.2, 10 | Adapter package unresolved; `int` to `int32` overflow risk remained under O-01/O-12 | Added `internal/catalogadapter`, mapped catalog errors to A's sentinels, and rejected out-of-range chapter totals; O-01 and O-12 resolved |
| 3.4, 7.2–7.4, 10 | `/api/health` omitted catalog state; A screens and TCP/UDP callbacks were not integrated under O-09/O-10 | Added a 1-second catalog check, all four A screens, TCP/UDP/WS lifecycle, and status reporting; O-09/O-10 resolved |
| 7.2, 7.4 | Shared shell had no F9 Login shortcut or local focus navigation | Added F9 routing and screen-local Tab/Shift+Tab focus behavior; reviewed by Person A |

---

## Decision log

Technical basis: Person B's Phase 1 brief recorded the decisions without a separate rationale. The text below was drafted from `docs/spec.pdf` and the repository; Person B should correct it where it does not match the real reasoning. Phase 1 rows were not approved by Person A; later approvals are marked per row.

| Date | § | Decision | Owner | Technical basis | Status | A review |
|---|---|---|---|---|---|---|
| 2026-12-17 | 1.1 | Slug IDs, `^[a-z0-9-]{1,64}$`, stable after creation | A+B | Identical to A's `mangaIDRe`; safe in URLs, SQLite, TCP and UDP JSON | `DECIDED_BY_PERSON_B` | No change to A's code needed; A should acknowledge |
| 2026-12-17 | 1.2 | `UpdateChapters(manga_id, total_chapters int32)` sets an absolute total; returns updated `Manga` (≥ `id`, `title`, `total_chapters`); `NotFound` / `InvalidArgument` rules | B | Admin handler needs title and total for the UDP alert; same rule as `StaticCatalog` | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 1.2.1 | Full Manga schema, enum values, SearchManga/GetManga semantics, proto package and generated-code paths | B | Defines the catalog service's stable protobuf API | `DECIDED_BY_PERSON_B` | B-owned interface; A review required before integration if consumed |
| 2026-12-17 | 1.1, 3.5 | B-side slug validation; malformed ID 400, valid missing ID 404; Manga HTTP JSON schema and search envelope | B | Keeps HTTP behaviour consistent with catalog ID validation and provides stable JSON for the TUI | `DECIDED_BY_PERSON_B` | B-owned endpoints; A review only for backend wiring |
| 2026-12-17 | 8.2 | Catalog bind address is `CATALOG_LISTEN_ADDR=:9092`, separate from backend dial target `CATALOG_ADDR=localhost:9092` | B | Separates server listen configuration from the client's target address | `DECIDED_BY_PERSON_B` | No A config change required for `cmd/catalog` |
| 2026-12-17 | 1.3 | B owns proto, generated code, catalog server, catalog DB and seed, `catalogclient`; A owns the `library.Catalog` and `admin.ChapterUpdater` adapters; `catalogclient` must not import `library` or `admin`; 2 s deadline | B (client side), A (adapters) | Spec F06 needs a separate catalog process and a client deadline; A already defines consumer-side interfaces | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 1.4 | `NotFound` 404, `InvalidArgument` 400, `Unavailable` 503, `DeadlineExceeded` 503, other 500; body per §3.1 | A+B | Spec §4 status codes; matches existing handler behaviour | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 2.2 | `/ws` authenticates with `Authorization: Bearer <token>` on the upgrade request, reusing A's JWT validation; no query-parameter tokens | B (WS), A (auth package) | Spec F05 and §4 require an authenticated upgrade; one auth system; tokens stay out of URLs | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 3.1 | `{"error":"error_code"}` with a stable machine-readable code; applied to the Manga HTTP endpoints | B (Manga endpoints) | Lets the TUI map errors without parsing text; status carries the category | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 7.1 | B owns Manga Browser, Manga Details, Discussion, Connection Status, Help and the shell; A owns Login, My Library, Update Chapter, Notifications; A integrates into B's app | B, A | Spec needs one tview application; matches the split in `mangahub.md` | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 7.2 | B owns shared `App`: `Pages`, `CurrentUser`, `APIClient`, `WSClient`, `ConnectionStatus`, `Navigate()`, `Notify()`; exact fields and signatures not fixed | B | Screens from both owners share one session and one set of connection states | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 8.2 | Env defaults as in §8.2; `CATALOG_DB` = `data/catalog.db`; `REDIS_ADDR` empty and optional; `JWT_SECRET` required; backend and catalog databases stay separate | A (config), B | Matches `config.go` defaults; spec §5 data ownership; spec F07 makes Redis optional | `DECIDED_BY_PERSON_B` | Requires Person A review before integration. |
| 2026-12-17 | 9 (O-16) | Minimum Go 1.25.0; local Go 1.27.2 does not change the minimum; pin `protoc` 36.2, `protoc-gen-go` 1.36.12 and `protoc-gen-go-grpc` 1.6.2; no `@latest`; runtime dependencies deferred to M1 | B | Establishes reproducible Protobuf code generation while preserving the minimum Go version | `DECIDED_BY_PERSON_B` | Documentation fix only; no A code affected |
| 2026-12-17 | 3.5 (O-02) | Manga HTTP errors use `invalid_manga_id`, `invalid_limit`, `invalid_request`, `manga_not_found`, `catalog_unavailable`, `catalog_timeout`, and `internal_error`; these codes do not apply to A-owned endpoints or `RequireAuth` | A | Stable codes let Manga API clients distinguish input, not-found, connectivity, timeout, and internal failures without parsing server details | `DECIDED_BY_PERSON_A` | Approved for Manga endpoints only |
| 2026-12-17 | 3.5 (O-17) | Negative, non-integer, and int64-overflow limits return 400; blank/zero defaults to 20; values above 100 are capped; search remains ASCII case-insensitive substring matching | A | Reject malformed input at the HTTP boundary while retaining the current SQLite search semantics | `DECIDED_BY_PERSON_A` | Approved |
| 2026-12-17 | 3.5 (O-20) | `GET /api/manga` and `GET /api/manga/:id` are public and do not require a JWT | A | Catalog metadata contains no user-specific data and public reads make F02 independently testable | `DECIDED_BY_PERSON_A` | Approved |
| 2026-12-17 | 8.1 (O-14) | Person B may wire `catalogclient` and Manga routes only at TODO(B); `/ws` wiring remains open and TODO(A) adapters are out of scope | A | Keeps the integration change within the explicitly approved boundary | `DECIDED_BY_PERSON_A` | Approved |
| 2026-12-17 | 2.4 (O-11) | WebSocket `/ws` uses Bearer JWT auth; room and message schemas, membership rules, limits, error codes, keepalive, slow-client behavior, and in-memory scope are defined | B | Provides a bounded, authenticated discussion protocol without adding persistence or allowing sender spoofing | `DECIDED_BY_PERSON_B` | Confirmed for M3 |
| 2026-12-17 | 8.1, 10 (O-14) | Person B wires the `/ws` route at TODO(B) and runs the Hub with the backend signal context; no TODO(A) adapters are changed | A | Uses the existing authentication and process shutdown lifecycle while respecting package ownership | `DECIDED_BY_PERSON_A` | Approved |
| 2026-12-17 | 7.2 (O-10) | Shared shell exposes `Register`, `Navigate`, `SetCurrentUser`, `CurrentUsername`, `APIClientSnapshot`, `Notify`, `QueueUpdateDraw`, `ConnectWS`, and TCP/UDP status setters; TCP session ID is copied to HTTP client state | B | One tview application owns navigation; snapshots prevent credential races in the unlocked HTTP client; sending `X-Session-ID` lets the server suppress an echo to the originating TCP session | `DECIDED_BY_PERSON_B` | A review required before merging A screens |
| 2026-12-17 | 7.4 (O-09) | B owns Connection Status and Help; A reports TCP session and UDP subscription through `SetTCP`/`SetUDP`; catalog state is shown only when `/api/health` reports it | B, A | Keeps protocol state in one shared screen without claiming unavailable health information | `DECIDED_BY_PERSON_B` | A review required before merging A screens |
| 2026-12-17 | 1.3, 1.2 (O-01/O-12) | A's gRPC adapters live in `internal/catalogadapter`, translate typed catalog errors, and reject totals outside the non-negative `int32` range | A | Keeps `catalogclient` independent of A's packages and prevents silent numeric truncation | `APPROVED_BY_PERSON_A` | Approved during staged implementation review |
| 2026-12-17 | 3.4, 7.4 (O-09) | `/api/health` calls the adapter's `Ping` with a 1-second deadline and returns HTTP 200 with `catalog: up|down` | A | Separates backend liveness from catalog availability while bounding the health request | `APPROVED_BY_PERSON_A` | Approved during staged implementation review |
| 2026-12-17 | 7.2–7.4 (O-09/O-10) | Register A's four screens in B's shell; after login start TCP/UDP and WS, report TCP session/UDP subscription, and close clients on logout/exit | A | Reuses one shared app and token, preserves TCP session echo suppression, and makes lifecycle cleanup explicit | `APPROVED_BY_PERSON_A` | Approved during staged implementation review |
| 2026-12-17 | 7.2, 7.4 | Route F9 to Login; keep Escape screen-local and support Tab/Shift+Tab focus navigation in shared screens | A+B | Supports the registered Login page without breaking individual screen interactions | `APPROVED_BY_PERSON_A` | Approved during staged implementation review |