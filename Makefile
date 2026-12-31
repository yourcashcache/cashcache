.PHONY: dev-api dev-web check-core check-web build-web gen-api build test docker-build clean

BINARY := bin/cashcache

dev-api:
	go run ./cmd/server

dev-web:
	npm run dev --workspace=cashcache-web

check-core:
	npm run check:core

check-web:
	npm run check:web

build-web:
	npm run build:web

gen-api:
	npm run gen:api

build: build-web
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/server

test:
	go test -v -race ./...

docker-build:
	docker build -t cashcache:local .

clean:
	rm -rf bin web/dist
