# Notes

## How to run

See README.md. Short version: `go run .`, then open http://localhost:8080
and use the buttons at the top right or the curl commands to send the
sample payloads. Tests: `go test ./...`

## Main steps

1. Read the Alertmanager webhook format (v4) and wrote sample payloads
   for firing, resolved and invalid requests.
2. Implemented validation and the in-memory store, with tests.
3. Added the HTTP endpoints: POST /webhook, GET /alerts, GET /summary.
4. Added a small HTML view with severity filters, the longest firing
   alert, all labels per alert and demo buttons that post the samples.

## Assumptions and decisions

- Status is evaluated per alert. A firing
  group can contain resolved alerts.
- A missing `severity` label is shown as `none` instead of rejecting the
  alert
- The whole payload is validated first and applied. An invalid request gets HTTP 400 with a list of
  errors that name the field (e.g. `alerts[1].status`) and leaves the
  stored alerts unchanged.
- /alerts returns all labels of each alert, sorted by severity (critical
  first) and then by age (oldest first). The Gui view shows all labels.
- "Longest firing" is the alert with the oldest `startsAt`.
- Only the Go standard library is used (`net/http`, `encoding/json`,
  `sync`, `embed`). No framework, no database, no separate web server.
  The HTML page and sample files are embedded in the binary.
- State is in memory only. On restart all alerts are lost.

## AI usage

I used Claude (claude.ai) to generate the code, tests, sample payloads and docs. I
reviewed the code, ran the tests and tried every endpoint with the
samples and the HTML view.
