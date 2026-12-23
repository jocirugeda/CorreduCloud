# Ingesta de ficheros EIAC

Recorrido de un fichero desde que llega al buzón hasta que sus datos quedan en el repositorio unificado (PENDIENTES 3.1, 3.2, 3.3 y 3.10). La lectura del XML la hace el lector de su versión, V06 o V07.1 ([eiac-v06.md](eiac-v06.md)); la publicación en el vault la hace después el publicador ([publicador.md](publicador.md)).

Objetos que se cargan de cada versión:

| Objeto EIAC | V06 | V07.1 | Dónde acaba |
|---|---|---|---|
| Pólizas (`<Poliza>`, incluidas las colectivas) | ✅ | ✅ | Ficha de póliza y de cada persona |
| Recibos (`<Recibo>`) | ✅ | ✅ | Nota del recibo |
| Siniestros (`<Siniestro>`: declaraciones, movimientos y pagos) | ✅ | ✅ | Nota del siniestro, con su estado, fechas, reservas y pagos |
| Mensajes de siniestro (`<Mensaje>`, proceso 601) | — | ✅ | **Notas de tramitación** dentro de la nota del siniestro, con sus adjuntos enlazados (en `_EIAC/Adjuntos/`) |
| Liquidaciones y cuenta de efectivo | ❌ | ❌ | Sin lector: el fichero queda RECHAZADO con `SIN_LECTOR` (V2) |

## Uso

```bash
# Una pasada por el buzón
DB_DSN=… EIAC_INBOX=./data/inbox EIAC_XSD_DIR=./xsd go run ./cmd/correducloud ingest

# Servicio: una pasada cada minuto hasta SIGINT/SIGTERM
go run ./cmd/correducloud ingest -vigilar -intervalo 1m
```

| Variable | Uso | Por defecto |
|---|---|---|
| `DB_DSN` | Base de datos | obligatoria |
| `EIAC_INBOX` | Buzón de entrada | obligatoria |
| `EIAC_XSD_DIR` | XSD oficiales: `v06/ProcesosEIAC*.xsd`, `v07_1/ProcesosEIAC*.xsd` | `xsd` |
| `EIAC_MAX_MB` | Tamaño máximo de un fichero | `100` |
| `VAULT_DIR` | Vault de Obsidian: destino de los adjuntos de los mensajes de siniestro | obligatoria |

Requiere `xmllint` (libxml2) en el `PATH`. El log es JSON (`log/slog`), con una línea por fichero.

## Buzón (`internal/app/buzon.go`)

```
EIAC_INBOX/
├── polizas_mapfre.xml          ← los ficheros se dejan aquí
├── parte_amistoso.pdf          ← adjuntos de los mensajes, junto al XML
├── procesados/2026-12/…        ← PROCESADO o CON_AVISOS, con los adjuntos que ha usado
└── rechazados/…                ← RECHAZADO, duplicados, ficheros que no son EIAC y adjuntos caducados
```

- Solo se procesan los ficheros de la raíz. Se ignoran los ocultos y los `.part`, `.tmp` y `~`, y los modificados en los últimos 10 segundos (aún se están copiando).
- Solo los `.xml` se procesan como EIAC. Los demás son **posibles adjuntos** de mensajes de siniestro: esperan en la raíz hasta que un XML los usa (entonces se archivan con él en `procesados/AAAA-MM/`) o hasta que pasan 7 días sin que ninguno lo haga (entonces van a `rechazados/`). Los adjuntos deben llegar **antes** que su XML (o en la misma subida, dejando el XML para el final): si el XML se procesa primero, el adjunto queda como `ADJUNTO_NO_ENCONTRADO`.
- Al mover un fichero no se pisa otro con el mismo nombre: se añade ` (1)`, ` (2)`…
- Si falla la infraestructura (base de datos, disco, `xmllint`), el fichero se queda en el buzón y se reintenta en la siguiente pasada.

## Origen: captura desde CIMA (planificado)

Los ficheros se descargarán del WS de descarga de CIMA con un captador (`correducloud capture`, README 1.1 e historias de usuario 4 a 7, PENDIENTES 3.12), aún sin implementar porque los contratos del servicio solo se obtienen en homologación. El captador no toca la base de datos ni el vault: su único contrato con la ingesta es el buzón.

- Descomprime el lote y escribe cada fichero como temporal oculto propio (`.cima-<id_fichero>-<nombre>.tmp`, que el buzón ignora). Después hace `fsync`, lo renombra a su nombre definitivo con `os.Chtimes` a la hora actual y hace `fsync` del directorio. Lo que protege de leer un fichero a medio escribir es el renombrado, no la espera de 10 s: el renombrado conserva la fecha del temporal y, sin `Chtimes`, el fichero pasaría el filtro al instante.
- Los adjuntos de un mensaje V07.1 se dejan **antes** que su XML, y el XML es el último fichero del lote. Los adjuntos conservan el nombre exacto que cita el XML: si ya hay un fichero con ese nombre en el buzón, el lote se aplaza en vez de renombrarlo.
- Solo acusa en CIMA (`DESCARGADO`) cuando todo el lote está en disco. Si el acuse falla y CIMA vuelve a ofrecer el fichero, el captador lo reconoce por su `id_fichero` y su SHA-256 y no lo reescribe. Si aun así llega al buzón, la ingesta lo trata como **duplicado** por SHA-256: no toca datos y el buzón lo archiva en `rechazados/`.
- Para la trazabilidad, el captador registra el `id_fichero` y el SHA-256 de cada fichero extraído (relación 1:N con `fichero_eiac`), y el informe de ingesta mostrará el origen.

## Caso de uso `IngestFile` (`internal/app/ingesta.go`)

1. **SHA-256 y cabecera** (`eiac.DetectHeader`). Si la cabecera no es legible, el fichero no se puede registrar (falta la versión) y va a `rechazados/` sin tocar la base de datos.
2. **Registro** en `fichero_eiac` (estado RECIBIDO), con la compañía emisora si está en el catálogo. Si el SHA-256 ya existe es un **duplicado**: no se toca nada.
3. **Tamaño**: por encima de `EIAC_MAX_MB`, RECHAZADO con `FICHERO_DEMASIADO_GRANDE`, sin leerlo.
4. **Validación XSD**: con errores, RECHAZADO con un `XSD_INVALIDO` o `XML_INVALIDO` por error (como mucho 100). Si no hay XSD para la versión, RECHAZADO con `XSD_NO_DISPONIBLE`. Si es válido, pasa a VALIDADO.
5. **`MIXTO`**: se divide con `eiac.SplitPorTipo` en un fichero por tipo, y cada parte se registra y procesa como un fichero propio (`<nombre>.POLIZA.xml`…). El original resume sus partes con una incidencia `PARTE_<estado>` por parte.
6. **Lectura y guardado**: el lector que acepta la cabecera (`Supports`) recorre el fichero y cada registro se guarda en **una sola transacción** para todo el fichero, con un punto de guardado por póliza o mensaje. Sin lector para la versión y el tipo, RECHAZADO con `SIN_LECTOR`. Si el XML resulta ilegible a medio camino, se revierte todo y queda RECHAZADO con `XML_INVALIDO`.
7. **Estado final**: PROCESADO sin incidencias, CON_AVISOS con alguna (aunque haya registros descartados). Las incidencias se guardan en `incidencia_ingesta` con el XPath del registro.

## Repositorio (`internal/adapters/postgres/repository.go`)

Por cada póliza, dentro de su punto de guardado:

| Paso | Detalle |
|---|---|
| Catálogos | Compañía por código DGS y ramo por código; si no están, ERROR `COMPANIA_DESCONOCIDA` o `RAMO_DESCONOCIDO` y el registro se descarta. |
| Póliza | `UpsertPoliza` por (compañía, número, certificado). |
| Movimiento | Uno por póliza y fichero, con el fragmento EIAC en `datos_origen`. |
| Objeto EIAC | La `<Poliza>` completa en `objeto_eiac`, si no es idéntica a la última guardada; si cambia, se encola `POLIZA` (no las fichas de los clientes, que no la muestran). Recibos, siniestros y mensajes guardan también el suyo ([obsidian-vault.md § 2.1](obsidian-vault.md#21-datos-eiac)). |
| Clientes | `UpsertCliente` por documento. Si el nombre es muy distinto del guardado (`domain.NombreMuyDistinto`), se conserva el guardado con el aviso `NOMBRE_DISCREPANTE`. |
| Contactos | Antes de uno principal, `ClearContactoPrincipal`. `origen_fichero_id` es el fichero en que llegó por primera vez. |
| Intervinientes | Se dejan exactamente los que trae la póliza, borrando e insertando solo los que cambian. |
| Outbox | `POLIZA` si la póliza o sus intervinientes cambian; `CLIENTE` por cada cliente que cambia o cuya póliza cambia. |
| Auditoría | Autor `ingesta:<nombre del fichero>` en toda la transacción. |

Al cerrar el fichero (`ActualizarFichero` con estado PROCESADO, CON_AVISOS o RECHAZADO) se encola además `FICHERO`, para que el publicador escriba su informe de ingesta en `_EIAC/Informes/` ([publicador.md](publicador.md)).

Una violación de restricción o una excepción de datos de PostgreSQL (clases `22` y `23`) es un ERROR `DATOS_RECHAZADOS_BD` del registro: se revierte su punto de guardado y el fichero sigue. Cualquier otro error es de infraestructura (`ports.ErrInfraestructura`) y revierte el fichero entero.

Por cada **recibo**, también en su punto de guardado: compañía (`COMPANIA_DESCONOCIDA`) y **póliza ya cargada** por compañía, número y certificado (si no está, ERROR `POLIZA_DESCONOCIDA`: los recibos deben llegar después que sus pólizas); `UpsertRecibo` por (póliza, número) con el estado de `domain.Recibo.EstadoAlGuardar` (un recibo retenido que ya estaba DEVUELTO sigue DEVUELTO); `liquidado_cia` no se deshace y `fichero_id` es el primer fichero en que llegó; evento `RECIBO` si el recibo cambia.

Los **siniestros** siguen el mismo patrón: póliza ya cargada (`POLIZA_DESCONOCIDA` si no), `UpsertSiniestro` por (póliza, número) y evento `SINIESTRO` si cambia. Los mensajes V07.1 de un siniestro deben llegar después que el siniestro.

**Idempotencia:** reingerir los mismos datos en otro fichero solo añade el movimiento: no cambia `actualizado_en`, no deja filas de auditoría y no encola eventos (`TestIngestaIdempotente`). Dentro de un fichero, cada agregado se encola una sola vez aunque cambie en varios registros (p. ej. un cliente en varias pólizas o un siniestro con varios mensajes).

## Mensajes de siniestro y adjuntos (V07.1)

Decisión de PENDIENTES 1.11: cada objeto `<Mensaje>` (proceso 601) es una **nota de tramitación del siniestro**, y sus adjuntos **se copian al vault** y se enlazan desde la nota del siniestro.

| Paso | Detalle |
|---|---|
| Lector (`v071.NewLectorMensajes()`) | Tipo `MENSAJE` en la cabecera (`ClaseMensaje` o código de proceso `6xx`). Compañía = emisor de la cabecera; siniestro = `IdSiniestroEntidad`. La fecha conserva la hora (sin zona, hora peninsular). Sin `IdMensaje`, siniestro o fecha válida: ERROR. Un adjunto sin `Nombre` (`ADJUNTO_SIN_NOMBRE`) o con un nombre que no es un fichero simple, como `../x.pdf` (`ADJUNTO_NOMBRE_INVALIDO`), se omite con un AVISO. |
| Siniestro | Por compañía y número (`ListSiniestrosByNumero`). Si no existe, ERROR `SINIESTRO_DESCONOCIDO`; si hay varios con ese número en pólizas distintas, ERROR `SINIESTRO_AMBIGUO`. |
| Nota | `nota_siniestro` con `origen = 'EIAC'`, `id_mensaje` (único por siniestro: reingerir el mensaje no la duplica), `sistema`, `ambito`, `titulo`, `titulo_entidad` y el fichero de origen. |
| Adjuntos | Se buscan **en la carpeta del XML** por su `Nombre`. Si no está, AVISO `ADJUNTO_NO_ENCONTRADO` y la nota se guarda sin él. Si está, se copia al vault (escritura atómica; no se reescribe si el contenido es igual) y se registra en `documento` con el siniestro, la nota, `generado = true`, el SHA-256, la descripción y la clase EIAC (`clase_eiac`); `tipo` es `PARTE` para `SIN-03` (parte amistoso) y `OTRO` para el resto. |
| Destino | `_EIAC/Adjuntos/<DGS>-<siniestro>/<AAAA-MM-DD> <DGS> <IdMensaje> <nombre>`. El nombre del fichero es único en todo el vault (`IdMensaje` es único por compañía), así que la nota del siniestro lo enlaza con `![[nombre]]` sin ruta. Los segmentos se sanean como las notas ([obsidian-vault.md](obsidian-vault.md)). |
| Outbox | `SINIESTRO` si cambia la nota o algún adjunto, para que el publicador ([publicador.md](publicador.md)) regenere la nota del siniestro con sus mensajes y enlaces. |

Si la copia al vault falla (disco, permisos), es un fallo de infraestructura: se revierte el fichero y se reintenta en la siguiente pasada. Un adjunto ya copiado en un intento fallido se sobrescribe con el mismo contenido.

## Validador XSD (`internal/adapters/xsd`)

`xmllint --noout --nonet --stream --schema <ProcesosEIAC*.xsd> <fichero>`:

- `--stream`: la memoria no depende del tamaño del fichero.
- `--nonet`: no descarga DTD ni entidades externas (XXE).
- `xmllint` no informa del XPath, así que el mensaje lleva la línea (`línea 5: Element 'FechaCreacion': 'mal' is not a valid value…`).

## Tests

| Test | Qué comprueba |
|---|---|
| `internal/app` (`TestIngestFile*`, `TestBuzon*`) | Estados y rechazos (XSD, sin XSD, tamaño, sin lector, XML truncado), duplicados, `MIXTO`, fallo de infraestructura sin rechazar el fichero, movimientos del buzón, adjuntos de mensajes (copia, ruta en el vault, archivo con su XML, caducidad). Con dobles del repositorio, del validador y del vault. |
| `internal/adapters/vault` | Saneamiento de nombres, copia atómica, no reescribir sin cambios, rutas con `..`, sin `VAULT_DIR`. |
| `internal/adapters/xsd` | Ficheros de prueba válidos, errores con línea, XML mal formado, límite de errores, versión sin XSD. Se omiten sin `xmllint` o sin los XSD. |
| `internal/adapters/postgres` (`TestIngesta*`) | Extremo a extremo con el validador real, los lectores y PostgreSQL: los cuatro ficheros de prueba, idempotencia, `NOMBRE_DISCREPANTE`, registro rechazado sin abortar el fichero, XSD inválido, tamaño, V07.1, recibos (`LI`, `RE` sobre un DEVUELTO, liquidación que no se deshace, póliza desconocida, reingesta V07.1 sin cambios), siniestros (`AP`, `CE`, `RA`, `RC`, reingesta V07.1 sin cambios, mensajes sobre un siniestro cargado por EIAC) y mensajes con adjuntos (notas, documento, fichero en el vault, un evento por siniestro, reenvío sin cambios). Necesitan `TEST_DB_DSN`. |

## Correcciones hechas al implementarlo

- `UpdateFicheroEIACEstado` usaba `$2` como `varchar` y como `text`, y PostgreSQL la rechazaba (`42P08`); ahora el parámetro lleva tipo explícito.
- `UpsertContactoCliente` sobrescribía `origen_fichero_id` con el último fichero, de modo que cada reingesta dejaba rastro en la auditoría; ahora conserva el primero.
- `testdata/eiac/v06/polizas_hogar.xml` usaba el código DGS antiguo de ALLIANZ (`C0010`, corregido a `C0109` en PENDIENTES 1.1): su póliza se habría rechazado por compañía desconocida.
