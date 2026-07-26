.PHONY: run build test-unit lint

run:
	go run ./application rest

build:
	go build -o bin/app ./application

test-unit:
	go test ./... -count=1

lint:
	golangci-lint run ./...
