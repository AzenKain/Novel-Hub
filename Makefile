DOCKER_IMAGE ?= azenkain/novel-hub:latest

ifeq ($(OS),Windows_NT)
BUN ?= bun
BINARY ?= novelhub.exe
else
BUN ?= $(shell command -v bun 2>/dev/null || echo $(HOME)/.bun/bin/bun)
BINARY ?= novelhub
endif

.DEFAULT_GOAL := help

.PHONY: help dev api-dev web-dev run build \
	web-install web-lint web-typecheck web-build \
	test test-go test-web sqlc vet tidy format check \
	docker-build docker-up docker-down docker-build-multi \
	build-native-all build-native-win build-native-linux build-native-mac

help:
	@echo Available targets:
	@echo   make dev                - Start full-stack dev servers: Go API + Vite frontend
	@echo   make api-dev            - Start Go backend API server only
	@echo   make web-dev            - Start Vite frontend dev server only
	@echo   make run                - Build frontend assets and run Go server
	@echo   make build              - Build frontend assets and compile $(BINARY) binary
	@echo   make test               - Run all Go and frontend tests
	@echo   make test-go            - Run Go unit tests
	@echo   make test-web           - Run frontend Vitest tests
	@echo   make check              - Run sqlc, go vet, web typecheck, all tests, and build
	@echo   make sqlc               - Regenerate SQLC database code
	@echo   make vet                - Run go vet static analysis
	@echo   make tidy               - Tidy Go module dependencies
	@echo   make format             - Format Go and frontend source files
	@echo   make web-install        - Install frontend dependencies with Bun
	@echo   make web-lint           - Run strict frontend linter (oxlint)
	@echo   make web-typecheck      - Run frontend TypeScript typecheck
	@echo   make web-build          - Typecheck and build frontend assets for embedding
	@echo   make docker-build       - Build local Docker image $(DOCKER_IMAGE)
	@echo   make docker-up          - Start services with Docker Compose
	@echo   make docker-down        - Stop Docker Compose services
	@echo   make docker-build-multi - Build and push multi-arch Docker image
	@echo   make build-native-all   - Build native binaries for all platforms
	@echo   make build-native-win   - Build Windows native binary
	@echo   make build-native-linux - Build Linux native binaries
	@echo   make build-native-mac   - Build macOS native binaries

dev:
	$(BUN) scripts/dev.mjs

api-dev:
	go run ./cmd/api

web-dev:
	cd web && $(BUN) run dev

run: web-build
	go run ./cmd/api

build: web-build
	go build -o $(BINARY) ./cmd/api

web-install:
	cd web && $(BUN) install

web-lint:
	cd web && $(BUN) run lint

web-typecheck:
	cd web && $(BUN) run typecheck

web-build:
	cd web && $(BUN) run build

test-go:
	go test ./...

test-web:
	cd web && $(BUN) run test

test: test-go test-web

sqlc:
	sqlc generate

vet:
	go vet ./...

tidy:
	go mod tidy

format:
	gofmt -w -s internal cmd pkg db
	cd web && $(BUN) x prettier --write "src/**/*.{ts,tsx,css,json}"

check: sqlc vet web-lint web-typecheck test build

docker-build:
	docker build -t $(DOCKER_IMAGE) .

docker-up:
	docker compose up -d

docker-down:
	docker compose down

docker-build-multi:
	docker buildx build --platform linux/amd64,linux/arm64 --no-cache -t $(DOCKER_IMAGE) --push .

build-native-all:
	$(BUN) scripts/build-native.mjs all

build-native-win:
	$(BUN) scripts/build-native.mjs windows

build-native-linux:
	$(BUN) scripts/build-native.mjs linux

build-native-mac:
	$(BUN) scripts/build-native.mjs mac
