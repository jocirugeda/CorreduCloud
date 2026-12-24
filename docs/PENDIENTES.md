# Temas pendientes

Lista de lo que queda por decidir, confirmar o implementar tras CC-05 (base de datos) y CC-12 (lector EIAC V06).
Al cerrar un tema, bórralo de esta lista o márcalo con ✅ y la PR que lo resuelve.

Prioridad: **Alta** bloquea el uso con datos reales; **Media** es necesaria para el MVP; **Baja** es una mejora.

> **Alcance (23/12/2026).** El MVP es un único Docker Compose con el motor de procesamiento y Nextcloud. Lo que falta para cerrarlo (tareas D1 a D6), lo que pasa a la V2 y el estado de cada punto de la revisión de la primera entrega están en [ajuste_alcance_Pendientes.md](ajuste_alcance_Pendientes.md). Los temas marcados **V2** de esta lista no bloquean el MVP.

## 1. Datos por confirmar con fuentes oficiales

| # | Tema | Dónde | Prioridad |
|---|---|---|---|
| 1.1 | ✅ **Códigos DGS de las compañías semilla.** La semilla se genera ahora desde los datos maestros `xsd/aseguradoras_dgsfp.json` (22 entidades, con CIF). Se corrige ALLIANZ: `C0010` → `C0109` (la semilla renombra la fila existente). *Queda abierto:* el propio JSON se marca como `semilla_provisional`; cuando se publique una versión definitiva del registro, regenerar la semilla. | `db/seed/02_companias.sql` | Alta |
| 1.2 | ✅ **Códigos de ramo.** La semilla carga las 24 claves que emite el lector (`claves_ramo` del XSD, iguales en V06 y V07.1) con su denominación de `xsd/catalogo_ramos_dgs_eiac.json`. La correspondencia `<grupo><nº ramo><modalidad>` está confirmada. Las etiquetas salen de la columna `ramo.etiqueta` (migraciones `000003` y `000008`): agrupación comercial para los ramos principales (`ramo/auto`, `ramo/salud`, `ramo/multirriesgo`) y la denominación para el resto (`ramo/vida`…). *Mejora futura:* distinguir HOGAR / COMERCIO_PYME / COMUNIDADES dentro de `ramo/multirriesgo` (el código de ramo no basta; habría que usar la modalidad o el producto de cada compañía). | `db/seed/01_ramos.sql`, `db/seed/03_etiquetas.sql` | Baja |
| 1.3 | ✅ **Significado de las claves EIAC.** Confirmados con las tablas maestras del diccionario EIAC (TIREA / CIMA) los de `SituacionPoliza`, `FraccionPago` y `TipoIdentificacion`; coinciden con la interpretación implementada, sin cambios de código. Tablas completas en [eiac-v06.md](eiac-v06.md#tablas-de-códigos-v06codigosgo). | `internal/adapters/eiac/v06/codigos.go` | Alta |
| 1.4 | ✅ **Pólizas con situación `PR`.** Se decide por cuándo la envía la entidad: si `FechaSituacion` es anterior a `FechaEfectoActual` es *Propuesta* y se omite con un aviso; si es igual o posterior es *Prorrogada* y se carga como VIGENTE con el aviso `POLIZA_PR_PRORROGADA`. Sin fechas, se aplica el significado EIAC (propuesta). Ver [eiac-v06.md](eiac-v06.md#tablas-de-códigos-v06codigosgo). | `codigos.go`, `mapper.go` | Media |
| 1.5 | ✅ **Fracción de pago `EX`** (*Extraordinaria*: suplementos, regularizaciones, extornos, fraccionamientos a medida). Se guarda como la nueva forma de pago `IRREGULAR` (dominio y migración `000004`). | `codigos.go`, `poliza.go` | Baja |
| 1.6 | ✅ **`ClasePoliza = PC`** (pre-cartera de colectivas) se registra como movimiento `CARTERA`. Confirmado. | `codigos.go` | Baja |
| 1.7 | ✅ **Fecha de efecto de la póliza.** Se usa `FechaEfectoActual` (periodo en curso), no `FechaEfectoInicial`; es la que se muestra en la ficha. Confirmado. `FechaEfectoInicial` se guarda además en `poliza.fecha_efecto_inicial` y determina la nueva producción (`poliza.nueva_produccion`, migración `000012`). | `mapper.go` | Media |
| 1.8 | ✅ **Recibos.** `SituacionRecibo`: `LI` (*liquidado*: la compañía y el mediador ya lo han saldado en la liquidación periódica) se guarda como **COBRADO** con `liquidado_cia` y `fecha_liquidacion` (la `FechaSituacion`); `RE` (*retenido* o en incidencia en la compañía: devolución en recobro, IBAN erróneo, disputa de importe) se guarda como **PENDIENTE** con `retenido_cia`, salvo que el recibo ya estuviera **DEVUELTO**, que se conserva para no ocultar el impago. `ClaseRecibo`: `recibo.tipo` admite las **11 clases** EIAC. Migración `000010`; ver [eiac-v06.md](eiac-v06.md#recibos-v06-y-v071). | `xsd/v06/TiposEIAC_V06.xsd` (`claves_situacionrecibo`, `claves_claserecibo`) | Alta |
| 1.9 | ✅ **Siniestros.** `SituacionSiniestro`: `AP` (abierto) y `RA` (reabierto) se guardan como **ABIERTO**, `CE` como CERRADO y `RC` como RECHAZADO. El estado es el de la situación más reciente. EIAC no informa EN_TRAMITE: la ingesta no lo produce y queda para la gestión manual. Ver [eiac-v06.md](eiac-v06.md#siniestros-v06-y-v071). | `claves_situacionsiniestro` | Alta |
| 1.10 | ✅ **XSD V07.1.** `xsd/v07_1/ProcesosEIAC-V07-1_V06.xsd` (con `TiposEIAC-V07-1_V06.xsd`); valida los 8 ejemplos oficiales V07.1 y el validador lo encuentra por el patrón `ProcesosEIAC*.xsd`. | `xsd/v07_1` | Alta |
| 1.11 | ✅ **Objeto `<Mensaje>` de V07.1** (proceso 601, `ClaseMensaje = MS`). Decidido: se vincula al **siniestro** (nota de tramitación en `nota_siniestro`) y sus **adjuntos se incluyen y se enlazan en el vault**. Implementado con el lector `v071.NewLectorMensajes()`, la migración `000009` y la copia de adjuntos al vault; ver [ingesta.md](ingesta.md#mensajes-de-siniestro-y-adjuntos-v071). | `TiposEIAC-V07-1_V06.xsd` (`tipo_mensaje`) | Media |

## 2. Decisiones de diseño pendientes

| # | Tema | Prioridad |
|---|---|---|
| 2.1 | ✅ **`actualizado_en` ante reingestas.** Alineado el criterio de CC-05 en el README: reingerir la misma póliza deja una sola fila y **no** cambia `actualizado_en`; solo cambia si algún dato es distinto. | Media |
| 2.2 | ✅ **Pólizas colectivas.** Nueva columna `poliza.certificado` (`IdAplicacion`; `''` en las individuales) dentro de la clave: `UNIQUE (compania_id, numero_poliza, certificado)` (migración `000005`). El lector la rellena y `UpsertPoliza` / `GetPolizaByNumero` la usan. | Alta |
| 2.3 | ✅ **Severidad de los documentos inválidos.** Confirmado: un documento inválido en el tomador descarta la póliza (ERROR); en asegurados, conductores y beneficiarios genera un AVISO y la persona se omite. | Media |
| 2.4 | ✅ **Ficheros con varios tipos de proceso.** Se admiten: `DetectHeader` los marca como `MIXTO` (también en `fichero_eiac.tipo_mensaje`, migración `000006`) y `eiac.SplitPorTipo` los desglosa en un fichero por tipo, con la cabecera reducida a los detalles de ese tipo, que se procesan con su lector. `IngestFile` lo aplica: registra el original como `MIXTO` y cada parte como un fichero propio (3.2). | Baja |
| 2.5 | ✅ **Tabla `auditoria`.** Migración `000007`: trigger `auditar()` en las tablas de clientes, pólizas, recibos, siniestros y documentos; guarda acción, autor (`correducloud.autor`, fijado con `SetAutorAuditoria`), fecha y solo los campos cambiados. Consultas para exportar y suprimir el rastro de un cliente (RGPD). | Media |
| 2.6 | ✅ **Contacto principal.** Es el del tomador: el lector marca como principal el primer contacto de cada tipo del tomador (`domain.MarcarPrincipales`); `ClearContactoPrincipal` + `UpsertContactoCliente` lo guardan sin que un contacto de asegurado o conductor le quite la marca. | Baja |
| 2.7 | ✅ **Unificación de nombres.** Regla en `domain.NombreMuyDistinto` (palabras sin tildes, signos ni partículas; coincidencia de más de la mitad con tolerancia a erratas). Si el nombre es muy distinto se conserva el guardado y se registra el aviso `NOMBRE_DISCREPANTE`. La aplica el repositorio al guardar cada cliente (3.1). | Media |
| 2.8 | ✅ **Liquidaciones.** Fuera de alcance como entidad: solo se guarda el estado de liquidación de cada recibo (`liquidado_cia`, `fecha_liquidacion`, `retenido_cia`, 1.8). Un fichero EIAC de solo liquidaciones se rechaza con `SIN_LECTOR`; dentro de un fichero `MIXTO` solo se rechaza esa parte. | Media |

## 3. Implementación pendiente

| # | Tema | Ticket | Prioridad |
|---|---|---|---|
| 3.1 | ✅ **Adaptador de repositorio** (`internal/adapters/postgres/repository.go`): implementa `ports.Repository` sobre `pgdb`. Registra ficheros (duplicados por SHA-256), guarda cada póliza en un punto de guardado con clientes, contactos, intervinientes (solo toca los que cambian), movimiento y eventos de outbox de lo que cambia; fija el autor de auditoría; aplica `NombreMuyDistinto`. Compañía o ramo fuera del catálogo y violaciones de restricciones son ERROR del registro, no del fichero. | — | Alta |
| 3.2 | ✅ **Caso de uso `IngestFile`** (`internal/app/ingesta.go`) y **buzón** (`internal/app/buzon.go`): SHA-256 y cabecera, registro, límite de tamaño, XSD, lector por `Supports`, registros en una sola transacción, incidencias con XPath y estado final (PROCESADO, CON_AVISOS o RECHAZADO). Los `MIXTO` se dividen con `eiac.SplitPorTipo`. El buzón mueve cada fichero a `procesados/AAAA-MM/` o `rechazados/`; los fallos de infraestructura lo dejan para la siguiente pasada. *Falta:* el informe de ingesta en el vault (`_EIAC/Informes/`), que depende del publicador (3.7). | — | Alta |
| 3.3 | ✅ **Validador XSD** (`internal/adapters/xsd`): `xmllint --stream --nonet` con el `ProcesosEIAC*.xsd` de cada versión en `EIAC_XSD_DIR`; una incidencia por error con su línea (como mucho 100). Requiere `xmllint` en la imagen del back-end (4.4). | — | Alta |
| 3.4 | ✅ Lector de **recibos** V06 (`v06.NewLectorRecibos()`) y V07.1 (`v071.NewLectorRecibos()`, el mismo lector), registrados en `ingest`. El recibo se vincula a una póliza ya cargada (compañía, número y certificado); si no está, ERROR `POLIZA_DESCONOCIDA`. | CC-13 | Alta |
| 3.5 | ✅ Lector de **siniestros** V06 (`v06.NewLectorSiniestros()`) y V07.1 (`v071.NewLectorSiniestros()`, el mismo lector), registrados en `ingest`. Como los recibos, el siniestro se vincula a una póliza ya cargada; si no está, ERROR `POLIZA_DESCONOCIDA`. | CC-14 | Alta |
| 3.6 | ✅ Lector **V07.1 de pólizas** (`internal/adapters/eiac/v071`): reutiliza el de V06, que admite los dos nodos que cambian (`CodigoEntidad` y `Numero`); registrado en `ingest`. Ver [eiac-v06.md](eiac-v06.md#lector-v071-de-pólizas-internaladapterseiacv071-cc-15). Lector V07.1 de **mensajes de siniestro** (1.11) con sus adjuntos. Lectores V07.1 de recibos (3.4) y siniestros (3.5). Los mensajes se guardan si su siniestro ya está cargado; si no, ERROR `SINIESTRO_DESCONOCIDO` (los siniestros deben llegar antes que sus mensajes). | CC-15 | Alta |
| 3.7 | ✅ **Publicador** ([ADR 0002](adr/0002-vault-obsidian.md), [publicador.md](publicador.md)): worker de outbox (`correducloud worker`, con reserva por plazo y backoff), notas de cliente, póliza, recibo, siniestro (con sus mensajes y adjuntos `![[nombre]]`) e informe de ingesta generadas con plantillas (`internal/render`), propiedades y etiquetas (registradas en `documento_etiqueta`), escritura atómica sin reescribir lo que no cambia, copia de las ediciones de usuario, renombrado de carpetas con regeneración de las notas que enlazan, y `bootstrap-vault` con los paneles Bases y la configuración de Obsidian. Migración `000011`. Decisiones de [obsidian-vault.md](obsidian-vault.md): 6.1 a 6.4 y 6.7 cerradas (Obsidian 1.15). Falta la prueba de concepto con Obsidian abierto (6.5, 6.6). | CC-21 | Alta |
| 3.8 | **Subcomandos** de `cmd/correducloud`: ✅ `ingest` (una pasada del buzón, o `-vigilar` cada `-intervalo`), ✅ `worker` (`-una-vez`, `-intervalo`), ✅ `bootstrap-vault`, ✅ `export-markdown`, ✅ `export-ia` y ✅ `publish-nextcloud`. Siguen como stub `serve` (depende de 3.9) y `reprocess` (por decidir: reprocesar un fichero ya registrado choca con la detección de duplicados por SHA-256). | — | Media |
| 3.9 | **V2.** **API REST** (`serve`). ✅ El contrato está ya en `api/openapi.yaml` (con los tipos `MIXTO` y `MENSAJE`); el README §4 lo resume. Antes de implementarla, decidir cómo se emiten y guardan los tokens con *scopes* (README 2.5): tabla, alta y revocación. | — | Media |
| 3.10 | ✅ **Límite de tamaño de fichero**: `EIAC_MAX_MB` (100 MB por defecto); un fichero mayor se registra como RECHAZADO con `FICHERO_DEMASIADO_GRANDE` sin leerlo. | — | Media |
| 3.11 | **Exportación y supresión de datos de un cliente** (RGPD). Antes, confirmar con el DPD qué se suprime y qué se conserva por obligación legal (pólizas y recibos vigentes, plazos de la normativa de distribución de seguros) y si se borra o se anonimiza. | — | Media |
| 3.13 | ✅ **Wiki para la IA local en Nextcloud** ([ADR 0008](adr/0008-ia-local-en-nextcloud.md)): canal `ia_local` en `NEXTCLOUD_CANALES` (nunca por defecto) y `publish-nextcloud -canal ia_local`. La wiki se replica en `NEXTCLOUD_IA_DIR` (`ia-local`), compartida en solo lectura solo con `correduria-ia`, para sincronizarla con el cliente de escritorio. Activo en el compose del MVP. | — | Media |
| 3.14 | ✅ **Optimizar las reescrituras de ficheros grandes** ([ADR 0009](adr/0009-notas-partidas.md), PR #27; [propuesta](propuesta-optimizacion-escrituras.md) decidida):

- paneles de Markdown puro sin fecha (`Paneles/Actualización.md`);
- vencimientos, pendientes, devueltos e informes por mes, y siniestros abiertos por año;
- recibos por compañía, para conciliar con la liquidación;
- recibos de cada póliza por ejercicio;
- movimientos y mensajes del siniestro en su propio fichero;
- compañía por ramo;
- DGSFP sin año como índice de ejercicios;
- métrica de bytes.

También en la wiki IA. Se descarta la 3.10 de la propuesta (ficha del cliente). *Queda abierto:* la paginación por tamaño (§2.5 de la propuesta), si una cartera real supera las 500 filas por mes. | — | Media |
| 3.15 | **Cartera de ejemplo como simiente base** (PR #27): `scripts/gen_eiac_ejemplo.py` genera, de forma determinista, 100 tomadores, 400 pólizas, 1.982 recibos (2024-2026), 102 siniestros (V06 y V07.1) y 61 mensajes V07.1. Son 27 ficheros validados con los XSD. ✅ Hecho. *Mejora futura:* añadir liquidaciones cuando haya lector. | `testdata/eiac/ejemplo/` | Baja |
| 3.12 | **V2.** **Captador CIMA** (README 1.1, historias de usuario 4 a 7): *polling* del WS de descarga de CIMA (pendientes, descarga, escritura `.tmp` + `fsync` + renombrado en `EIAC_INBOX`, acuse `DESCARGADO`), subcomando `capture`, registro de descargas con `id_fichero` y trazabilidad con `fichero_eiac`. **Bloqueado por un requisito externo** hasta tener la adhesión a CIMA y los contratos (WSDL/OpenAPI, códigos de retorno, certificados) de `homologacioncima.tirea.es`. Mientras tanto los ficheros se dejan en el buzón a mano o por SFTP. | — | Alta |

## 4. Infraestructura, CI y calidad

| # | Tema | Prioridad |
|---|---|---|
| 4.1 | ✅ **MVP (D3). CI en GitHub Actions** (PR #22, [ci.md](ci.md)): [`.github/workflows/ci.yml`](../.github/workflows/ci.yml) con `gofmt`, `go vet`, `make lint`, `go test -race` con PostgreSQL de servicio, migraciones arriba, abajo y arriba, semillas, `sqlc compile` y código generado al día, `govulncheck`, `gitleaks` sobre el historial, y construcción de la imagen con `docker compose config`. *Queda abierto:* hacer obligatorios los trabajos en la protección de rama de `main` (ajuste de GitHub). Además, en CI no están los XSD oficiales, así que no se ejecutan `TestPublicacionVault` ni los tests del validador XSD: habría que guardarlos como secreto o artefacto privado. | Alta |
| 4.2 | ✅ **Tests de integración con `testcontainers-go`** (PR #22): sin `TEST_DB_DSN`, `internal/adapters/postgres` levanta un `postgres:16-alpine` efímero con las migraciones y semillas de `db/`. Con `TEST_DB_DSN`, usa esa base de datos; sin Docker o con `TEST_CONTAINERS=0`, se omiten. | Media |
| 4.3 | ✅ **MVP (D2). Docker Compose único** (PR #22, [despliegue.md](despliegue.md)): [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) incluye el de Nextcloud y añade `corredu-db`, `corredu-migrate`, `corredu-seed`, `corredu-vault`, `corredu-ingest` y `corredu-worker`, con un único `deploy/.env.example`. Probado: la cartera de ejemplo acaba en `markEiac`. *Queda abierto:* admitir *Docker secrets* (`*_FILE`) para las contraseñas. | Alta |
| 4.4 | ✅ **MVP (D1). Dockerfile** del motor (PR #22): multi-etapa, `CGO_ENABLED=0`, `debian:bookworm-slim` + `libxml2-utils`, usuario `corredu` (uid 10001) y XSD montados en `/app/xsd` ([ADR 0007](adr/0007-contenedores-y-ci.md)). | Alta |
| 4.5 | ✅ **`.golangci.yml`** (PR #22): linters estándar más `bodyclose`, `errorlint`, `nilerr`, `noctx`, `rowserrcheck`, `sqlclosecheck`, `unconvert`, `wastedassign`, `copyloopvar`, `durationcheck` y `makezero`; formateador `gofmt`. 0 incidencias. | Baja |
| 4.6 | ✅ **`make fetch-xsd`** (PR #22, [`scripts/fetch_xsd.py`](../scripts/fetch_xsd.py)): sin argumentos comprueba qué XSD faltan; con `XSD_VERSION`, `XSD_URL` (solo https) o `XSD_FILE`, y `XSD_SHA256` obligatorio, instala los `.xsd` y `.xml` en `xsd/<versión>/` sin sus rutas. *Queda abierto:* fijar en el repositorio la URL y la suma de cada versión cuando CIMA publique una ubicación estable. | Baja |
| 4.7 | ✅ **Fuzzing periódico** (PR #22): `make fuzz` y [`.github/workflows/fuzz.yml`](../.github/workflows/fuzz.yml), cada noche 10 minutos de `FuzzEIACDecoder` con el corpus conservado en la caché; los fallos quedan como artefacto. | Baja |

## 5. Documentación y entrega

| # | Tema | Prioridad |
|---|---|---|
| 5.1 | ✅ **README**: actualizar el ticket CC-12 (las fechas EIAC son `xs:dateTime`, no `AAAAMMDD`; los tipos del puerto están en `ports`, no en `eiac`; los importes usan `domain.Importe` en céntimos) y la sección 2.3, que cita `readme.md` en minúsculas. | Media |
| 5.2 | ✅ **README §7 Pull Requests**: lista de las PR reales (#1 a #20). | Media |
| 5.3 | **`prompts.md`**: completar las secciones vacías (los prompts de CC-05, CC-12, documentación y PR ya están). | Baja |
| 5.4 | ✅ **PR #1 (CC-05)** y CC-12 fusionadas en `main` (#1 a #3). | Alta |
| 5.5 | **MVP (D6).** **Guía de despliegue con el compose y capturas o vídeo** del MVP en el README (§1.3 y §1.4). La guía escrita ya está en [despliegue.md](despliegue.md) (PR #22); faltan las capturas o el vídeo y el README §1.4. | Media |
| 5.6 | ✅ **`CLAUDE.md`** con la regla de dependencias, sqlc, incidencias con XPath, goldens y la obligación de mantener la documentación (revisión de la primera entrega). | Media |
