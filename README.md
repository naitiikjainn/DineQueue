# DineQueue

[![DineQueue CI](https://github.com/naitiikjainn/DineQueue/actions/workflows/ci.yml/badge.svg)](https://github.com/naitiikjainn/DineQueue/actions/workflows/ci.yml)

DineQueue helps a restaurant host seat walk-ins, track the waitlist and release tables. A Go server runs the REST API and serves a browser dashboard. PostgreSQL keeps the queue consistent when multiple hosts work at once.

![DineQueue host desk showing five occupied tables, one available table and two waiting parties](docs/host-desk.png)

## Run locally

With Docker and the Compose plugin installed, run

```sh
git clone https://github.com/naitiikjainn/DineQueue.git
cd DineQueue
docker compose up --build -d --wait
```

Open [the host desk](http://127.0.0.1:8080). The six tables have 2, 2, 4, 4, 6 and 8 seats. The dashboard refreshes after each action and every five seconds while visible. Stop with `docker compose down`. The database volume keeps prior visits.

## Try a checkout

On an empty floor, run `./scripts/demo.ps1` in PowerShell or add the parties in the screenshot in this order — Aarav (2), Diya (3), Ishaan (4), Neha (5), Kabir (7), Sana (6), Aditya (4).

1. Sana and Aditya are waiting. The only free table seats two.
2. Check out Diya at table 3. Aditya moves there because four seats are available. Sana keeps her position.
3. Check out Neha at table 5. Sana now has six seats and leaves the queue.

For requests, responses and error cases, see the [HTTP API guide](docs/api.md).

## How seating works

- **Arrival.** The server selects the smallest available table that fits the whole party. Ties go to the lowest table number. Parties wait if all suitable tables are occupied. Parties that could never fit are rejected.
- **Checkout.** The earliest waiting party that fits the released table is seated in the same transaction. Arrival IDs determine order. A party that gets skipped stays in place.
- **Concurrency.** Writers lock one PostgreSQL room row with `SELECT … FOR UPDATE` before reading availability. A partial unique index prevents two seated parties from claiming the same table. The board uses a repeatable-read snapshot so a promoted party cannot appear in both lists.
- **Retries.** The dashboard sends a unique request key per check-in. Repeating a request with that key returns the existing visit.

The single room lock keeps the code easy to follow but limits write throughput. This project handles one restaurant, one party per table and walk-ins only. It has no authentication or automatic data retention policy. Keep it local and use sample names.

## Read the code

| Start here | What to look for |
| --- | --- |
| [main.go](cmd/dinequeue/main.go) | Database setup, server timeouts and shutdown |
| [api.go](internal/api/api.go) | HTTP routing, validation and status codes |
| [arrival.go](internal/queue/arrival.go) | Best-fit selection and duplicate requests |
| [departure.go](internal/queue/departure.go) | Cancellation, checkout and promotion |
| [store.go](internal/queue/store.go) and [schema.sql](internal/queue/schema.sql) | Transaction boundaries, constraints and indexes |
| [board.go](internal/queue/board.go) and [web](internal/api/web) | Floor snapshot and embedded dashboard |

## Develop and test

For a native setup, use Go 1.26 and PostgreSQL 17. Create a local development database and set `DATABASE_URL` to its connection string. The app creates the schema and seeds the tables on startup. `ADDR` defaults to `127.0.0.1:8080`.

```powershell
$env:DATABASE_URL = 'postgres://USER:PASSWORD@127.0.0.1:5432/dinequeue?sslmode=disable'
go run ./cmd/dinequeue
```

Run `go test ./...` for the database-independent checks. To include the integration tests, set `TEST_DATABASE_URL` to a test database where the role can create schemas. Each test creates and drops its own isolated schema. CI runs these tests with the Go race detector and starts the Compose stack for a separate smoke test.

```powershell
$env:TEST_DATABASE_URL = 'postgres://USER:PASSWORD@127.0.0.1:5432/dinequeue_test?sslmode=disable'
go vet ./...
go test -v -count=1 ./...
```

The [concurrency test](internal/queue/concurrency_test.go) starts 50 goroutines against an empty room. With distinct keys, six two-person parties sit and 44 wait. With one shared key, exactly one visit is created. The [checkout test](internal/api/checkout_test.go) sends two competing HTTP requests and checks for one successful checkout and one conflict.

## Inspiration

The walk-in scheduling problem comes from [daniOrtiz11/table-booking](https://github.com/daniOrtiz11/table-booking). DineQueue implements its own API, schema, dashboard and tests.
