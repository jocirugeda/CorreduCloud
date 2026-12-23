# CI y calidad

Qué comprueba la integración continua, cómo reproducirlo en local, y las herramientas de calidad del repositorio ([ADR 0007](adr/0007-contenedores-y-ci.md)).

## GitHub Actions

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) se ejecuta en cada PR, en cada *push* a `main` y a mano. Cinco trabajos en paralelo, con permisos de solo lectura:

| Trabajo | Qué hace | En local |
|---|---|---|
| `lint` | `gofmt -l`, `go vet` y golangci-lint con la versión del `Makefile` y [`.golangci.yml`](../.golangci.yml) | `gofmt -l . && go vet ./... && make lint` |
| `test` | PostgreSQL 16 de servicio: migraciones arriba, abajo del todo y otra vez arriba; semillas dos veces (son idempotentes); `go test ./... -race` con `TEST_DB_DSN` y `TEST_REQUIRE_DB=1`, para que los tests de integración no puedan omitirse en silencio. La cobertura queda como artefacto. | `make migrate-up migrate-down migrate-up seed && TEST_DB_DSN=… make test` |
| `sqlc` | `sqlc compile` y regenera `internal/adapters/postgres/pgdb`: falla si el código generado no coincide con `db/queries` | `make sqlc-vet sqlc && git diff --exit-code` |
| `seguridad` | `govulncheck` (dependencias y biblioteca estándar) y `gitleaks` sobre todo el historial | `make vuln`; `docker run --rm -v "$PWD":/repo:ro ghcr.io/gitleaks/gitleaks:v8.28.0 git /repo --redact` |
| `docker` | Construye la imagen del motor, comprueba que trae `xmllint` y que no corre como root, valida `deploy/docker-compose.yml` con el `.env.example` y arranca de verdad `corredu-db`, `corredu-migrate`, `corredu-seed` y `corredu-vault` con esa imagen (deben terminar con 0) | `make docker-build`; `docker compose -f deploy/docker-compose.yml --env-file deploy/.env config -q` |

Go es `stable`: `go.mod` fija la versión mínima y `stable` trae los parches de seguridad de la biblioteca estándar, que `govulncheck` exigiría. Si tu Go local es más antiguo, `make vuln` puede avisar de vulnerabilidades del propio Go ya corregidas: actualízalo.

Los XSD oficiales no están en el repositorio, así que en CI se omiten los tests que los necesitan (`TestPublicacionVault`, los del validador XSD, los de los ejemplos oficiales de CIMA y `TestSplitPorTipo*`). Ejecútalos en local con `xsd/` completo antes de tocar la ingesta o el publicador.

## Tests de integración con PostgreSQL

Los tests de `internal/adapters/postgres` necesitan una base de datos migrada y con semillas. La toman, por orden:

1. de `TEST_DB_DSN`, si está definida (la CI y quien ya tiene `make db-up migrate-up seed`);
2. si no, de un `postgres:16-alpine` efímero que levanta **testcontainers-go**, con las migraciones `db/migrations/*.up.sql` y las semillas `db/seed/*.sql` aplicadas (`main_integration_test.go`). Tarda unos segundos y se elimina al acabar.

Sin Docker, con `TEST_CONTAINERS=0` o con `go test -short`, se omiten. `make test-unit` los salta a propósito. Con `TEST_REQUIRE_DB=1` (la CI), no tener base de datos es un fallo. Si Docker responde pero el contenedor no arranca, o falla una migración o una semilla, el paquete falla siempre: nunca se convierte en un *skip*.

## Lint

[`.golangci.yml`](../.golangci.yml) fija los linters (golangci-lint v2.15.0): los estándar (`errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`) y los que vigilan los riesgos del proyecto: cuerpos HTTP y filas de BD sin cerrar (`bodyclose`, `rowserrcheck`, `sqlclosecheck`), peticiones sin contexto (`noctx`), comparación de errores sin `errors.Is/As` (`errorlint`), `nilerr`, `unconvert`, `wastedassign`, `copyloopvar`, `durationcheck` y `makezero`. Excluye el código generado por sqlc. Un `//nolint:<linter> // motivo` solo cuando el caso es deliberado, siempre con el motivo.

## Fuzzing

`FuzzEIACDecoder` (`internal/adapters/eiac/v06`) recibe XML arbitrario y comprueba que el lector no entra en pánico ni se cuelga.

- En local: `make fuzz` (2 minutos; `FUZZTIME=10m` para más).
- Cada noche: [`.github/workflows/fuzz.yml`](../.github/workflows/fuzz.yml) lo ejecuta 10 minutos (o lo que se indique al lanzarlo a mano). Conserva el corpus que va generando Go entre ejecuciones, en la caché de Actions. Si encuentra un fallo, el caso mínimo queda como artefacto `fuzz-fallos`. Cópialo a `internal/adapters/eiac/v06/testdata/fuzz/FuzzEIACDecoder/` en la PR que lo corrija, para que quede como test de regresión.

## XSD oficiales: `make fetch-xsd`

Los XSD y ejemplos de la Biblioteca EIAC de CIMA ([cimaseg.es/mundo-eiac](https://www.cimaseg.es/mundo-eiac/)) no se redistribuyen: van en `xsd/v06` y `xsd/v07_1`, excluidos de git. [`scripts/fetch_xsd.py`](../scripts/fetch_xsd.py) los comprueba y los instala de forma reproducible:

```bash
make fetch-xsd                                                     # dice qué falta
make fetch-xsd XSD_VERSION=v07_1 XSD_URL=https://… XSD_SHA256=…    # descarga e instala
make fetch-xsd XSD_VERSION=v06 XSD_FILE=~/Descargas/EIAC_V06.zip XSD_SHA256=…   # desde un fichero ya descargado
make fetch-xsd XSD_VERSION=v06 XSD_FILE=… XSD_INSEGURO=1           # solo calcula la suma, no instala
```

- La URL la elige quien lo ejecuta, y solo se admite `https`, también en las redirecciones. No se fija ninguna en el repositorio: la biblioteca de CIMA cambia de ubicación.
- Sin `XSD_SHA256` no instala nada. Con una suma distinta, tampoco.
- De un `.zip` solo extrae los `.xsd` y `.xml`, sin sus rutas, dentro de `xsd/<versión>/`. Limita el tamaño de la descarga, el total extraído (200 MB) y el número de entradas, y rechaza dos ficheros con el mismo nombre en carpetas distintas.
- Rechaza un origen que trae los XSD de otra versión y ninguno de la pedida.
- Comprueba todos los conflictos antes de escribir nada. Escribe cada fichero de forma atómica y no sustituye uno distinto salvo con `XSD_SOBRESCRIBIR=1`.
- Termina con 0 si la versión pedida queda completa. De las demás, solo avisa. `make check-xsd` (también previo a `make stack-up` y `stack-demo`) falla si falta cualquiera.
- Imprescindibles para validar: `ProcesosEIAC_V06.xsd` y `TiposEIAC_V06.xsd` en `v06`, y `ProcesosEIAC-V07-1_V06.xsd` y `TiposEIAC-V07-1_V06.xsd` en `v07_1`.

## Revisión de las PR

Además de la CI, cada PR pasa la revisión adversarial del subagente `adversarial-reviewer` antes de cerrarse ([AGENTS.md](../AGENTS.md)).
