.PHONY: dev-api dev-web build-web build test docker-build clean

BINARY := bin/money

dev-api:
	go run ./cmd/server

dev-web:
	cd web && npm run dev

build-web:
	cd web && npm run build

build: build-web
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/server

test:
	go test -v -race ./...

docker-build:
	docker build -t money:local .

clean:
	rm -rf bin web/dist
