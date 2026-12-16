# ADR 0003 · Segundo canal de publicación: réplica del vault en Nextcloud

- **Estado:** aceptada e implementada (`correducloud publish-nextcloud`, worker con `NEXTCLOUD_URL`, despliegue en [`deploy/nextcloud/`](../../deploy/nextcloud/README.md))
- **Fecha:** 2026-12-16
- **Matiza a:** [ADR 0002](0002-vault-obsidian.md) (punto 2, "se elimina Nextcloud", y punto 3, distribución fuera de alcance)
- **Afecta a:** publicador ([publicador.md](../publicador.md)), configuración (`NEXTCLOUD_*`), infraestructura (README 2.4)
- **Completada por:** [ADR 0004](0004-version-markdown-puro.md): versión en Markdown puro en `markEiac`, que pasa a ser la raíz del wiki

## Contexto

El ADR 0002 sustituyó Nextcloud por un vault de Obsidian y dejó fuera de alcance cómo llega el vault a los puestos. Hace falta un canal para consultar las notas **desde el navegador**, sin instalar Obsidian ni copiar el vault, con usuarios y permisos gestionados por un servidor.

## Decisión

1. **El vault sigue siendo la única salida del publicador** y PostgreSQL la fuente de verdad. Nextcloud recibe una **réplica de solo lectura** del contenido de `VAULT_DIR`; no se vuelve a las integraciones del diseño anterior (GCS, `occ` desde el back-end, CardDAV, CalDAV, etiquetas).
2. La réplica va **por API (WebDAV de Nextcloud)**, con un usuario de servicio y contraseña de aplicación, a una carpeta suya (`NEXTCLOUD_DIR`, por defecto `eiac`). El back-end no necesita acceso al contenedor ni al disco de Nextcloud.
3. La carpeta se **comparte en solo lectura** con un grupo de lectores (`correduria`) y se consulta con la app [Markdown Wiki](https://github.com/JoaoMSacramento/markdown-wiki) (`markdown_wiki`), configurada con esa carpeta como raíz del wiki de cada usuario.
4. El despliegue de Nextcloud (Docker Compose, instalación y configuración de la app, usuario de servicio, compartición) vive en el repo, en `deploy/nextcloud/`.

```
worker (outbox → vault) ──► $VAULT_DIR ──► Replicador ──WebDAV──► Nextcloud /eiac (usuario correducloud)
                                                                     └─ compartida RO con el grupo correduria
                                                                        └─ Markdown Wiki (wiki_root = /eiac)
```

## Cómo funciona

- **Sincronización sin estado.** `app.Replicador` recorre el vault (sin ficheros ni carpetas ocultos, como `.obsidian/`) y calcula el SHA-1 de cada fichero. Lista la carpeta remota con `PROPFIND Depth: 1` por niveles (Nextcloud no admite `infinity`) y pide `oc:checksums`, que Nextcloud guarda a partir de la cabecera `OC-Checksum: SHA1:…` de cada `PUT`. Con eso:
  - sube los ficheros que faltan o cuyo SHA-1 difiere;
  - crea las carpetas que faltan, de padres a hijos;
  - borra lo que sobra en remoto (la entrada más alta) o cambió de tipo. Lo borrado va a la papelera de Nextcloud.
  
  Un fallo en un fichero no para la réplica: se sigue con el resto y se devuelve el error agregado.
- **Protecciones del destino.**
  - No se replica un directorio sin `.obsidian/` (lo crea `bootstrap-vault`) ni un vault sin ficheros.
  - Una réplica que borraría más de la mitad de los ficheros remotos (y más de 20) se detiene, salvo con `publish-nextcloud -forzar`. Cubre un `VAULT_DIR` equivocado o montado a medias.
  - `NEXTCLOUD_DIR` y toda ruta que se sube, crea o borra se validan: sin segmentos vacíos, `.` ni `..`. La réplica nunca opera fuera de la carpeta ni sobre la carpeta entera.
  - `NEXTCLOUD_URL` debe ser `http(s)://host` sin credenciales. Con `http` hacia un host no local se avisa de que la contraseña viaja sin cifrar.
  - No se siguen redirecciones (`net/http` convertiría un `PUT` redirigido en `GET`), y un `PUT` solo cuenta como subido con 201 o 204.
- **Cuándo se replica.**
  - `correducloud publish-nextcloud`: una vez, o cada `-intervalo` con `-vigilar`.
  - `correducloud worker` con `NEXTCLOUD_URL`: al arrancar y tras cada pasada que publica algo, cuando la outbox queda vacía. Si la réplica falla, se reintenta tras 1 minuto, doblando la espera con cada fallo seguido hasta 30 minutos (por ejemplo con credenciales malas, para no disparar la protección anti fuerza bruta de Nextcloud).
- **Despliegue.** Un *hook* de la imagen oficial (`post-installation` y `before-starting`), idempotente, instala la app desde el *tarball* del tag de GitHub en `custom_apps/`, comprobando un SHA-256 fijado (`MARKDOWN_WIKI_SHA256`) y sustituyendo la versión instalada solo si todo ha ido bien, la habilita, crea el grupo, el usuario de servicio y su carpeta, y fija la preferencia `markdown_wiki` / `wiki_root` = `/eiac` para el usuario de servicio y los miembros del grupo. Un servicio `nc-setup` crea la compartición por la API OCS.

## Consecuencias

**Positivas**

- Consulta desde el navegador, con usuarios, grupos y auditoría de Nextcloud, sin tocar el publicador ni el formato del vault.
- La réplica es reproducible: la carpeta remota se puede borrar y se reconstruye en la siguiente pasada.
- Los lectores no pueden modificar la réplica (compartición de solo lectura), así que no hay conflictos con las notas generadas.

**Negativas y riesgos**

| Riesgo | Mitigación |
|---|---|
| Markdown Wiki 0.1.x es joven y solo resuelve enlaces Markdown relativos: **no muestra `[[wikilinks]]`, propiedades YAML ni paneles Bases** como Obsidian | Canal secundario de consulta; Obsidian sigue siendo la interfaz completa. La versión de la app está fijada (`MARKDOWN_WIKI_VERSION`). |
| **Datos personales y de salud en otro servidor** | Mismo nivel de acceso que el vault: compartir solo con el grupo autorizado; TLS delante de Nextcloud; contraseña de aplicación para el usuario de servicio. |
| Réplica serie: un vault grande tarda (≈ 2 min la primera vez y ≈ 30 s sin cambios para 240 ficheros y 190 carpetas) | Solo se transfiere lo que cambió; el worker replica al vaciar la outbox, no por evento. |
| Lectores añadidos al grupo después del arranque no tienen `wiki_root` hasta el siguiente reinicio | Reiniciar el contenedor o ejecutar el *hook* a mano ([deploy/nextcloud/README.md](../../deploy/nextcloud/README.md)). |
| Papelera y versiones crecen con cada réplica | Retención `NC_RETENCION` (por defecto `auto, 7`) fijada por el *hook*. **Es un ajuste de toda la instancia**: afecta a todos los usuarios, y es también la ventana para recuperar de la papelera lo que borre la réplica. |
| Los errores y avisos de la réplica nombran rutas del vault, que llevan nombres de cliente y números de póliza | Igual que los logs del publicador: los logs se tratan como datos personales (acceso restringido y retención limitada). Las credenciales nunca aparecen. |
| Dos procesos replicando a la vez (`worker` con `NEXTCLOUD_URL` y `publish-nextcloud -vigilar`) se pisan | Usar uno solo de los dos. |
