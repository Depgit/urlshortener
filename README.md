# URL Shortener

A high-performance URL shortening service built in Go, with Redis caching and PostgreSQL persistence.

## Features

- Shorten any URL with an auto-generated or custom code
- Redis cache layer for sub-millisecond redirects on hot URLs
- Click analytics — track how many times each short link is visited
- Async click counting so redirects are never blocked
- Input validation, collision-safe code generation using `crypto/rand`
- Graceful handling of cache misses with automatic backfill
- Fully Dockerised — one command to run

## Architecture

```
Client
  │
  ▼
HTTP Server (Go net/http)
  │
  ├── POST /api/shorten   → validate → generate code → save to Postgres → warm Redis cache
  ├── GET  /{code}        → Redis lookup → (miss) → Postgres → redirect → async click++
  ├── GET  /api/stats/{code} → Postgres → return click count + metadata
  └── GET  /health
```

**Cache strategy:** Read-through with write-on-create. On redirect, clicks are incremented asynchronously in a goroutine and the cache entry is invalidated to prevent stale counts.

## Tech Stack

- **Go 1.22** — standard library HTTP server, no external router
- **PostgreSQL 16** — persistent storage with indexed lookups
- **Redis 7** — TTL-based cache (24h), JSON serialisation
- **Docker / Docker Compose** — containerised local dev and deployment

## Getting Started

### Prerequisites
- Docker + Docker Compose

### Run

```bash
git clone https://github.com/yourusername/urlshortener
cd urlshortener
docker compose up --build
```

Server is live at `http://localhost:8080`

## API

### Shorten a URL

```bash
curl -X POST http://localhost:8080/api/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/some/very/long/path"}'
```

```json
{
  "short_url": "http://localhost:8080/aB3kX9z",
  "code": "aB3kX9z",
  "original_url": "https://example.com/some/very/long/path"
}
```

### Custom code

```bash
curl -X POST http://localhost:8080/api/shorten \
  -H "Content-Type: application/json" \
  -d '{"url": "https://github.com/yourusername", "custom_code": "mygh"}'
```

### Redirect

```bash
curl -L http://localhost:8080/aB3kX9z
# → redirects to original URL
```

### Get stats

```bash
curl http://localhost:8080/api/stats/aB3kX9z
```

```json
{
  "code": "aB3kX9z",
  "original_url": "https://example.com/some/very/long/path",
  "clicks": 42,
  "created_at": "2026-01-15T10:30:00Z"
}
```

## Project Structure

```
.
├── cmd/
│   └── main.go               # Entry point, server setup
├── internal/
│   ├── handler/
│   │   ├── handler.go        # HTTP handlers
│   │   └── handler_test.go   # Tests
│   ├── models/
│   │   └── models.go         # Shared types
│   └── store/
│       ├── postgres.go       # PostgreSQL layer
│       └── redis.go          # Redis cache layer
├── docker-compose.yml
├── Dockerfile
├── Makefile
└── go.mod
```

## Performance Notes

- Redis cache serves repeat redirects with ~0.2ms latency
- Click increments are non-blocking (goroutine) — redirect latency is unaffected
- PostgreSQL connection pool: 25 max open, 10 idle
- Codes generated using `crypto/rand` — no collision risk at normal scale
