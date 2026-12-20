# CLAUDE.md

Instructions for AI coding assistants working in this repository.

## Project

Small Go HTTP service that receives Prometheus Alertmanager webhooks (payload version 4), keeps the currently firing alerts in memory and shows them as JSON and as a simple HTML page. It is a timeboxed DevOps exercise (about one hour): small and finished beats big and unfinished.

## Rules

- Go standard library only. No frameworks, no database, no new dependencies.
- Keep it small: `main.go` (HTTP), `store.go` (validation and state), `store_test.go`, `index.html`.
- State lives in memory only. Do not add persistence unless asked.
- Do not change the API shape without updating README, tests and `index.html` together.
- Run `gofmt -l .`, `go vet ./...` and `go test ./...` before calling a change done. All must be clean.
- Explain planned changes before making larger edits and wait for confirmation.

## Layout

| File | Purpose |
|---|---|
| `main.go` | Routes, JSON responses, embeds `index.html` and `sample-*.json` |
| `store.go` | Payload types, `validate()`, in-memory `Store`, sorting, summary |
| `store_test.go` | Tests for resolve, validation, atomicity, sorting, summary, affected labels |
| `index.html` | Single page UI, plain HTML, CSS and JavaScript, no build step |
| `sample-firing.json` | 4 firing alerts (critical, warning, info, one without severity) |
| `sample-resolved.json` | Resolves `DiskFull` |
| `sample-invalid.json` | Invalid payload, must be rejected with 400 |

## Endpoints

| Method and path | Behaviour |
|---|---|
| `POST /webhook` | Validate the whole payload, then apply all alerts under one lock |
| `GET /alerts` | Firing alerts, critical first, then oldest first |
| `GET /alerts?severity=X` | Only one severity |
| `GET /summary` | Count per severity and the longest firing alert |
| `GET /samples/{file}` | Serves the embedded sample payloads for the UI buttons |
| `GET /` | HTML page |

## Decisions (keep them unless asked to change)

- **Status per alert**, not the top-level `status`. A group can be `firing` and still contain resolved alerts.
- **Key is `fingerprint`.** If it is missing, use a SHA-256 hash over the sorted labels (`lbl-...`).
- **Missing `severity` label** is shown as `none`, not rejected.
- **Affected** = all labels except `alertname` and `severity`. Returned as `affected` next to the full `labels`.
- **Validation is atomic.** Check the whole payload first, only then change state. Invalid JSON, missing `alerts`, a status other than `firing` or `resolved`, a missing `alertname` or an invalid `startsAt` give HTTP 400 with messages that name the field, e.g. `alerts[1].status: expected "firing" or "resolved", got "fire"`.
- **Resolve of an unknown alert** is a no-op.
- **Restart** loses all state. Alertmanager resends firing alerts after `repeat_interval` (default 4h), so the state rebuilds over time.
- **UI:** the "Longest firing" line follows the active severity filter. `/summary` always covers all severities.

## Run

```bash
go run .        # http://localhost:8080
go test ./...
```
