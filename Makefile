# CorreduCloud · tareas de desarrollo
-include .env
export

DB_DSN          ?= postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable
MIGRATIONS_DIR  := db/migrations
SEED_DIR        := db/seed
MIGRATE_VERSION := v4.18.1
SQLC_VERSION    := 1.27.0
LINT_VERSION    := v2.15.0
GOVULNCHECK_VERSION := v1.11.0

MIGRATE := go run -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@$(MIGRATE_VERSION)
LINT    := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(LINT_VERSION)
SQLC    := docker run --rm --user "$$(id -u):$$(id -g)" -v "$(CURDIR)":/src -w /src sqlc/sqlc:$(SQLC_VERSION)

.PHONY: help db-up db-down migrate-up migrate-down migrate-new seed sqlc sqlc-vet \
        build run test test-unit lint fmt vuln fuzz fetch-xsd nc-up nc-down publish-nextcloud \
        export-markdown export-ia ejemplo-eiac docker-build check-xsd stack-up stack-down stack-logs stack-demo

help: ## Muestra esta ayuda
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  %-14s %s\n",$$1,$$2}'

db-up: ## Arranca PostgreSQL local (docker compose)
	docker compose -f deploy/docker-compose.dev.yml up -d --wait db

db-down: ## Para PostgreSQL local
	docker compose -f deploy/docker-compose.dev.yml down

# MVP: motor + Nextcloud en un único compose (deploy/docker-compose.yml, deploy/.env).
# Con un entorno limpio: el `export` de arriba pondría las variables del .env
# raíz (desarrollo) por encima de deploy/.env (p. ej. POSTGRES_PASSWORD).
STACK := env -i PATH="$$PATH" HOME="$$HOME" $${DOCKER_HOST:+DOCKER_HOST="$$DOCKER_HOST"} \
         $${DOCKER_CONTEXT:+DOCKER_CONTEXT="$$DOCKER_CONTEXT"} $${DOCKER_CONFIG:+DOCKER_CONFIG="$$DOCKER_CONFIG"} \
         docker compose -f deploy/docker-compose.yml --env-file deploy/.env

docker-build: ## Construye la imagen del motor (correducloud:dev)
	docker build -t correducloud:dev .

stack-up: check-xsd ## Arranca el MVP: motor EIAC + Nextcloud (deploy/.env)
	sh scripts/stack-up.sh $(STACK)

stack-down: ## Para el MVP (conserva los volúmenes)
	$(STACK) down

stack-logs: ## Sigue los registros del motor
	$(STACK) logs -f corredu-ingest corredu-worker

stack-demo: check-xsd ## Deja la cartera de ejemplo (testdata/eiac/ejemplo) en el buzón del MVP
	$(STACK) exec -T corredu-ingest mkdir -p /data/inbox/.demo
	tar -C testdata/eiac/ejemplo -cf - . | $(STACK) exec -T corredu-ingest tar -C /data/inbox/.demo -xf -
	$(STACK) exec -T corredu-ingest sh -c 'mv /data/inbox/.demo/*.xml /data/inbox/'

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

test: ## Tests con detector de carreras (integración: TEST_DB_DSN o Docker)
	go test ./... -race

test-unit: ## Tests sin los de integración con PostgreSQL
	TEST_CONTAINERS=0 TEST_DB_DSN= go test ./... -race

vuln: ## Vulnerabilidades conocidas en dependencias y stdlib (govulncheck)
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

FUZZTIME ?= 2m
fuzz: ## Fuzzing del decodificador EIAC (FUZZTIME=2m)
	go test ./internal/adapters/eiac/v06 -run '^$$' -fuzz '^FuzzEIACDecoder$$' -fuzztime $(FUZZTIME)

lint: ## golangci-lint
	$(LINT) run ./...

fmt: ## gofmt + goimports
	gofmt -w .

check-xsd: ## Falla si faltan los XSD oficiales (sin ellos la ingesta rechaza cada fichero)
	@python3 -I scripts/fetch_xsd.py

fetch-xsd: ## XSD oficiales EIAC: comprueba o instala (XSD_VERSION, XSD_URL|XSD_FILE, XSD_SHA256)
	python3 -I scripts/fetch_xsd.py
