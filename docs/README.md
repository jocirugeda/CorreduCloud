# Documentación técnica de CorreduCloud

La visión general del producto, la arquitectura y el diseño están en el [README del proyecto](../README.md).
Esta carpeta documenta lo que **ya está implementado** y lo que queda pendiente.

| Documento | Contenido |
|---|---|
| [base-de-datos.md](base-de-datos.md) | Esquema PostgreSQL, migraciones, consultas sqlc, semillas y tests (CC-05) |
| [eiac-v06.md](eiac-v06.md) | Lector EIAC V06 de pólizas: cabecera, streaming, mapeo a dominio, incidencias y tests (CC-12) |
| [ingesta.md](ingesta.md) | Ingesta de ficheros EIAC: buzón, validación XSD, caso de uso `IngestFile`, repositorio y estados |
| [PENDIENTES.md](PENDIENTES.md) | Temas por confirmar, decidir o implementar |
| [obsidian-vault.md](obsidian-vault.md) | Diseño del vault de Obsidian que genera el publicador y puntos abiertos (CC-21) |
| [publicador.md](publicador.md) | Publicador: worker de outbox, escritura de notas, renombrados, `bootstrap-vault` y tests (CC-21) |
| `adr/` | Registros de decisiones de arquitectura: [0002 · publicación en un vault de Obsidian](adr/0002-vault-obsidian.md) (vigente), que sustituye a [0001 · buckets de GCP montados en Nextcloud](adr/0001-almacenamiento-gcs-externo.md) |

## Estado de la implementación

| Componente | Estado | Ubicación |
|---|---|---|
| Estructura de ficheros (README §2.3) | ✅ | todo el repositorio |
| Esquema de base de datos y migraciones | ✅ | `db/migrations` |
| Consultas y código de acceso a datos | ✅ | `db/queries`, `internal/adapters/postgres/pgdb` |
| Datos semilla | ✅ catálogos DGS / EIAC | `db/seed` |
| Dominio: póliza, cliente, documento identificativo, importes | ✅ | `internal/domain` |
| Puerto `EIACReader` y detección de cabecera | ✅ | `internal/ports`, `internal/adapters/eiac` |
| Lector EIAC V06 de pólizas | ✅ | `internal/adapters/eiac/v06` |
| Lector EIAC V07.1 de pólizas | ✅ | `internal/adapters/eiac/v071` |
| Mensajes de siniestro V07.1 y sus adjuntos en el vault | ✅ | [ingesta.md](ingesta.md#mensajes-de-siniestro-y-adjuntos-v071) |
| Lector de recibos V06 y V07.1 | ✅ | [eiac-v06.md](eiac-v06.md#recibos-v06-y-v071) |
| Lector de siniestros V06 y V07.1 | ✅ | [eiac-v06.md](eiac-v06.md#siniestros-v06-y-v071) |
| Repositorio, caso de uso de ingesta, buzón y validador XSD | ✅ | `internal/adapters/postgres`, `internal/app`, `internal/adapters/xsd` |
| Subcomandos `ingest`, `worker` y `bootstrap-vault` | ✅ | `cmd/correducloud` |
| Publicación en el vault de Obsidian | ✅ | `internal/app/publicador.go`, `internal/render`, `internal/adapters/vault`; ver [publicador.md](publicador.md) |
| API REST y subcomandos `serve` y `reprocess` | ⏳ | PENDIENTES 3.8 y 3.9 |

## Estructura del repositorio

```
cmd/correducloud/          main con subcomandos (ingest, worker, bootstrap-vault; serve y reprocess sin implementar)
internal/
  domain/                  entidades y reglas puras
  ports/                   interfaces (EIACReader, Repository, PublicacionRepo, VaultNotas…)
  app/                     casos de uso: IngestFile, buzón EIAC, publicador y bootstrap del vault
  adapters/
    eiac/                  común EIAC: cabecera, fechas, XPath
    eiac/v06/              lectores V06 de pólizas, recibos y siniestros
    eiac/v071/             lectores V07.1: pólizas, recibos y siniestros (reutilizan los de V06) y mensajes de siniestro
    postgres/              repositorio (ports.Repository y ports.PublicacionRepo)
    postgres/pgdb/         código generado por sqlc
    xsd/                   validador XSD con xmllint
    vault/                 escritura en el vault: notas, adjuntos, carpetas
    httpapi/               (vacío)
  platform/                configuración y logging
  render/                  nombres, rutas, etiquetas y plantillas de las notas; ficheros fijos del vault
db/                        migraciones, consultas y semillas
testdata/eiac/v06/         ficheros EIAC sintéticos y resultados golden
testdata/eiac/v071/        los mismos ficheros en formato V07.1, y mensajes de siniestro con un adjunto
testdata/vault/            notas golden de cada tipo y vault completo del test de integración
xsd/                       XSD y ejemplos oficiales (no se suben a git)
deploy/                    docker-compose de desarrollo
docs/                      esta documentación
```

## Requisitos y comandos

Go ≥ 1.25 (lo exige pgx v5), Docker, `make` y `xmllint` (libxml2), que usa el validador XSD de la ingesta. Opcional: `psql` para las semillas.

```bash
cp .env.example .env
make db-up migrate-up seed   # PostgreSQL local con esquema y semillas
make test                    # go test ./... -race
make lint                    # golangci-lint v2.15.0 (versión fijada)
make sqlc                    # regenera el acceso a datos
go run ./cmd/correducloud ingest   # procesa los ficheros de EIAC_INBOX
make help                    # resto de tareas
```

Tests de integración de base de datos:

```bash
TEST_DB_DSN=postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable make test
```

Los XSD y ejemplos oficiales EIAC se descargan de la Biblioteca EIAC de CIMA y se copian en `xsd/v06` y `xsd/v07_1`. Están excluidos de git porque no se redistribuyen.
