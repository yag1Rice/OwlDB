# OwlDB

A concurrent, in-memory document database server written in Go. OwlDB stores JSON documents
in a hierarchy of databases, documents, and nested collections, exposes them over a REST API,
validates them against a JSON Schema, and streams live updates to clients via Server-Sent Events.

## Requirements

- Go (see the version pinned in `go.mod`)
- A JSON Schema file for document validation (`schema.json`)
- Optionally, a token file mapping usernames to bearer tokens (`token.json`)

## Build

```bash
go build -o owldb
```

## Run

```bash
./owldb -p 3318 -s schema.json -t token.json
```

| Flag | Description |
| --- | --- |
| `-p` | Port to listen on |
| `-s` | Path to the JSON Schema used to validate documents |
| `-t` | Path to a token file for pre-seeded auth tokens (optional) |

<!-- TODO: verify flag names, defaults, and any additional flags against main.go -->

## Authentication

All data endpoints require a bearer token.

```bash
# Log in to obtain a token
curl -X POST http://localhost:3318/auth -d '{"username": "alice"}'

# Use it on subsequent requests
curl -H "Authorization: Bearer <token>" http://localhost:3318/v1/db/doc
```

`DELETE /auth` invalidates the current token. Tokens expire after a fixed lifetime managed by
the `auth` package.

## API

Paths follow the pattern `/v1/{database}/{document}/{collection}/{document}/...`, alternating
document and collection segments to arbitrary depth.

| Method | Target | Behavior |
| --- | --- | --- |
| `GET` | database / collection | List documents; supports interval and comparison queries |
| `GET` | document | Retrieve a single document |
| `PUT` | database | Create a database |
| `PUT` | document | Create or replace a document (schema validated) |
| `POST` | collection | Create a document with a server-generated name |
| `PATCH` | document | Apply a JSON patch list (`ObjectAdd`, `ArrayAdd`, `ArrayRemove`) |
| `DELETE` | database / document | Remove the target and its descendants |
| `OPTIONS` | any | CORS preflight |

Query parameters on collection `GET`:

- `interval=[low,high]` — restrict results to a key range
- `mode=subscribe` — open a Server-Sent Events stream of `update` and `delete` events

<!-- TODO: verify query parameter names and patch operation names against requests/ -->

## Architecture

| Package | Responsibility |
| --- | --- |
| `main.go` | Flag parsing, server construction, graceful shutdown |
| `requests` | HTTP handlers, path parsing and dispatch, response encoding |
| `storage` | Databases, collections, documents; concurrent-safe mutation |
| `skiplist` | Lock-free-ish concurrent skip list backing collections; ordered range queries |
| `jsondata` | JSON value wrapper and visitor for typed traversal |
| `patcher` | JSON patch application via a visitor over `jsondata` values |
| `validator` | JSON Schema validation of incoming documents |
| `auth` | Token issuance, lookup, and expiration |
| `sse` | Publish/subscribe hub, per-subscriber event queues |
| `cli_reader` | Reads token and schema files at startup |
| `logger` | Shared structured logging setup |

Collections are backed by a concurrent skip list so that key-ordered iteration and interval
queries are efficient while writes proceed without a global lock.

## Testing

```bash
go test ./...
go test ./... -race
go test ./... -cover
```

Integration tests live in `integration_test.go` and exercise the server end to end.

## Linting

```bash
golangci-lint run
```

Configuration is in `.golangci.yml`.