# AI interaction log

The report (Section 4) needs a brief record of **three meaningful AI-assisted interactions**, including at least one suggestion that was tested, corrected, or rejected. Log them here as they happen; pick the best three for the report.

Template per entry:

```
## <date> — <short title>
- Asked: what I asked the AI to do
- AI suggested: the key suggestion (one or two lines)
- Verified / changed / rejected: what I checked (test, run, reading the spec) and what I kept or changed
- Why: my reasoning
```

---

## 2026-12-17 — Avoid duplicate connection-status methods
- Asked: verify the suggested `SetSessionID` and `NotifyStatusChanged` additions against the current TUI code.
- AI suggested: do not add them because `ConnectionStatus.SetTCP` already synchronizes `APIClient.SessionID`, and both `SetTCP` and `SetUDP` refresh the status screen.
- Verified / changed / rejected: inspected `internal/tui/status.go` and the existing status tests; rejected the duplicate methods.
- Why: keep TCP session ownership and redraw behavior in the existing status API.

## 2026-12-17 — Correct response language
- Asked: continue the implementation and use Vietnamese for all conversation.
- AI suggested: first presented a review form with non-Vietnamese labels.
- Verified / changed / rejected: the user corrected the language; the follow-up review form and subsequent conversation were changed to Vietnamese.
- Why: follow the user's explicit communication requirement.

## 2026-12-17 — Integrate Phong's TUI screens
- Asked: complete the approved Login/Register, My Library, Update Chapter, and Notifications integration.
- AI suggested: use the shared TUI shell, `APIClientSnapshot()` for HTTP requests, and a lifecycle manager for TCP/UDP/WebSocket clients.
- Verified / changed / rejected: added focused screen tests and a fake TCP/UDP lifecycle test; `go test ./internal/tui ./cmd/tui`, `go vet ./internal/tui ./cmd/tui`, and `git diff --check` passed.
- Why: preserve one application/session and ensure network goroutines do not update widgets outside `QueueUpdateDraw`.

## 2026-12-17 — Connect catalog adapters and health
- Asked: replace the static catalog wiring and report catalog reachability in health.
- AI suggested: map typed gRPC errors in a Phong-owned adapter and bound the health probe with a two-second deadline.
- Verified / changed / rejected: the local implementation's targeted tests/build/vet passed. Before push, remote PR #6 had landed an equivalent adapter and health implementation, so the duplicate local backend commit was dropped during rebase; the remote version was retained. Both implementations reject an out-of-range chapter count; the retained health handler uses a one-second deadline.
- Why: avoid duplicating or overwriting a concurrent remote change while keeping the agreed error mapping, overflow guard, and independent backend health behavior.

<!-- DRAFT written with the AI from the session history. Rewrite each "Why" in my own words before the report. Phong's entries; Bình's entries are above. The report needs 3 in total. -->

## 2026-12-13 — F03 design: catalog not ready yet
- Asked: propose files, types, data flow and tests for F03 (library + TCP progress sync) before writing code.
- AI suggested: put the catalog behind a small `Catalog` interface defined in `internal/library` (consumer-defined interface), and gave three options for the missing gRPC service: a temporary in-memory `StaticCatalog`, tests-only with no wiring, or wait for Bình's `.proto`.
- Verified / changed / rejected: I chose the temporary `StaticCatalog`. Handler tests used a fake catalog (401/400/404/409/503 cases), and a manual run with two TCP sessions showed only the *other* session got `progress_updated`. On 2026-12-17, when Bình's gRPC catalog landed, I replaced the stub with `internal/catalogadapter`; `StaticCatalog` is kept only as a test fake.
- Why: I could finish and demo F03 without waiting for Bình, and the interface meant switching to gRPC changed only `main.go` plus one adapter, not the handlers.

## 2026-12-13 — TCP message: `chapter` as `int` was wrong
- Asked: implement the TCP hub (step 2 of the F03 plan).
- AI suggested: in the plan, one flat `Message` struct with `Chapter int` without `omitempty`, so that chapter 0 is still sent.
- Verified / changed / rejected: changed during implementation. With a plain `int`, every message (`auth_ok`, `pong`, …) would also carry `"chapter":0`; with `int` + `omitempty`, a real chapter 0 would disappear. Changed to `Chapter *int` with `omitempty`. Test `TestChapterZeroIsSent` checks that chapter 0 is still delivered.
- Why: the JSON on the wire must match the contract exactly; a pointer is the usual Go way to tell "not set" from "zero".

## 2026-12-17 — Merge conflict: two catalog connections
- Asked: open a PR for the catalog adapter + `/api/health`.
- AI suggested: rebase onto the latest `main`; Bình's manga/WebSocket commit had also created its own `catalogClient` in `cmd/backend/main.go`, so keep only one connection and share it between Bình's `manga` handler and my library/admin/health handlers.
- Verified / changed / rejected: kept one `catalogclient.New(...)` near the top of `main()`, used Bình's logged `Close()`, left Bình's manga/ws wiring unchanged. `go build`, `go vet` and `go test ./...` passed on all 15 packages, including Bình's. The manual end-to-end run (catalog up / down / restarted) was done *before* the rebase, so it still has to be repeated after the merge.
- Why: contract §1.3 says one gRPC connection created in `cmd/backend` and injected into both sides; two connections to the same service is wasteful and confusing in a demo.

## 2026-12-13 / 12-17 — `gofmt -l` listed almost every file
- Asked: run the usual checks after wiring the TCP hub into `main.go`.
- AI suggested: `gofmt -l` listed almost every file, even untouched ones; the AI said this was *probably* CRLF line endings, not bad formatting, but marked it as not yet verified.
- Verified / changed / rejected: verified on 2026-12-17. Git on Windows converts line endings to CRLF on checkout (`LF will be replaced by CRLF` warnings), and `gofmt` reports CRLF files as unformatted. `tr -d '\r' < cmd/backend/main.go | gofmt -l` printed nothing. No code was changed.
- Why: a tool's output has to be explained before acting on it; "fixing" every file would have produced a huge diff for no reason.
