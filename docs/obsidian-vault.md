# Vault de Obsidian: diseño y necesidades

Qué genera el **publicador** (PENDIENTES 3.7, ticket CC-21) y el subcomando `bootstrap-vault`, y qué queda por decidir antes de implementarlos. La decisión de arquitectura está en el [ADR 0002](adr/0002-vault-obsidian.md).

El back-end escribe en `VAULT_DIR` (y en `VAULT_SALUD_DIR` las pólizas con datos de salud). **Cómo llega el vault a los equipos de la correduría queda fuera de alcance.**

---

## 1. Estructura

```
$VAULT_DIR/
├── Inicio.md                                    ← portada: enlaces a paneles e informes
├── Paneles/
│   ├── Vencimientos.base                        ← pólizas vigentes que vencen en 60 días
│   ├── Recibos pendientes.base
│   ├── Siniestros abiertos.base
│   └── Clientes.base                            ← sustituye a la libreta de contactos
├── Clientes/
│   └── 12345678Z - GARCÍA LÓPEZ, MARÍA/
│       ├── 12345678Z - GARCÍA LÓPEZ, MARÍA.md   ← ficha 360º (nota de carpeta)
│       ├── Pólizas/
│       │   └── MAPFRE-0960123456 (Autos)/
│       │       ├── MAPFRE-0960123456 (Autos).md
│       │       ├── Recibos/
│       │       │   └── 2026-01 MAPFRE-0960123456 R00123.md
│       │       └── Documentos/                  ← usuarios: condicionados, suplementos
│       ├── Siniestros/
│       │   └── 2026-0042 MAPFRE-0960123456/
│       │       └── 2026-0042 MAPFRE-0960123456.md
│       └── Documentación/                       ← usuarios: DNI, correos, otros
├── _EIAC/
│   └── Informes/
│       └── 2026-12-06 polizas_autos.xml.md
└── .obsidian/                                   ← configuración mínima (solo si no existe)
```

| Regla | Detalle |
|---|---|
| Nombres únicos | Cada nota generada tiene un nombre único en todo el vault, para que los wikilinks, el selector rápido y el grafo no sean ambiguos. |
| Nota de carpeta | La nota principal de cada carpeta se llama como la carpeta (convención del plugin *Folder notes*; sin él funciona igual). |
| Póliza en el tomador | La carpeta de la póliza vive en la del **tomador**. Asegurados, conductores y beneficiarios la ven enlazada desde su ficha. |
| Colectivas | El certificado se añade al nombre: `MAPFRE-0960123456-0007 (Vida)` (PENDIENTES 2.2). |
| Orden | Recibos con prefijo `AAAA-MM`, para que se ordenen cronológicamente. |
| Zonas de usuario | `Documentos/` y `Documentación/` no se tocan nunca; tampoco ningún fichero sin registro `generado = true` en `documento`. |
| Saneamiento | Sin `/ \ : * ? " < > \| # ^ [ ]`, sin `..`, como mucho 120 caracteres por segmento; la ruta final debe quedar dentro de `VAULT_DIR`. |

## 2. Propiedades por tipo de nota

Todas las notas generadas llevan `tipo`, `id` (UUID de la BD), `generado` (fecha y hora) y `tags`. Los enlaces van como wikilinks entre comillas, que es como Obsidian los reconoce en las propiedades.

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
fecha_vencimiento: 2027-03-01
forma_pago: ANUAL
prima_total: 412.50
datos_salud: false
generado: 2026-12-06T10:15:00+01:00
tags:
  - compania/MAPFRE
  - ramo/auto
  - estado/vigente
  - tipo_doc/ficha
---

# MAPFRE-0960123456 (Autos)

> [!warning] Nota generada automáticamente desde CorreduCloud. No editar: los cambios se pierden en la próxima publicación.

Tomador: [[12345678Z - GARCÍA LÓPEZ, MARÍA]]
…
```

| Tipo | Propiedades propias |
|---|---|
| `cliente` | `documento`, `tipo_documento`, `tipo_persona`, `email`, `telefono`, `direccion` (principales), `polizas` (lista de enlaces) |
| `poliza` | las del ejemplo |
| `recibo` | `poliza` (enlace), `cliente` (enlace), `numero_recibo`, `tipo`, `estado`, `fecha_efecto`, `fecha_vencimiento`, `prima_total`, `comision` |
| `siniestro` | `poliza` (enlace), `cliente` (enlace), `numero_siniestro`, `estado`, `fecha_ocurrencia`, `fecha_apertura`, `fecha_cierre`, `importe_reserva`, `importe_pagado` |
| `informe_ingesta` | `fichero`, `sha256`, `version_eiac`, `estado`, `registros_total`, `registros_ok` |

Fechas en ISO (`AAAA-MM-DD`) e importes como número, para que Bases pueda filtrar y ordenar.

## 3. Etiquetas

Formato de Obsidian: anidadas con `/`, sin espacios ni `:`. Están en la tabla `etiqueta` (semilla `db/seed/03_etiquetas.sql`; `compania.etiqueta` y `ramo.etiqueta` para las de catálogo).

| Categoría | Ejemplos |
|---|---|
| `COMPANIA` | `compania/MAPFRE`, `compania/MUTUA_MADRILEÑA` |
| `RAMO` | `ramo/auto`, `ramo/salud`, `ramo/multirriesgo`, `ramo/vida` |
| `ESTADO` | `estado/vigente`, `estado/pendiente_cobro`, `estado/siniestro_abierto` |
| `ANIO` | `anio/2026` |
| `TIPO_DOC` | `tipo_doc/ficha`, `tipo_doc/recibo` |

Al estar anidadas, el panel de etiquetas de Obsidian las agrupa (`compania` → `MAPFRE`, `ALLIANZ`…) y una búsqueda por `#estado` encuentra todos los estados.

## 4. Paneles (Bases)

`bootstrap-vault` genera los ficheros `.base` de `Paneles/`. Ejemplo de *Vencimientos* (sintaxis a verificar en la prueba de concepto, sección 6):

```yaml
filters:
  and:
    - tipo == "poliza"
    - estado == "VIGENTE"
    - fecha_vencimiento <= today() + "60d"
views:
  - type: table
    name: Próximos 60 días
    order:
      - file.name
      - cliente
      - compania
      - ramo
      - fecha_vencimiento
    sort:
      - property: fecha_vencimiento
        direction: ASC
```

| Panel | Filtro | Sustituye a |
|---|---|---|
| Vencimientos | pólizas `VIGENTE` con vencimiento en 60 días | calendario "Vencimientos" (CalDAV) y widget del *Dashboard* |
| Recibos pendientes | recibos `PENDIENTE` o `DEVUELTO` | calendario "Recibos pendientes" (CalDAV) |
| Siniestros abiertos | siniestros `ABIERTO` o `EN_TRAMITE` | widget "Siniestros abiertos" |
| Clientes | notas `tipo: cliente`, con email y teléfono | libreta "Clientes" (CardDAV) |

## 5. `bootstrap-vault`

Idempotente; no sobrescribe nada que ya exista.

1. Crea `VAULT_DIR` (y `VAULT_SALUD_DIR`) con `Clientes/`, `Paneles/` y `_EIAC/Informes/`.
2. Escribe `Inicio.md` y los paneles `.base`.
3. Si no existe `.obsidian/`, escribe una configuración mínima: plugins principales *Bases*, *Propiedades*, *Etiquetas*, *Enlaces entrantes* y *Grafo* activados; enlaces nuevos como wikilinks por nombre más corto.
4. Comprueba que el proceso puede escribir y renombrar dentro del vault.

## 6. Necesidades y puntos abiertos

Cada fila indica quién debería aportarla y la propuesta por defecto. Marca con ✅ al cerrarla.

| # | Necesidad | Quién | Propuesta por defecto |
|---|---|---|---|
| 6.1 | **Distribución del vault** a los puestos (Git, Syncthing, Obsidian Sync, carpeta de red) y su control de acceso | Negocio / Sistemas | Fuera de alcance por ahora; el back-end solo escribe en `VAULT_DIR` |
| 6.2 | **Datos de salud** (RGPD art. 9): vault separado o ninguna restricción adicional | DPD | Vault separado `VAULT_SALUD_DIR`, distribuido solo al personal autorizado |
| 6.3 | **Cifrado de los equipos** que tengan una copia del vault | DPD / Sistemas | Cifrado de disco obligatorio (BitLocker, FileVault, LUKS) |
| 6.4 | Versión mínima de Obsidian (Bases es un plugin principal desde la 1.9) | Desarrollo | Obsidian 1.9 o superior |
| 6.5 | Sintaxis y rendimiento de los filtros de Bases con fechas relativas, con el volumen de una cartera real | Desarrollo (prueba) | Vault sintético de 10 000 clientes generado desde `testdata/` |
| 6.6 | Comportamiento de Obsidian cuando el back-end renombra una carpeta con el vault abierto | Desarrollo (prueba) | `os.Rename` y regeneración de las notas que enlazan |
| 6.7 | Avisos de vencimiento fuera de Obsidian (las alarmas de calendario se pierden) | Negocio | Panel de vencimientos; exportar `.ics` como mejora |
| 6.8 | Patrón de nombres definitivo de cliente, póliza, recibo y siniestro | Negocio | El de la sección 1 |
| 6.9 | Clientes fusionados (`fusionado_en`) | Negocio | Mover los documentos a la carpeta del cliente destino y dejar una nota de redirección con enlace |
| 6.10 | Retención de los ficheros EIAC originales en `EIAC_INBOX/procesados` | DPD | 5 años y después borrado |
| 6.11 | Copia de seguridad del vault: las notas generadas se regeneran desde la BD, pero `Documentos/` y `Documentación/` no | Sistemas | `restic` diario del vault junto con PostgreSQL |

## Siguiente paso

1. Cerrar 6.1 a 6.3 (distribución, datos de salud y cifrado) antes de usar datos reales.
2. Prueba de concepto (6.4 a 6.6) con un vault sintético, y anotar aquí los resultados.
3. Detallar el ticket CC-21 y el subcomando `bootstrap-vault`.
