-include .env
export

MIGRATIONS_PATH = ./migrations
COMPOSE = docker compose

.PHONY: help
help: ## List the commands
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  %-16s %s\n", $$1, $$2}'

.PHONY: up
up: ## Start MySQL, MinIO and the web app in Docker
	@$(COMPOSE) up -d --build

.PHONY: down
down: ## Stop the Docker stack
	@$(COMPOSE) down

.PHONY: reset
reset: ## Stop the stack and delete its data
	@$(COMPOSE) down -v

.PHONY: logs
logs: ## Follow the Docker logs
	@$(COMPOSE) logs -f

.PHONY: services
services: ## Start only MySQL and MinIO, for make dev
	@$(COMPOSE) up -d mysql minio create-bucket

.PHONY: dev
dev: services ## Run the web app locally with hot reload
	@air

.PHONY: run
run: ## Run the web app locally without hot reload
	@go run ./cmd/app serve

.PHONY: edition
edition: ## Build today's paper locally
	@go run ./cmd/app edition

.PHONY: edition-docker
edition-docker: ## Build today's paper inside the Docker stack
	@$(COMPOSE) run --rm app ./app edition

.PHONY: migrate-up
migrate-up: ## Apply every pending migration
	@go run ./cmd/app migrate up

.PHONY: migrate-down
migrate-down: ## Roll back migrations: make migrate-down steps=1
	@go run ./cmd/app migrate down $(or $(steps),1)

.PHONY: migration
migration: ## New migration files: make migration name=add_something
	@migrate create -seq -ext sql -dir $(MIGRATIONS_PATH) $(name)

.PHONY: seed
seed: ## Add the starter sources and interests
	@go run ./cmd/app seed

.PHONY: db
db: ## Open a MySQL shell on the local database
	@$(COMPOSE) exec mysql mysql -upaper -ppaper paper

.PHONY: test
test: ## Run the tests
	@go test ./...

.PHONY: lint
lint: ## Vet the code
	@go vet ./...

.PHONY: build
build: ## Build the binary into ./bin/app
	@CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/app ./cmd/app

.PHONY: docker-build
docker-build: ## Build the Docker image
	@docker build -t daily-newspaper .
