# CLAUDE.md

Contexto fijo para cada sesión de un agente en CorreduCloud. Las reglas de
proceso (rama, `/commit`, PR, revisión adversarial y `prompts.md`) están en
AGENTS.md y se aplican igual:

@AGENTS.md

## Alcance

El MVP es **un único Docker Compose con el motor de procesamiento de ficheros
EIAC y Nextcloud**: ver [docs/ajuste_alcance_Pendientes.md](docs/ajuste_alcance_Pendientes.md).
No amplíes lo que está marcado como V2 (captador CIMA, SFTP, API REST,
CalDAV, fusión asistida, comunicaciones) salvo que se pida expresamente.

## Arquitectura hexagonal: regla de dependencias

```
cmd/correducloud ──▶ internal/app ──▶ internal/ports ──▶ internal/domain
        │                  └──▶ internal/render ──▶ ports, domain
        └──▶ internal/adapters/* ──▶ ports, domain, render
```

- `internal/domain` no importa ningún paquete del proyecto: entidades y reglas
  puras (`Importe` en céntimos, `NormalizeTaxID`, estados y roles).
- `internal/ports` solo importa `domain`. Define las interfaces
  (`EIACReader`, `Repository`, `PublicacionRepo`, `AgendaRepo`,
  `CorpusIARepo`…) y sus tipos.
- `internal/app` (casos de uso) depende de `ports` y `render`, no de los
  adaptadores con E/S (`postgres`, `vault`, `nextcloud`, `xsd`). La única
  excepción es `adapters/eiac`, que lee la cabecera y desglosa los ficheros
  mixtos sin E/S propia. Los tests de `app` sí usan adaptadores reales
  (`vault`, `eiac/v06`, `eiac/v071`). Los adaptadores se conectan en
  `cmd/correducloud/main.go`.
- `internal/adapters/*` implementa los puertos: `eiac/v06` y `eiac/v071`
  (lectores), `postgres` (repositorio), `vault`, `nextcloud` (WebDAV y
  CardDAV) y `xsd`. Un lector por versión de EIAC; `eiac/v071` reutiliza los
  lectores de `eiac/v06` para los nodos que no cambian.
- `internal/render` genera texto (notas, Markdown puro, paneles, vCard, wiki
  IA) a partir de los tipos de `ports`, sin E/S.
- La configuración solo se lee en `internal/platform` (variables de entorno,
  documentadas en `.env.example`).

## Base de datos y sqlc

- PostgreSQL es la fuente de verdad. Todo lo publicado (vault, Nextcloud,
  wiki IA) se puede regenerar desde ella.
- El esquema solo cambia con una migración nueva `db/migrations/0000NN_*.up.sql`
  con su `.down.sql`. No se editan las ya fusionadas.
- El acceso a datos se escribe en SQL en `db/queries/*.sql` y se genera con
  `make sqlc` (docker `sqlc/sqlc:1.27.0`). No se edita
  `internal/adapters/postgres/pgdb` a mano. `sqlc.embed` no funciona con
  subconsultas `LATERAL`.
- Solo consultas parametrizadas. Las lecturas en bloque se hacen en una
  transacción `REPEATABLE READ` de solo lectura (`Repository.abrirLectura`).
- Cada cambio de negocio deja su evento en `outbox`; el publicador es el único
  que escribe en el vault.

## Ingesta e incidencias

- Los ficheros se leen en *streaming* (`xml.Decoder.Token` +
  `DecodeElement`), nunca enteros en memoria.
- Cada incidencia es un `ports.EIACRecordError{Severidad, Codigo, Mensaje, XPath}`:
  - `Severidad` es `ERROR` (descarta el registro) o `AVISO` (no lo descarta);
  - `Codigo` es una constante en MAYÚSCULAS (`POLIZA_DESCONOCIDA`, `SIN_LECTOR`…);
  - `XPath` localiza el nodo con índice (`/…/Poliza[3]/Tomador/NIF`), del tipo `eiac.XPath` (`eiac.RutaObjeto` y sus métodos).
- Un error de un registro no aborta el fichero. Sí lo abortan un XML mal
  formado, la cancelación o un fallo de infraestructura.
- Las fechas EIAC son `xs:dateTime`/`xs:date` (`eiac.ParseFecha`). Los
  importes, `domain.Importe`.

## Publicación y privacidad

- Las notas se generan con plantillas en `internal/render/plantillas` y se
  comparan con goldens (`testdata/`). Si cambias la salida, regenera con
  `go test ./internal/render -update` y revisa el diff de los goldens.
- Escritura atómica y solo de lo que cambia. Hay salvaguardas de borrado
  masivo (`-forzar`), y una carpeta de destino solo se poda si lleva la marca
  del canal.
- Datos personales y de salud (RGPD art. 9): no se escriben en logs ni en
  nombres de fichero fuera del vault. El canal `ia_local` los minimiza (ADR 0006).

## Calidad

- Antes de abrir una PR: `gofmt`, `make lint` (golangci-lint v2.15.0 con
  `.golangci.yml`, 0 incidencias) y `go test ./...`. Los tests de integración
  usan `TEST_DB_DSN` o, sin ella, un PostgreSQL efímero con testcontainers-go
  (necesita Docker; sin él se saltan). La CI (`.github/workflows/ci.yml`,
  docs/ci.md) repite todo esto y añade migraciones arriba y abajo, sqlc,
  `govulncheck`, `gitleaks` y la imagen Docker.
- El despliegue del MVP es `deploy/docker-compose.yml` con el `Dockerfile`
  (ADR 0007). Un servicio o una variable nueva del motor va también al compose
  y a `deploy/.env.example`.
- Tests: tabla de casos para el dominio, goldens para lectores y render,
  integración con PostgreSQL para el repositorio, y *fuzzing* para el
  decodificador EIAC.
- Errores envueltos con contexto (`fmt.Errorf("…: %w", err)`). Comentarios y
  mensajes en español.

## Documentación viva

Mantén al día en la misma PR:

- el `README.md`: funcionalidades, arquitectura, modelo de datos y tickets;
- `docs/PENDIENTES.md`: marca con ✅ y la PR lo que se cierra, y añade lo que se abre;
- `docs/ajuste_alcance_Pendientes.md`, si cambia el estado del MVP;
- la guía de `docs/` afectada, y un ADR en `docs/adr/` para cada decisión de arquitectura.
