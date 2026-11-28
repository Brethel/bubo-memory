.PHONY: test test-bdd run

test:
	go test ./...

test-bdd:
	go test -v ./features

run:
	go run ./cmd/bubo
