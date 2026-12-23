# Documentación técnica de CorreduCloud

La visión general del producto, la arquitectura y el diseño están en el [README del proyecto](../README.md).
Esta carpeta documenta lo que **ya está implementado** y lo que queda pendiente.

| Documento | Contenido |
|---|---|
| [base-de-datos.md](base-de-datos.md) | Esquema PostgreSQL, migraciones, consultas sqlc, semillas y tests (CC-05) |
| [eiac-v06.md](eiac-v06.md) | Lector EIAC V06 de pólizas: cabecera, streaming, mapeo a dominio, incidencias y tests (CC-12) |
| [ingesta.md](ingesta.md) | Ingesta de ficheros EIAC: buzón, validación XSD, caso de uso `IngestFile`, repositorio y estados |
| [ajuste_alcance_Pendientes.md](ajuste_alcance_Pendientes.md) | **Alcance del MVP** tras la revisión de la primera entrega (un Docker Compose con el motor y Nextcloud), estado del proyecto, puntos de la revisión y tareas D1–D6 para cerrarlo |
| [PENDIENTES.md](PENDIENTES.md) | Temas por confirmar, decidir o implementar |
| [obsidian-vault.md](obsidian-vault.md) | Diseño del vault de Obsidian que genera el publicador y puntos abiertos (CC-21) |
| [publicador.md](publicador.md) | Publicador: worker de outbox, escritura de notas, renombrados, `bootstrap-vault`, réplica en Nextcloud, versión Markdown puro, agenda CardDAV y tests (CC-21) |
| [ia-local.md](ia-local.md) | **Wiki para la IA local** (guía de operación): canal `ia_local`, estructura de la wiki, `AGENTS.md`, minimización de datos personales, configuración y cómo conectarla a una IA local |
| [nextcloud.md](nextcloud.md) | **Publicación en Nextcloud** (guía de operación): canales `obsidian`, `markdown` y `contactos`, configuración, comandos, salvaguardas, comprobación y problemas frecuentes |
| `adr/` | Registros de decisiones de arquitectura: [0002 · publicación en un vault de Obsidian](adr/0002-vault-obsidian.md) (vigente), que sustituye a [0001 · buckets de GCP montados en Nextcloud](adr/0001-almacenamiento-gcs-externo.md); [0003 · réplica del vault en Nextcloud](adr/0003-publicacion-nextcloud.md); [0004 · versión en Markdown puro](adr/0004-version-markdown-puro.md); [0005 · agenda de contactos por CardDAV](adr/0005-agenda-carddav.md); [0006 · wiki de la cartera para una IA local](adr/0006-wiki-ia-local.md) |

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
| Subcomandos `ingest`, `worker`, `bootstrap-vault`, `export-markdown`, `export-ia` y `publish-nextcloud` | ✅ | `cmd/correducloud` |
| Publicación en el vault de Obsidian (fichas, pólizas, recibos, siniestros, compañías, paneles y paneles DGSFP por ejercicio) | ✅ | `internal/app/publicador.go`, `internal/render`, `internal/adapters/vault`; ver [publicador.md](publicador.md) |
| Publicación en Nextcloud: réplica WebDAV del vault (`obsidian`) | ✅ | `internal/app/replica.go`, `internal/adapters/nextcloud/webdav.go`; ver [nextcloud.md](nextcloud.md) |
| Publicación en Nextcloud: versión Markdown puro con paneles en tablas (`markdown`) | ✅ | `internal/app/markdown_puro.go`, `internal/render/markdown_puro.go`, `internal/render/paneles.go` |
| Publicación en Nextcloud: agenda de contactos CardDAV (`contactos`, F6) | ✅ | `internal/app/contactos.go`, `internal/adapters/nextcloud/carddav.go`, `internal/render/vcard.go` |
| Wiki de la cartera para una IA local, con datos personales minimizados (`ia_local`) | ✅ | `internal/app/ia_local.go`, `internal/render/ia_local.go`; ver [ia-local.md](ia-local.md) |
| Despliegue de Nextcloud con Markdown Wiki | ✅ | [deploy/nextcloud/](../deploy/nextcloud/README.md) |
| Contrato de la API administrativa | ✅ | [`api/openapi.yaml`](../api/openapi.yaml) |
| API REST y subcomandos `serve` y `reprocess` | ⏳ V2 | PENDIENTES 3.8 y 3.9 |
| Dockerfile del motor, compose único con Nextcloud y CI | ⏳ MVP | [ajuste_alcance_Pendientes.md](ajuste_alcance_Pendientes.md#4-pendientes-para-cerrar-el-mvp) (D1–D3) |

## Estructura del repositorio

```
cmd/correducloud/          main con subcomandos (ingest, worker, bootstrap-vault, export-markdown, export-ia, publish-nextcloud; serve y reprocess sin implementar)
internal/
  domain/                  entidades y reglas puras
  ports/                   interfaces (EIACReader, Repository, PublicacionRepo, VaultNotas, DestinoReplica, AgendaContactos, CorpusIARepo…)
  app/                     casos de uso: IngestFile, buzón EIAC, publicador, bootstrap del vault, réplica y versión Markdown, agenda de contactos, wiki IA
  adapters/
    eiac/                  común EIAC: cabecera, fechas, XPath
    eiac/v06/              lectores V06 de pólizas, recibos y siniestros
    eiac/v071/             lectores V07.1: pólizas, recibos y siniestros (reutilizan los de V06) y mensajes de siniestro
    postgres/              repositorio (ports.Repository y ports.PublicacionRepo)
    postgres/pgdb/         código generado por sqlc
    xsd/                   validador XSD con xmllint
    vault/                 escritura en el vault: notas, adjuntos, carpetas
    nextcloud/             clientes WebDAV (réplica de ficheros) y CardDAV (agenda de contactos) de Nextcloud
    httpapi/               (vacío)
  platform/                configuración y logging
  render/                  nombres, rutas, etiquetas y plantillas de las notas; ficheros fijos del vault; Markdown puro, paneles, vCard y wiki IA
db/                        migraciones, consultas y semillas
testdata/eiac/v06/         ficheros EIAC sintéticos y resultados golden
testdata/eiac/v071/        los mismos ficheros en formato V07.1, y mensajes de siniestro con un adjunto
testdata/eiac/ejemplo/     cartera sintética 2024-2026 (make ejemplo-eiac, scripts/gen_eiac_ejemplo.py)
testdata/vault/            notas golden de cada tipo y vault completo del test de integración
testdata/ia_local/         wiki IA golden en los dos niveles de privacidad
xsd/                       XSD y ejemplos oficiales (no se suben a git)
deploy/                    docker-compose de desarrollo; deploy/nextcloud/: Nextcloud + Markdown Wiki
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

Publicación en Nextcloud (detalle en [nextcloud.md](nextcloud.md)):

```bash
make nc-up                   # Nextcloud + Markdown Wiki local (deploy/nextcloud/.env)
make export-markdown         # genera la versión Markdown puro en MARKDOWN_DIR
make publish-nextcloud       # publica los canales configurados (NEXTCLOUD_*)
go run ./cmd/correducloud publish-nextcloud -canal contactos   # solo la agenda CardDAV
```

Wiki para la IA local (detalle en [ia-local.md](ia-local.md)):

```bash
make export-ia               # genera la wiki de la cartera en IA_LOCAL_DIR (DB_DSN)
```

Tests de integración de base de datos:

```bash
TEST_DB_DSN=postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable make test
```

Los XSD y ejemplos oficiales EIAC se descargan de la Biblioteca EIAC de CIMA y se copian en `xsd/v06` y `xsd/v07_1`. Están excluidos de git porque no se redistribuyen.
