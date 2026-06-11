.PHONY: run build test docker-up docker-down

run:
	go run ./cmd/main.go

build:
	go build -o bin/server ./cmd/main.go

test:
	go test ./... -v

docker-up:
	docker compose up --build

docker-down:
	docker compose down -v

lint:
	golangci-lint run ./...
