DATABASE_URL ?= postgres://stroyagg:stroyagg@localhost:5432/stroyagg?sslmode=disable

.PHONY: up down run scrape scrape-dry migrate-up migrate-down migrate-create test-unit lint go-generate

up: ## поднять postgres
	docker compose up -d postgres

down:
	docker compose down

run: ## веб + API
	go run ./application rest

scrape: ## сбор каталогов
	go run ./application cron-scrape

scrape-dry:
	go run ./application cron-scrape --dry-run

migrate-up: ## требует golang-migrate: https://github.com/golang-migrate/migrate
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

migrate-create: ## make migrate-create name=add_something
	migrate create -ext sql -dir migrations $(name)

test-unit:
	go test ./modules/... ./pkg/...

lint:
	golangci-lint run

go-generate: ## мокери-моки портов
	mockery
