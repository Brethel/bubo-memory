.PHONY: test test-bdd run

test:
	go test ./...

test-bdd:
	go test -v .

run:
	go run ./cmd/bubo
