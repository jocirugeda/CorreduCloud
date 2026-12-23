# Publicador del vault de Obsidian

Cómo pasan los datos de PostgreSQL al vault de Obsidian (PENDIENTES 3.7, ticket CC-21, [ADR 0002](adr/0002-vault-obsidian.md)). Qué notas, nombres, propiedades y paneles se generan está en [obsidian-vault.md](obsidian-vault.md).

## Subcomandos

| Subcomando | Variables | Qué hace |
|---|---|---|
| `correducloud bootstrap-vault` | `VAULT_DIR` | Crea `Clientes/`, `Paneles/`, `_EIAC/Informes/` y `_EIAC/Adjuntos/`, escribe `Inicio.md` y los paneles `.base` si no existen y, solo si no hay `.obsidian/`, una configuración mínima. Comprueba que se puede escribir y renombrar en el vault. Idempotente: no sobrescribe nada. |
| `correducloud worker` | `DB_DSN`, `VAULT_DIR` | Consume la outbox sin parar: tras una pasada con el lote lleno sigue; si no, espera `-intervalo` (5 s por defecto). Termina con SIGINT/SIGTERM. |
| `correducloud worker -una-vez` | ídem | Vacía la outbox y termina (útil tras una carga o en cron). |
| `correducloud export-markdown` | `VAULT_DIR`, `MARKDOWN_DIR` | Genera la versión Markdown puro del vault en `MARKDOWN_DIR`. Ver [Versión en Markdown puro](#versión-en-markdown-puro). |
| `correducloud publish-nextcloud` | `VAULT_DIR`, `NEXTCLOUD_URL`, `NEXTCLOUD_USER`, `NEXTCLOUD_PASSWORD`, `NEXTCLOUD_DIR`; canal markdown: `MARKDOWN_DIR`, `NEXTCLOUD_MD_DIR`; canal contactos: `DB_DSN`, `NEXTCLOUD_CONTACTOS_LIBRETA`, `NEXTCLOUD_CONTACTOS_GRUPO` | Publica en Nextcloud cada canal de `NEXTCLOUD_CANALES` y termina. `obsidian` replica el vault en `NEXTCLOUD_DIR`. `markdown` genera la versión Markdown y la replica en `NEXTCLOUD_MD_DIR`. `contactos` sincroniza la agenda por CardDAV ([Agenda de contactos](#agenda-de-contactos-carddav)). Con `-canal`, solo uno; con `-vigilar`, cada `-intervalo` (5 min por defecto). Ver [Réplica en Nextcloud](#réplica-en-nextcloud). |

Con `NEXTCLOUD_URL` definida, `worker` replica además los canales en Nextcloud (también con `-una-vez`, al vaciar la outbox). Con `MARKDOWN_DIR` genera la versión Markdown aunque no haya Nextcloud.

```bash
correducloud bootstrap-vault          # una vez, al preparar el vault
correducloud ingest -vigilar &        # buzón EIAC → BD + outbox
correducloud worker                   # outbox → vault
```

## Flujo

```
ingesta (misma transacción que los datos)          worker
  INSERT outbox (CLIENTE|POLIZA|RECIBO|SINIESTRO)    ReservarOutbox (lote, plazo 5 min, SKIP LOCKED)
  INSERT outbox (FICHERO) al cerrar el fichero  ──►  por evento: leer BD → render → vault → documento
                                                     MarkOutboxPublicado | MarkOutboxFallido (backoff)
```

1. **Reserva.** `ReservarOutbox` toma hasta 100 eventos pendientes (`FOR UPDATE SKIP LOCKED`) y los aplaza 5 minutos. No hay transacción abierta mientras se escriben ficheros: si el worker se cae, los eventos vuelven a estar disponibles al vencer el plazo. Varios workers pueden trabajar a la vez.
2. **Publicación.** Cada evento regenera la nota de su agregado y las que muestran sus datos:

   | Evento | Notas que regenera |
   |---|---|
   | `CLIENTE` | Ficha del cliente y fichas de sus personas relacionadas: un nivel, porque muestran sus contactos. Si una falla, el evento se reintenta. Con más de 200 no hay cascada. |
   | `POLIZA` | Nota de la póliza y de cada ejercicio con recibos (`Recibos/<año>/Recibos <año> <póliza>.md`), nota de su compañía y de sus ramos (`Compañías/<compañía>/`) y fichas de todos sus intervinientes |
   | `RECIBO` | Nota del recibo (`Recibos/<año>/`), de su póliza y sus ejercicios, y fichas de los intervinientes |
   | `SINIESTRO` | Nota del siniestro, una por movimiento (`Movimientos/`) y una por mensaje con sus adjuntos (`Tramitación/`), nota de su póliza y fichas de los intervinientes |
   | `FICHERO` | Informe de ingesta en `_EIAC/Informes/` |
   | `COMPANIA` | Nota de la compañía y de sus ramos (republicación); sin pólizas, se retiran |
   | `DELETE`, o un agregado que ya no existe | Retira su nota y sus notas parciales (si un usuario editó alguna, la conserva como copia) |

   **Notas parciales** ([ADR 0009](adr/0009-notas-partidas.md)). Las notas que crecían sin límite se parten en una nota principal pequeña y notas parciales, cada una con su fila en `documento` (columna `parte`: `recibos/<año>`, `movimiento/<n>`, `mensaje/<id>`, `ramo/<código>`). Al publicar un agregado se escriben las partes que le corresponden y se retiran las que ya no (un ejercicio que se queda sin recibos, un ramo sin pólizas). Como cada parte solo cambia con sus datos, los ejercicios cerrados, los movimientos ya recibidos y los ramos sin cambios no se reescriben.

   En una misma pasada cada nota se genera una sola vez: los datos se leen después de reservar los eventos.
3. **Resultado.** Si el evento se publica, `MarkOutboxPublicado`. Si falla, `MarkOutboxFallido` guarda el error y lo aplaza (`10 s · 2^intentos`, máximo 1 hora); el resto del lote sigue.

## Escritura de una nota

| Situación | Qué hace |
|---|---|
| El fichero ya tiene ese contenido | Nada: ni fichero temporal ni renombrado (la carpeta tampoco cambia de fecha). No se toca la BD. |
| No existe, o coincide con la última versión publicada (`documento.sha256`) | Escritura atómica: temporal `.correducloud-*.tmp` en la misma carpeta y `rename`. |
| Existe y no coincide con la publicada | Lo editó un usuario (o no es del publicador): se conserva como `<nombre> (editado AAAA-MM-DD).md` (con un número si ya hay otra ese día) y se escribe la nueva. Queda un aviso en el log. |
| La nota cambia de ruta (otro nombre o carpeta) | Se retira la anterior, con la misma regla de ediciones, y se escribe la nueva. |

La nota se registra en `documento` (`agregado`, `agregado_id`, `parte`, `vault_path`, `sha256`, `generado = true`) con sus etiquetas en `documento_etiqueta` (las que faltan se crean en `etiqueta`), solo si cambia.

Republicar sin cambios no modifica ningún fichero ni fila: la propiedad `actualizado` de cada nota es la última modificación de los datos que muestra, no la hora de publicación, y fijar `vault_carpeta` no cambia `actualizado_en` (migración `000011`). La nota de póliza toma `actualizado` de la póliza, sus intervinientes, sus siniestros, sus recibos por cobrar y los del último ejercicio. No lo toma de los recibos ya cobrados de años anteriores, que solo cuentan en su nota de ejercicio.

## Carpetas y renombrados

La carpeta de cada cliente, póliza y siniestro se calcula a partir de sus datos (`render.CarpetaCliente`, `CarpetaPoliza`, `CarpetaSiniestro`) y se compara con la guardada en `vault_carpeta`:

- Primera publicación: se guarda.
- Distinta (cambia el nombre del cliente, el tomador de una póliza…): `os.Rename` de la carpeta con todo su contenido, también `Documentación/` y `Documentos/` de los usuarios. Después `FijarCarpeta` actualiza en una transacción `vault_carpeta`, las rutas de `documento` (`MoverDocumentosCarpeta`) y las carpetas de las pólizas y siniestros que cuelgan de ella, y encola las notas que enlazan a la renombrada:
  - Cliente: sus pólizas y los recibos y siniestros de las que es tomador (`EncolarDependientesCliente`).
  - Póliza: sus recibos y siniestros (`EncolarDependientesPoliza`).
- Si la carpeta anterior ya no está en disco (p. ej. un reintento tras mover), solo se actualiza la BD. Si el destino ya existe, el evento falla y se reintenta.

Antes de escribir una póliza, recibo o siniestro se asegura la carpeta del tomador; antes de un recibo, la de su póliza.

`.obsidian/app.json` lleva `alwaysUpdateLinks: false`, para que Obsidian no reescriba enlaces en las notas generadas al ver un renombrado (los genera el publicador).

## Réplica en Nextcloud

Segundo canal de publicación ([ADR 0003](adr/0003-publicacion-nextcloud.md); despliegue en [`deploy/nextcloud/`](../deploy/nextcloud/README.md)). `app.Replicador` copia el contenido de `VAULT_DIR` a la carpeta `NEXTCLOUD_DIR` del usuario `NEXTCLOUD_USER` por WebDAV (`/remote.php/dav/files/<usuario>/`), donde la lee la app Markdown Wiki.

1. **Local.** Recorre el vault sin ficheros ni carpetas ocultos (`.obsidian/`, temporales) y calcula el SHA-1 de cada fichero (un fichero retirado mientras se recorre se omite). Se niega si el directorio no tiene `.obsidian/` (`ErrNoEsVault`) o no tiene ficheros (`ErrVaultVacio`), para no vaciar la carpeta remota con un `VAULT_DIR` equivocado.
2. **Remoto.** Crea la carpeta raíz si falta y la lista por niveles con `PROPFIND Depth: 1`, pidiendo `oc:checksums`: el SHA-1 que Nextcloud guardó de la cabecera `OC-Checksum` del `PUT` que subió el fichero.
3. **Diferencias.**
   - Si se borraría más de la mitad de los ficheros remotos (y más de `MinBorradoMasivo` = 20), se detiene sin tocar nada (`ErrBorradoMasivo`), salvo con `Forzar` (`publish-nextcloud -forzar`).
   - Borra (`DELETE`, a la papelera) la entrada remota más alta que ya no está en el vault o cambió de tipo.
   - Crea (`MKCOL`) las carpetas que faltan, de padres a hijos; si una falla, no intenta su contenido.
   - Sube (`PUT` con `OC-Checksum: SHA1:…`) los ficheros que faltan o cuyo SHA-1 difiere. Lee el fichero entero y sube esos bytes con su suma, así que una nota reescrita entretanto se sube en su versión nueva.

   Un error no para la réplica: se sigue con el resto y se devuelve el error agregado.
4. **Cuándo.** `publish-nextcloud` una vez o cada `-intervalo`. El worker (`Publicador.TrasPublicar`) replica al arrancar y tras cada pasada que publicó algo, cuando la outbox queda vacía (con `-una-vez`, al final, aunque haya habido eventos fallidos). Si falla, reintenta tras `ReintentoReplica` (1 min), doblando la espera con cada fallo seguido hasta `ReintentoReplicaMax` (30 min).

El cliente WebDAV valida la configuración (`Cliente.Validar`): `NEXTCLOUD_URL` debe ser `http(s)://host` sin credenciales, y `NEXTCLOUD_DIR` no puede tener segmentos vacíos, `.` ni `..`. También valida cada ruta antes de `PUT`, `MKCOL` o `DELETE`, y cada *href* que devuelve el servidor. No sigue redirecciones (un `PUT` redirigido se convertiría en `GET`): una redirección se informa como error, con su destino. Un `PUT` solo se da por bueno con 201 o 204.

Los errores HTTP llevan el mensaje de Nextcloud (`<s:message>`) y, en un 401, el aviso de revisar `NEXTCLOUD_USER` y `NEXTCLOUD_PASSWORD` (contraseña de aplicación), sin mostrar la contraseña.

## Versión en Markdown puro

Estructura de lo que se publica: [markdown-puro.md](markdown-puro.md).

Segundo formato del canal Nextcloud ([ADR 0004](adr/0004-version-markdown-puro.md)): `app.ExportadorMarkdown` deja `MARKDOWN_DIR` igual que el vault, convertido a Markdown estándar para lectores como Markdown Wiki.

| Del vault | En la versión Markdown |
|---|---|
| Propiedades YAML y etiquetas | Se quitan; los datos ya están en el cuerpo de cada nota |
| `[[Nota]]`, `[[Nota\|alias]]`, `[[Nota#Encabezado]]` | `[Nota](ruta/relativa/Nota.md)`, `[alias](…)`, `[…](….md#encabezado)`: la ruta es relativa a la carpeta de la nota y cada segmento va codificado (`%20`, `%28`, `%C3%B3`…) |
| `![[adjunto.pdf]]`, `![[foto.jpg]]` | `[adjunto.pdf](…)`, `![foto.jpg](…)` |
| Enlace sin destino publicado (nota retirada) | Texto |
| `[[Panel.base]]` | Enlace a la nota del panel (`Panel.md`) |
| `> [!warning] Texto` (también anidados, `>> [!note]`) | `> **Aviso.** Texto` |
| `![[foto.png\|200]]` (tamaño) | `![foto.png](…)` |
| `[[Nota#^bloque]]` (ancla de bloque) | `[Nota](….md)`, sin ancla |
| Comentarios `%%…%%` | Se quitan |
| Código: bloques con valla (``` o ~~~, de cualquier longitud, cerrados según CommonMark) y en línea | Sin cambios |
| Paneles `.base` | Nota `.md` con el mismo nombre y tablas con sus datos (ver abajo) |
| `Inicio.md` | Portada propia con índices de paneles, clientes e informes de ingesta (`render.InicioMarkdownPuro`) |
| Adjuntos y documentación de usuarios | Copiados tal cual |

- Los wikilinks se resuelven como en Obsidian: por nombre de fichero (las notas sin `.md`), sin distinguir mayúsculas si no hay coincidencia exacta y, si hay varias, la de la misma carpeta.
- Solo se escribe lo que cambia (temporal oculto + `rename`). Se borra lo que ya no sale del vault y las carpetas que quedan vacías.
- Protecciones:
  - exige `.obsidian/` en el vault;
  - escribe solo en un `MARKDOWN_DIR` vacío o marcado (`.correducloud-markdown`, `ErrDestinoAjeno`);
  - `MARKDOWN_DIR` y `VAULT_DIR` no pueden estar uno dentro del otro;
  - se detiene si fuese a borrar más de la mitad de los ficheros de `MARKDOWN_DIR` (más de 20), salvo con `-forzar` (`ErrBorradoMasivo`, como el replicador);
  - la comparación de `MARKDOWN_DIR` y `VAULT_DIR` se hace también con los enlaces simbólicos resueltos;
  - el replicador del canal markdown exige la marca como fichero (`Replicador.Marca`); el del canal obsidian exige `.obsidian/` como carpeta;
  - `NEXTCLOUD_DIR` y `NEXTCLOUD_MD_DIR` no pueden solaparse.
- Si la generación falla, ese canal no se replica, para no subir una versión a medias.
- Con `MARKDOWN_DIR`, la versión Markdown se genera siempre (worker y `publish-nextcloud`), aunque `NEXTCLOUD_CANALES` no la replique. `export-markdown` no depende de `NEXTCLOUD_CANALES`.
- Sin bloqueo entre procesos: usa un solo proceso que genere y replique (el `worker` o `publish-nextcloud -vigilar`).
- Las rutas de enlace cuyo primer segmento lleva `:` se prefijan con `./`, para que no se lean como esquema de URL.

### Paneles en Markdown puro

`render.PanelMarkdown` evalúa cada panel `.base` sobre las propiedades (front matter) de todas las notas del vault y lo publica como `Paneles/<Panel>.md`, una foto a la fecha de la exportación (`today()` es ese día; `ExportadorMarkdown.Ahora` lo fija en los tests).

| Del panel | En la nota |
|---|---|
| Comentarios `#` iniciales del `.base` | Párrafo de explicación (p. ej. la casilla de la DGSFP) |
| `filters` del panel y de cada vista (`and`, `or`, `not`) | Se aplican y se listan en la nota |
| Cada vista (`views`) | `## Nombre (filas)`; las que no son `table` también se muestran como tabla |
| `order` | Columnas; `file.name` es el enlace a la nota y los wikilinks de las propiedades son enlaces relativos |
| `properties.<p>.displayName` | Título de columna (si no, el de la propiedad, con tildes para las de CorreduCloud) |
| `sort`, `limit` | Orden (colación española; vacíos al final) y límite |
| `groupBy` | Tabla "Resumen por …" (filas y resúmenes por grupo, con total) y una tabla por grupo |
| `summaries` (`Sum`, `Average`, `Min`, `Max`, `Median`, `Range`, `Stddev`, `Filled`, `Empty`, `Unique`, `Checked`, `Unchecked`, `Earliest`, `Latest`) | Fila de resumen de cada tabla, con los decimales de los datos |
| `formulas` (`formula.x`) | Se evalúan |

- El evaluador (`render/bases_expr.go`) admite:
  - propiedades (`x`, `note.x`, `note["x"]`), `file.name`/`basename`/`path`/`folder`/`ext` y `formula.x`;
  - literales, `! && || == != < <= > >= + - * / %` y paréntesis;
  - fechas: `today()`, `now()`, `date()`, `.year`/`.month`/`.day`…, fecha ± `"60d"`/`"1 year"`;
  - funciones `if`, `min`, `max` y `number`;
  - métodos `contains`, `startsWith`, `endsWith`, `isEmpty`, `lower`, `upper`, `trim`, `toString` y `length`.
- Una comparación con una propiedad ausente o de otro tipo no se cumple, como en Obsidian. Una fecha escrita como texto (`"2025-03-01"` entre comillas) se compara y se descompone (`.year`) como fecha.
- Una nota cuyo filtro da error (un dato con otro tipo, p. ej. una lista donde se espera una fecha) no aparece. La vista sigue con las demás y avisa de cuántas notas se excluyeron y por qué, nombrando la primera.
- `Stddev` es la desviación típica poblacional (entre N). `Average`, `Median` y `Stddev` llevan al menos 2 decimales, y el resto los de los datos. El separador decimal es el punto, como en las notas.
- La salida es determinista (fórmulas y resúmenes en orden), para no volver a subir paneles que no cambian. Los encabezados de grupo y los avisos van en una sola línea, y las expresiones tienen un tope de anidamiento.
- Lo que no reconoce (otra función, un filtro distinto de `and`/`or`/`not`, YAML inválido) **no se adivina**: la vista o el panel muestran `> **Aviso.** …`, la exportación lo registra (`AvisosPaneles`) y no se publican datos dudosos.
- Si ya existe una nota con el nombre del panel, también solo con otras mayúsculas, gana la nota: el panel no se publica (aviso en el log) y `[[Panel.base]]` queda como texto.

## Agenda de contactos (CardDAV)

Canal `contactos` ([ADR 0005](adr/0005-agenda-carddav.md)). Se activa al incluirlo en `NEXTCLOUD_CANALES` o al definir `NEXTCLOUD_CONTACTOS_LIBRETA`. Es una libreta CardDAV del usuario de Nextcloud (`NEXTCLOUD_CONTACTOS_LIBRETA`, por defecto `correducloud`, que se muestra como «Clientes CorreduCloud»). Lleva una tarjeta vCard 3.0 por persona que interviene en alguna póliza:

- todos sus teléfonos, emails y domicilios, con `TYPE=pref` en los principales (los que constan cuando es tomadora);
- un grupo «Tomador <documento> - <nombre>» por cada tomador de sus pólizas;
- `RELATED` con las personas relacionadas;
- una nota con sus pólizas y roles.

Cada pasada:

1. Lee la agenda de la BD en una instantánea.
2. Crea la libreta si no existe. Con `NEXTCLOUD_CONTACTOS_GRUPO` la comparte de solo lectura con ese grupo.
3. Lista las tarjetas (solo `UID` y huella `X-CORREDUCLOUD-SHA`).
4. Sube las que faltan o han cambiado y borra las propias de personas que ya no están.

Solo toca tarjetas con UID `correducloud-…`. Con la agenda vacía no borra nada. Borrar más de la mitad de las tarjetas propias (y al menos 5) requiere `-forzar`, que además vuelve a subir todas las tarjetas.

```bash
DB_DSN=… NEXTCLOUD_URL=… NEXTCLOUD_USER=… NEXTCLOUD_PASSWORD=… correducloud publish-nextcloud -canal contactos
```

## Wiki para la IA local

Con `IA_LOCAL_DIR`, el worker regenera tras cada pasada con cambios la wiki de
la cartera para una IA local (canal `ia_local`, [ADR 0006](adr/0006-wiki-ia-local.md)).
También la genera el subcomando `export-ia`. Se lee de la base de datos, no del
vault, con los datos personales minimizados según `IA_LOCAL_PRIVACIDAD`. Con
`ia_local` en `NEXTCLOUD_CANALES`, tras generarla la replica en
`NEXTCLOUD_IA_DIR` con el mismo `Replicador` que los demás canales (marca
`.correducloud-ia`; si la generación falla o la cartera está vacía, no se
replica; [ADR 0008](adr/0008-ia-local-en-nextcloud.md)). Guía de operación:
[ia-local.md](ia-local.md).

## Código

| Pieza | Dónde |
|---|---|
| Caso de uso (`Publicador`, `BootstrapVault`) | `internal/app/publicador.go` |
| Puertos (`PublicacionRepo`, `VaultNotas`, vistas `*Vault`) | `internal/ports/publicacion.go` |
| Nombres, rutas, etiquetas y plantillas | `internal/render` (`plantillas/*.md.tmpl`, `estaticos/`) |
| Repositorio | `internal/adapters/postgres/publicacion.go`, `db/queries/publicador.sql`, `ReservarOutbox` en `outbox.sql` |
| Escritura en el vault | `internal/adapters/vault/notas.go` |
| Versión Markdown puro (`ExportadorMarkdown`; conversión `MarkdownPuro`, `InicioMarkdownPuro`, `RutaRelativa`) | `internal/app/markdown_puro.go`, `internal/render/markdown_puro.go` |
| Paneles en Markdown puro (`PanelMarkdown`, `LeerNotaPanel`; evaluador de expresiones de Bases) | `internal/render/paneles.go`, `internal/render/bases_expr.go` |
| Canales (`montarCanales`, `publicarCanales`; `Config.CanalesNextcloud`) | `cmd/correducloud/main.go`, `internal/platform/config.go` |
| Réplica en Nextcloud (`Replicador`; puerto `DestinoReplica`; cliente WebDAV) | `internal/app/replica.go`, `internal/ports/replica.go`, `internal/adapters/nextcloud/webdav.go` |
| Agenda de contactos (`SincronizadorContactos`; puertos `AgendaRepo`, `AgendaContactos`; `TarjetasAgenda`; cliente CardDAV `Libreta`; consulta `Agenda`) | `internal/app/contactos.go`, `internal/ports/agenda.go`, `internal/render/vcard.go`, `internal/adapters/nextcloud/carddav.go`, `internal/adapters/postgres/agenda.go`, `db/queries/contactos.sql` |
| Subcomandos | `cmd/correducloud/main.go` |

## Tests

| Test | Qué cubre |
|---|---|
| `internal/render` | Golden de cada tipo de nota (`testdata/vault/*.md`; regenerar con `go test ./internal/render -update`), nombres y rutas, etiquetas, ficheros fijos. |
| `internal/adapters/vault` | Escritura sin cambios (sin tocar la carpeta), actualización, copias editadas, rutas fuera del vault, retirada, movimiento de carpetas, bootstrap. |
| `internal/app` | Notas parciales: ejercicio que se queda sin recibos y retirada de la póliza con sus partes. Regeneración en cascada sin repetir notas, republicación sin cambios, renombrado de cliente con sus documentos, evento fallido, retirada, bootstrap. Réplica: primera subida, segunda sin operaciones, borrados y cambios de tipo, fallos parciales, vault vacío, directorio sin `.obsidian/`, borrado masivo y `Forzar`; el worker replica al arrancar y tras publicar, y espacia los reintentos. |
| `internal/render` (`markdown_puro_test.go`) | Conversión: sin front matter ni etiquetas, wikilinks con alias (también `\|` en tablas), encabezados, embebidos de PDF e imagen, enlaces sin destino como texto, callouts, código intacto, escapes y codificación de rutas, portada; vallas largas o con texto, tildes, callouts anidados, tamaño de imagen, ancla de bloque, comentarios `%%`, `:` en el primer segmento. |
| `internal/render` (`paneles_test.go`, `bases_expr_test.go`) | Paneles: filtros del panel y de la vista, `and`/`or`, notas editadas excluidas, columnas con enlaces relativos y alias, `displayName`, orden descendente, agrupación con resumen por grupo y total, `Sum`/`Average`/`Checked`, `limit`, vista no tabla, escapes de celdas, avisos (YAML roto, filtro desconocido, expresión mal formada, función desconocida, sin vistas). Expresiones: propiedades, `file.*`, fechas y duraciones, aritmética, nulos, listas, métodos, fórmulas, errores de sintaxis y de evaluación; front matter. |
| `internal/app` (`markdown_puro_test.go`) | Exportación: borrado masivo y `Forzar`, `MARKDOWN_DIR` por enlace simbólico al vault, marca que no es fichero, `.obsidian` que no es carpeta; ficheros generados, panel `.base` convertido en nota con su tabla y en la portada, sin ocultos, segunda pasada sin escrituras, retirada con poda de carpetas, fichero que pasa a carpeta, réplica con la marca; directorio ajeno, anidado o vault sin `.obsidian/`. Paneles partidos (ADR 0009): índice y ficheros por mes y por compañía, índice DGSFP de ejercicios, otro día sin cambios solo reescribe `Paneles/Actualización.md`, un cobro solo reescribe su parte y el índice y borra el mes vacío. |
| `internal/platform` | `NEXTCLOUD_CANALES` (con `contactos` por defecto si hay `DB_DSN`). |
| `internal/render` (`vcard_test.go`) | Tarjetas: contactos con `pref`, grupos por tomador, `RELATED` con el tomador primero, persona jurídica, escapes, plegado a 75 octetos sin partir UTF-8, huella determinista que cambia con los datos, una línea por póliza en la nota. |
| `internal/app` (`contactos_test.go`) | Sincronización: alta, sin cambios no sube nada, sustitución en su `href`, borrado de personas que ya no están, tarjetas del usuario intactas, agenda vacía, borrado masivo y `Forzar`, fallo parcial. Cascada de fichas relacionadas (`publicador_test.go`). |
| `internal/adapters/nextcloud` (`carddav_test.go`) | Libreta contra un CardDAV falso: creación con `MKCOL` extendido y nombre visible, compartición de solo lectura, `REPORT`, `PUT` con `If-None-Match`, `DELETE`; rechaza `href` fuera de la libreta y nombres de libreta inválidos. |
| `internal/adapters/nextcloud` | Cliente WebDAV contra un Nextcloud falso (`httptest`, *hrefs* codificados como Sabre, solo `Depth` 0/1, `OC-Checksum`): nombres con caracteres especiales, carpeta anidada, réplica incremental, no toca lo que hay fuera de la carpeta, carpeta y rutas con `.`/`..` o vacías, URL con credenciales o sin esquema, no sigue redirecciones, credenciales incorrectas, mensaje de error. |
| `internal/adapters/postgres` (`TestPublicacionVault`, con BD) | Ingesta de los ficheros de prueba, publicación y comparación del vault con `testdata/vault/integracion.golden`; republicar sin cambios no cambia ficheros ni auditoría; renombrado de la tomadora. Agenda de contactos: una persona por interviniente, con contactos e intervenciones. |
