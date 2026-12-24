# Vault de Obsidian: diseño y necesidades

Qué genera el **publicador** (PENDIENTES 3.7, ticket CC-21) y el subcomando `bootstrap-vault`, y qué queda por decidir. La copia en Markdown puro que se publica en Nextcloud (`markEiac`) tiene la misma estructura con algunas diferencias: [markdown-puro.md](markdown-puro.md). Cómo funciona el publicador (worker, escritura, renombrados) está en [publicador.md](publicador.md). La decisión de arquitectura está en el [ADR 0002](adr/0002-vault-obsidian.md).

El back-end escribe en `VAULT_DIR`, un único vault que incluye también los datos de salud (6.2). **Cómo llega el vault a los equipos de la correduría y el cifrado de esos equipos quedan fuera de alcance** (6.1 y 6.3). Los puestos usan **Obsidian 1.15** (6.4).

---

## 1. Estructura

```
$VAULT_DIR/
├── Inicio.md                                    ← portada: enlaces a paneles e informes
├── Paneles/
│   ├── Vencimientos.base                        ← vigentes: próximos 60 días y todas por vencimiento
│   ├── Nueva producción.base                    ← pólizas en su primer año
│   ├── Recibos pendientes.base                  ← pendientes, devueltos y por compañía (conciliación)
│   ├── Siniestros abiertos.base
│   ├── Clientes.base                            ← sustituye a la libreta de contactos
│   ├── Informes de ingesta.base
│   └── DGSFP/                                   ← declaración anual de mediadores (§ 4.1)
│       ├── Volumen por entidad.base
│       ├── Pólizas por entidad.base
│       ├── Distribución de cartera.base
│       ├── Pólizas colectivas.base
│       ├── Cartera por ramo.base
│       ├── Distribución territorial.base
│       └── 2025/                                ← un juego por ejercicio con recibos (§ 4.1)
│           ├── DGSFP 2025.md                    ← índice del ejercicio
│           └── Volumen por entidad 2025.base …  ← los seis paneles, con el año fijo
├── Compañías/
│   └── MAPFRE ESPAÑA (C0058)/
│       ├── MAPFRE ESPAÑA (C0058).md             ← resumen por ramos (nota de carpeta)
│       └── MAPFRE ESPAÑA (C0058) - Automóviles (0201).md   ← pólizas del ramo (ADR 0009)
├── Clientes/
│   └── 12345678Z - GARCÍA LÓPEZ, MARÍA/
│       ├── 12345678Z - GARCÍA LÓPEZ, MARÍA.md   ← ficha 360º (nota de carpeta)
│       ├── Pólizas/
│       │   └── MAPFRE-0960123456 (auto)/
│       │       ├── MAPFRE-0960123456 (auto).md
│       │       ├── Recibos/
│       │       │   └── 2026/                    ← por año de efecto (ADR 0009)
│       │       │       ├── Recibos 2026 MAPFRE-0960123456 (auto).md   ← tabla y totales del ejercicio
│       │       │       └── 2026-01 MAPFRE-0960123456 R00123.md
│       │       └── Documentos/                  ← usuarios: condicionados, suplementos
│       ├── Siniestros/
│       │   └── 2026-0042 MAPFRE-0960123456/
│       │       ├── 2026-0042 MAPFRE-0960123456.md       ← datos, último movimiento e índices
│       │       ├── Movimientos/                         ← un objeto EIAC recibido por nota
│       │       │   └── 2026-11-16 2026-0042 001 Siniestro.md
│       │       └── Tramitación/                         ← un mensaje V07.1 por nota
│       │           └── 2026-11-18 2026-0042 M-0001.md
│       └── Documentación/                       ← usuarios: DNI, correos, otros
├── _EIAC/
│   ├── Informes/
│   │   └── 2026-12-06 polizas_autos.xml (b019df1d).md   ← con el inicio del SHA-256
│   └── Adjuntos/                                ← adjuntos de los mensajes de siniestro (V07.1)
│       └── C0058-2026-0042/
│           └── 2026-11-18 C0058 M-0001 parte_amistoso.pdf
└── .obsidian/                                   ← configuración mínima (solo si no existe)
```

| Regla | Detalle |
|---|---|
| Nombres únicos | Cada nota generada tiene un nombre único en todo el vault, para que los wikilinks, el selector rápido y el grafo no sean ambiguos. |
| Nota de carpeta | La nota principal de cada carpeta se llama como la carpeta (convención del plugin *Folder notes*; sin él funciona igual). |
| Póliza en el tomador | La carpeta de la póliza vive en la del **tomador**. Asegurados, conductores y beneficiarios la ven enlazada desde su ficha. |
| Nombres | Cliente: `<documento> - <APELLIDOS, NOMBRE>` (razón social en las personas jurídicas). Póliza: `<compañía>-<número> (<ramo>)`, con la compañía y el ramo de su etiqueta (`compania/MAPFRE` → `MAPFRE`, `ramo/auto` → `auto`). Recibo: `<AAAA-MM de efecto> <compañía>-<número de póliza> <número de recibo>`, en `Recibos/<AAAA>/`. Recibos de un ejercicio: `Recibos <AAAA> <póliza>`. Siniestro: `<número> <compañía>-<número de póliza>`; sus movimientos, `<AAAA-MM-DD de llegada> <número> <orden> <objeto>`, y sus mensajes, `<AAAA-MM-DD> <número> <id del mensaje>`. Ramo de una compañía: `<compañía> (<DGS>) - <ramo> (<código>)`. Informe: `<AAAA-MM-DD> <fichero> (<8 primeros del SHA-256>)`. Se calculan en `internal/render/nombres.go`. |
| Colectivas | El certificado se añade al nombre: `MAPFRE-0960123456-0007 (vida)` (PENDIENTES 2.2). |
| Orden | Recibos con prefijo `AAAA-MM`, para que se ordenen cronológicamente. |
| Zonas de usuario | `Documentos/` y `Documentación/` se crean vacías y no se tocan nunca (se mueven con su carpeta si esta se renombra). Una nota generada que un usuario edita se conserva como `… (editado AAAA-MM-DD).md`; los paneles excluyen esas copias. |
| Saneamiento | Sin `/ \ : * ? " < > \| # ^ [ ]` (se cambian por `-`), sin puntos ni espacios en los extremos, como mucho 120 caracteres por segmento (`.md` incluido); la ruta final debe quedar dentro de `VAULT_DIR`. |

## 2. Propiedades por tipo de nota

Todas las notas generadas llevan `tipo`, `id` (UUID de la BD), `actualizado` (fecha y hora de la última modificación de los datos que muestra, no de la publicación: así republicar sin cambios no reescribe la nota) y `tags`. Los enlaces van como wikilinks entre comillas, que es como Obsidian los reconoce en las propiedades. Las propiedades vacías quedan sin valor (nulas). Las plantillas están en `internal/render/plantillas/` y hay un ejemplo de cada tipo en `testdata/vault/`.

**Póliza** (ejemplo):

```markdown
---
tipo: poliza
id: 3f1c…
cliente: "[[12345678Z - GARCÍA LÓPEZ, MARÍA]]"
compania: MAPFRE ESPAÑA
ramo: Responsabilidad civil en vehículos terrestres automóviles
numero_poliza: "0960123456"
certificado: ""
estado: VIGENTE
fecha_efecto: 2026-03-01
fecha_efecto_inicial: 2026-03-01
nueva_produccion: true
fecha_vencimiento: 2027-03-01
forma_pago: ANUAL
prima_total: 412.50
datos_salud: false
actualizado: 2026-12-06T10:15:00+01:00
tags:
  - compania/MAPFRE
  - ramo/auto
  - estado/vigente
  - tipo_doc/ficha
---

# MAPFRE-0960123456 (auto)

> [!warning] Nota generada automáticamente desde CorreduCloud. No editar: los cambios se pierden en la próxima publicación.

Tomador: [[12345678Z - GARCÍA LÓPEZ, MARÍA]]
…
```

| Tipo | Propiedades propias |
|---|---|
| `cliente` | `documento`, `tipo_documento`, `tipo_persona` (`fisica` / `juridica`), `nombre`, `fecha_nacimiento`, `email`, `telefono`, `direccion` (principales), `telefonos` y `emails` (todos), `relacionados` (enlaces a las personas con las que comparte pólizas, tomadores primero), `polizas` (lista de enlaces). En el cuerpo: «Contactos» (todos los teléfonos, emails y domicilios del documento, con el principal marcado: el que consta cuando es tomador) y «Personas relacionadas» (relación, pólizas compartidas, teléfono y email; el tomador es el contacto principal), pólizas con su rol, recibos pendientes y siniestros abiertos de las que es tomador. En Nextcloud, las mismas personas forman la agenda CardDAV ([ADR 0005](adr/0005-agenda-carddav.md)) |
| `compania` | `compania`, `compania_dgs`, `num_polizas`, `polizas_vigentes`, `prima_vigente` (suma de la prima total de las vigentes), `ramos` (lista). Nota `Compañías/<Nombre> (<DGS>)/<Nombre> (<DGS>).md`, una por compañía con pólizas. En el cuerpo: resumen por ramo (pólizas, vigentes, prima vigente y total), con enlace a la nota de cada ramo |
| `compania_ramo` | `compania`, `compania_nota`, `compania_dgs`, `ramo`, `ramo_codigo`, `num_polizas`, `polizas_vigentes`, `prima_vigente`. Nota por ramo en la carpeta de la compañía, con sus pólizas (enlace), tomador (enlace), estado, efecto, vencimiento y prima. Un cambio en una póliza solo reescribe la de su ramo (ADR 0009) |
| `poliza` | las del ejemplo, más `compania_nota` (enlace a la nota de la compañía; también en recibos y siniestros, y el nombre de la compañía enlaza a ella en el cuerpo de las pólizas y en la tabla de pólizas de la ficha), `compania_dgs`, `producto`, `grupo_ramo` (`Vida` / `No Vida`, por el primer dígito de la clave de ramo), `tipo_persona` (la del tomador) y `colectiva` (casilla: tiene certificado). `fecha_efecto` es el periodo en curso y `fecha_efecto_inicial`, el primer efecto; `nueva_produccion` (casilla) indica si sigue en su primer año, y entonces lleva además la etiqueta `estado/nueva_produccion`. En el cuerpo: intervinientes, un resumen de recibos por ejercicio (con enlace a su nota), los recibos pendientes o devueltos de cualquier año, el último ejercicio con recibos entero, y los siniestros |
| `recibos_ejercicio` | `poliza`, `cliente`, `compania`, `compania_nota`, `ejercicio`, `num_recibos`, `recibos_pendientes`, `prima_total`, `comision`. Una nota por póliza y año de efecto, en `Recibos/<AAAA>/`, con la tabla de sus recibos y los totales. Su `actualizado` es el de sus recibos: un ejercicio cerrado no se vuelve a escribir |
| `recibo` | `poliza` (enlace), `cliente` (enlace al tomador), `compania`, `ramo`, `grupo_ramo`, `tipo_persona` (la del tomador), `ccaa` (comunidad autónoma del domicilio del tomador, con su código INE: `13 Comunidad de Madrid`, o `Extranjero`), `nueva_produccion` (el efecto del recibo es anterior a la primera renovación de la póliza; a diferencia de la de la póliza, no cambia al renovarse), `numero_recibo`, `tipo_recibo` (clase EIAC; `tipo` es el tipo de nota), `estado`, `fecha_efecto`, `fecha_vencimiento`, `prima_neta`, `impuestos`, `prima_total`, `comision`, `liquidado_cia`, `fecha_liquidacion`, `retenido_cia` |
| `siniestro` | `poliza` (enlace), `cliente` (enlace al tomador), `compania`, `numero_siniestro`, `estado`, `fecha_ocurrencia`, `fecha_apertura`, `fecha_cierre`, `importe_reserva`, `importe_pagado`. En el cuerpo, el último movimiento y dos índices con enlace: los mensajes de tramitación y los objetos EIAC recibidos |
| `siniestro_movimiento` | `siniestro`, `poliza`, `numero_siniestro`, `orden`, `objeto`, `fichero`, `recibido`. Una nota por objeto EIAC recibido (`<Siniestro>` o `<Mensaje>`), en `Movimientos/`, con su `Datos EIAC`. No cambia una vez escrita |
| `siniestro_mensaje` | `siniestro`, `poliza`, `numero_siniestro`, `id_mensaje`, `fecha`, `titulo`, `entidad`, `origen`. Un mensaje de tramitación (`nota_siniestro`) por nota, en `Tramitación/`, en un *callout* con sus adjuntos incrustados (`![[2026-11-18 C0058 M-0001 parte_amistoso.pdf]]`) |
| `informe_ingesta` | `fichero`, `sha256`, `version_eiac`, `tipo_mensaje`, `compania_dgs`, `estado`, `registros_total`, `registros_ok`, `recibido`, `procesado`. En el cuerpo, las incidencias |

Fechas en ISO (`AAAA-MM-DD`) e importes como número, para que Bases pueda filtrar y ordenar. `bootstrap-vault` declara sus tipos en `.obsidian/types.json` (fecha, número, casilla).

### 2.1 Datos EIAC

Las notas de póliza, recibo y siniestro terminan con la sección **`## Datos EIAC`**, que vuelca el objeto EIAC completo tal como lo envió la compañía: **todos** sus bloques y campos, también los que el modelo unificado no interpreta (vehículo, coberturas, capitales, beneficiarios, forma de pago, datos de la colectiva…). Así no queda nada del fichero sin publicar.

- La ingesta guarda el árbol de elementos de cada `<Poliza>`, `<Recibo>`, `<Siniestro>` y `<Mensaje>` en `objeto_eiac` (`eiac.DecodificarObjeto` lee cada objeto una sola vez y lo devuelve decodificado y como árbol).
- La estructura sigue la del esquema, con los nombres de sus elementos. Los campos (elementos hoja) de cada bloque van en una tabla *Campo | Valor*; cada bloque hijo es un encabezado un nivel por debajo de su padre (`### DatosPoliza`, `#### DatosRamo`…), y los que se repiten llevan su posición (`#### Riesgo 1`, `#### Riesgo 2`). Los encabezados se pueden plegar en Obsidian.
- Markdown no tiene encabezados por debajo del nivel 6: a partir de ahí el bloque se vuelca en una sola tabla con la ruta de cada campo (`Conductor 1 › DatosConductor › Nombre`).
- Los valores se muestran tal cual llegan (claves EIAC sin traducir, fechas `AAAA-MM-DDThh:mm:ss`), con los caracteres que Obsidian interpretaría (enlaces, etiquetas, HTML, tablas, fórmulas) escapados y los saltos de línea como `<br>`.
- **Póliza y recibo** muestran el **último objeto recibido**, que es una foto completa. **Siniestro**: cada objeto que ha llegado (el `<Siniestro>` de cada fichero distinto y sus `<Mensaje>` V07.1) tiene su nota en `Movimientos/`, numerada por orden de llegada, porque cada uno puede traer movimientos y pagos distintos. La nota del siniestro solo los enlaza (ADR 0009).
- Encima de cada objeto se indica el fichero en que llegó y cuándo. Un objeto idéntico al último no cambia la nota; uno distinto, aunque los datos del modelo no cambien (por ejemplo, el mismo contenido en V06 y en V07.1, que dan forma distinta a `CodigoEntidad`), sí la republica.
- Las pólizas y recibos ingeridos antes de la migración `000013` no tienen objeto guardado: la sección aparece cuando vuelve a llegar el objeto (renovación, cartera, reingesta del fichero con otro nombre).
- La sección incluye datos personales y bancarios (IBAN, documentos de asegurados y beneficiarios) y, en los ramos con `datos_salud`, lo que la compañía envíe de salud: aplican las decisiones 6.1 a 6.3 sobre distribución y acceso al vault.

## 3. Etiquetas

Formato de Obsidian: anidadas con `/`, sin espacios ni `:`. Están en la tabla `etiqueta` (semilla `db/seed/03_etiquetas.sql`; `compania.etiqueta` y `ramo.etiqueta` para las de catálogo).

| Categoría | Ejemplos |
|---|---|
| `COMPANIA` | `compania/MAPFRE`, `compania/MUTUA_MADRILEÑA` |
| `RAMO` | `ramo/auto`, `ramo/salud`, `ramo/multirriesgo`, `ramo/vida` |
| `ESTADO` | Póliza: `estado/vigente`, `estado/anulada`… Recibo: `estado/pendiente_cobro`, `estado/devuelto`, `estado/cobrado`, `estado/anulado`. Siniestro: `estado/siniestro_abierto` (también en trámite), `estado/siniestro_cerrado`, `estado/siniestro_rechazado` |
| `ANIO` | `anio/2026` (efecto de la póliza o del recibo, ocurrencia del siniestro, recepción del fichero) |
| `TIPO_DOC` | `tipo_doc/ficha` (cliente, póliza, siniestro), `tipo_doc/recibo`, `tipo_doc/informe` |

Cada nota lleva las de su compañía, ramo, estado, año y tipo; la ficha del cliente, las compañías y ramos de sus pólizas. El publicador las registra en `documento_etiqueta` y crea en `etiqueta` las que falten.

Al estar anidadas, el panel de etiquetas de Obsidian las agrupa (`compania` → `MAPFRE`, `ALLIANZ`…) y una búsqueda por `#estado` encuentra todos los estados.

## 4. Paneles (Bases)

`bootstrap-vault` genera los ficheros `.base` de `Paneles/` (en `internal/render/estaticos/Paneles/`). Ejemplo de *Vencimientos* (rendimiento a verificar en la prueba de concepto, 6.5):

```yaml
filters:
  and:
    - tipo == "poliza"
    - estado == "VIGENTE"
    - '!file.name.contains("(editado ")'
views:
  - type: table
    name: Próximos 60 días
    filters:
      and:
        - fecha_vencimiento <= today() + "60d"
    order:
      - file.name
      - note.cliente
      - note.compania_nota
      - note.ramo
      - note.fecha_vencimiento
      - note.prima_total
    sort:
      - property: note.fecha_vencimiento
        direction: ASC
  - type: table
    name: Por vencimiento
    # … las mismas columnas, sin el filtro de 60 días y con la suma de primas
```

La condición que depende de hoy va en la vista, no en el filtro del panel: así la versión Markdown puro puede partir el panel por mes sin que cambie cada día (ADR 0009).

| Panel | Filtro | Sustituye a |
|---|---|---|
| Vencimientos | pólizas `VIGENTE`: vistas «Próximos 60 días» y «Por vencimiento» (todas, con la suma de primas) | calendario "Vencimientos" (CalDAV) y widget del *Dashboard* |
| Nueva producción | pólizas con `nueva_produccion` (primer año, hasta la primera renovación), por efecto inicial descendente | — |
| Recibos pendientes | recibos `PENDIENTE` o `DEVUELTO`: vistas «Pendientes» y «Devueltos» por fecha de efecto, y «Por compañía», agrupada con la suma de prima y comisión y la columna «liquidado», para conciliar con la liquidación de cada compañía | calendario "Recibos pendientes" (CalDAV) |
| Siniestros abiertos | siniestros `ABIERTO` o `EN_TRAMITE`, por fecha de apertura, con la suma de la reserva | widget "Siniestros abiertos" |
| Compañías | notas `tipo: compania` (las compañías con pólizas), con número de pólizas, vigentes, prima vigente y ramos | — |
| Clientes | notas `tipo: cliente`, con email y teléfono | libreta "Clientes" (en Nextcloud, la libreta CardDAV del canal `contactos`, ADR 0005) |
| Informes de ingesta | notas `tipo: informe_ingesta`, las más recientes primero | — |

### 4.1 Declaración anual a la DGSFP

`Paneles/DGSFP/` tiene un panel por cada módulo de la declaración anual de mediadores (`xsd/EsquemaAnualVinculados2025.xsd`, `DEC_ANUAL_DE_VINCULADOS`) que se puede obtener de los datos EIAC. Todos usan los recibos (o las pólizas) del **ejercicio anterior** (`today().year - 1`, el de la declaración; para otro ejercicio se cambia el filtro del `.base`), tienen una vista para personas físicas (PF, `tipo_persona == "fisica"`) y otra para jurídicas (PJ), y totalizan primas (`prima_total`) y comisiones (`comision`) con los resúmenes de Bases. Las primas son las de los recibos con efecto en el ejercicio y no anulados; los extornos restan porque llegan con importe negativo.

| Panel | Módulo y campos | Cómo se obtiene |
|---|---|---|
| Volumen por entidad | `D_MOD21_VOL_TOTAL_X_ENTIDAD`: `NVALPRIMASVT_PF/PJ`, `NVALPRIMASNP_PF/PJ`, `NVALCOMISION` | Recibos agrupados por compañía; vistas VT y NP (`nueva_produccion` del recibo) |
| Pólizas por entidad | `D_MOD21_VOL_TOTAL_X_ENTIDAD`: `NVALPOLIZASVT_PF/PJ`, `NVALPOLIZASNP_PF/PJ` | Pólizas por compañía, contadas con el resumen *Filled*. VT: alta (`fecha_efecto_inicial`) hasta el fin del ejercicio y vigentes hoy o con vencimiento posterior; es una aproximación, porque la nota no guarda la fecha de anulación. NP: efecto inicial en el ejercicio |
| Distribución de cartera | `D_MOD21_DISTRIBUCION_CARTERA`: primas y comisiones Vida / No Vida | Recibos agrupados por `grupo_ramo`. Vida riesgo y Vida ahorro (`VPI/VPA/VDI/VDA`, `NRATVIDAR/NRATVIDAA`) no se distinguen con la clave de ramo |
| Pólizas colectivas | `D_MOD21_POLIZAS_COLECTIVAS`: `NVALPOLIZASCOLEC`, `NVALNTOTASEGURADOS` | Pólizas vigentes con certificado, por compañía: colectivas = números de póliza distintos (*Unique*), asegurados = certificados (*Filled*); la media es el cociente |
| Cartera por ramo | `D_MOD22_23_DISTRIBUCION_CARTERA_RAMOS`: `NVALPRIMAS_PF/PJ`, `NVALCOMISIONES` | Recibos agrupados por `ramo` (la correspondencia con `NCODGRAMO/NCODRAMO/NCODDTRAMO` se hace al transcribir) |
| Distribución territorial | `D_MOD24_DISTRIBUCION_TERRITORIAL_CCAA`: `NCODCCAA`, `NVALPRIMAS_PF/PJ`, `NVALCOMISION` | Recibos agrupados por `ccaa`, que sale de la provincia del domicilio principal del tomador (o de las dos primeras cifras del código postal). La parte UE y terceros países (`_UE`, `_3P`) queda en el grupo `Extranjero` |

Los porcentajes (`NRAT…`) se calculan a partir de estos totales. **No se pueden obtener de EIAC**: los datos del mediador y su sociedad (`D_MOD00`, administradores, socios, vinculaciones con aseguradoras y redes, IBAN), los medios personales, sedes y sucursales (`D_MOD1`), la actividad externalizada (`D_MOD12`), el detalle de venta vinculada o combinada (`D_MOD21_DETALLE_VENTA`), el canal de distribución (`NCODDISTRIBUCION`, red propia o auxiliares, con o sin cobertura), los fondos de pensiones (`D_MOD25`) y la cuenta de resultados (`D_MOD3`).

**Paneles por ejercicio.** El publicador escribe además los mismos seis paneles con el año fijo en `Paneles/DGSFP/<año>/`, para cada año en que haya recibos (por su fecha de efecto). Funciona así:

- **Cuándo:** al publicar el primer recibo de ese año (`render.PanelesDGSFPAnio`).
- **Nombres:** el año en el nombre (`Volumen por entidad 2025.base`), porque los nombres de nota son únicos en el vault.
- **Índice:** una nota por ejercicio, `DGSFP <año>.md`, que enlaza los seis paneles.
- **Filtros:** `today().year - 1` pasa a ser el año. "Pólizas colectivas" cuenta las colectivas en vigor en el ejercicio con el criterio de las VT de "Pólizas por entidad": alta hasta su fin y vigentes hoy o con vencimiento posterior.
- **Escritura:** como los demás paneles, solo se escriben si no existen. Un panel editado se conserva y uno borrado vuelve con el siguiente recibo de ese año.
- **Vaults ya publicados:** reciben los paneles de un año cuando se publica algún recibo de ese año.
- **Fallos y erratas:** son un extra y nunca bloquean la publicación.
  - Si no se pueden escribir, se registra un aviso y el recibo, su póliza y las fichas se publican igual; se reintenta con el siguiente recibo de ese año.
  - Un año fuera de 1990…(año actual + 1), que sería una errata en la fecha de efecto, no crea carpetas.
- **Markdown puro:** la exportación los convierte como el resto de paneles (`Paneles/DGSFP/<año>/*.md`), y los seis paneles sin año son un índice que enlaza los de cada ejercicio ([markdown-puro.md](markdown-puro.md), ADR 0009).

Las propiedades `ccaa`, `tipo_persona` y `grupo_ramo` de un recibo se calculan al publicarlo: si cambia el domicilio del tomador, el recibo se actualiza la próxima vez que se publique.

## 5. `bootstrap-vault`

Idempotente; no sobrescribe nada que un usuario haya editado.

1. Crea `VAULT_DIR` con `Clientes/`, `Paneles/`, `_EIAC/Informes/` y `_EIAC/Adjuntos/`.
2. Escribe `Inicio.md` y los paneles `.base` que falten. Un fichero fijo que es una versión anterior **sin editar** (su SHA-256 está en `render.EstaticosAnteriores`) se sustituye por la actual: así un vault existente recibe las vistas nuevas de la [ADR 0009](adr/0009-notas-partidas.md). Uno editado se deja como está; para adoptar la versión nueva, se borra y se vuelve a ejecutar.
3. Si no existe `.obsidian/`, escribe una configuración mínima: plugins principales *Bases*, *Propiedades*, *Etiquetas*, *Enlaces entrantes* y *Grafo* activados (`core-plugins.json`); enlaces nuevos como wikilinks por nombre más corto y sin actualización automática de enlaces al renombrar (`app.json`); tipos de las propiedades (`types.json`).
4. Comprueba que el proceso puede escribir y renombrar dentro del vault.

## 6. Necesidades y puntos abiertos

Cada fila indica quién debería aportarla y la propuesta por defecto. Marca con ✅ al cerrarla.

| # | Necesidad | Quién | Propuesta por defecto |
|---|---|---|---|
| 6.1 | ✅ **Distribución del vault** a los puestos (Git, Syncthing, Obsidian Sync, carpeta de red) y su control de acceso | Negocio / Sistemas | **Decidido:** fuera de alcance; el back-end solo escribe en `VAULT_DIR` |
| 6.2 | ✅ **Datos de salud** (RGPD art. 9): vault separado o ninguna restricción adicional | DPD | **Decidido:** los datos de salud van **en el mismo vault**. Se elimina `VAULT_SALUD_DIR`; las pólizas de ramos con `datos_salud` siguen marcadas con esa propiedad. Quien tenga el vault ve también esos datos: su control de acceso depende de la distribución (6.1) |
| 6.3 | ✅ **Cifrado de los equipos** que tengan una copia del vault | DPD / Sistemas | **Decidido:** fuera de alcance |
| 6.4 | ✅ Versión mínima de Obsidian (Bases es un plugin principal desde la 1.9) | Desarrollo | **Decidido:** Obsidian 1.15, la versión instalada en los puestos |
| 6.5 | Sintaxis y rendimiento de los filtros de Bases con fechas relativas, con el volumen de una cartera real | Desarrollo (prueba) | Vault sintético de 10 000 clientes generado desde `testdata/` |
| 6.6 | Comportamiento de Obsidian cuando el back-end renombra una carpeta con el vault abierto | Desarrollo (prueba) | Implementado: `os.Rename` y regeneración de las notas que enlazan, con `alwaysUpdateLinks: false` ([publicador.md](publicador.md#carpetas-y-renombrados)). Falta verlo con Obsidian abierto |
| 6.7 | ✅ Avisos de vencimiento fuera de Obsidian (las alarmas de calendario se pierden) | Negocio | **Decidido:** fuera de alcance; queda el panel de vencimientos |
| 6.8 | Patrón de nombres definitivo de cliente, póliza, recibo y siniestro | Negocio | El de la sección 1 (implementado) |
| 6.9 | Clientes fusionados (`fusionado_en`) | Negocio | Mover los documentos a la carpeta del cliente destino y dejar una nota de redirección con enlace. Hoy el publicador trata al cliente fusionado como uno más |
| 6.10 | Retención de los ficheros EIAC originales en `EIAC_INBOX/procesados` | DPD | 5 años y después borrado |
| 6.11 | Copia de seguridad del vault: las notas generadas se regeneran desde la BD, pero `Documentos/` y `Documentación/` no | Sistemas | `restic` diario del vault junto con PostgreSQL |

## Siguiente paso

1. ✅ 6.1 a 6.3 cerrados (distribución y cifrado fuera de alcance; datos de salud en el mismo vault).
2. ✅ 6.4 (Obsidian 1.15) y 6.7 (avisos fuera de alcance) cerrados.
3. ✅ Publicador y `bootstrap-vault` implementados ([publicador.md](publicador.md)).
4. Prueba de concepto con Obsidian 1.15 (6.5 y 6.6): abrir un vault generado, comprobar los paneles Bases con un vault sintético grande y renombrar un cliente con el vault abierto. Anotar aquí los resultados.
