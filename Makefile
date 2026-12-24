SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

BACKEND_DIR := backend
BIN_DIR := bin
BIN := $(BIN_DIR)/khronos
GOPATH_BIN := $(shell go env GOPATH)/bin
export PATH := $(GOPATH_BIN):$(PATH)

GOOSE ?= goose
SQLC ?= sqlc
COMPOSE ?= docker compose

DATABASE_URL ?= postgres://khronos_app:khronos_app_dev@127.0.0.1:5432/khronos?sslmode=disable
MIGRATION_DATABASE_URL ?= postgres://khronos_owner:khronos_owner_dev@127.0.0.1:5432/khronos?sslmode=disable
TEST_OWNER_DATABASE_URL ?= postgres://khronos_owner:khronos_owner_dev@127.0.0.1:5432/khronos_test?sslmode=disable
TEST_APP_DATABASE_URL ?= postgres://khronos_app:khronos_app_dev@127.0.0.1:5432/khronos_test?sslmode=disable
TEST_PLATFORM_DATABASE_URL ?= postgres://khronos_platform:khronos_platform_dev@127.0.0.1:5432/khronos_test?sslmode=disable
TEST_READONLY_DATABASE_URL ?= postgres://khronos_readonly:khronos_readonly_dev@127.0.0.1:5432/khronos_test?sslmode=disable

.PHONY: help build run test test-integration vet fmt tidy up down logs migrate-up migrate-down migrate-status sqlc openapi clean

help: ## Muestra los targets disponibles del Makefile
	@awk 'BEGIN {FS = ":.*##"; printf "\nUso:\n  make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

build: ## Compila el binario de Khronos en bin/khronos
	@mkdir -p $(BIN_DIR)
	cd $(BACKEND_DIR) && go build -o ../$(BIN) ./cmd/khronos

run: build ## Compila y arranca el servidor HTTP de Khronos
	KHRONOS_DATABASE_URL="$(DATABASE_URL)" ./$(BIN) serve

test: ## Ejecuta las pruebas unitarias del backend
	cd $(BACKEND_DIR) && go test -race -count=1 ./...

test-integration: ## Ejecuta las pruebas de integración contra PostgreSQL real
	cd $(BACKEND_DIR) && \
		KHRONOS_TEST_OWNER_DATABASE_URL="$(TEST_OWNER_DATABASE_URL)" \
		KHRONOS_TEST_APP_DATABASE_URL="$(TEST_APP_DATABASE_URL)" \
		KHRONOS_TEST_PLATFORM_DATABASE_URL="$(TEST_PLATFORM_DATABASE_URL)" \
		KHRONOS_TEST_READONLY_DATABASE_URL="$(TEST_READONLY_DATABASE_URL)" \
		go test -tags=integration -race -count=1 -v ./...

vet: ## Ejecuta go vet sobre el backend
	cd $(BACKEND_DIR) && go vet ./...

fmt: ## Formatea el código Go con gofmt
	cd $(BACKEND_DIR) && gofmt -s -w .

tidy: ## Limpia y sincroniza backend/go.mod y backend/go.sum
	cd $(BACKEND_DIR) && go mod tidy

up: ## Levanta los servicios locales con Docker Compose
	$(COMPOSE) up -d

down: ## Detiene y elimina los contenedores locales de Docker Compose
	$(COMPOSE) down

logs: ## Muestra los logs de Docker Compose
	$(COMPOSE) logs -f

migrate-up: ## Aplica todas las migraciones goose pendientes (rol khronos_owner)
	$(GOOSE) -dir $(BACKEND_DIR)/migrations postgres "$(MIGRATION_DATABASE_URL)" up

migrate-down: ## Revierte la última migración goose (rol khronos_owner)
	$(GOOSE) -dir $(BACKEND_DIR)/migrations postgres "$(MIGRATION_DATABASE_URL)" down

migrate-status: ## Muestra el estado de las migraciones goose
	$(GOOSE) -dir $(BACKEND_DIR)/migrations postgres "$(MIGRATION_DATABASE_URL)" status

sqlc: ## Genera el código Go tipado a partir de las consultas SQL con sqlc
	cd $(BACKEND_DIR) && $(SQLC) generate

openapi: build ## Regenera contracts/openapi.json desde Huma v2
	@mkdir -p contracts
	./$(BIN) openapi -out contracts/openapi.json

clean: ## Elimina binarios y artefactos temporales de compilación
	rm -rf $(BIN_DIR)
