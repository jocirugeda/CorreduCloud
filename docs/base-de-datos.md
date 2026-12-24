# Base de datos: repositorio unificado (CC-05)

Implementación en PostgreSQL 16 del modelo de datos descrito en el [README, sección 3](../README.md#3-modelo-de-datos).
El esquema se gestiona con migraciones de `golang-migrate` y el acceso desde Go se genera con `sqlc`.

## Contenido de `db/`

```
db/
├── migrations/
│   ├── 000001_init.up.sql / .down.sql             # esquema inicial (CC-05)
│   ├── 000002_eiac_v06_claves.up.sql / .down.sql  # enumerados ampliados para EIAC V06 (CC-12)
│   ├── 000003_ramo_etiqueta_nc                    # etiqueta de cada ramo
│   ├── 000004_forma_pago_irregular                # FraccionPago EX → IRREGULAR
│   ├── 000005_poliza_certificado                  # certificado en la clave de la póliza (colectivas)
│   ├── 000006_fichero_eiac_mixto                  # tipo de mensaje MIXTO
│   ├── 000007_auditoria                           # tabla y trigger de auditoría (RGPD)
│   ├── 000008_obsidian_vault                      # destino vault de Obsidian: rutas del vault, sin ids de Nextcloud
│   ├── 000009_mensajes_siniestro                  # mensajes V07.1 como notas del siniestro y sus adjuntos
│   ├── 000010_recibos_eiac                        # 11 clases de recibo, liquidado y retenido por la compañía
│   ├── 000011_publicador                          # nota de cada agregado, informes de ingesta, vault_carpeta sin tocar actualizado_en
│   ├── 000012_poliza_nueva_produccion             # fecha de efecto inicial, primer vencimiento y nueva producción (generada)
│   ├── 000013_objeto_eiac                         # objetos EIAC completos para la sección «Datos EIAC»
│   ├── 000014_nota_compania                       # agregado COMPANIA: nota de compañía
│   └── 000015_partes_nota                         # notas parciales de un agregado (ADR 0009)
├── queries/        # 105 consultas para sqlc, agrupadas por área
└── seed/           # datos semilla idempotentes (ramos, compañías, etiquetas)
```

El código Go generado está en `internal/adapters/postgres/pgdb` (no se edita a mano: `make sqlc`).

## Convenciones del esquema

| Decisión | Detalle |
|---|---|
| Enumerados | `VARCHAR` + `CHECK` en lugar de tipos `ENUM` nativos: ampliar un valor es un `ALTER … CONSTRAINT`, sin reescribir el tipo. |
| Claves primarias | `UUID` (`gen_random_uuid()`) en entidades de negocio; `IDENTITY` en catálogos e históricos (`ramo`, `etiqueta`, `movimiento_poliza`, `incidencia_ingesta`, `nota_siniestro`, `outbox`). |
| Borrado | Todas las FK de negocio son `ON DELETE RESTRICT`: nunca se borra en cascada. Única excepción: `documento_etiqueta`, espejo de las etiquetas de las notas del vault (`CASCADE`). |
| Importes | `NUMERIC(12,2)`. |
| Nombres de restricciones | `<tabla>_<columnas>_uk` (únicas), `_ck` (check), `_idx` (índices). Los errores de PostgreSQL indican así qué regla falló. |
| `actualizado_en` | Trigger `set_actualizado_en` en `compania`, `cliente`, `poliza`, `recibo` y `siniestro`. **Solo cambia si la fila cambia de verdad** (`ROW(NEW.*) IS DISTINCT FROM ROW(OLD.*)`), de modo que reingerir el mismo fichero no altera nada. Usa `clock_timestamp()`, no `now()`, para reflejar el momento real dentro de transacciones largas. |

## Tablas

| Tabla | Clave natural / restricciones principales |
|---|---|
| `compania` | `UNIQUE (codigo_dgs)`, `UNIQUE (cif)` |
| `ramo` | `UNIQUE (codigo)`; `datos_salud` marca datos de categoría especial (RGPD art. 9) |
| `etiqueta` | `UNIQUE (nombre)`; formato de Obsidian (`compania/MAPFRE`: sin espacios, `:`, `#` ni `,`); `categoria` ∈ COMPANIA, RAMO, ESTADO, ANIO, TIPO_DOC |
| `fichero_eiac` | `UNIQUE (sha256)` (idempotencia de la ingesta); `tipo_mensaje` ∈ POLIZA, RECIBO, SINIESTRO, LIQUIDACION, MIXTO; `sha256` validado como 64 hex en minúscula; `registros_ok <= registros_total` |
| `incidencia_ingesta` | `severidad` ∈ ERROR, AVISO; `xpath` para localizar el error en el XML |
| `cliente` | `UNIQUE (documento)` normalizado (`^[0-9A-Z]+$`); `tipo_documento` ∈ NIF, NIE, CIF, PAS, OTR; `fusionado_en` autorreferencia (no puede apuntar a sí mismo) |
| `contacto_cliente` | `UNIQUE (cliente_id, tipo, valor)`; como mucho un `principal` por cliente y tipo (índice único parcial) |
| `comunicacion` | `canal` ∈ EMAIL, TELEFONO, CHAT, CARTA; `sentido` ∈ ENTRANTE, SALIENTE |
| `poliza` | `UNIQUE (compania_id, numero_poliza, certificado)` (`certificado = ''` en las individuales); `fecha_vencimiento >= fecha_efecto`; `fecha_efecto_inicial <= fecha_efecto`; `fecha_primer_vencimiento > fecha_efecto_inicial`; `nueva_produccion` es columna generada; `forma_pago` ∈ ANUAL, SEMESTRAL, CUATRIMESTRAL, TRIMESTRAL, BIMESTRAL, MENSUAL, UNICA, IRREGULAR |
| `poliza_interviniente` | PK `(poliza_id, cliente_id, rol)`; `rol` ∈ TOMADOR, ASEGURADO, BENEFICIARIO, CONDUCTOR |
| `movimiento_poliza` | Histórico inmutable; `datos_origen JSONB` con el fragmento EIAC normalizado |
| `objeto_eiac` | Objetos EIAC completos de pólizas, recibos y siniestros; `UNIQUE (agregado, agregado_id, huella)`; `agregado_id` sin FK (referencia polimórfica, como en `outbox`) |
| `recibo` | `UNIQUE (poliza_id, numero_recibo)`; `prima_total >= 0` salvo `EXTORNO` |
| `siniestro` | `UNIQUE (poliza_id, numero_siniestro)`; `fecha_cierre >= fecha_ocurrencia` |
| `nota_siniestro` | `origen` ∈ EIAC, USUARIO |
| `documento` | `UNIQUE (vault_path)` (ruta relativa a la raíz del vault); `CHECK (num_nonnulls(cliente_id, poliza_id, siniestro_id) >= 1)` |
| `documento_etiqueta` | PK `(documento_id, etiqueta_id)` |
| `outbox` | Cola de publicación; `agregado_id` sin FK (referencia polimórfica) |
| `auditoria` | Sin FK (el histórico sobrevive a los borrados); `accion` ∈ INSERT, UPDATE, DELETE; índices por `(tabla, registro_id)` y por `cliente_id` |

### Añadidos respecto al diagrama del README

- `creado_en` / `actualizado_en` en `compania`, `recibo` y `siniestro` (y `creado_en` en `poliza`).
- `outbox.creado_en` y `outbox.siguiente_intento_en` para programar los reintentos.
- `UNIQUE (cliente_id, tipo, valor)` en `contacto_cliente`, para que el upsert sea idempotente.
- Migración `000002`: `BIMESTRAL` y `CUATRIMESTRAL` en `forma_pago`, y `OTR` en `tipo_documento`, porque EIAC V06 los envía.
- Migración `000008` ([ADR 0002](adr/0002-vault-obsidian.md)): el destino pasa de Nextcloud a un vault de Obsidian. `nc_carpeta_path` → `vault_carpeta` (cliente, póliza, siniestro); `documento.nc_path` → `vault_path`, que pasa a ser la clave única; `etiqueta_nc` → `etiqueta` (compañía, ramo) en formato de Obsidian (`compañia:MAPFRE` → `compania/MAPFRE`); `comunicacion.nc_referencia` → `referencia` y canal `TALK` → `CHAT`. Se eliminan `cliente.nc_contacto_uid`, `recibo.nc_evento_uid`, `documento.nc_file_id` y `etiqueta.nc_tag_id`. El diagrama del README ya refleja el esquema resultante.
- Migración `000009` (PENDIENTES 1.11): `MENSAJE` en `fichero_eiac.tipo_mensaje`; en `nota_siniestro`, los datos del mensaje V07.1 (`id_mensaje`, `sistema`, `ambito`, `titulo`, `titulo_entidad`, `origen_fichero_id`) con `UNIQUE (siniestro_id, id_mensaje)`; en `documento`, `nota_siniestro_id` (el mensaje que trae el adjunto), `descripcion` y `clase_eiac`.
- Migración `000010` (PENDIENTES 1.8): `recibo.tipo` admite las 11 clases de recibo de EIAC (`VARCHAR(30)`); nuevas columnas `liquidado_cia` y `fecha_liquidacion` (situación `LI`, con `CHECK` de que no hay fecha sin liquidar) y `retenido_cia` (situación `RE`). Al revertirla, `PRE_CARTERA` vuelve a `CARTERA`, `MOVIMIENTOS` a `SUPLEMENTO` y las clases sin equivalente quedan sin tipo.
- Migración `000011` (PENDIENTES 3.7, publicador): `documento.agregado` y `agregado_id` identifican la nota que el publicador genera para cada cliente, póliza, recibo, siniestro o fichero EIAC (índice único parcial `documento_agregado_uk`); el `CHECK` de vínculo admite `agregado_id`, porque el informe de ingesta no tiene cliente, póliza ni siniestro; tipo de documento `INFORME`; agregado `FICHERO` en la outbox (el repositorio lo encola al cerrar cada fichero). El trigger `set_actualizado_en` deja de contar `vault_carpeta` como cambio: es un dato de la publicación, y la propiedad `actualizado` de las notas sale de `actualizado_en`. Al revertirla se borran los informes y los eventos `FICHERO`.
- Migración `000012` (nueva producción): en `poliza`, `fecha_efecto_inicial DATE NOT NULL` (`FechaEfectoInicial`, primer efecto del contrato; `fecha_efecto` sigue siendo el del periodo en curso), `fecha_primer_vencimiento DATE` (`FechaPrimerVencimiento`, solo cuando el primer periodo no dura un año) y la columna generada `nueva_produccion BOOLEAN`: `fecha_efecto < COALESCE(fecha_primer_vencimiento, fecha_efecto_inicial + 1 año)`, es decir, la póliza está en su primer año de vida hasta la primera renovación (definición EIAC de la clase `NP`). Depende solo de las fechas, no de `now()`: pasa a `false` cuando llega la renovación (`FechaEfectoActual` del nuevo periodo). La misma regla está en `domain.Poliza.NuevaProduccion`. Las pólizas existentes toman el efecto inicial del último `movimiento_poliza.datos_origen` y, si no consta o es posterior al efecto, el efecto actual. Índice `poliza_efecto_inicial_idx` para los listados de producción por fecha de alta (`ListNuevaProduccion`). El trigger `set_actualizado_en` excluye `nueva_produccion` de la comparación (en un trigger `BEFORE` las columnas generadas aún no están calculadas).

- Migración `000013` (datos EIAC completos en las notas): tabla `objeto_eiac` con el árbol de elementos de cada `<Poliza>`, `<Recibo>`, `<Siniestro>` y `<Mensaje>` recibido (`datos JSONB`: `{"n": nombre, "v": valor, "h": hijos}`), el agregado al que pertenece (`POLIZA`, `RECIBO` o `SINIESTRO`; los mensajes van con su siniestro), el elemento, el fichero en que llegó por última vez, `recibido_en` y `huella` (SHA-256 de `datos`). Un objeto idéntico no se repite para el mismo agregado: en póliza y recibo pasa a ser el último (`UpsertObjetoEIAC` actualiza `recibido_en` y `fichero_id`); en el siniestro se ignora (`InsertObjetoEIAC`). Índice `objeto_eiac_ultimo_idx (agregado, agregado_id, recibido_en DESC, id DESC)` para `GetUltimoObjetoEIAC`. Ver [obsidian-vault.md § 2.1](obsidian-vault.md#21-datos-eiac).
- Migración `000015` ([ADR 0009](adr/0009-notas-partidas.md), notas partidas): `documento.parte VARCHAR(120) NOT NULL DEFAULT ''` identifica una nota parcial de un agregado (`''` es la nota principal): `recibos/<año>` de una póliza, `movimiento/<n>` y `mensaje/<id>` de un siniestro, `ramo/<código>` de una compañía. El índice único `documento_agregado_uk` pasa a `(agregado, agregado_id, parte)`. Encola la republicación de recibos, pólizas, siniestros y compañías con pólizas, para mover las notas a sus rutas nuevas. Al revertirla se borran las filas de las notas parciales (los ficheros quedan en el vault hasta que se borren a mano o se regenere).

## Índices

| Índice | Uso |
|---|---|
| `poliza_vencimiento_vigente_idx` — `(fecha_vencimiento) WHERE estado = 'VIGENTE'` | Calendario de vencimientos (consulta `ListVencimientos`) |
| `recibo_estado_vencimiento_idx` — `(estado, fecha_vencimiento)` | Recibos pendientes y devueltos |
| `siniestro_estado_idx` | Siniestros abiertos |
| `outbox_pendiente_idx` — `(siguiente_intento_en, id) WHERE publicado_en IS NULL` | Cola del worker |
| `cliente_nombre_fts_idx` — GIN `to_tsvector('spanish', nombre ‖ apellidos)` | Búsqueda de clientes por nombre (`SearchClientes`) |
| `poliza_interviniente_cliente_idx` | Ficha 360º: pólizas de un cliente con cualquier rol |
| Índices en todas las FK usadas en filtros | `fichero_id`, `cliente_id`, `poliza_id`… (algunos parciales `WHERE … IS NOT NULL`) |

## Consultas (sqlc)

| Fichero | Consultas |
|---|---|
| `catalogos.sql` | `GetCompania`, `GetCompaniaByCodigoDGS`, `ListCompaniasActivas`, `GetRamoByCodigo`, `ListRamos`, `ListEtiquetas`, `GetEtiquetaByNombre`, `UpsertEtiqueta` |
| `ficheros.sql` | `InsertFicheroEIAC`, `GetFicheroEIAC`, `GetFicheroEIACBySHA256`, `UpdateFicheroEIACEstado`, `ListFicherosEIAC`, `InsertIncidenciaIngesta`, `ListIncidenciasByFichero` |
| `clientes.sql` | `UpsertCliente`, `GetCliente`, `GetClienteByDocumento`, `SearchClientes`, `SetClienteVaultCarpeta`, `FusionarCliente`, `ClearContactoPrincipal`, `UpsertContactoCliente`, `ListContactosCliente`, `InsertComunicacion`, `ListComunicacionesCliente` |
| `polizas.sql` | `UpsertPoliza`, `GetPoliza`, `GetPolizaByNumero`, `SetPolizaVaultCarpeta`, `ListIntervinientesPoliza`, `DeleteInterviniente`, `UpsertInterviniente`, `DeleteIntervinientesPoliza`, `InsertMovimientoPoliza`, `ListMovimientosPoliza`, `ListPolizasCliente`, `ListVencimientos`, `ListNuevaProduccion` |
| `recibos.sql` | `UpsertRecibo`, `GetReciboByNumero`, `GetRecibo`, `ListRecibosPoliza`, `ListRecibosPendientes`, `CountRecibosPendientesCliente` |
| `siniestros.sql` | `UpsertSiniestro`, `GetSiniestroByNumero`, `GetSiniestro`, `SetSiniestroVaultCarpeta`, `ListSiniestrosAbiertos`, `CountSiniestrosAbiertosCliente`, `InsertNotaSiniestro`, `ListNotasSiniestro`, `ListSiniestrosByNumero`, `UpsertNotaMensaje`, `GetNotaMensaje` |
| `documentos.sql` | `UpsertDocumento`, `GetDocumentoByVaultPath`, `MoverDocumentosCarpeta`, `ListDocumentosCliente`, `AddDocumentoEtiqueta`, `RemoveDocumentoEtiqueta`, `ListEtiquetasDocumento`, `UpsertDocumentoAdjunto`, `ListDocumentosNotaSiniestro` |
| `outbox.sql` | `EnqueueOutbox`, `ReservarOutbox`, `MarkOutboxPublicado`, `MarkOutboxFallido` |
| `publicador.sql` | `GetPolizaVault`, `ListIntervinientesVault`, `ListRolesCliente`, `ListRecibosPendientesTomador`, `ListSiniestrosAbiertosTomador`, `ListSiniestrosPoliza`, `ListAdjuntosSiniestro`, `GetNotaAgregado`, `ListPartesAgregado`, `UpsertNotaAgregado`, `DeleteNotaAgregado`, `DeleteEtiquetasDocumento`, `InsertEtiquetaSiFalta`, `SetEtiquetasDocumento`, `MoverCarpetasPoliza`, `MoverCarpetasSiniestro`, `EncolarDependientesCliente`, `EncolarDependientesPoliza` |
| `auditoria.sql` | `SetAutorAuditoria`, `ListAuditoriaRegistro`, `ListAuditoriaCliente`, `DeleteAuditoriaCliente` |

Comportamientos a tener en cuenta:

- **Upserts** (`INSERT … ON CONFLICT … DO UPDATE … RETURNING`): devuelven la fila y `insertado` (`xmax = 0`) para saber si fue alta o actualización. `UpsertNotaMensaje` y `UpsertDocumentoAdjunto` solo actualizan si algún dato es distinto (`IS DISTINCT FROM`) y, si no, no devuelven fila (`pgx.ErrNoRows`): así la reingesta no encola eventos.
- **`UpsertRecibo`**: conserva el primer `fichero_id` (una reingesta igual no cambia la fila), no deshace `liquidado_cia` y mantiene la última `fecha_liquidacion` informada.
- **`UpsertCliente`**: los datos que llegan vacíos no borran los existentes (`COALESCE`). Si el nombre que llega es muy distinto del guardado (`domain.NombreMuyDistinto`), el servicio de ingesta pasa el nombre guardado y registra el aviso `NOMBRE_DISCREPANTE`.
- **Contacto principal**: es el del tomador. Antes de guardar un contacto con `principal = true` se llama a `ClearContactoPrincipal` (índice único parcial); `UpsertContactoCliente` no quita la marca a un contacto que vuelve a llegar sin ella, conserva el `origen_fichero_id` del primer fichero y devuelve `insertado`.
- **Intervinientes**: la ingesta usa `ListIntervinientesPoliza` y `DeleteInterviniente` para tocar solo los que cambian (`DeleteIntervinientesPoliza` borraría y reinsertaría todos, con rastro en la auditoría).
- **`UpdateFicheroEIACEstado`**: el estado lleva tipo explícito (`::text`), porque se usa también en la condición de `procesado_en`.
- **Auditoría**: el trigger `auditar()` toma el autor de `correducloud.autor`; el repositorio lo fija al inicio de cada transacción con `SetAutorAuditoria` (`ingesta:<fichero>`, `usuario:<uid>`). Sin él, consta el usuario de la base de datos.
- **`InsertFicheroEIAC`**: si el SHA-256 ya existe no devuelve filas (`pgx.ErrNoRows`), lo que identifica un fichero duplicado.
- **`ReservarOutbox`**: reserva un lote de eventos pendientes (`FOR UPDATE SKIP LOCKED`, para varios workers en paralelo) aplazando su `siguiente_intento_en` un plazo: si el worker se cae sin marcarlos, vuelven a estar disponibles. Así no hay una transacción abierta mientras se escriben ficheros. El orden de las filas devueltas no está garantizado: el repositorio las ordena por `id`.
- **`MarkOutboxFallido`**: reintento con espera exponencial `10 s · 2^intentos`, con un máximo de 1 hora.
- **`EnqueueOutbox`**: debe ejecutarse en la misma transacción que el cambio de negocio (patrón outbox).

Tipos Go: `uuid` → `github.com/google/uuid.UUID` (`uuid.NullUUID` si admite nulos). El resto usa los tipos `pgtype` de pgx v5 (`pgtype.Numeric`, `pgtype.Date`, `pgtype.Text`…).

## Datos semilla

Se cargan con `make seed`; son idempotentes (`ON CONFLICT`) y pueden ejecutarse varias veces.

| Fichero | Contenido |
|---|---|
| `01_ramos.sql` | 24 ramos con las `claves_ramo` de EIAC y su denominación (`xsd/catalogo_ramos_dgs_eiac.json`) y su etiqueta |
| `02_companias.sql` | 22 compañías con código DGS y CIF (`xsd/aseguradoras_dgsfp.json`) |
| `03_etiquetas.sql` | Etiquetas de compañía y de ramo tomadas de los catálogos, más estados (`estado/*`) y tipos de documento (`tipo_doc/*`), en formato de etiqueta de Obsidian |

## Uso

```bash
make db-up        # PostgreSQL 16 en Docker (deploy/docker-compose.dev.yml)
make migrate-up   # aplica las migraciones
make seed         # datos semilla
make sqlc         # regenera internal/adapters/postgres/pgdb tras cambiar migraciones o consultas
make sqlc-vet     # valida las consultas contra el esquema
make migrate-new NAME=descripcion   # nueva migración numerada
```

## Tests

`internal/adapters/postgres/pgdb_integration_test.go` necesita una base de datos migrada y con semillas. Cada test trabaja en una transacción que se revierte al terminar.

```bash
TEST_DB_DSN=postgres://corredu:corredu@localhost:5432/corredu?sslmode=disable go test ./internal/adapters/postgres/...
```

Sin `TEST_DB_DSN`, los tests se omiten.

| Test | Qué comprueba |
|---|---|
| `TestUpsertPolizaIdempotente` | Insertar la misma póliza dos veces deja una fila; sin cambios no se toca `actualizado_en`; con cambios avanza |
| `TestInsertFicheroEIACDuplicado` | Un SHA-256 repetido devuelve `pgx.ErrNoRows` |
| `TestVencimientosUsaIndiceParcial` | El plan de la consulta de vencimientos a 60 días usa `poliza_vencimiento_vigente_idx` |
| `TestDocumentoRequiereVinculo` | Un documento sin cliente, póliza ni siniestro viola `documento_vinculo_ck` |
| `TestMoverDocumentosCarpeta` | Renombrar la carpeta de un cliente actualiza la ruta de sus documentos y no la de carpetas con el mismo prefijo |

Verificado manualmente: `migrate-up → migrate-down → migrate-up` sin errores, semillas cargadas dos veces sin duplicados, espera de la outbox y búsqueda de texto completo.
