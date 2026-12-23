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
├── Inicio.md                                     ← portada propia: índices de paneles, clientes e informes
├── Paneles/
│   ├── Vencimientos.md                           ← cada .base evaluado como tablas, foto del día
│   ├── Nueva producción.md
│   ├── Recibos pendientes.md
│   ├── Siniestros abiertos.md
│   ├── Clientes.md
│   ├── Compañías.md
│   ├── Informes de ingesta.md
│   └── DGSFP/
│       ├── Volumen por entidad.md …              ← los seis paneles de la declaración anual
│       └── 2025/
│           ├── DGSFP 2025.md                     ← índice del ejercicio
│           └── Volumen por entidad 2025.md …     ← los seis, con el año fijo
├── Compañías/
│   └── MAPFRE ESPAÑA (C0058).md
├── Clientes/
│   └── 12345678Z - GARCÍA LÓPEZ, MARÍA/
│       ├── 12345678Z - GARCÍA LÓPEZ, MARÍA.md    ← ficha del cliente
│       ├── Pólizas/
│       │   └── MAPFRE-0960123456 (auto)/
│       │       ├── MAPFRE-0960123456 (auto).md
│       │       ├── Recibos/
│       │       │   └── 2026-01 MAPFRE-0960123456 R00123.md
│       │       └── Documentos/                   ← copiados tal cual del vault
│       ├── Siniestros/
│       │   └── 2026-0042 MAPFRE-0960123456/
│       │       └── 2026-0042 MAPFRE-0960123456.md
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
- **Tamaño de referencia:** la cartera de ejemplo (39 clientes, 67 pólizas, 12 ficheros EIAC) da 504 notas y 3,4 MB. De ellos, 1,4 MB son paneles.

## 3. Contenido de cada tipo de nota

Ninguna nota lleva propiedades YAML ni etiquetas: los datos ya están en el cuerpo, que es el mismo de la plantilla del vault ([obsidian-vault.md §2](obsidian-vault.md#2-propiedades-por-tipo-de-nota)), convertido.

| Nota | Ruta | Secciones del cuerpo | Se reescribe cuando… |
|---|---|---|---|
| Portada | `Inicio.md` | Paneles (con recuento), Clientes (índice alfabético) e Informes de ingesta (todos) | cambia un cliente, un panel o llega un fichero |
| Panel | `Paneles/**/<Panel>.md` | Aviso con la fecha de los datos, filtros, una tabla por vista (con resumen por grupo y fila de totales) | cambia cualquier nota que filtre **o cambia el día** (ver §5) |
| Compañía | `Compañías/<Nombre> (<DGS>).md` | Resumen por ramo y una sección por ramo con **todas** sus pólizas | cambia cualquiera de sus pólizas |
| Cliente | `Clientes/<doc> - <nombre>/<doc> - <nombre>.md` | Contactos, personas relacionadas, pólizas con su rol, recibos pendientes y siniestros abiertos de las que es tomador | cambia el cliente, un relacionado o una de sus pólizas, recibos o siniestros |
| Póliza | `…/Pólizas/<compañía>-<nº> (<ramo>)/<…>.md` | Datos, riesgo, intervinientes, **tabla de todos sus recibos**, siniestros y `Datos EIAC` (último objeto recibido) | cambia la póliza o uno de sus recibos o siniestros |
| Recibo | `…/Recibos/<AAAA-MM> <compañía>-<nº> <recibo>.md` | Datos del recibo, liquidación y `Datos EIAC` | cambia el recibo |
| Siniestro | `…/Siniestros/<nº> <compañía>-<nº>/<…>.md` | Descripción, **tramitación** (mensajes V07.1 por fecha, con enlace a sus adjuntos) y `Datos EIAC` (**todos** los objetos recibidos) | llega un movimiento o un mensaje del siniestro |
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

El exportador solo escribe los ficheros cuyo contenido cambia, y el replicador solo sube esos. Aun así, algunos ficheros son grandes y cambian a menudo:

| Fichero | Tamaño (ejemplo de 67 pólizas) | Crece con | Cambia |
|---|---|---|---|
| 31 paneles evaluados | 1,4 MB en total, hasta 105 KB cada uno | pólizas y recibos de toda la cartera | **cada día** (llevan la fecha de los datos) y con cualquier cambio que filtren |
| `Inicio.md` | 9,6 KB | clientes e informes de ingesta (uno por fichero, sin límite) | con cada fichero recibido |
| Nota de compañía | hasta 5 KB | pólizas de la compañía | con cada evento de una de sus pólizas |
| Nota de póliza | hasta 8 KB | recibos de la póliza (uno por periodo, sin límite) | con cada recibo |
| Nota de siniestro | variable | objetos EIAC y mensajes del siniestro | con cada movimiento |

Con una cartera real (miles de pólizas), los paneles y la nota de compañía llegan a varios MB y se suben enteros cada día. La propuesta para partirlos por año y por estado está en [propuesta-optimizacion-escrituras.md](propuesta-optimizacion-escrituras.md).

## 6. Operación

- **Se genera:** con `MARKDOWN_DIR`, tras cada pasada del worker; también con `correducloud export-markdown` y con `publish-nextcloud -canal markdown`.
- **Se replica:** con `markdown` en `NEXTCLOUD_CANALES` (por defecto, si hay `MARKDOWN_DIR`).
- **Reconstruir:** se puede borrar la carpeta: se regenera entera desde el vault, y este desde la BD.
- **No editar:** cada nota se sobrescribe en la siguiente generación. Las notas de usuario van en `Documentos/` y `Documentación/` del vault.
