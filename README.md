# Alert receiver

Small Go service that receives Prometheus Alertmanager webhooks, keeps the currently firing alerts in memory and shows them as JSON and as a simple HTML page. Standard library only.

## Run

```bash
go run .              # listens on :8080
go run . -addr :9000  # other port
go test ./...
```

Then open **[http://localhost:8080](http://localhost:8080)** in the browser.

The page shows the firing alerts with a severity filter. Two buttons at the top right change the data in memory: **Fire 4 alerts** sends `sample-firing.json` and **Resolve DiskFull** sends `sample-resolved.json`. The toolbar at the bottom sends the invalid payload (rejected, nothing changes) and calls the read endpoints, and shows the raw request and response. So everything can be tried without a terminal.

## Simulate Alertmanager

```bash
# 4 firing alerts (critical, warning, info, one without severity)
curl -X POST localhost:8080/webhook -H "Content-Type: application/json" -d @sample-firing.json

# resolves DiskFull
curl -X POST localhost:8080/webhook -H "Content-Type: application/json" -d @sample-resolved.json

# rejected with 400, state stays unchanged
curl -X POST localhost:8080/webhook -H "Content-Type: application/json" -d @sample-invalid.json
```

## Read

| Endpoint | Returns |
|---|---|
| `GET /` | HTML page with severity filter, auto refresh every 5s |
| `GET /alerts` | firing alerts, critical first, then oldest first |
| `GET /alerts?severity=critical` | only one severity |
| `GET /summary` | count per severity and the longest firing alert |

```bash
curl localhost:8080/alerts
curl "localhost:8080/alerts?severity=warning"
curl localhost:8080/summary
```
