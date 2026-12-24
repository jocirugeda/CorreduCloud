# Versión en Markdown puro (`markEiac`): estructura de lo publicado

Qué hay en la carpeta de **Markdown puro** que CorreduCloud genera en `MARKDOWN_DIR` y replica en Nextcloud (`NEXTCLOUD_MD_DIR`, por defecto `markEiac`). Es la carpeta raíz de la app Markdown Wiki para los lectores de la correduría.

Esta guía describe el **resultado**: carpetas, ficheros y contenido de cada tipo de nota. Las demás guías cubren el resto:

| Tema | Dónde |
|---|---|
| Por qué existe y reglas de conversión | [ADR 0004](adr/0004-version-markdown-puro.md) |
| Cómo se genera (exportador, protecciones, evaluación de paneles) | [publicador.md](publicador.md#versión-en-markdown-puro) |
| Estructura y propiedades del vault de Obsidian, del que deriva | [obsidian-vault.md](obsidian-vault.md) |
| Configuración, réplica y comprobación en Nextcloud | [nextcloud.md](nextcloud.md) |
| La otra salida en Markdown, para una IA local (desde la BD y con datos minimizados) | [ia-local.md](ia-local.md) |
| Propuesta para reducir las reescrituras de ficheros grandes | [propuesta-optimizacion-escrituras.md](propuesta-optimizacion-escrituras.md) |

## 1. Lugar entre los canales

La versión Markdown puro **se deriva del vault**: no lee la base de datos. Es una transformación de ficheros y siempre coincide con lo publicado en Obsidian.

```
PostgreSQL ──publicador──► VAULT_DIR (Obsidian) ──────────────────────► Nextcloud /eiac      canal obsidian
    │                         └─ExportadorMarkdown─► MARKDOWN_DIR ─────► Nextcloud /markEiac  canal markdown  ← esta guía
    ├──SincronizadorContactos────────────────────────────────────────► libreta CardDAV      canal contactos
    └──ExportadorIA──────────► IA_LOCAL_DIR ───────────────────────────► Nextcloud /ia-local  canal ia_local (ADR 0008)
```

| | Vault (`eiac`) | Markdown puro (`markEiac`) | Wiki IA (`ia-local`) |
|---|---|---|---|
| Origen | BD (plantillas) | Vault (conversión) | BD (plantillas propias) |
| Lector previsto | Obsidian | Markdown Wiki, navegador, cualquier visor | IA local (RAG, agente) |
| Datos personales | Completos | Completos (los mismos que el vault) | Minimizados o seudonimizados |
| Nombres de fichero | Documento y nombre del cliente | Los mismos que el vault | Códigos (`CLI-…`, `POL-…`) |
| Enlaces | `[[wikilinks]]` por nombre | Markdown relativos | Markdown relativos |
| Paneles | `.base` dinámicos | Tablas evaluadas al generar | Resúmenes calculados en la BD |
| Compartida con | Grupo `correduria` | Grupo `correduria` | Grupo `correduria-ia` |

## 2. Árbol de carpetas

Es el mismo árbol que el vault ([obsidian-vault.md §1](obsidian-vault.md#1-estructura)), con estas diferencias: los paneles son notas, la portada es otra, no hay `.obsidian/` y hay un fichero de marca.

```
$MARKDOWN_DIR/                                    (Nextcloud: /markEiac, raíz de Markdown Wiki)
├── .correducloud-markdown                        ← marca: el directorio es del exportador (no se replica: oculto)
├── Inicio.md                                     ← portada propia: paneles, clientes y los 20 últimos informes
├── Paneles/
│   ├── Actualización.md                          ← fecha de los datos: la única nota que cambia cada día
│   ├── Vencimientos.md                           ← índice: pólizas y prima por mes de vencimiento
│   ├── Vencimientos/2027-01.md …                 ← las pólizas que vencen ese mes
│   ├── Recibos pendientes.md                     ← índice: pendientes y devueltos por mes, y por compañía
│   ├── Recibos pendientes/2026-12.md …           ← pendientes con efecto ese mes
│   ├── Recibos devueltos/2026-11.md …            ← devueltos con efecto ese mes
│   ├── Recibos pendientes por compañía/MAPFRE ESPAÑA.md …   ← conciliación con la liquidación
│   ├── Siniestros abiertos.md                    ← índice por año de apertura
│   ├── Siniestros abiertos/2026.md …
│   ├── Informes de ingesta.md                    ← índice por mes de recepción
│   ├── Informes de ingesta/2026-12.md …
│   ├── Nueva producción.md                       ← sin partir: una tabla por vista
│   ├── Clientes.md
│   ├── Compañías.md
│   └── DGSFP/
│       ├── Volumen por entidad.md …              ← índice de los ejercicios de cada panel
│       └── 2025/
│           ├── DGSFP 2025.md                     ← índice del ejercicio
│           └── Volumen por entidad 2025.md …     ← los seis, con el año fijo
├── Compañías/
│   └── MAPFRE ESPAÑA (C0058)/
│       ├── MAPFRE ESPAÑA (C0058).md              ← resumen por ramo
│       └── MAPFRE ESPAÑA (C0058) - Automóviles (0201).md
├── Clientes/
│   └── 12345678Z - GARCÍA LÓPEZ, MARÍA/
│       ├── 12345678Z - GARCÍA LÓPEZ, MARÍA.md    ← ficha del cliente
│       ├── Pólizas/
│       │   └── MAPFRE-0960123456 (auto)/
│       │       ├── MAPFRE-0960123456 (auto).md
│       │       ├── Recibos/
│       │       │   └── 2026/
│       │       │       ├── Recibos 2026 MAPFRE-0960123456 (auto).md
│       │       │       └── 2026-01 MAPFRE-0960123456 R00123.md
│       │       └── Documentos/                   ← copiados tal cual del vault
│       ├── Siniestros/
│       │   └── 2026-0042 MAPFRE-0960123456/
│       │       ├── 2026-0042 MAPFRE-0960123456.md
│       │       ├── Movimientos/2026-11-16 2026-0042 001 Siniestro.md …
│       │       └── Tramitación/2026-11-18 2026-0042 M-0001.md …
│       └── Documentación/                        ← copiados tal cual del vault
└── _EIAC/
    ├── Informes/
    │   └── 2026-12-06 polizas_autos.xml (b019df1d).md
    └── Adjuntos/                                 ← adjuntos de los mensajes de siniestro V07.1, copiados
        └── C0058-2026-0042/
            └── 2026-11-18 C0058 M-0001 parte_amistoso.pdf
```

- **Nombres:** los del vault, con sus reglas de saneamiento y unicidad ([obsidian-vault.md §1](obsidian-vault.md#1-estructura)). Una nota se encuentra en la misma ruta en `eiac` y en `markEiac`.
- **Qué no se publica:** ficheros y carpetas ocultos (`.obsidian/`, temporales), las copias `… (editado AAAA-MM-DD).md` no salen en los paneles, y una nota de usuario con el nombre de un panel gana al panel.
- **Tamaño de referencia:** la cartera de ejemplo (simiente base: 115 clientes, 400 pólizas, 1.982 recibos de 2024 a 2026, 102 siniestros, 27 ficheros EIAC) da 4.099 notas y 23 MB. De ellos, 6,1 MB son paneles: 5,6 MB los DGSFP anuales y 0,5 MB los demás (68 ficheros entre índices y partes).

## 3. Contenido de cada tipo de nota

Ninguna nota lleva propiedades YAML ni etiquetas: los datos ya están en el cuerpo, que es el mismo de la plantilla del vault ([obsidian-vault.md §2](obsidian-vault.md#2-propiedades-por-tipo-de-nota)), convertido.

| Nota | Ruta | Secciones del cuerpo | Se reescribe cuando… |
|---|---|---|---|
| Portada | `Inicio.md` | Enlace a `Paneles/Actualización.md`, paneles, clientes (índice alfabético) y los 20 últimos informes de ingesta | cambia un cliente o llega un fichero |
| Actualización | `Paneles/Actualización.md` | Fecha de los datos de los paneles | cada día |
| Panel | `Paneles/**/<Panel>.md` | Filtros y una tabla por vista (con resumen por grupo y fila de totales), **sin la fecha**. En los paneles partidos, cada vista partida es un índice con una fila por mes, año o compañía (recuento y resúmenes) | cambia una nota que filtre; los que usan `today()` sin partir (Nueva producción), también al cambiar el día que filtran |
| Parte de un panel | `Paneles/<Panel>/<AAAA-MM>.md`, `…/<AAAA>.md`, `…/<Compañía>.md` | Las notas de la vista con esa clave, con su tabla y resumen | cambia una nota de ese periodo o compañía |
| Panel DGSFP sin año | `Paneles/DGSFP/<Panel>.md` | Índice de ese panel en cada ejercicio | aparece un ejercicio |
| Compañía | `Compañías/<Nombre> (<DGS>)/<Nombre> (<DGS>).md` | Resumen por ramo, con enlace a cada ramo | cambia una de sus pólizas |
| Ramo de una compañía | `Compañías/<Nombre> (<DGS>)/<Nombre> (<DGS>) - <ramo> (<código>).md` | Las pólizas de la compañía en ese ramo | cambia una póliza del ramo |
| Cliente | `Clientes/<doc> - <nombre>/<doc> - <nombre>.md` | Contactos, personas relacionadas, pólizas con su rol, recibos pendientes y siniestros abiertos de las que es tomador | cambia el cliente, un relacionado o una de sus pólizas, recibos o siniestros |
| Póliza | `…/Pólizas/<compañía>-<nº> (<ramo>)/<…>.md` | Datos, riesgo, intervinientes, resumen de recibos por ejercicio (con enlace), recibos por cobrar, el último ejercicio entero, siniestros y `Datos EIAC` (último objeto recibido) | cambia la póliza, un siniestro, un recibo por cobrar o del último ejercicio, o el total de un ejercicio |
| Recibos de un ejercicio | `…/Recibos/<AAAA>/Recibos <AAAA> <póliza>.md` | Tabla de los recibos de ese año de efecto y totales | cambia un recibo de ese año |
| Recibo | `…/Recibos/<AAAA>/<AAAA-MM> <compañía>-<nº> <recibo>.md` | Datos del recibo, liquidación y `Datos EIAC` | cambia el recibo |
| Siniestro | `…/Siniestros/<nº> <compañía>-<nº>/<…>.md` | Descripción, último movimiento, índice de mensajes y de movimientos | llega un movimiento o un mensaje del siniestro |
| Movimiento | `…/Siniestros/<…>/Movimientos/<fecha> <siniestro> <orden> <objeto>.md` | `Datos EIAC` de un objeto recibido | nunca, una vez escrito |
| Mensaje | `…/Siniestros/<…>/Tramitación/<fecha> <siniestro> <id>.md` | El mensaje V07.1 con enlace a sus adjuntos | nunca, una vez escrito |
| Informe de ingesta | `_EIAC/Informes/<fecha> <fichero> (<sha>).md` | Resultado del fichero e incidencias | solo al procesarse el fichero |

### Conversión de la sintaxis de Obsidian

| En el vault | En `markEiac` |
|---|---|
| `[[Nota]]`, `[[Nota\|alias]]`, `[[Nota#Encabezado]]` | `[Nota](../ruta/relativa/Nota.md)`: ruta relativa a la carpeta de la nota, con cada segmento codificado (`%20`, `%C3%B3`…) |
| `![[adjunto.pdf]]`, `![[foto.jpg]]` | `[adjunto.pdf](…)`, `![foto.jpg](…)` |
| `> [!warning] …` | `> **Aviso.** …` |
| `[[Panel.base]]` | Enlace a `Panel.md` |
| Enlace a una nota retirada | Texto sin enlace |

La tabla completa está en [publicador.md](publicador.md#versión-en-markdown-puro).

## 4. Navegación en Markdown Wiki

- **Entrada:** `Inicio.md` → un panel o un cliente.
- **Cliente:** ficha → póliza → recibos y siniestros. Y de vuelta: cada recibo y siniestro enlaza a su póliza y a su tomador.
- **Compañía:** desde la póliza o desde `Paneles/Compañías.md`.
- **Adjuntos:** Markdown Wiki 0.1.2 solo navega a `.md`. Los PDF se abren desde la app Archivos, en la misma carpeta.

## 5. Qué ficheros cambian en cada pasada

El exportador solo escribe los ficheros cuyo contenido cambia, y el replicador solo sube esos. Con las notas y los paneles partidos (ADR 0009), lo que cambia a diario es pequeño. Medido con la simiente base:

| Fichero | Tamaño (simiente base, 400 pólizas) | Crece con | Cambia |
|---|---|---|---|
| `Paneles/Actualización.md` | < 1 KB | nada | cada día: es el único fichero que lleva la fecha de los datos |
| Índice de un panel partido | hasta 30 KB (`Clientes.md`, `Nueva producción.md`) | claves (meses, años, compañías) | cuando cambia el recuento o el resumen de una clave |
| Parte de un panel (`AAAA-MM.md`, `AAAA.md`, `<Compañía>.md`) | hasta 47 KB (`Recibos pendientes/2026-12.md`) | filas de esa clave | solo con un cambio en sus filas |
| Panel DGSFP de un año | hasta 520 KB | pólizas y recibos de ese año | solo con datos de su año; los índices DGSFP sin año ocupan < 1 KB |
| `Inicio.md` | 22 KB | clientes (los informes, solo los 20 últimos) | con un cliente nuevo o un fichero recibido |
| Nota de compañía | hasta 3 KB; la de un ramo, hasta 12 KB | ramos; pólizas del ramo | con un evento de una póliza de ese ramo |
| Nota de póliza | hasta 8 KB | pendientes y ejercicios | con cada recibo |
| `Recibos <año> <póliza>` | hasta 3 KB | recibos del ejercicio | con un recibo de su año |
| Nota de siniestro | hasta 2,5 KB | movimientos (solo enlaces) | con cada movimiento; cada movimiento o mensaje es una nota nueva que no cambia |

Una segunda pasada sin cambios en los datos escribe 0 bytes. La primera réplica en un Nextcloud vacío subió 4.024 ficheros (9,5 MB) de `obsidian`, 4.098 (13,8 MB) de `markdown` y 1.680 (2,2 MB) de `ia_local`, sin fallos.

## 6. Operación

- **Se genera:** con `MARKDOWN_DIR`, tras cada pasada del worker; también con `correducloud export-markdown` y con `publish-nextcloud -canal markdown`.
- **Se replica:** con `markdown` en `NEXTCLOUD_CANALES` (por defecto, si hay `MARKDOWN_DIR`).
- **Reconstruir:** se puede borrar la carpeta: se regenera entera desde el vault, y este desde la BD.
- **No editar:** cada nota se sobrescribe en la siguiente generación. Las notas de usuario van en `Documentos/` y `Documentación/` del vault.
