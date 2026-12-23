# ADR 0009 · Notas y paneles partidos para escribir solo lo que cambia

- **Estado:** aceptada e implementada (migración `000015_partes_nota`, `render/partes.go`, `render/paneles_partidos.go`, `render/ia_partes.go`)
- **Fecha:** 2026-12-23
- **Origen:** [propuesta de optimización de escrituras](../propuesta-optimizacion-escrituras.md). Se aceptan los puntos 3.1, 3.2, 3.3, 3.5, 3.6, 3.7, 3.8 y 3.9, y el 3.4 con la vista por compañía para conciliar con la liquidación. Se descarta el 3.10.
- **Modifica a:** [ADR 0002](0002-vault-obsidian.md) (una nota por agregado), [ADR 0004](0004-version-markdown-puro.md) (paneles «a fecha de la exportación») y [ADR 0006](0006-wiki-ia-local.md) (estructura de la wiki)
- **Afecta a:** tabla `documento`, publicador, versión Markdown puro, wiki IA, paneles fijos del vault y guías [obsidian-vault.md](../obsidian-vault.md), [markdown-puro.md](../markdown-puro.md), [ia-local.md](../ia-local.md), [publicador.md](../publicador.md) y [base-de-datos.md](../base-de-datos.md)

## Contexto

Cada canal escribe solo los ficheros cuyo contenido cambia, y Nextcloud y su cliente de escritorio sincronizan solo esos. Pero algunos ficheros juntaban datos que cambian a menudo con datos que no cambian nunca, y se reescribían enteros con cualquier cambio:

- la nota de póliza llevaba la tabla de **todos** sus recibos;
- la nota de siniestro, todos los objetos EIAC y mensajes recibidos;
- la nota de compañía, todas sus pólizas;
- en Markdown puro, los 31 paneles llevaban la fecha del día y cambiaban cada día (41 % de la exportación en la cartera de ejemplo antigua);
- los resúmenes de la wiki IA y los paneles de vencimientos, recibos por cobrar, siniestros e informes listaban toda la cartera.

## Decisión

1. **Notas parciales de un agregado.** La tabla `documento` gana la columna `parte` (`''` es la nota principal) y la clave única pasa a `(agregado, agregado_id, parte)`. El publicador escribe la nota principal y sus partes, y retira las partes que ya no corresponden (un ejercicio que se queda sin recibos). Retirar un agregado retira también todas sus partes. Cada nota parcial tiene su SHA-256, con la misma protección de ediciones que las demás.

   | Agregado | Parte | Nota |
   |---|---|---|
   | POLIZA | `recibos/<año>` | `…/<póliza>/Recibos/<año>/Recibos <año> <póliza>.md`: recibos del ejercicio y totales |
   | SINIESTRO | `movimiento/<n>` | `…/<siniestro>/Movimientos/<fecha> <siniestro> <n> <objeto>.md`: un objeto EIAC recibido |
   | SINIESTRO | `mensaje/<id>` | `…/<siniestro>/Tramitación/<fecha> <siniestro> <id>.md`: un mensaje con sus adjuntos |
   | COMPANIA | `ramo/<código>` | `Compañías/<compañía>/<compañía> - <ramo> (<código>).md`: pólizas del ramo |

   `<siniestro>` es el nombre de la nota del siniestro, que añade al número la referencia de la póliza: el número solo es único por compañía, y los enlaces de Obsidian van por nombre.

2. **Notas principales pequeñas** y `actualizado` calculado solo con lo que muestran:
   - la **póliza** lleva los recibos por cobrar (pendientes y devueltos), el último ejercicio con recibos entero y un resumen con enlace de cada ejercicio. No usa el reloj: el «último ejercicio» es el último con recibos. Su `actualizado` es el del recibo más reciente, porque el resumen por ejercicio (recuentos, pendientes y primas) depende de todos. Un cambio en un recibo de un año cerrado reescribe la nota de su ejercicio y la de la póliza (ligera), pero ya no la de los demás ejercicios;
   - el **siniestro**, sus datos, el último movimiento y un índice de mensajes y movimientos;
   - la **compañía** pasa a `Compañías/<compañía>/<compañía>.md`, con el resumen por ramo.
   - Las notas de recibo pasan a `Recibos/<año>/`. Los nombres no cambian, así que los wikilinks siguen valiendo.
3. **Markdown puro sin fecha.** Los paneles no llevan la fecha: va en `Paneles/Actualización.md`, que la portada enlaza. La portada lista los 20 últimos informes de ingesta, no todos.
4. **Paneles partidos en Markdown puro** (`render.PanelesPartidos`): la nota del panel es un índice con una fila por periodo o compañía (recuento y resúmenes), y cada fila es un fichero.

   | Panel | Vista | Ficheros |
   |---|---|---|
   | Vencimientos | Por vencimiento | `Paneles/Vencimientos/AAAA-MM.md`. «Próximos 60 días», que depende de hoy, solo en Obsidian |
   | Recibos pendientes | Pendientes / Devueltos | `Paneles/Recibos pendientes/AAAA-MM.md` y `Paneles/Recibos devueltos/AAAA-MM.md`, por mes de efecto |
   | Recibos pendientes | Por compañía | `Paneles/Recibos pendientes por compañía/<compañía>.md`, con prima, comisión y «liquidado», para conciliar con la liquidación |
   | Siniestros abiertos | Abiertos | `Paneles/Siniestros abiertos/AAAA.md`, por año de apertura |
   | Informes de ingesta | Ficheros EIAC | `Paneles/Informes de ingesta/AAAA-MM.md`, por mes de recepción |

   Los seis paneles DGSFP sin año son, en Markdown puro, un índice que enlaza el mismo panel de cada ejercicio (`DGSFP/<año>/…`), que ya está calculado. Sin fecha, los ejercicios cerrados no cambian.
5. **Vault: vistas nuevas en los `.base`.** Vencimientos lleva la condición de 60 días en su vista, no en el filtro del panel, y añade la vista «Por vencimiento». Recibos pendientes tiene las vistas Pendientes, Devueltos y Por compañía, esta agrupada con sumas de prima y comisión. Siniestros abiertos suma la reserva. `bootstrap-vault` sustituye un fichero fijo solo si es una versión anterior **sin editar** (`render.EstaticosAnteriores`). Si un usuario lo ha adaptado, lo deja como está.
6. **Wiki IA partida:**
   - `polizas/POL-x.md` lleva el resumen por ejercicio y los recibos por cobrar; los recibos de cada ejercicio van en `polizas/POL-x/recibos-AAAA.md`;
   - `companias/<DGS>.md` lleva el resumen por ramo; las pólizas de cada ramo van en `companias/<DGS>/<ramo>.md`;
   - `resumen/vencimientos.md`, `resumen/recibos-pendientes.md` y `resumen/siniestros.md` son índices con cifras, con un fichero por mes o año (`resumen/vencimientos/AAAA-MM.md`, `resumen/recibos-pendientes/AAAA-MM.md`, `resumen/recibos-devueltos/AAAA-MM.md`, `resumen/siniestros/AAAA.md`) y uno por compañía para la conciliación (`resumen/recibos-pendientes-por-compania/<DGS>.md`);
   - `AGENTS.md` explica la estructura.
7. **Medida:** los resúmenes y los registros de la versión Markdown y de la wiki IA dan `bytes_escritos`, y los de la réplica, `bytes_subidos`.

## Consecuencias

**Positivas**

- Un recibo nuevo o cobrado reescribe su nota, la de su ejercicio y la de su póliza. Ya no reescribe una tabla que crece sin límite. Los ejercicios cerrados, los movimientos de siniestro ya recibidos y los meses pasados no se vuelven a escribir ni a subir.
- Un día sin cambios en la cartera, la versión Markdown solo reescribe `Paneles/Actualización.md`.
- La vista por compañía de recibos por cobrar sirve para cruzar con la liquidación de cada compañía, en el vault, en Markdown puro y en la wiki IA.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| Al desplegar, cambian de ruta las notas de recibo, de compañía y de siniestro: la primera publicación mueve muchas, y la réplica puede pedir `-forzar` | La migración 000015 encola la republicación de recibos, pólizas, siniestros y compañías. El publicador retira las notas de la ruta anterior, conservando las editadas como copia. Si la réplica se detiene por borrado masivo, se repite una vez con `-forzar` ([despliegue.md](../despliegue.md)). |
| Más ficheros: hay una nota por ejercicio, movimiento, mensaje y ramo | Los ficheros son pequeños, y lo que se sincroniza es lo que cambia. |
| El nombre de un movimiento lleva la fecha de llegada del objeto EIAC | Esa fecha no cambia: un objeto idéntico no se vuelve a guardar. |
| Un `.base` adaptado por un usuario no recibe las vistas nuevas | Se conserva a propósito. Para adoptar las nuevas, se borra y se ejecuta `bootstrap-vault`. |
