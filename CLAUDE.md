# MangaHub — IT096IIU Net-Centric Programming project

Pair project (replaces the midterm). Full spec: `docs/spec.pdf`. All code, UI labels, tests and docs in **English**.

## My role
I am **Person A**: Gin backend core + user data.
- F01 auth (register/login, bcrypt, JWT, auth middleware)
- F03 library + reading progress (HTTP) and **TCP** progress sync
- F04 **UDP** new-chapter notifications + admin release endpoint
- TUI screens: Login/Register, My Library, Update Chapter, Notifications

Person B owns: gRPC catalog service (`.proto`, SearchManga/GetManga/UpdateChapters), Gin→gRPC search/details, WebSocket chat, TUI shell/navigation, Browser/Details/Discussion screens, optional Redis.
Do not change B's packages without asking me first.

## How to work with me
- I must be able to explain every line in a live demo with AI turned off. Work in **small steps**, explain the networking reasoning briefly, and let me review before moving on.
- Before writing a feature, propose the design (files, types, message flow) and wait for my OK.
- After changes, run `go build ./...` and `go test ./...` and report results honestly.
- When I correct or reject a suggestion, remind me to log it in `ai-log.md` (the report needs 3 AI interactions).

## Fixed stack (do not substitute)
- Go 1.25+, backend **Gin**, TUI **tview** (never a `fmt.Scan` menu)
- SQLite via `database/sql` + `modernc.org/sqlite` (pure Go; I'm on Windows, avoid cgo)
- TCP/UDP: Go `net` package; WebSocket: Gorilla; gRPC: grpc-go + protobuf
- JWT: `github.com/golang-jwt/jwt/v5`; passwords: `golang.org/x/crypto/bcrypt`

## Layout
```
cmd/tui/        TUI client
cmd/backend/    Gin + TCP + UDP + WS listeners (one process)
cmd/catalog/    gRPC catalog service (separate process)
internal/...    packages (auth, library, tcpsync, udpnotify, apiclient, ...)
proto/          .proto + generated stubs
```

## Ports (configurable via env, never hardcoded in many places)
HTTP+WS 8080 · TCP 9090 · UDP 9091 · gRPC 9092 · Redis 6379

## HTTP contract (JSON only)
| Method | Path | Owner |
|---|---|---|
| POST | /api/auth/register | A |
| POST | /api/auth/login → JWT | A |
| GET | /api/manga?q= | B |
| GET | /api/manga/:id | B |
| GET | /api/library | A |
| POST | /api/library | A |
| PUT | /api/library/:mangaId/progress → then TCP event | A |
| POST | /api/admin/manga/:id/release → gRPC UpdateChapters → UDP | A |
| GET | /api/health | A |
| GET | /ws | B |

Status codes: 400 invalid input, 401 unauthenticated, 403 forbidden, 404 unknown manga, 409 duplicate registration, 503 catalog unavailable.
Never trust a client-supplied user ID — always use the identity from the JWT.

## Data (backend SQLite, owned by A)
- `users(id, username UNIQUE, password_hash, created_at)`
- `user_library(user_id, manga_id, status, current_chapter, updated_at, version, UNIQUE(user_id, manga_id))`
- status ∈ plan-to-read | reading | completed; 0 ≤ current_chapter ≤ total_chapters (from catalog)
- `version` increases by 1 on every progress update (server-side)

## TCP contract (progress sync)
- One JSON object per line (`\n`-delimited) — TCP is a byte stream, not a message queue.
- First client message authenticates: `{"type":"auth","token":"<JWT>"}`
- Server push after DB update succeeds, only to OTHER sessions of the SAME user:
  `{"type":"progress_updated","manga_id":"one-piece","chapter":25,"version":2}`
- Handle disconnects: remove the session, never crash.

## UDP contract (new-chapter alerts)
- One JSON object per datagram.
- `{"type":"subscribe","token":"<JWT>"}` / `{"type":"unsubscribe","token":"<JWT>"}` — server stores the sender's return address.
- Broadcast: `{"type":"new_chapter","manga_id":"one-piece","chapter":26}`
- Best effort: never claim guaranteed delivery; an unreachable receiver must not crash the server.

## TUI rule
Network goroutines must update widgets only via `app.QueueUpdateDraw(...)`.
