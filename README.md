# Exchange Backend

A small but complete exchange backend in Go: an in-memory matching engine,
TimescaleDB-backed market data, a Redis pub/sub event bus, a WebSocket market
data gateway, a market-maker bot, and an HTTP API.

The purpose of the system is to demonstrate the core building blocks of an
exchange — price-time matching, balances and fund locking, trade persistence,
candlestick aggregation, and real-time delivery — in a codebase that is easy to
read and extend.

> A detailed walkthrough, design discussion, and interview question bank live in
> [INTERVIEW_PREP.md](INTERVIEW_PREP.md).

---

## Architecture

```
                    HTTP                        Redis lists / pub-sub                TimescaleDB
  Client ───────────────▶ API (:8080) ──LPUSH──▶ messages ──BRPOP──▶ Matching Engine
                            │                                             │
                            │◀──────── PUBLISH clientId ──────────────────┘
                            │                                             │
                            │                              PUBLISH trade@ / depth@
                            ▼                                             ▼
                     WebSocket Gateway (:3001) ◀───────────── Redis pub/sub
                            ▲
                            │
                     Browser / CLI client

  Matching Engine ──LPUSH db_processor──▶ Persistence Worker ──INSERT──▶ trade_prices
                                                          │
                                                          └──REFRESH──▶ klines_1m / 1h / 1w
```

Each service is a separate process and communicates only through Redis and
TimescaleDB. This keeps the hot matching path in memory while allowing
persistence and fan-out to scale independently.

### Services

| Command | Service | Responsibility |
|---|---|---|
| `go run ./cmd/api` | HTTP API | REST endpoints, validation, forwards order/depth requests to the engine |
| `go run ./cmd/engine` | Matching engine | In-memory orderbooks and balances, price-time matching, snapshots |
| `go run ./cmd/db` | Persistence worker | Consumes trade events, writes `trade_prices`, refreshes kline views |
| `go run ./cmd/ws` | WebSocket gateway | Streams `trade@` and `depth@` events to subscribed clients |
| `go run ./cmd/mm` | Market maker | Continuously quotes both sides of a market through the API |
| `go run ./cmd/feed` | Demo feeder | Seeds symbols, ticks, orders and crossing trades for local demos |

### Data flow

1. `POST /api/v1/order` enqueues a command on the Redis `messages` list and
   subscribes to a unique `clientId` reply channel.
2. The matching engine blocks on `messages`, matches the order against its
   in-memory book, updates balances, and publishes the reply on `clientId`.
3. Fills are pushed to the `db_processor` list for persistence and published on
   `trade@<market>` / `depth@<market>` for WebSocket subscribers.
4. The persistence worker writes trade prints to `trade_prices`; the view
   refresher periodically rebuilds the `klines_*` materialized views.

---

## Project Structure

```
.
├── cmd/                      # One thin entrypoint per service
│   ├── api/                  # HTTP API server
│   ├── db/                   # Persistence worker + view refresher
│   ├── engine/               # Matching engine
│   ├── feed/                 # Demo data feeder
│   ├── migrate/              # Goose migration CLI
│   ├── mm/                   # Market-maker bot
│   └── ws/                   # WebSocket gateway
│
├── internal/
│   ├── api/                  # HTTP layer
│   │   ├── server.go         # Server wiring + graceful shutdown
│   │   ├── middleware.go     # CORS middleware
│   │   ├── routes/           # Route registration
│   │   └── handlers/         # One file per endpoint group
│   ├── config/               # Environment configuration
│   ├── database/             # pgx pool + generated sqlc queries
│   │   └── sqlc/             # Generated code (do not edit)
│   ├── engine/               # Matching engine
│   │   ├── engine.go         # Engine struct + command dispatch
│   │   ├── orderbook.go      # Orderbook, matching, depth
│   │   ├── orders.go         # Create/cancel order flows
│   │   ├── balances.go       # Balance locking and settlement
│   │   ├── events.go         # DB messages + WebSocket events
│   │   ├── snapshot.go       # Periodic state persistence
│   │   ├── redis.go          # Redis adapter
│   │   ├── types.go          # Message contracts
│   │   └── util.go           # Small helpers
│   ├── engineclient/         # API-side client for the matching engine
│   ├── feed/                 # Demo feeder implementation
│   ├── mm/                   # Market-maker bot
│   ├── persistence/          # Trade persistence + kline view refresh
│   ├── redis/                # Redis connection helper
│   └── ws/                   # WebSocket gateway
│       ├── server.go
│       ├── client.go
│       ├── client_manager.go
│       ├── subscription_manager.go
│       └── types.go
│
├── db/
│   ├── migrations/           # Goose SQL migrations
│   └── queries/              # SQL consumed by sqlc
│
├── monitoring/                # Prometheus scrape config and Grafana dashboard
├── docker-compose.yml        # Datastores and monitoring
├── Makefile
├── sqlc.yaml
└── .env.example
```

---

## Tech Stack

- **Go** — standard library HTTP, goroutines, channels
- **Gin** — HTTP routing and middleware
- **pgx / sqlc** — typed PostgreSQL access
- **TimescaleDB** — hypertables and continuous-style kline materialized views
- **Redis** — command queues and pub/sub fan-out
- **Gorilla WebSocket** — market data streaming
- **Goose** — database migrations
- **Prometheus / Grafana** — service metrics and dashboards

---

## Getting Started

### 1. Start dependencies

```bash
cp .env.example .env
make up          # TimescaleDB, Redis, Prometheus, and Grafana
make ps          # verify they are healthy
```

### 2. Apply migrations and generate database code

```bash
make migrate-up
make sqlc        # only needed after changing db/queries or db/migrations
```

### 3. Run the services

In separate terminals:

```bash
make run-engine  # matching engine
make run          # HTTP API       :8080
make run-db      # persistence worker
make run-ws      # WebSocket       :3001
```

Seed demo data:

```bash
make feed        # one-shot seed
make feed-watch  # keep streaming live ticks and trades
```

Start the market maker:

```bash
make run-mm
```

---

## Metrics and dashboards

`make up` starts [Prometheus](http://localhost:9090/targets) and
[Grafana](http://localhost:3000/d/exchange-overview/exchange-overview). After
starting the four Go services above, run `make feed` to generate requests and
trades, or run `make feed-watch` for continuous demo activity. These orders use
simulated participants and go through matching and persistence. Sign in to Grafana with `admin` / `admin` on a fresh local setup, or set
`GRAFANA_ADMIN_USER` and `GRAFANA_ADMIN_PASSWORD` in `.env` before the first
startup. The **Exchange Overview** dashboard and Prometheus data source are
provisioned automatically.

Prometheus scrapes these host endpoints every five seconds. If you change
`APP_PORT`, `WS_PORT`, `ENGINE_METRICS_PORT`, or `DB_METRICS_PORT`, update the
matching target in [monitoring/prometheus.yml](monitoring/prometheus.yml) and run
`docker compose restart prometheus`. `PROMETHEUS_PORT` and `GRAFANA_PORT` change the
local UI ports.

| Service | Metrics endpoint |
|---|---|
| HTTP API | `http://localhost:8080/metrics` |
| Matching engine | `http://localhost:9101/metrics` |
| Persistence worker | `http://localhost:9102/metrics` |
| WebSocket gateway | `http://localhost:3001/metrics` |

| Metric | Type | Labels | Measures |
|---|---|---|---|
| `exchange_http_requests_total` | Counter | `method`, `route`, `status` | Completed API requests using route templates |
| `exchange_http_request_duration_seconds` | Histogram | `method`, `route` | End-to-end API handling time |
| `exchange_engine_command_duration_seconds` | Histogram | `command` | Engine command handling time including event and reply publication |
| `exchange_engine_fills_total` | Counter | | Matched trades, one per fill |
| `exchange_engine_order_requests_total` | Counter | `action`, `outcome` | Create and cancel requests accepted or rejected by the matching engine |
| `exchange_engine_resting_orders` | Gauge | `market`, `side` | Open resting orders, excluding fully filled and cancelled orders |
| `exchange_engine_matched_base_quantity_total` | Counter | `market` | Executed trade volume in units of the base asset |
| `exchange_persistence_trade_writes_total` | Counter | `result` | Trade insert attempts by success or error |
| `exchange_persistence_view_refreshes_total` | Counter | `view`, `result` | Kline view refresh attempts |
| `exchange_ws_connections` | Gauge | | Active WebSocket clients |
| `exchange_ws_slow_client_disconnects_total` | Counter | | WebSocket clients disconnected when their outbound queue filled |

Each service also exposes `go_*` and `process_*` metrics. Prometheus adds
`up{job=...}` to show whether each service is being scraped successfully.

For example, query the API's p95 latency in seconds by route:

```promql
histogram_quantile(0.95,
  sum by (le, method, route) (rate(exchange_http_request_duration_seconds_bucket[1m]))
)
```

---

## HTTP API

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/health` | Liveness plus database and Redis connectivity |
| `GET` | `/api/v1/symbols` | List active trading symbols |
| `POST` | `/api/v1/symbols` | Create a trading symbol |
| `POST` | `/api/v1/ticks` | Persist a tick, cache it, and publish it |
| `GET` | `/api/v1/ticks?symbol=BTC-USD` | Recent ticks for a symbol |
| `GET` | `/api/v1/ticker?symbol=BTC-USD` | Latest cached ticker from Redis |
| `POST` | `/api/v1/order` | Place an order |
| `DELETE` | `/api/v1/order` | Cancel a resting order |
| `GET` | `/api/v1/order/open?userId=&market=` | Resting orders for a user |
| `GET` | `/api/v1/depth?symbol=TATA_INR` | Aggregated orderbook depth |
| `GET` | `/api/v1/klines?market=&interval=&startTime=&endTime=` | Candlesticks (`1m`, `1h`, `1w`) |

### Example requests

```bash
# Health
curl http://localhost:8080/health

# Create a symbol
curl -X POST http://localhost:8080/api/v1/symbols \
  -H "Content-Type: application/json" \
  -d '{"name":"BTC-USD","base_currency":"BTC","quote_currency":"USD"}'

# Insert a tick
curl -X POST http://localhost:8080/api/v1/ticks \
  -H "Content-Type: application/json" \
  -d '{"symbol":"BTC-USD","price":69420.50,"volume":2.5}'

# Place a buy order
curl -X POST http://localhost:8080/api/v1/order \
  -H "Content-Type: application/json" \
  -d '{"market":"TATA_INR","price":"1005.50","quantity":"1.5","side":"buy","userId":"1"}'

# Read depth
curl "http://localhost:8080/api/v1/depth?symbol=TATA_INR"

# Read candlesticks
curl "http://localhost:8080/api/v1/klines?market=TATA_INR&interval=1m&startTime=1700000000&endTime=1900000000"
```

---

## WebSocket API

Connect to `ws://localhost:3001/ws` and subscribe to streams:

```json
{"method":"SUBSCRIBE","params":["trade@TATA_INR","depth@TATA_INR"]}
```

Unsubscribe with:

```json
{"method":"UNSUBSCRIBE","params":["trade@TATA_INR"]}
```

Events are forwarded verbatim from the engine:

```json
{"stream":"trade@TATA_INR","data":{"e":"trade","t":1,"m":false,"p":"1005.5","q":"1.5","s":"TATA_INR"}}
{"stream":"depth@TATA_INR","data":{"a":[["1005.5","2.5"]],"b":[["1005.0","1"]],"e":"depth"}}
```

---

## Makefile

| Command | Action |
|---|---|
| `make up` / `make down` | Start / stop TimescaleDB and Redis |
| `make down-v` | Stop containers and delete volumes |
| `make ps` / `make logs` | Container status / logs |
| `make migrate-up` | Apply pending migrations |
| `make migrate-down` | Roll back the latest migration |
| `make migrate-create name=<name>` | Create a migration |
| `make sqlc` | Regenerate database code |
| `make run` | Run the HTTP API |
| `make run-engine` | Run the matching engine |
| `make run-db` | Run the persistence worker |
| `make run-ws` | Run the WebSocket gateway |
| `make run-mm` | Run the market maker |
| `make feed` / `make feed-watch` | Seed demo data (optionally streaming) |
| `make test` | Run all tests |
| `make fmt` / `make vet` | Format / vet the code |
| `make build` | Build `bin/api` |

---

## Testing

```bash
make test
```

Unit tests cover balance settlement and price improvement, depth ordering and
cancellation, WebSocket subscription management, and the market-maker top-up
logic. Integration tests against live Redis and TimescaleDB are intentionally
kept out of the default suite so `go test ./...` runs without infrastructure.

---

## Design Notes

- **In-memory matching.** The engine owns the authoritative book and balances;
  Redis is only the transport. This keeps matching latency low.
- **Single-writer orderbook.** The engine processes commands and captures
  snapshots in one loop. A stable price sort preserves arrival order among
  resting orders at the same price.
- **Failure isolation.** The API can run in a degraded mode without database or
  Redis; handlers return `503` when their dependency is unavailable.
- **Typed SQL.** All database access goes through sqlc-generated code.
- **Snapshots.** The engine periodically replaces `snapshot.json` with an
  atomic rename. Set `WITH_SNAPSHOT=1` to restore the last successful snapshot
  on startup.
- **WebSocket backpressure.** Each connection has a bounded send queue. If it
  fills, the gateway disconnects that client. Reconnect and reload depth to
  resume tracking the book.
