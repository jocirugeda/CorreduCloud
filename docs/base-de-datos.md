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
│   └── 000008_obsidian_vault                      # destino vault de Obsidian: rutas del vault, sin ids de Nextcloud
├── queries/        # 62 consultas para sqlc, agrupadas por área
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
| `poliza` | `UNIQUE (compania_id, numero_poliza, certificado)` (`certificado = ''` en las individuales); `fecha_vencimiento >= fecha_efecto`; `forma_pago` ∈ ANUAL, SEMESTRAL, CUATRIMESTRAL, TRIMESTRAL, BIMESTRAL, MENSUAL, UNICA, IRREGULAR |
| `poliza_interviniente` | PK `(poliza_id, cliente_id, rol)`; `rol` ∈ TOMADOR, ASEGURADO, BENEFICIARIO, CONDUCTOR |
| `movimiento_poliza` | Histórico inmutable; `datos_origen JSONB` con el fragmento EIAC normalizado |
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
| `catalogos.sql` | `GetCompaniaByCodigoDGS`, `ListCompaniasActivas`, `GetRamoByCodigo`, `ListRamos`, `ListEtiquetas`, `GetEtiquetaByNombre`, `UpsertEtiqueta` |
| `ficheros.sql` | `InsertFicheroEIAC`, `GetFicheroEIAC`, `GetFicheroEIACBySHA256`, `UpdateFicheroEIACEstado`, `ListFicherosEIAC`, `InsertIncidenciaIngesta`, `ListIncidenciasByFichero` |
| `clientes.sql` | `UpsertCliente`, `GetCliente`, `GetClienteByDocumento`, `SearchClientes`, `SetClienteVaultCarpeta`, `FusionarCliente`, `ClearContactoPrincipal`, `UpsertContactoCliente`, `ListContactosCliente`, `InsertComunicacion`, `ListComunicacionesCliente` |
| `polizas.sql` | `UpsertPoliza`, `GetPoliza`, `GetPolizaByNumero`, `SetPolizaVaultCarpeta`, `UpsertInterviniente`, `DeleteIntervinientesPoliza`, `InsertMovimientoPoliza`, `ListMovimientosPoliza`, `ListPolizasCliente`, `ListVencimientos` |
| `recibos.sql` | `UpsertRecibo`, `GetRecibo`, `ListRecibosPoliza`, `ListRecibosPendientes`, `CountRecibosPendientesCliente` |
| `siniestros.sql` | `UpsertSiniestro`, `GetSiniestro`, `SetSiniestroVaultCarpeta`, `ListSiniestrosAbiertos`, `CountSiniestrosAbiertosCliente`, `InsertNotaSiniestro`, `ListNotasSiniestro` |
| `documentos.sql` | `UpsertDocumento`, `GetDocumentoByVaultPath`, `MoverDocumentosCarpeta`, `ListDocumentosCliente`, `AddDocumentoEtiqueta`, `RemoveDocumentoEtiqueta`, `ListEtiquetasDocumento` |
| `outbox.sql` | `EnqueueOutbox`, `ClaimOutbox`, `MarkOutboxPublicado`, `MarkOutboxFallido` |
| `auditoria.sql` | `SetAutorAuditoria`, `ListAuditoriaRegistro`, `ListAuditoriaCliente`, `DeleteAuditoriaCliente` |

Comportamientos a tener en cuenta:

- **Upserts** (`INSERT … ON CONFLICT … DO UPDATE … RETURNING`): devuelven la fila y `insertado` (`xmax = 0`) para saber si fue alta o actualización.
- **`UpsertCliente`**: los datos que llegan vacíos no borran los existentes (`COALESCE`). Si el nombre que llega es muy distinto del guardado (`domain.NombreMuyDistinto`), el servicio de ingesta pasa el nombre guardado y registra el aviso `NOMBRE_DISCREPANTE`.
- **Contacto principal**: es el del tomador. Antes de guardar un contacto con `principal = true` se llama a `ClearContactoPrincipal` (índice único parcial); `UpsertContactoCliente` no quita la marca a un contacto que vuelve a llegar sin ella.
- **Auditoría**: el trigger `auditar()` toma el autor de `correducloud.autor`; el repositorio lo fija al inicio de cada transacción con `SetAutorAuditoria` (`ingesta:<fichero>`, `usuario:<uid>`). Sin él, consta el usuario de la base de datos.
- **`InsertFicheroEIAC`**: si el SHA-256 ya existe no devuelve filas (`pgx.ErrNoRows`), lo que identifica un fichero duplicado.
- **`ClaimOutbox`**: `FOR UPDATE SKIP LOCKED`, para varios workers en paralelo. Debe ejecutarse dentro de una transacción.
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
