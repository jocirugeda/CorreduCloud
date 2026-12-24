# Propuesta: menos reescrituras de ficheros grandes en los canales publicados

- **Estado:** decidida e implementada en el [ADR 0009](adr/0009-notas-partidas.md). Se aceptan 3.1, 3.2, 3.3, 3.5, 3.6, 3.7, 3.8 y 3.9, y el 3.4 con la vista por compañía para conciliar con la liquidación. Se descarta el 3.10. Este documento queda como estudio previo; la estructura vigente está en el ADR y en las guías.
- **Fecha:** 2026-12-23
- **Afecta a:** vault (`render/plantillas`, publicador), versión Markdown puro ([markdown-puro.md](markdown-puro.md)), wiki IA ([ia-local.md](ia-local.md)) y réplica en Nextcloud

## 1. Problema

Todos los canales escriben solo los ficheros cuyo contenido cambia: el publicador compara con `documento.sha256`, y el exportador y el replicador comparan con el SHA-1. El problema no es reescribir ficheros sin cambios. El problema es que **algunos ficheros son grandes, crecen sin límite y cambian casi siempre**. Cada cambio supone:

- reescribir el fichero entero en disco;
- subirlo entero a Nextcloud por WebDAV;
- una **versión** nueva en Nextcloud (limitada por `NC_RETENCION`);
- que cada cliente de escritorio lo **baje entero**. Esto pesa más desde el ADR 0008, que distribuye la wiki IA por sincronización.

### Medición (cartera de ejemplo: 39 clientes, 67 pólizas, 12 ficheros)

| Canal | Total | Ficheros grandes que cambian a menudo |
|---|---|---|
| Vault (`eiac`) | 504 notas | Nota de póliza (hasta 8 KB, con todos sus recibos), nota de compañía (hasta 5 KB, con todas sus pólizas). Los paneles son `.base` pequeños (62 KB en total) y no cambian. |
| Markdown puro (`markEiac`) | 3,4 MB | **31 paneles evaluados: 1,4 MB (41 %), hasta 105 KB cada uno, que cambian todos cada día** porque llevan la fecha de los datos en el aviso. También `Inicio.md`, que lista todos los informes de ingesta. |
| Wiki IA (`ia-local`) | 148 ficheros | `resumen/vencimientos.md` (14 KB), `resumen/recibos-pendientes.md`, `companias/*.md` (todas las pólizas de la compañía), `polizas/POL-*.md` (todos sus recibos) |

Los tamaños crecen de forma lineal con la cartera. Por ejemplo, «Volumen por entidad» ocupa 105 KB con 67 pólizas. **Estimación** para una correduría de 5.000 pólizas: unos 7 MB por panel y unos 100 MB de paneles. Todo ello se subiría, se versionaría y se bajaría cada día, aunque no hubiese llegado ningún fichero.

## 2. Principios

1. **Contenido estable.** Un fichero solo cambia si cambian sus datos. Nada de fecha u hora de generación dentro del contenido.
2. **Partición por una clave que no cambia**, normalmente la fecha de efecto (año o mes). Un periodo cerrado queda congelado: solo se reescribe si llega un dato de ese periodo, como un extorno o una corrección.
3. **Objetos inmutables en su propio fichero, y solo se añaden.** Lo que llega una vez y no cambia (un objeto EIAC, un mensaje de siniestro, un informe de ingesta) va en un fichero propio. La nota que lo agrupa solo lleva un índice.
4. **Índices pequeños.** La nota «padre» resume y enlaza; el detalle va en ficheros por periodo o por estado.
5. **Tope de tamaño.** Si un fichero supera unas N filas (propuesta: 500), se pagina (`… (2).md`), para que ningún fichero crezca sin límite.
6. **Medir.** Cada pasada registra en el log los bytes escritos y subidos de cada canal (hoy solo registra el número de ficheros).

## 3. Propuestas por caso

Prioridad: **A**, mucho efecto y poco coste; **B**, efecto medio o coste medio; **C**, cuando la cartera lo pida.

### 3.1 Paneles evaluados de Markdown puro: quitar la fecha (A)

- **Hoy:** cada panel dice «convertido a tablas con los datos del 2026-12-23». Los 31 cambian cada día.
- **Propuesta:** la fecha de la foto va en un único fichero pequeño, `Paneles/Actualización.md`, y en `Inicio.md`. Los paneles que no dependen de `today()` dejan de cambiar si no cambian sus datos.
- **Paneles que siguen cambiando cada día por diseño:** los que filtran con `today()` (Vencimientos a 60 días, Nueva producción). Para ellos, ver §3.2.
- **Efecto:** la mayor parte de los 1,4 MB diarios desaparece desde el primer día. Es el cambio más barato: el aviso de `render.PanelMarkdown` y su golden.

### 3.2 Vencimientos: un fichero por mes (A)

- **Hoy:** un listado con una ventana móvil de 60 días (en el vault, en Markdown puro y en la wiki IA). Al moverse la ventana, cambia el fichero entero.
- **Propuesta:**
  - un fichero por mes de vencimiento, `Paneles/Vencimientos/2027-01.md` (y en la wiki IA, `resumen/vencimientos/2027-01.md`);
  - un índice pequeño con los próximos meses y su recuento;
  - cada fichero de mes cambia solo si cambia una póliza que vence ese mes; los meses pasados se congelan.
- **Vault:** el `.base` sigue igual (es dinámico y no pesa). Se pueden añadir vistas por mes.

### 3.3 Recibos de cada póliza: separarlos por años (A)

- **Hoy:** la nota de póliza (vault, Markdown puro y `polizas/POL-*.md` de la wiki IA) lleva la tabla de **todos** sus recibos. Cada recibo nuevo o cada cambio de estado reescribe la póliza, que crece un recibo por periodo (12 al año en mensuales). Las notas de recibo están todas en `Recibos/`.
- **Propuesta:**
  - las notas de recibo pasan a `Recibos/<AAAA>/…`, por el año de efecto. El nombre ya empieza por `AAAA-MM`, así que sigue siendo único;
  - un índice por año, `Recibos/<AAAA>/Recibos <AAAA> <póliza>.md`, con la tabla de ese año y sus totales. Los años cerrados se congelan;
  - la nota de póliza deja la tabla completa y lleva solo los recibos **pendientes o devueltos**, el **ejercicio en curso** y enlaces a los años anteriores;
  - en el vault, la tabla puede ser un `.base` incrustado y filtrado por la póliza. Obsidian la calcula sin reescribir la nota;
  - en la wiki IA: `polizas/POL-x.md` con un resumen y `polizas/POL-x/recibos-AAAA.md`.
- **Efecto:**
  - la póliza deja de crecer;
  - un cambio en un recibo de otro año ya no la toca;
  - los años cerrados no se vuelven a subir.

### 3.4 Recibos pendientes y devueltos: por mes de efecto y por compañía (B)

- **Hoy:** un listado de toda la cartera (`Recibos pendientes`, 12 KB en el ejemplo, y `resumen/recibos-pendientes.md` en la wiki IA). Cambia con cualquier cobro o devolución.
- **Propuesta:**
  - un fichero por mes de efecto, `Paneles/Recibos pendientes/2026-12.md`, más un índice con los recuentos y los importes por mes;
  - los **devueltos** en su propio fichero, `Paneles/Recibos devueltos/<AAAA-MM>.md`, porque se gestionan aparte (reclamar al cliente o anular);
  - opcional: una vista por compañía, útil para la conciliación con la liquidación.
- **Efecto:** un cobro solo reescribe el fichero de su mes, no todo el listado.

### 3.5 Siniestros abiertos: por estado y año de apertura (B)

- **Hoy:** un panel con todos los abiertos. Es pequeño en el ejemplo, pero en una cartera real cambia con cada movimiento de cualquier siniestro.
- **Propuesta:**
  - `Paneles/Siniestros abiertos/<AAAA>.md` por año de apertura, más un índice;
  - los cerrados no aparecen. Si se quiere un histórico, `Siniestros cerrados/<AAAA>.md`, que se congela.

### 3.6 Nota de siniestro: cada objeto y mensaje en su propio fichero (B)

- **Hoy:** la nota del siniestro acumula los `Datos EIAC` de **todos** los objetos recibidos y todos los mensajes de tramitación. Crece y se reescribe entera con cada movimiento.
- **Propuesta:**
  - `Siniestros/<n>/Movimientos/<AAAA-MM-DD> <fichero>.md`, uno por objeto EIAC, que no cambia una vez escrito;
  - `Siniestros/<n>/Tramitación/<AAAA-MM-DD> <id mensaje>.md`, uno por mensaje V07.1, con sus adjuntos;
  - la nota del siniestro queda con el estado, los importes, el último movimiento y un índice cronológico de enlaces;
  - cada movimiento nuevo crea un fichero pequeño y solo toca el índice.

### 3.7 Nota de compañía: partir por ramo (B)

- **Hoy:** `Compañías/<Nombre>.md` lista **todas** las pólizas de la compañía. Se reescribe con cada evento de cualquiera de ellas. Con miles de pólizas por compañía, es el fichero más grande del vault.
- **Propuesta:**
  - `Compañías/<Nombre> (<DGS>)/<Nombre> (<DGS>).md` como nota de carpeta, con el resumen por ramo, que es pequeño;
  - `Compañías/<Nombre> (<DGS>)/<ramo>.md` con las pólizas de cada ramo. Si un ramo es muy grande, también por año de efecto inicial;
  - lo mismo en `companias/*.md` de la wiki IA.

### 3.8 Portada e informes de ingesta: índice por mes (B)

- **Hoy:** `Inicio.md` (Markdown puro) lista **todos** los informes de ingesta, uno por fichero recibido, sin límite. Cambia con cada fichero.
- **Propuesta:**
  - `_EIAC/Informes/<AAAA-MM>.md` como índice por mes, que se congela al acabar el mes;
  - la portada enlaza los meses y los 20 últimos informes;
  - lo mismo en el panel `Informes de ingesta`.

### 3.9 Paneles DGSFP: ejercicios cerrados congelados (C)

- Los paneles por ejercicio (`DGSFP/<AAAA>/`) ya están partidos. Con §3.1 (sin fecha), los ejercicios cerrados dejan de cambiar solos.
- Los seis paneles sin año (`DGSFP/Volumen por entidad.md`…) repiten todos los ejercicios en una sola nota. En Markdown puro, la propuesta es que sean un índice que enlace los ejercicios, no una tabla con todo.

### 3.10 Ficha del cliente (C)

- Es pequeña: sus pólizas, sus recibos pendientes y sus siniestros abiertos. Solo crece en clientes con muchas pólizas, como flotas o colectivos.
- Se aplica el tope de tamaño del §2.5, con los pendientes y abiertos por año si se supera.

## 4. Resumen

| # | Caso | Canales | Prioridad | Coste | Efecto |
|---|---|---|---|---|---|
| 3.1 | Paneles sin fecha en el contenido | Markdown puro | A | Bajo | Evita reescribir y subir cada día la mayor parte de los paneles (41 % del canal) |
| 3.2 | Vencimientos por mes | Markdown puro, wiki IA | A | Medio | La ventana móvil no reescribe todo el listado |
| 3.3 | Recibos de la póliza por años | Los tres | A | Medio-alto (cambia rutas) | La póliza deja de crecer; los años cerrados se congelan |
| 3.4 | Pendientes y devueltos por mes | Markdown puro, wiki IA | B | Medio | Un cobro toca un mes, no todo el listado |
| 3.5 | Siniestros abiertos por año | Markdown puro, wiki IA | B | Bajo | Listados acotados |
| 3.6 | Siniestro: movimientos y mensajes en su propio fichero | Vault, Markdown puro | B | Medio | La nota deja de crecer; lo nuevo es un fichero pequeño |
| 3.7 | Compañía por ramo | Los tres | B | Medio | Divide el fichero más grande del vault |
| 3.8 | Informes de ingesta por mes | Markdown puro, vault | B | Bajo | La portada deja de crecer |
| 3.9 | DGSFP: ejercicios cerrados congelados | Markdown puro | C | Bajo, tras 3.1 | Los ejercicios cerrados no se vuelven a subir |
| 3.10 | Tope de tamaño en la ficha del cliente | Los tres | C | Bajo | Protección para clientes grandes |

**Orden propuesto:**

1. **3.1** y la **métrica de bytes** (§2.6), en una PR pequeña. Dan la línea base y el ahorro mayor.
2. **3.2** y **3.3**: el caso que se planteó (recibos por años) y el otro listado con ventana móvil.
3. **3.4** a **3.8**, según lo que muestre la métrica con datos reales.

## 5. Riesgos y compatibilidad

| Riesgo | Mitigación |
|---|---|
| Cambian rutas (recibos a `Recibos/AAAA/`, compañías a carpetas). El primer despliegue borra y crea muchos ficheros, y el replicador o el exportador se paran ante el borrado masivo | Un despliegue con `-forzar`, documentado en la PR. Los wikilinks son por nombre y no se rompen en Obsidian; los enlaces guardados a URLs de `markEiac` sí cambian. |
| El publicador mueve notas con `vault_carpeta` y `documento`; hay que mover los recibos que ya existen | Migración de datos que recalcule la carpeta de los recibos y los encole (como `EncolarDependientesPoliza`). |
| Más ficheros: más entradas en `PROPFIND` y en el árbol de Markdown Wiki | Son ficheros pequeños, y el replicador ya lista el árbol entero en cada pasada. Hay que medirlo con la métrica. |
| La wiki IA cambia de estructura y el `AGENTS.md` debe explicarla | Se actualizan `AGENTS.md`, `INDICE.md` y los goldens en la misma PR. |
| Los goldens de `render` cambian mucho | Se regeneran con `go test ./internal/render -update` y se revisa el diff por bloques. |

## 6. Decisión

Decidida el 2026-12-23 (ADR 0009):

- **Aceptados:** 3.1, 3.2, 3.3, 3.5, 3.6, 3.7, 3.8 y 3.9, con la métrica de bytes del §2.6.
- **3.4, con la vista por compañía:** además de los ficheros por mes de pendientes y devueltos, hay un fichero de recibos por cobrar por compañía, con prima, comisión y si está liquidado, para conciliar con la liquidación. Está en el vault (vista agrupada del `.base`), en Markdown puro y en la wiki IA.
- **Descartado:** 3.10 (ficha del cliente).
- **Nota de póliza:** lleva los pendientes y devueltos, el último ejercicio con recibos entero y el resumen con enlaces de los demás. «Último ejercicio con recibos» en vez de «ejercicio en curso», para no depender del reloj.
- **Paginación por tamaño (§2.5):** no se implementa. Con la partición por periodo, los ficheros de la cartera de ejemplo (100 clientes, 400 pólizas) quedan muy por debajo de 500 filas.
