.PHONY: test run bdd

test:
	go test ./...

run:
	go run ./cmd/bubo

bdd:
	go test -tags bdd .
