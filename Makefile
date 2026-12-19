# CorreduCloud · tareas de desarrollo
-include .env
export

DB_DSN          ?= postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable
MIGRATIONS_DIR  := db/migrations
SEED_DIR        := db/seed
MIGRATE_VERSION := v4.18.1
SQLC_VERSION    := 1.27.0
LINT_VERSION    := v2.15.0

MIGRATE := go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@$(MIGRATE_VERSION)
LINT    := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VERSION)
SQLC    := docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR)":/src -w /src sqlc/sqlc:$(SQLC_VERSION)

.PHONY: help db-up db-down migrate-up migrate-down migrate-new seed sqlc sqlc-vet \
        build run test lint fmt fetch-xsd nc-up nc-down publish-nextcloud export-markdown export-ia ejemplo-eiac

help: ## Muestra esta ayuda
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-14s %s\n",$$1,$$2}'

db-up: ## Arranca PostgreSQL local (docker compose)
	docker compose -f deploy/docker-compose.dev.yml up -d --wait db

db-down: ## Para PostgreSQL local
	docker compose -f deploy/docker-compose.dev.yml down

nc-up: ## Arranca Nextcloud + Markdown Wiki (deploy/nextcloud/.env)
	docker compose --project-directory deploy/nextcloud -f deploy/nextcloud/docker-compose.yml up -d

nc-down: ## Para Nextcloud (conserva los datos)
	docker compose --project-directory deploy/nextcloud -f deploy/nextcloud/docker-compose.yml down

publish-nextcloud: ## Replica el vault y la versión Markdown en Nextcloud (NEXTCLOUD_*)
	go run ./cmd/correducloud publish-nextcloud

export-markdown: ## Genera la versión Markdown puro del vault (MARKDOWN_DIR)
	go run ./cmd/correducloud export-markdown

export-ia: ## Genera la wiki de la cartera para la IA local (IA_LOCAL_DIR, DB_DSN)
	go run ./cmd/correducloud export-ia

ejemplo-eiac: ## Regenera testdata/eiac/ejemplo (cartera sintética 2024-2026)
	rm -rf testdata/eiac/.ejemplo.tmp && python3 -I scripts/gen_eiac_ejemplo.py testdata/eiac/.ejemplo.tmp && \
	rm -rf testdata/eiac/ejemplo && mv testdata/eiac/.ejemplo.tmp testdata/eiac/ejemplo

migrate-up: ## Aplica todas las migraciones
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database "$(DB_DSN)" up

migrate-down: ## Revierte todas las migraciones
	$(MIGRATE) -path $(MIGRATIONS_DIR) -database "$(DB_DSN)" down -all

migrate-new: ## Crea una migración: make migrate-new NAME=descripcion
	$(MIGRATE) create -ext sql -dir $(MIGRATIONS_DIR) -seq -digits 6 $(NAME)

seed: ## Carga los datos semilla (idempotente)
	@for f in $(SEED_DIR)/*.sql; do \
		echo "seed: $$f"; \
		psql "$(DB_DSN)" -v ON_ERROR_STOP=1 -q -f "$$f" || exit 1; \
	done

sqlc: ## Genera el código Go de las consultas
	$(SQLC) generate

sqlc-vet: ## Valida las consultas contra el esquema
	$(SQLC) compile

build: ## Compila el binario
	go build -o bin/correducloud ./cmd/correducloud

run: ## Ejecuta el servidor
	go run ./cmd/correducloud serve

test: ## Tests con detector de carreras
	go test ./... -race

lint: ## golangci-lint
	$(LINT) run ./...

fmt: ## gofmt + goimports
	gofmt -w .

fetch-xsd: ## Indica cómo obtener los XSD oficiales EIAC
	@echo "Descarga los XSD de la Biblioteca EIAC de CIMA (https://www.cimaseg.es/mundo-eiac/)"
	@echo "y colócalos en ./xsd/v06 y ./xsd/v07_1. No se redistribuyen en el repositorio."
