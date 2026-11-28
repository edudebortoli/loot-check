.PHONY: all fmt vet test build

all: fmt vet test build

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

build:
	go build -o bin/lootcheck ./cmd/lootcheck
