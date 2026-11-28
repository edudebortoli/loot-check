.PHONY: all ui fmt vet test build

all: ui fmt vet test build

ui:
	esbuild web/src/app.ts --bundle --outfile=web/dist/app.js --format=iife --minify

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./...

build: ui
	go build -o bin/lootcheck ./cmd/lootcheck
