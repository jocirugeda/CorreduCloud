# Wiki para la IA local (canal IA_LOCAL)

Guía de operación del canal `ia_local`: una carpeta local con toda la cartera
de CorreduCloud en forma de wiki en Markdown, pensada para que una IA que se
ejecuta en la correduría responda preguntas sobre ella, con los datos
personales minimizados. El porqué de cada decisión está en el
[ADR 0006](adr/0006-wiki-ia-local.md).

## Qué se genera

```
IA_LOCAL_DIR/
  .correducloud-ia          marca: la carpeta es de CorreduCloud
  AGENTS.md                 instrucciones para la IA: contenido, cómo responder, protección de datos
  INDICE.md                 mapa de la wiki
  glosario.md               estados, roles, tipos de recibo y términos
  resumen/
    cartera.md              totales por compañía, ramo y estado; siniestros por estado
    anios.md                recibos, primas y comisiones por año, y por compañía en cada año
    vencimientos.md         índice: pólizas vigentes y prima por mes de vencimiento
    vencimientos/AAAA-MM.md las pólizas que vencen ese mes
    recibos-pendientes.md   índice: por cobrar por mes de efecto y por compañía
    recibos-pendientes/AAAA-MM.md, recibos-devueltos/AAAA-MM.md   los de ese mes de efecto
    recibos-pendientes-por-compania/<DGS>.md      por cobrar de una compañía, con comisión
                                                  y «liquidado»: conciliación con su liquidación
    siniestros.md           índice: siniestros, abiertos, reserva y pagado por año
    siniestros/AAAA.md      los ocurridos ese año (sin descripción)
  companias/INDICE.md, companias/<DGS>.md        resumen por ramo, p. ej. companias/C0058.md
  companias/<DGS>/<ramo>.md                      pólizas de la compañía en ese ramo
  ramos/INDICE.md, ramos/<código>.md             p. ej. ramos/2101.md
  clientes/INDICE.md, clientes/CLI-<8 hex>.md    una ficha por cliente
  polizas/INDICE.md, polizas/POL-<8 hex>.md      una ficha por póliza: resumen de recibos por
                                                  ejercicio, recibos por cobrar y siniestros
  polizas/POL-<8 hex>/recibos-AAAA.md            los recibos de la póliza en ese ejercicio
```

Los listados largos van partidos por mes, año, ramo o ejercicio ([ADR 0009](adr/0009-notas-partidas.md)). La wiki se regenera entera en cada pasada, pero solo se escriben, y el cliente de escritorio solo baja, los ficheros que cambian: un cobro reescribe el fichero de su mes, el de su compañía, el del ejercicio de la póliza y la ficha de la póliza, no un listado de toda la cartera. `AGENTS.md` explica a la IA que lea primero el índice, que ya trae las cifras.

Cada fichero empieza con una cabecera YAML (`tipo`, `codigo`, cifras…) y un
párrafo **Resumen** en lenguaje natural. Los enlaces son relativos, así que la
carpeta se puede mover o copiar entera.

Ejemplo de ficha de cliente (nivel `minimizada`):

```markdown
---
tipo: cliente
codigo: "CLI-11c7234c"
nombre: "Pilar Sáez Ortega"
persona: "persona física"
documento: "***6789**"
localidad: "Toledo (Toledo)"
polizas: 3
polizas_vigentes: 3
---
# Cliente CLI-11c7234c — Pilar Sáez Ortega

**Resumen:** Pilar Sáez Ortega, persona física con documento `***6789**`, de
Toledo (Toledo). Interviene en 3 pólizas (vigentes: 3) y es tomador de 3 pólizas. …
```

## Protección de datos

| Dato | `minimizada` (por defecto) | `seudonimizada` |
|---|---|---|
| Nombre de persona física | sí | no: solo el código `CLI-…` |
| DNI/NIE | enmascarado (`***4567**`) | no |
| Teléfonos y emails | enmascarados (`******789`, `m***@dominio`) | no (solo cuántos hay) |
| Domicilio | población y provincia | provincia |
| Fecha de nacimiento | año | no |
| Descripción del riesgo | no (puede llevar direcciones o matrículas) | no |
| Personas jurídicas | nombre y CIF completos | nombre y CIF completos |
| Siniestros | estado, fechas e importes; sin descripción | igual |
| Ramos de salud (`datos_salud`) | sin producto ni datos de siniestros por póliza (solo cuentan en los totales de compañía, ramo y cartera) | igual |
| IBAN, ficheros EIAC, adjuntos, mensajes | nunca | nunca |

Los textos de las compañías (nombres, números, productos) se escapan para
Markdown: no pueden crear enlaces, énfasis ni encabezados.

Las direcciones solo se reducen a población y provincia si siguen la forma
«[vía, ]CP población (provincia)». Si no, no se muestra nada de ellas.

`AGENTS.md` recoge estas reglas e indica a la IA que no reidentifique a
nadie, que no especule sobre la salud de nadie y que remita a la aplicación
de gestión para el dato completo.

La carpeta sigue conteniendo datos personales. Por eso:

- Ponla en un disco cifrado del equipo de la IA, **fuera de carpetas
  sincronizadas** con nubes de terceros (Dropbox, OneDrive, Google Drive…).
  La única sincronización prevista es la del Nextcloud **propio** de la
  correduría, con el canal `ia_local` (ver
  [Distribución por Nextcloud](#distribución-por-nextcloud)).
- Los ficheros se crean con permisos `0600`: ejecuta la IA (o la indexación)
  con el mismo usuario del sistema que genera la wiki, o da acceso por grupo
  a sabiendas.
- Usa una IA que se ejecute en local de verdad: sin telemetría ni envío de
  documentos a servicios externos.
- Recoge el tratamiento en el registro de actividades de la correduría.

## Configuración

| Variable | Uso |
|---|---|
| `IA_LOCAL_DIR` | Carpeta local donde se genera la wiki. Sin ella, el canal no existe. No puede estar dentro de `VAULT_DIR`, `MARKDOWN_DIR` ni `EIAC_INBOX` (ni contenerlos). Debe estar vacía la primera vez. |
| `IA_LOCAL_PRIVACIDAD` | `minimizada` (por defecto) o `seudonimizada`. Otro valor es un error de configuración. |
| `DB_DSN` | Obligatoria: la wiki se lee de la base de datos. |
| `NEXTCLOUD_CANALES` | Con `ia_local`, la wiki se replica además en Nextcloud ([nextcloud.md](nextcloud.md)). No entra por defecto. |
| `NEXTCLOUD_IA_DIR` | Carpeta de Nextcloud de la réplica (por defecto `ia-local`). |

## Comandos

```bash
# Generar o actualizar la wiki una vez
DB_DSN=... IA_LOCAL_DIR=/srv/ia/correducloud make export-ia
# o: go run ./cmd/correducloud export-ia [-forzar]

# Mantenerla al día: el worker la regenera tras cada pasada con cambios
DB_DSN=... VAULT_DIR=... IA_LOCAL_DIR=/srv/ia/correducloud go run ./cmd/correducloud worker
```

La generación solo reescribe los ficheros que cambian y borra los de
clientes y pólizas que ya no están. Un ejemplo de log:

```json
{"msg":"wiki para la IA local generada","dir":"/srv/ia/correducloud","privacidad":"minimizada",
 "ficheros":156,"clientes":44,"polizas":70,"escritos":3,"iguales":153,"borrados":0}
```

## Distribución por Nextcloud

La IA suele ejecutarse en un equipo distinto del servidor del motor. Con
`ia_local` en `NEXTCLOUD_CANALES`, el worker (o
`publish-nextcloud -canal ia_local`) replica la wiki en la carpeta
`NEXTCLOUD_IA_DIR` (`ia-local`) del Nextcloud de la correduría, y el cliente
de escritorio la sincroniza en el equipo de la IA
([ADR 0008](adr/0008-ia-local-en-nextcloud.md)). El compose del MVP lo hace
así por defecto.

1. El *hook* de Nextcloud crea la carpeta y el grupo `correduria-ia`
   (`CORREDU_NC_IA_GROUP`), vacío. `nc-setup` la comparte en **solo
   lectura** únicamente con ese grupo.
2. El administrador crea un usuario de Nextcloud para el equipo de la IA y lo
   añade a `correduria-ia`. Nadie más debe estar en ese grupo.
3. En el equipo de la IA, instala el cliente de escritorio de Nextcloud, entra
   con ese usuario y sincroniza **solo** la carpeta `ia-local`, en un disco
   cifrado y en una carpeta del usuario que ejecuta la IA.
4. Apunta la IA (o su indexación) a esa carpeta local. Cada cambio en la
   cartera llega como ficheros nuevos o modificados: el cliente baja solo lo
   que cambia.

Como los demás canales, la réplica sube solo lo que cambió, borra lo que ya no
está y exige la marca `.correducloud-ia`. Si la generación falla o la cartera
está vacía, no se replica, para no vaciar la copia de los equipos.

```bash
DB_DSN=... IA_LOCAL_DIR=/srv/ia/correducloud NEXTCLOUD_URL=... NEXTCLOUD_USER=... \
  NEXTCLOUD_PASSWORD=... correducloud publish-nextcloud -canal ia_local
```

Sin `ia_local` en `NEXTCLOUD_CANALES`, la wiki solo se genera en local.

## Conectarla a la IA local

La wiki es Markdown sin dependencias, así que vale para cualquier
herramienta que lea ficheros. Por ejemplo:

- **Agente con acceso a ficheros** (OpenCode, Aider, Continue…
  con un modelo local): abre la carpeta como proyecto. El agente lee
  `AGENTS.md` al empezar y navega por los índices.
- **Open WebUI + Ollama:** crea una colección de conocimiento con la carpeta
  y añade el contenido de `AGENTS.md` como prompt de sistema del modelo.
- **AnythingLLM / LM Studio:** crea un espacio de trabajo, sube la carpeta y
  pega `AGENTS.md` en las instrucciones del espacio.

Recomendaciones:

- Trocea por fichero o por encabezado (`##`), no por un número fijo de
  caracteres: las fichas son cortas y el resumen va al principio.
- Reindexa tras cada generación (o programa la reindexación con la misma
  frecuencia que el worker).
- Dile a la IA la fecha de hoy (casi todas las interfaces lo permiten): la
  necesita para «vence pronto» o «este año».

Preguntas que la wiki responde bien:

- «¿Cuántas pólizas vigentes tenemos con AXA y cuánto suman?» → `resumen/cartera.md`
- «¿Cuánta comisión generamos en 2025?» → `resumen/anios.md`
- «¿Qué pólizas vencen en enero?» → `resumen/vencimientos.md` y `resumen/vencimientos/2027-01.md`
- «¿Qué recibos están devueltos?» → `resumen/recibos-pendientes.md` y los ficheros de `resumen/recibos-devueltos/`
- «¿Qué recibos de MAPFRE tenemos por cobrar y cuánta comisión suponen?» → `resumen/recibos-pendientes-por-compania/C0058.md`
- «¿Qué tiene contratado Pilar Sáez y quién más está en sus pólizas?» → su ficha en `clientes/`

## Salvaguardas y errores

| Mensaje | Causa y solución |
|---|---|
| `el directorio de la wiki IA_LOCAL tiene ficheros que no son suyos (falta .correducloud-ia)` | `IA_LOCAL_DIR` tiene contenido que no generó CorreduCloud. Usa una carpeta vacía. |
| `la cartera está vacía (sin clientes ni pólizas)` | `DB_DSN` apunta a una base vacía o equivocada. No se toca la wiki. En el worker es solo un aviso, para no repetir la réplica de los demás canales. |
| `la réplica borraría más de la mitad de los ficheros del destino` | La cartera ha encogido mucho de golpe. Si es correcto, repite con `export-ia -forzar`. |
| `IA_LOCAL_DIR (…) y … no pueden estar uno dentro del otro` | La wiki y el vault, la versión Markdown o el buzón se podarían entre sí. Usa otra carpeta. |
| `IA_LOCAL_PRIVACIDAD debe ser minimizada o seudonimizada` | Valor mal escrito. |

## Código y tests

- `internal/render/ia_local.go`: `WikiIA` (estructura, resúmenes y
  minimización); `internal/render/ia_partes.go`: ficheros partidos por mes,
  año, ejercicio, ramo y compañía (ADR 0009); `EnmascararDocumento`, `EnmascararTelefono`,
  `EnmascararEmail`, `LocalidadIA`, `CodigosCortos`. Plantillas en
  `internal/render/plantillas/ia/` (`AGENTS.md.tmpl`, `glosario.md`).
- `internal/app/ia_local.go`: `ExportadorIA` (escritura, poda y
  salvaguardas).
- `internal/adapters/postgres/ia_local.go` y `db/queries/ia_local.sql`:
  `CorpusIA`, lectura en una instantánea.
- Tests: goldens de los dos niveles en `testdata/ia_local/` (regenerar con
  `go test ./internal/render -update`); comprobación de que no aparecen
  documentos, contactos, vías, códigos postales, fechas de nacimiento,
  descripciones de siniestros ni riesgos de salud; enlaces sin destino; y,
  en el test de integración, que el corpus cuadra con la base de datos y que
  ningún documento completo de persona física llega a la wiki.
