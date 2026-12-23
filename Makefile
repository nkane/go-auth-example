TEST_DATABASE_URL ?= postgres://goauth:goauth@localhost:5432/goauth?sslmode=disable

.PHONY: help db-up db-down build run dev-client test test-db lint clean
all: help

db-up: ## Start Postgres in Docker and wait until it is ready
	docker compose up -d --wait postgres

db-down: ## Stop Postgres (data is kept in a volume)
	docker compose down

build: ## Build the API server to bin/api
	go build -o bin/api ./cmd/api

run: ## Run the API server on :3000 (reads .env)
	go run ./cmd/api

dev-client: ## Run the React client on :5173
	cd client && npm install && npm run dev

test: ## Run unit tests (no database needed)
	go test ./...

test-db: db-up ## Run all tests, including Postgres store tests
	TEST_DATABASE_URL='$(TEST_DATABASE_URL)' go test -count=1 ./...

lint: ## gofmt, go vet and the client linter
	test -z "$$(gofmt -l .)"
	go vet ./...
	cd client && npm run lint

clean: ## Remove build output
	rm -rf bin client/dist

help: ## Display this help screen
	@grep -h -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-11s\033[0m %s\n", $$1, $$2}'
