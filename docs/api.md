# DineQueue HTTP API

Use `http://127.0.0.1:8080` with the default configuration. The root page serves the host desk. The API uses JSON. The default local server has a shared room without authentication. Bind it only to a trusted local interface.

## Public demo

The [public host desk](https://dinequeue-production.up.railway.app/) assigns a private room on the first API request. Keep the response cookie for subsequent requests, including retries. A different cookie receives an independent waitlist and table assignments. Do not share cookies or use real personal information.

| Method | Path | Result |
| --- | --- | --- |
| POST | `/api/demo/sample` | Replace your room’s visits with seven samples and return the board |
| POST | `/api/demo/reset` | Clear your room’s visits and return the board |

Both endpoints are available only in demo mode. The `X-Demo-Expires` header gives the fixed session deadline in UTC. Expired sessions get an empty room on their next API request. The app purges expired records during later traffic. For a local demo, set `DEMO_MODE=true` before starting the server.

## Core endpoints

| Method | Path | Result |
| --- | --- | --- |
| GET | `/healthz` | 200 if PostgreSQL responds, 503 if unavailable |
| GET | `/api/board` | 200 with `tables` and `waiting` arrays from a single snapshot |
| POST | `/api/parties` | 201 for a new visit, 200 for an idempotent replay |
| GET | `/api/parties/{id}` | 200 with a single visit, including closed visits |
| POST | `/api/parties/{id}/complete` | 200 with the completed `party` and an optional `promoted` party |
| POST | `/api/parties/{id}/cancel` | 200 with the cancelled `party`. Only waiting parties can cancel |

## Follow a visit

In PowerShell, run this on an empty floor. The two groups both need table 6, the only eight-seat table.

```powershell
$base = 'http://127.0.0.1:8080/api'
$a = Invoke-RestMethod "$base/parties" -Method Post -ContentType 'application/json' -Body '{"name":"Uma","size":8}'
$b = Invoke-RestMethod "$base/parties" -Method Post -ContentType 'application/json' -Body '{"name":"Raj","size":7}'
$b.status    # waiting
Invoke-RestMethod "$base/parties/$($a.id)/complete" -Method Post
(Invoke-RestMethod "$base/parties/$($b.id)").status    # seated
Invoke-RestMethod "$base/parties/$($b.id)/complete" -Method Post
```

The equivalent check-in request with curl is

```sh
curl -i http://127.0.0.1:8080/api/parties \
  -H 'Content-Type: application/json' \
  -H 'Idempotency-Key: walkin-001' \
  -d '{"name":"Uma","size":8}'
```

The `Location` header points to the visit. The response includes `id`, `name`, `size`, `status`, `table_id` and `arrived_at`. Timestamps use RFC 3339. A waiting party has a null `table_id`. Seating adds `seated_at` and closing adds `closed_at`.

## Retry safely

Generate a unique `Idempotency-Key` for each new check-in. Repeat that key and the same name and size if the response is lost. A retry returns the existing visit's current state, including after checkout. A different payload with the same key gets 409. Keys are optional, limited to 128 bytes and stored for the lifetime of the visit record. Without a key, each submission creates a new visit.

If two hosts try to close the same visit, only the first request can succeed. The second receives 409. Refresh the board before taking another action.

## Validation

Send one JSON object up to 4 KiB with a nonblank name (up to 60 characters after trimming) and an integer size. The default room seats parties of 1–8. The server rejects unknown fields and parties too large for every table.

| Status | Meaning |
| --- | --- |
| 400 | Malformed body, unknown field or invalid ID |
| 404 | No visit with that ID |
| 409 | Invalid status transition or reused key with different input |
| 415 | Missing or incorrect JSON content type on check-in |
| 422 | Invalid name, key or party size |
| 429 | Demo request budget exhausted. Wait for the seconds in `Retry-After` before retrying |
| 500 / 504 | Internal error or request timeout |

Example error body for an invalid checkout

```json
{"error":"action not allowed for this party status"}
```
