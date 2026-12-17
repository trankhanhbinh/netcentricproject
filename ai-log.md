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

## 2026-12-17 — Integrate Person A TUI screens
- Asked: complete the approved Login/Register, My Library, Update Chapter, and Notifications integration.
- AI suggested: use the shared TUI shell, `APIClientSnapshot()` for HTTP requests, and a lifecycle manager for TCP/UDP/WebSocket clients.
- Verified / changed / rejected: added focused screen tests and a fake TCP/UDP lifecycle test; `go test ./internal/tui ./cmd/tui`, `go vet ./internal/tui ./cmd/tui`, and `git diff --check` passed.
- Why: preserve one application/session and ensure network goroutines do not update widgets outside `QueueUpdateDraw`.

## 2026-12-17 — Connect catalog adapters and health
- Asked: replace the static catalog wiring and report catalog reachability in health.
- AI suggested: map typed gRPC errors in an A-owned adapter and bound the health probe with a two-second deadline.
- Verified / changed / rejected: the local implementation's targeted tests/build/vet passed. Before push, remote PR #6 had landed an equivalent adapter and health implementation, so the duplicate local backend commit was dropped during rebase; the remote version was retained. Both implementations reject an out-of-range chapter count; the retained health handler uses a one-second deadline.
- Why: avoid duplicating or overwriting a concurrent remote change while keeping the agreed error mapping, overflow guard, and independent backend health behavior.
