# Bubo acceptance features

These Gherkin feature files are the executable acceptance specifications for Bubo, mirroring the requirements in [`docs/BUBO_PROJECT.md`](../docs/BUBO_PROJECT.md).

## 1. How They Run


Step bindings live alongside the feature files in this directory (`*_steps_test.go`, entry point `bdd_test.go`) and run in **strict `cucumber/godog` mode** — any scenario without a matching binding fails the build. The suite runs by default with the rest of the tests:

```sh
# everything: unit + integration + BDD (28 scenarios, 116 steps)
go test -count=1 ./...

# BDD suite alone, verbose
go test -v ./features
# or
make test-bdd
```

## 2. Adding a Feature


1. Add or extend a `.feature` file here using existing step vocabulary where possible.
2. Bind new steps in a `*_steps_test.go` in this directory — undefined steps fail strict mode.
3. Keep scenarios deterministic: fake providers only, no network.
