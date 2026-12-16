# ADR 0001 · El back-end escribe en buckets de GCP montados en Nextcloud como almacenamiento externo

- **Estado:** sustituida por el [ADR 0002](0002-vault-obsidian.md) (vault de Obsidian; Nextcloud y GCS se eliminan del sistema)
- **Fecha:** 2026-12-06
- **Afecta a:** publicador Nextcloud (CC-21, PENDIENTES 3.7), ingestor, infraestructura (README 2.4), seguridad (README 2.5)

## Contexto

En el diseño inicial, el publicador escribe cada ficha y carpeta en Nextcloud por WebDAV (`MKCOL`, `PUT`). Eso tiene tres problemas:

- **Capacidad:** el árbol de clientes, pólizas, recibos y siniestros vive en el disco del VPS de Nextcloud, que es limitado.
- **Rendimiento:** cada fichero es una petición HTTP a Nextcloud, y la carga inicial de una cartera completa son decenas de miles.
- **Acoplamiento:** si Nextcloud no está disponible, la publicación se detiene.

## Decisión

1. El back-end escribe los ficheros generados (fichas Markdown e informes) **directamente en buckets de Google Cloud Storage (GCS)**.
2. Nextcloud **monta esos buckets como almacenamiento externo** (app *External storage support*). Los usuarios ven el árbol como una carpeta más y Markdown Wiki lo navega igual.
3. El back-end **ya no envía ficheros a Nextcloud**. Tras escribir en GCS, solo envía **una petición de refresco por cada directorio tocado**, para que Nextcloud actualice la caché de su sistema de ficheros (`oc_filecache`).

```
correducloud (worker outbox)
   ├─ 1. escribe objetos en GCS ─────────────────────────► gs://correducloud-clientes/…
   └─ 2. petición de refresco por directorio tocado ──► agente de refresco (VPS 1)
                                                            └─ occ files:scan --path=<dir> --shallow
Nextcloud ── External storage (S3 compatible / HMAC) ──► gs://correducloud-clientes
```

## Cómo funciona

### Montaje en Nextcloud

- Nextcloud no tiene un tipo de almacenamiento externo nativo para GCS. Se usa el tipo **Amazon S3** contra la **API compatible de GCS** (`storage.googleapis.com`), con **claves HMAC** de una cuenta de servicio.
- Alternativa, si el tipo S3 da problemas en la prueba de concepto: montar el bucket en el VPS 1 con `gcsfuse` y declararlo como almacenamiento externo de tipo **Local**.
- El montaje se configura como administrador (`occ files_external:create`) y se asigna a los grupos de la correduría. Opción **"Comprobar cambios": Nunca**, porque los cambios se notifican explícitamente.

### Refresco de la caché

- Nextcloud no ofrece una API REST para reescanear una ruta: se hace con `occ files:scan --path="/<usuario>/files/<montaje>/<dir>" --shallow`. Basta con hacerlo con un usuario que vea el montaje: la caché es del almacenamiento y la comparten todos los usuarios.
- Por eso hace falta un **agente de refresco** en el lado de Nextcloud (VPS 1). Es un servicio mínimo que recibe `POST /refresh {"paths": [...]}` autenticado (token y lista blanca de IP) y ejecuta `occ files:scan --shallow` sobre cada ruta, de forma serializada. La alternativa es una app de Nextcloud propia con un endpoint OCS.
- El worker de outbox **agrupa los directorios tocados** en cada lote y envía una sola petición con la lista sin duplicados. El refresco es idempotente, y un fallo se reintenta con el mismo *backoff* que el resto de la outbox.

### Escritura en GCS

- Escritura condicionada con **`ifGenerationMatch`** (precondiciones de generación de GCS) en lugar de `If-Match`/ETag de WebDAV, para no pisar ediciones concurrentes de los usuarios.
- Antes de escribir se compara el hash (CRC32C o MD5 del objeto) con el del contenido generado. Si coincide, no se escribe ni se pide refresco: republicar sin cambios no crea versiones ni tráfico (criterio de CC-21).
- GCS no tiene directorios. El S3 de Nextcloud representa una carpeta vacía con un objeto marcador terminado en `/`. El back-end crea ese marcador para las carpetas que deban existir vacías (`Documentación/`).

## Consecuencias

**Positivas**

- Capacidad prácticamente ilimitada y coste por uso. El disco del VPS 1 solo guarda la aplicación y su base de datos.
- Publicación rápida (SDK de GCS, en paralelo) e independiente de la disponibilidad de Nextcloud. Si Nextcloud está caído, los ficheros quedan escritos y solo se reintenta el refresco.
- Regenerar el árbol completo desde PostgreSQL es una escritura masiva en GCS más un refresco por directorio.
- Durabilidad, versionado de objetos y retención los gestiona GCS.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| **Identificadores de fichero (`fileid`).** Si el back-end renombra o mueve objetos directamente en GCS (copia + borrado), Nextcloud lo ve como borrado y alta: cambia el `fileid` y se pierden etiquetas, comentarios, comparticiones y `documento.nc_file_id`. | Los renombrados (p. ej. cambio de nombre del cliente) se hacen **por WebDAV `MOVE`** a través de Nextcloud, que actualiza la caché y conserva el `fileid`. En GCS el back-end solo crea y sobrescribe en la misma ruta. |
| **Etiquetas.** Se asignan por `fileid`, que solo existe después del refresco. | Orden fijo en el worker: escribir → refrescar → etiquetar por WebDAV/OCS. |
| **Permisos.** Las ACL de *Group folders* no se aplican dentro de un almacenamiento externo. Un montaje se asigna entero a usuarios o grupos, y su opción de solo lectura afecta a todo el montaje. | Separar por zona de acceso en **buckets o montajes distintos**: uno general y otro para los ramos con `datos_salud`, asignado solo al grupo autorizado. Esto condiciona el árbol. |
| **Versiones y papelera de Nextcloud** pueden no estar disponibles, o comportarse distinto, en almacenamiento externo. | Activar el **versionado de objetos** y una política de retención en el bucket. Verificar el comportamiento de Nextcloud en la prueba de concepto. |
| **Cambios hechos fuera de Nextcloud** que nadie notifica no se ven hasta un escaneo. | Solo el back-end escribe en GCS. Escaneo completo nocturno (`occ files:scan` del montaje) como red de seguridad. |
| **Latencia y coste de salida.** Nextcloud está en un VPS externo a GCP y cada lectura de un usuario es tráfico de salida de GCS. | Bucket en una región de la UE cercana al VPS. Vigilar el coste de salida; si crece, valorar mover Nextcloud a GCP o poner una caché delante. |
| **RGPD.** Los datos personales pasan a un proveedor más. | Región de la UE, contrato de encargado del tratamiento (DPA) con Google, cifrado en reposo (por defecto o con CMEK) y registro de la actividad de tratamiento. |
| **Componente nuevo en el VPS 1** (agente de refresco) que puede ejecutar `occ`. | Servicio mínimo que solo admite `files:scan --shallow` sobre rutas bajo los montajes de CorreduCloud. Las rutas se validan (sin `..`) y se exige token. |

## Lo que no cambia

- **Contactos (CardDAV), calendarios (CalDAV) y etiquetas (OCS/WebDAV)** se siguen publicando por las APIs de Nextcloud: no son ficheros.
- PostgreSQL sigue siendo la fuente de verdad, y el patrón outbox se mantiene.
- Los enlaces de la wiki siguen siendo rutas relativas dentro del árbol (README 0.3).

## Puntos abiertos (prueba de concepto)

1. Montaje S3/HMAC de GCS en la versión de Nextcloud elegida: listado, subida de usuarios (multipart), carpetas vacías y rendimiento. Si falla, `gcsfuse` con almacenamiento Local.
2. `occ files:scan --shallow` sobre una ruta de almacenamiento externo: ¿basta para que aparezcan altas, cambios y bajas? ¿Cuánto tarda por directorio?
3. Conservación del `fileid` al sobrescribir un objeto en la misma ruta y al hacer `MOVE` por WebDAV.
4. Versiones y papelera de Nextcloud sobre el montaje.
5. Markdown Wiki con el *Wiki Root* dentro de un almacenamiento externo.
6. Ingesta: valorar que `/_EIAC/Entrada` sea también un bucket, leído directamente por el back-end con notificaciones de GCS (Pub/Sub) en lugar de sondear por WebDAV.
