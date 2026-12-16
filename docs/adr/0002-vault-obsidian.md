# ADR 0002 · El back-end publica en un vault de Obsidian en lugar de en Nextcloud

- **Estado:** aceptada e implementada ([publicador.md](../publicador.md)); queda la prueba de concepto con Obsidian abierto (ver "Puntos abiertos")
- **Fecha:** 2026-12-06
- **Sustituye a:** [ADR 0001](0001-almacenamiento-gcs-externo.md) (buckets de GCS montados en Nextcloud)
- **Matizada por:** [ADR 0003](0003-publicacion-nextcloud.md): Nextcloud vuelve como réplica de solo lectura del vault, por WebDAV
- **Afecta a:** publicador (CC-21, PENDIENTES 3.7), ingestor, modelo de datos (migraciones `000008` y `000011`), infraestructura (README 2.4), seguridad (README 2.5)

## Contexto

El diseño anterior usaba Nextcloud como interfaz y gestor documental: el back-end escribía fichas Markdown en buckets de GCS montados en Nextcloud, pedía un refresco de caché por directorio y publicaba etiquetas, contactos (CardDAV) y calendarios (CalDAV) por sus APIs. Eso exigía un segundo servidor, un agente de refresco con acceso a `occ`, una app de terceros (Markdown Wiki) con comportamiento sin documentar y varias integraciones por protocolo.

Lo que la correduría necesita ver es, sobre todo, un **árbol navegable de fichas enlazadas** con filtros por compañía, ramo y estado. [Obsidian](https://obsidian.md) lo ofrece sobre ficheros Markdown planos: enlaces y *backlinks*, propiedades YAML, etiquetas, búsqueda, grafo y vistas tipo base de datos (*Bases*) sin servidor.

## Decisión

1. El back-end genera un **vault de Obsidian**: un directorio (`VAULT_DIR`) con notas Markdown, una por entidad (cliente, póliza, recibo, siniestro), más paneles e informes de ingesta.
2. **Se elimina Nextcloud** del sistema, junto con GCS, el agente de refresco, CardDAV, CalDAV y las etiquetas colaborativas.
3. **La distribución del vault a los equipos queda fuera de alcance.** El back-end solo escribe en `VAULT_DIR`; cómo llega a cada puesto (Git, Syncthing, Obsidian Sync, carpeta de red…) se decidirá aparte (ver "Puntos abiertos").
4. PostgreSQL sigue siendo la **fuente de verdad** y el vault se puede regenerar entero desde la BD, salvo los ficheros que suben los usuarios (`Documentación/`, `Documentos/`).

```
correducloud (worker outbox)
   └─ escribe notas (fichero temporal + rename) ──► $VAULT_DIR/Clientes/…
                                                    $VAULT_DIR/Paneles/*.base
                                                    $VAULT_DIR/_EIAC/Informes/…
Obsidian (cada puesto) ── abre el vault ──► detecta los cambios solo, sin refresco
```

## Cómo funciona

El diseño detallado del vault (estructura, nombres, propiedades, paneles) está en [obsidian-vault.md](../obsidian-vault.md). Resumen:

### Notas y enlaces

- **Nombres de nota únicos en todo el vault** (`MAPFRE-0960123456 (auto).md`, no `Ficha_poliza.md`). Obsidian resuelve los enlaces, el selector rápido y el grafo por nombre de fichero; con nombres repetidos serían ambiguos.
- **Enlaces `[[wikilink]]`** por nombre, en el cuerpo y en las propiedades (`cliente: "[[12345678Z - GARCÍA LÓPEZ, MARÍA]]"`). Solo los wikilinks se reconocen como enlaces dentro de las propiedades, que es lo que usan Bases, los *backlinks* y el grafo. Al no llevar ruta, **siguen valiendo si se mueve una carpeta**.
- Esto **sustituye a la regla de rutas relativas** del README 0.3, pensada para la app Markdown Wiki de Nextcloud.

### Metadatos y etiquetas

- Cada nota lleva **propiedades YAML** (*front matter*): `tipo`, identificador interno, compañía, ramo, estado, fechas, importes y enlaces a las notas relacionadas.
- Las etiquetas van en la propiedad `tags` con el **formato de Obsidian**: anidadas con `/`, sin espacios ni `:` (`compania/MAPFRE`, `ramo/auto`, `estado/pendiente_cobro`). La tabla `etiqueta` las guarda en ese formato (migración `000008`).

### Paneles en lugar de contactos, calendarios y *Dashboard*

- Vistas **Bases** (ficheros `.base`, plugin principal de Obsidian) generadas en `Paneles/`: *Vencimientos* (pólizas vigentes que vencen en 60 días), *Recibos pendientes*, *Siniestros abiertos* y *Clientes* (sustituye a la libreta de contactos).
- Se pierden las **alarmas de calendario** (60/30/15 días). Mitigación: el panel de vencimientos ordenado por fecha. Los avisos fuera de Obsidian (p. ej. un `.ics`) quedan fuera de alcance (obsidian-vault.md 6.7).

### Escritura

- **Atómica:** se escribe un fichero temporal en el mismo directorio y se renombra, para que Obsidian nunca lea una nota a medias.
- **Sin cambios, sin escritura:** si el fichero ya tiene el contenido generado (mismo SHA-256), no se toca, ni crea temporal. La propiedad `actualizado` de las notas es la última modificación de los datos, no la hora de publicación, para que republicar sin cambios genere lo mismo.
- **Ediciones de usuario:** si el fichero en disco no coincide con el último SHA-256 publicado, alguien lo editó. Se conserva su versión como `… (editado AAAA-MM-DD).md` y se escribe la nueva. El texto propio de los usuarios va en notas o ficheros que el back-end no genera.
- **Renombrados** (p. ej. cambio de nombre del cliente): `os.Rename` de la carpeta, `MoverDocumentosCarpeta` en la BD y regeneración de las notas que enlazan a la nota renombrada (se encolan en la outbox). Obsidian se configura sin actualización automática de enlaces (`alwaysUpdateLinks: false`), para que no reescriba notas generadas.
- **Saneamiento de rutas:** sin `/ \ : * ? " < > | # ^ [ ]` (los cuatro últimos rompen los wikilinks), sin `..`, longitud limitada; toda ruta se comprueba dentro de `VAULT_DIR` antes de escribir.

### Ingesta

Los ficheros EIAC **no entran al vault**: llegan a `EIAC_INBOX` (captura del WS de descarga de CIMA, directorio local, buzón SFTP o subida por API) y se mueven a `procesados/AAAA-MM/` o `rechazados/`. En el vault solo se publica el informe de cada fichero, en `_EIAC/Informes/`.

### Datos de salud

Un vault no tiene permisos por carpeta: quien lo abre lo ve entero. **Decisión (obsidian-vault.md 6.2): los datos de salud van en el mismo vault** (`VAULT_DIR`), sin un vault separado. Las pólizas de ramos con `datos_salud = true` llevan esa propiedad en su nota. El control de acceso depende del mecanismo de distribución, que queda fuera de alcance, igual que el cifrado de los equipos (6.1 y 6.3).

## Consecuencias

**Positivas**

- Un servidor menos y ninguna integración por protocolo (WebDAV, OCS, CardDAV, CalDAV, `occ`): el publicador solo escribe ficheros.
- Publicación rápida, local y sin dependencia de un servicio externo; regenerar el vault es reescribir ficheros.
- Funciona sin conexión en cada puesto; búsqueda, grafo, *backlinks* y paneles sin desarrollo de UI.
- Ficheros Markdown planos: legibles sin Obsidian y sin dependencia de un proveedor.
- Tests de integración sencillos: un directorio temporal en lugar de un contenedor de Nextcloud.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| **Sin control de acceso** dentro del vault, también para los datos de salud (mismo vault) | Control de acceso en el mecanismo de distribución (fuera de alcance). |
| **Datos personales en cada puesto** que tenga el vault | Fuera de alcance: el cifrado de los equipos corresponde a la correduría. |
| **Sin contactos ni calendario** con alarmas en el móvil | Paneles Bases; exportación `.ics` como mejora. |
| **Ediciones de usuario sobre notas generadas** | Detección por hash y copia `(editado …)`; aviso "no editar" en cada nota. |
| **Distribución sin resolver**: hasta decidirla, solo se ve el vault en la máquina del back-end | Punto abierto prioritario antes del uso con datos reales. |
| **Obsidian es software propietario** (gratuito, también para uso comercial desde 2025) | El vault son ficheros Markdown estándar; se puede abrir con otro editor si hiciera falta. |
| **Volumen**: decenas de miles de notas en un vault | Verificar rendimiento de indexado y de Bases en la prueba de concepto. |

## Lo que no cambia

- PostgreSQL como fuente de verdad, patrón outbox y worker con reintentos.
- Árbol por cliente (`Clientes/{NIF} - {NOMBRE}/Pólizas/…`) y carpetas de usuario que el back-end nunca toca.
- Ingesta, validación y unificación de datos.

## Puntos abiertos (prueba de concepto)

Los puestos usan **Obsidian 1.15** (obsidian-vault.md 6.4).

1. ~~Distribución del vault~~: fuera de alcance (obsidian-vault.md 6.1).
2. Sintaxis y rendimiento de los filtros de Bases con fechas relativas (`today() + "60d"`) sobre un vault con el volumen de una cartera real (6.5).
3. Comportamiento de Obsidian cuando el back-end renombra una carpeta con el vault abierto (6.6; el renombrado ya está implementado).
4. ~~Exportación a `.ics`~~: fuera de alcance (6.7).
5. ~~Modelo de acceso a datos de salud~~: decidido, en el mismo vault (obsidian-vault.md 6.2).
