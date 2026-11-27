# Bubo

Minimal biomimetic memory engine in Go, backed by isolated SQLite databases.

## Start

```sh
go run ./cmd/bubo -data-dir .bubo -addr 127.0.0.1:8888
curl http://127.0.0.1:8888/health
```

## Tests

```sh
go test ./...
```

Acceptance specifications live in [`features/`](features/). They are wired for Godog behind the `bdd` build tag while step bindings are added slice by slice:

```sh
go test -tags bdd .
```

See [`docs/BUBO_PROJECT.md`](docs/BUBO_PROJECT.md) for API and architecture requirements.
