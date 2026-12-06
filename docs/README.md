# Documentación técnica de CorreduCloud

La visión general del producto, la arquitectura y el diseño están en el [README del proyecto](../README.md).
Esta carpeta documenta lo que **ya está implementado** y lo que queda pendiente.

| Documento | Contenido |
|---|---|
| [base-de-datos.md](base-de-datos.md) | Esquema PostgreSQL, migraciones, consultas sqlc, semillas y tests (CC-05) |
| [eiac-v06.md](eiac-v06.md) | Lector EIAC V06 de pólizas: cabecera, streaming, mapeo a dominio, incidencias y tests (CC-12) |
| [PENDIENTES.md](PENDIENTES.md) | Temas por confirmar, decidir o implementar |
| [obsidian-vault.md](obsidian-vault.md) | Diseño del vault de Obsidian que genera el publicador y puntos abiertos (CC-21) |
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
| Lectores de recibos, siniestros y V07.1 | ⏳ | CC-13, CC-14, CC-15 |
| Repositorio, caso de uso de ingesta y validador XSD | ⏳ | ver [PENDIENTES.md](PENDIENTES.md) |
| Publicación en el vault de Obsidian, API REST y subcomandos | ⏳ | CC-21 y siguientes; diseño en [obsidian-vault.md](obsidian-vault.md) |

## Estructura del repositorio

```
cmd/correducloud/          main con subcomandos (por ahora sin implementar)
internal/
  domain/                  entidades y reglas puras
  ports/                   interfaces (EIACReader…)
  app/                     casos de uso (vacío)
  adapters/
    eiac/                  común EIAC: cabecera, fechas, XPath
    eiac/v06/              lector V06 de pólizas
    eiac/v071/             lector V07.1 (vacío)
    postgres/pgdb/         código generado por sqlc
    vault/, httpapi/       (vacíos)
  render/, platform/       (vacíos)
db/                        migraciones, consultas y semillas
testdata/eiac/v06/         ficheros EIAC sintéticos y resultados golden
xsd/                       XSD y ejemplos oficiales (no se suben a git)
deploy/                    docker-compose de desarrollo
docs/                      esta documentación
```

## Requisitos y comandos

Go ≥ 1.25 (lo exige pgx v5), Docker y `make`. Opcional: `psql` para las semillas y `xmllint` para validar ficheros contra el XSD.

```bash
cp .env.example .env
make db-up migrate-up seed   # PostgreSQL local con esquema y semillas
make test                    # go test ./... -race
make lint                    # golangci-lint v2.15.0 (versión fijada)
make sqlc                    # regenera el acceso a datos
make help                    # resto de tareas
```

Tests de integración de base de datos:

```bash
TEST_DB_DSN=postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable make test
```

Los XSD y ejemplos oficiales EIAC se descargan de la Biblioteca EIAC de CIMA y se copian en `xsd/v06` y `xsd/v07_1`. Están excluidos de git porque no se redistribuyen.
