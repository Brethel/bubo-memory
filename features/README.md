# Bubo acceptance features

Feature files mirror Bubo project requirements in `docs/BUBO_PROJECT.md`.

Run unit tests:

```sh
go test ./...
```

Run Godog after adding step bindings:

```sh
go test -tags bdd ./features
```

The `bdd` build tag keeps the initial scaffold green while implementation slices are added.
