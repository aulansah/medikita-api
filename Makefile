.DEFAULT_GOAL := help
SHELL := /bin/bash

APP        := medikita-api
BIN        := bin/$(APP)
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PKG        := ./...
INTEG_PKG  := ./test/integration/...

# Konfigurasi untuk test integrasi (bisa ditimpa: make test-integration DB_HOST=db)
export DB_HOST     ?= localhost
export DB_PORT     ?= 5432
export DB_USER     ?= medikita
export DB_PASSWORD ?= medikita
export DB_NAME     ?= medikita_test
export REDIS_HOST  ?= localhost
export REDIS_PORT  ?= 6379
export JWT_SECRET  ?= rahasia-jwt-integrasi-medikita-32-karakter

.PHONY: help
help: ## Tampilkan daftar perintah
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

.PHONY: tidy
tidy: ## Rapikan go.mod dan go.sum
	go mod tidy

.PHONY: fmt
fmt: ## Format seluruh kode
	gofmt -w .

.PHONY: vet
vet: ## Analisis statis bawaan Go
	go vet $(PKG)

.PHONY: lint
lint: ## Jalankan golangci-lint (install dulu kalau belum ada)
	golangci-lint run

.PHONY: build
build: ## Build binary ke bin/
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o $(BIN) ./cmd/api
	@echo "selesai: $(BIN) ($(VERSION))"

.PHONY: run
run: ## Jalankan API dengan file .env
	go run ./cmd/api -env .env

.PHONY: migrate
migrate: ## Jalankan migrasi saja lalu keluar
	go run ./cmd/api -env .env -migrate-only

.PHONY: test
test: ## Unit test (tanpa database)
	go test -race -count=1 $(PKG)

.PHONY: test-integration
test-integration: ## Test integrasi (butuh PostgreSQL + Redis hidup)
	go test -tags=integration -count=1 -v $(INTEG_PKG)

.PHONY: test-all
test-all: test test-integration ## Semua test

.PHONY: cover
cover: ## Laporan coverage gabungan (unit + integrasi) ke coverage.html
	go test -tags=integration -coverpkg=./internal/...,./migrations/... \
		-coverprofile=coverage.out -count=1 $(PKG)
	go tool cover -func=coverage.out | tail -1
	go tool cover -html=coverage.out -o coverage.html
	@echo "buka coverage.html di browser"

.PHONY: check
check: fmt vet test ## Format, vet, unit test (dipakai sebelum commit)

.PHONY: up
up: ## Jalankan stack lengkap (api + postgres + redis) lewat Docker
	docker compose up -d --build

.PHONY: down
down: ## Matikan stack Docker
	docker compose down

.PHONY: down-clean
down-clean: ## Matikan stack Docker sekaligus hapus data database
	docker compose down -v

.PHONY: logs
logs: ## Ikuti log container API
	docker compose logs -f api

.PHONY: db-test
db-test: ## Buat database khusus test di PostgreSQL lokal
	createdb -h $(DB_HOST) -p $(DB_PORT) -U $(DB_USER) $(DB_NAME) || true

.PHONY: clean
clean: ## Hapus hasil build dan laporan coverage
	rm -rf bin coverage.out coverage.html
