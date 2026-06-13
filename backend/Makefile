.PHONY: up down build run-api run-worker test lint migrate-up migrate-down seed load-test logs clean

## Docker Compose
up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f

restart:
	docker compose restart api worker

## Build binaries locally
build:
	go build -o bin/api ./cmd/api
	go build -o bin/worker ./cmd/worker

## Run services locally (requires Postgres + Redis running)
run-api:
	go run ./cmd/api

run-worker:
	go run ./cmd/worker

## Tests
test:
	go test ./... -v -race -timeout 60s

test-short:
	go test ./... -short -timeout 30s

## Lint (requires golangci-lint)
lint:
	golangci-lint run ./...

## Migrations (runs inside docker, uses migrate CLI)
migrate-up:
	docker compose exec api sh -c "true"
	@echo "Migrations run automatically on API startup."

migrate-down:
	docker run --rm \
	  --network host \
	  -v $(PWD)/migrations:/migrations \
	  migrate/migrate \
	  -path=/migrations \
	  -database "$(DATABASE_URL)" \
	  down 1

## Seed a handful of example jobs
seed:
	@./scripts/seed.sh

## Load test: submit 1000 jobs concurrently
load-test:
	@./scripts/load_test.sh

## Cleanup
clean:
	rm -rf bin/
	docker compose down -v
