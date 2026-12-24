# Ajuste del alcance y pendientes

- **Fecha:** 2026-12-23
- **Origen:** revisión de la primera entrega (AI4DEVS · LIDR, 11/12/2026, «luz amarilla: avanzar ajustando»).
- **Sustituye en prioridad a:** la lista de funcionalidades del [README §1.2](../README.md#12-características-y-funcionalidades-principales), que describe el producto completo. La lista detallada de temas abiertos sigue en [PENDIENTES.md](PENDIENTES.md).

## 1. Decisión de alcance

La revisión pedía cerrar el MVP en un **corte de punta a punta**. Se acota así:

> **MVP = un único Docker Compose que levanta el motor de procesamiento de ficheros EIAC y Nextcloud.** El compose deja ficheros EIAC en un buzón y la cartera aparece publicada en Nextcloud, sin pasos manuales.

Entra en el MVP:

| Pieza | Qué hace en el compose | Estado del código |
|---|---|---|
| PostgreSQL 16 | Repositorio unificado, fuente de verdad | ✅ Migraciones `000001`–`000014` y semillas |
| Migración y semillas | Servicios de un solo uso al arrancar (`corredu-migrate`, `corredu-seed`) | ✅ En el compose del MVP (D2) |
| Motor de ingesta (`correducloud ingest -vigilar`) | Lee el buzón, valida con XSD y carga pólizas, recibos y siniestros V06 y V07.1, y los mensajes de siniestro V07.1 como notas de tramitación con sus adjuntos | ✅ Implementado y probado |
| Publicador (`correducloud worker`) | Vacía la outbox: vault de Obsidian, versión Markdown y réplica en Nextcloud | ✅ Implementado y probado |
| Nextcloud 34 + Markdown Wiki | Interfaz de consulta: carpetas `eiac` (vault) y `markEiac` (wiki), compartidas en solo lectura con el grupo de la correduría | ✅ `deploy/nextcloud/docker-compose.yml`, desplegado y probado en local |
| Imagen del motor y compose único | `Dockerfile` y `deploy/docker-compose.yml`, que incluye el de Nextcloud ([despliegue.md](despliegue.md), [ADR 0007](adr/0007-contenedores-y-ci.md)) | ✅ D1 y D2: `make stack-up` y `make stack-demo` publican la cartera de ejemplo en `markEiac` |

Queda **fuera del MVP**. Se conserva lo ya implementado, pero no forma parte de la aceptación ni se amplía hasta la versión 2:

| Funcionalidad | Situación |
|---|---|
| Captador CIMA (*polling* del WS de descarga) | Diseñado (historias 4 a 7), **bloqueado** por la adhesión a CIMA. V2. |
| Entrada por SFTP y subida por API REST | V2. La API (`serve`) no tiene código; su contrato está en [api/openapi.yaml](../api/openapi.yaml). |
| CalDAV (vencimientos en el calendario) | V2. Mientras tanto, panel Vencimientos y `resumen/vencimientos.md`. |
| Fusión asistida de clientes (F3) | V2. Hoy se unifica por documento y se avisa con `NOMBRE_DISCREPANTE`. |
| Comunicaciones de Mail y Talk (F10), fichas en PDF | V2. |
| Segundo servidor / alta disponibilidad | V2. |
| **Liquidaciones** como entidad | **Fuera de alcance.** Solo se guarda el estado de liquidación de cada recibo (`liquidado_cia`, `fecha_liquidacion`, `retenido_cia`). Un fichero EIAC de solo liquidaciones se registra y queda RECHAZADO con la incidencia `SIN_LECTOR`. Si va dentro de un fichero `MIXTO`, solo se rechaza esa parte y el resto se procesa. |
| Agenda CardDAV (`contactos`, F6) y wiki para IA local (`ia_local`) | **Ya implementados** (ADR 0005 y 0006). Funcionan, pero son opcionales en el compose (se activan por configuración) y no bloquean el MVP. |

## 2. Estado actual del proyecto

Las PR fusionadas desde la revisión (#7 a #20) han llevado el proyecto mucho más allá del corte propuesto. Lo que entonces era «la parte con más incógnitas» ya funciona:

- **Ingesta completa:**
  - lectores V06 y V07.1 de pólizas, recibos, siniestros y mensajes de siniestro con adjuntos;
  - ficheros mixtos, validación XSD, duplicados por SHA-256;
  - incidencias con XPath;
  - buzón con `procesados/` y `rechazados/`.
- **Publicación en un vault de Obsidian** ([ADR 0002](adr/0002-vault-obsidian.md)):
  - fichas de cliente, póliza, recibo, siniestro, compañía e informe de ingesta;
  - paneles Bases, incluidos los paneles DGSFP por ejercicio;
  - outbox con reintentos.
- **Publicación en Nextcloud por WebDAV:**
  - réplica del vault (`obsidian`, [ADR 0003](adr/0003-publicacion-nextcloud.md));
  - versión en Markdown puro con los paneles como tablas (`markdown`, [ADR 0004](adr/0004-version-markdown-puro.md)), que es la wiki navegable que pedía la ficha del proyecto.
- **Canales opcionales:**
  - agenda CardDAV ([ADR 0005](adr/0005-agenda-carddav.md));
  - wiki local para una IA con datos personales minimizados ([ADR 0006](adr/0006-wiki-ia-local.md)). Desde el [ADR 0008](adr/0008-ia-local-en-nextcloud.md) se replica también en Nextcloud (`ia-local`, canal `ia_local`, activo en el compose del MVP), compartida solo con el grupo `correduria-ia`, para sincronizarla con el cliente de escritorio en el equipo de la IA.
- **Estructura de la versión Markdown puro** documentada en [markdown-puro.md](markdown-puro.md).
- **Notas y paneles partidos** ([ADR 0009](adr/0009-notas-partidas.md)): los canales escriben y suben solo lo que cambia. Recibos por ejercicio, movimientos de siniestro, compañía por ramo, paneles de Markdown puro sin fecha y por mes o año, y una vista de recibos por cobrar por compañía para conciliar con la liquidación.
- **Cartera de ejemplo como simiente base:** 100 tomadores, 400 pólizas, 1.982 recibos 2024-2026, 102 siniestros y 61 mensajes (`make stack-demo`).
- **Nextcloud real probado.** El compose de `deploy/nextcloud/` (Nextcloud 34, PostgreSQL, Redis, cron y Markdown Wiki) se ha desplegado en local. Recibió la cartera de ejemplo con 0 fallos:
  - 521 ficheros en `eiac` y 521 en `markEiac`, con 9103 enlaces y ninguno sin resolver;
  - 44 tarjetas en la libreta CardDAV.

  Republicar sin cambios no sube nada del vault (521 ficheros iguales), porque la réplica compara sumas de control (`OC-Checksum`) antes de subir. De la versión Markdown solo se suben los paneles que se calculan con la fecha del día: al republicar en otro día, 32 de 521.
- **Calidad.** CI en GitHub Actions (D3, [ci.md](ci.md)): formato, lint con `.golangci.yml`, `go test -race` con PostgreSQL, migraciones arriba y abajo, sqlc, `govulncheck`, `gitleaks` e imagen Docker; *fuzzing* nocturno. Los tests de integración usan `testcontainers-go` si no hay `TEST_DB_DSN`. `make lint` sin incidencias. Hay tests golden de notas, vault, versión Markdown y wiki IA; *fuzzing* del decodificador EIAC; y una revisión adversarial automática de cada PR (subagente `adversarial-reviewer`).

## 3. Puntos de la revisión y cómo quedan

| # | Punto de la revisión | Estado |
|---|---|---|
| R1 | El ticket de base de datos define la clave única de la póliza sin el certificado | ✅ Corregido en el README: `UNIQUE (compania_id, numero_poliza, certificado)` (migración `000005`). |
| R2 | El ticket del parser habla de fechas `AAAAMMDD` | ✅ Corregido: las fechas EIAC son `xs:dateTime`/`xs:date` (`eiac.ParseFecha`), los importes van en céntimos (`domain.Importe`) y los tipos del puerto están en `internal/ports`. |
| R3 | Alcance del MVP: la lista describe el producto completo | ✅ Este documento (§1). El README §1.2 marca qué entra en el MVP y enlaza aquí. |
| R4 | El publicador en Nextcloud no tiene código | ✅ Superado: tiene tres canales WebDAV/CardDAV y se ha probado contra un Nextcloud real (§2). |
| R5 | Liquidaciones sin entidad | ✅ Fuera de alcance de forma explícita (§1). El README §1.2 (F2) ya no las incluye. |
| R6 | La API no recoge el tipo de fichero `MIXTO` | ✅ El contrato recoge `MIXTO` (migración `000006`) y `MENSAJE` (migración `000009`). |
| R7 | `api/openapi.yaml` vacío | ✅ El contrato está ahora en [api/openapi.yaml](../api/openapi.yaml); el README §4 lo resume y enlaza. La validación de handlers con `kin-openapi` llegará con la API (V2). |
| R8 | Falta un `CLAUDE.md` con las reglas de arquitectura y convenciones | ✅ [CLAUDE.md](../CLAUDE.md): dependencias de la arquitectura hexagonal, sqlc, incidencias con XPath, plantillas y goldens, y mantener al día el README y `docs/PENDIENTES.md`. Importa `AGENTS.md`, con las reglas de proceso. |
| R9 | Despliegue: falta el Dockerfile, el compose completo con Nextcloud y el CI | ✅ D1 a D3 hechos (PR #22): [`Dockerfile`](../Dockerfile), [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) y [`.github/workflows/ci.yml`](../.github/workflows/ci.yml). |
| R10 | Probar Nextcloud de verdad (`nextcloud:34`) con un test de integración: una ficha se crea, se etiqueta y no genera versión nueva al republicarla | ⏳ Parcial. Probado a mano con `nextcloud:34-apache`, la imagen de referencia del compose. Las «etiquetas» ya no son etiquetas OCS de Nextcloud: desde el ADR 0002 son propiedades y etiquetas del vault dentro de cada nota. Falta automatizar el test (D4). |
| R11 | Revisión automática de PR | ✅ El subagente `adversarial-reviewer` revisa cada PR antes de cerrarla (regla de `AGENTS.md`). La CI (D3) comprueba ya formato, lint, tests, migraciones y seguridad en cada PR; la revisión adversarial sigue siendo local. |

## 4. Pendientes para cerrar el MVP

En orden de ejecución. Cada uno es un ticket y una PR.

| # | Tarea | Detalle | Prioridad |
|---|---|---|---|
| D1 | ✅ **Dockerfile del motor** (PR #22) | Imagen multi-etapa: compila `correducloud` con `CGO_ENABLED=0` y la copia en una imagen base con `xmllint`, que usa el validador XSD. **Decisión:** `debian:bookworm-slim` + `libxml2-utils` con usuario sin privilegios, en lugar de *distroless*: *distroless* no trae `xmllint`, y empaquetarlo aparte complica la imagen para poco beneficio. Los XSD oficiales no se redistribuyen: se montan como volumen de solo lectura (`EIAC_XSD_DIR`). | Alta |
| D2 | ✅ **Docker Compose único** (`deploy/docker-compose.yml`, PR #22; las migraciones y las semillas quedaron en dos servicios, `corredu-migrate` y `corredu-seed`, y `corredu-vault` prepara el vault) | Incluye el compose de Nextcloud (`include:`). Añade: <br>• `corredu-db` (PostgreSQL 16); <br>• `corredu-migrate` (migraciones y semillas, una vez); <br>• `corredu-ingest` (`ingest -vigilar`); <br>• `corredu-worker` (`worker` con `NEXTCLOUD_URL=http://nextcloud`, el usuario de servicio que crea `nc-setup` y los canales `obsidian,markdown`). La contraseña del usuario de servicio llega por variable de entorno desde el `.env` (o como Docker secret), nunca escrita en el compose. `http` es aceptable dentro de la red interna de Docker: el aviso del worker de que la contraseña viaja sin cifrar es esperado. <br>Volúmenes: buzón, vault, versión Markdown y XSD. Un `.env.example` único con lo que hoy está repartido entre `.env.example` y `deploy/nextcloud/.env.example`. Aceptación: `docker compose up -d` y un fichero de `testdata/eiac/ejemplo` en el buzón hacen aparecer la ficha en `markEiac`. | Alta |
| D3 | ✅ **CI en GitHub Actions** (PR #22, [ci.md](ci.md)) | `gofmt`, `make lint`, `go test -race` con PostgreSQL como servicio, migraciones arriba y abajo, `govulncheck` y construcción de la imagen de D1. Recoge PENDIENTES 4.1. | Alta |
| D4 | **Test de integración con Nextcloud** | Sobre el compose de D2 (o `testcontainers-go`): publicar, comprobar que la ficha existe por WebDAV y que una segunda publicación del vault no sube nada ni crea versiones (`subidos = 0` en `obsidian`; en `markdown` solo cambian los paneles fechados). | Media |
| D5 | **Entrada por la carpeta de Nextcloud** | La revisión propone que el buzón sea una carpeta de Nextcloud (que la correduría arrastre ahí los XML). **Propuesta:** un paso del motor que descargue por WebDAV los ficheros de una carpeta `EIAC_entrada` del usuario de servicio al buzón local y los mueva a `procesados/` en Nextcloud. Así se reutiliza el buzón actual sin compartir el volumen de datos de Nextcloud (eso exigiría `occ files:scan` y permisos cruzados). Hasta entonces, el buzón es un volumen del compose. | Media |
| D6 | **Guía de despliegue y demo** | La guía ya está en [despliegue.md](despliegue.md) (`make stack-up` y `make stack-demo`). Falta el README §1.4 con capturas o vídeo del recorrido (PENDIENTES 5.5). | Media |

## 5. Pendientes que no bloquean el MVP

Siguen abiertos en [PENDIENTES.md](PENDIENTES.md): API REST y `serve` (3.9), `reprocess` (3.8), exportación y supresión RGPD (3.11), y captador CIMA (3.12). Los de infraestructura y calidad (4.1 a 4.7) se cerraron en la PR #22.
