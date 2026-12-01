.PHONY: test test-bdd build run

build:
	go build -o bin/bubo ./cmd/bubo

test:
	go test ./...

test-bdd:
	go test -v ./features

run:
	go run ./cmd/bubo
