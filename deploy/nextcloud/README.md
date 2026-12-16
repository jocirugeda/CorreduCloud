# Nextcloud: segundo canal de publicación del vault

Nextcloud 34 con la app [Markdown Wiki](https://github.com/JoaoMSacramento/markdown-wiki) (`markdown_wiki`), donde CorreduCloud replica el vault de Obsidian por WebDAV ([ADR 0003](../../docs/adr/0003-publicacion-nextcloud.md)).

| Servicio | Qué hace |
|---|---|
| `nextcloud` | Nextcloud (`nextcloud:${NEXTCLOUD_VERSION}-apache`) en `http://localhost:${NC_PORT}`. El *hook* [`hooks/correducloud.sh`](hooks/correducloud.sh) se ejecuta tras la instalación y en cada arranque. |
| `nc-db`, `nc-redis` | PostgreSQL 16 y Redis de Nextcloud (no los de CorreduCloud). |
| `nc-setup` | Al estar Nextcloud sano, comparte la carpeta del wiki en solo lectura con el grupo de lectores ([`hooks/compartir.sh`](hooks/compartir.sh)). Termina al acabar. |
| `nc-cron` | Tareas de fondo de Nextcloud (`cron.sh`). |

El *hook* es idempotente y hace, como `www-data` y con `occ`:

1. Instala `markdown_wiki` (`MARKDOWN_WIKI_VERSION`, por defecto 0.1.2) desde el *tarball* del tag de GitHub en `custom_apps/` si no está o cambió de versión, y la habilita. Comprueba el SHA-256 (`MARKDOWN_WIKI_SHA256`, fijado para 0.1.2; al cambiar de versión, cámbialo con `curl -fsSL <url> | sha256sum`). Solo sustituye la versión instalada si la descarga, la suma y el contenido son correctos; si falla y ya había una versión, sigue con ella.
2. Crea el grupo `CORREDU_NC_GROUP` y el usuario de servicio `CORREDU_NC_USER` con su carpeta `CORREDU_NC_DIR`.
3. Fija la raíz del wiki (`occ user:setting <uid> markdown_wiki wiki_root /eiac`) del usuario de servicio y de los miembros del grupo que no la tengan.
4. Limita la papelera y las versiones (`NC_RETENCION`, por defecto `auto, 7`). **Es un ajuste de toda la instancia**, no solo del usuario de servicio.

`CORREDU_NC_DIR` debe ser una ruta relativa sencilla (letras ASCII, números, `.`, `_`, `-`, espacios y `/`, sin `.` ni `..` como segmento); el *hook* se niega a arrancar si no lo es. Debe coincidir con `NEXTCLOUD_DIR` de CorreduCloud.

## Puesta en marcha

```bash
cd deploy/nextcloud
cp .env.example .env              # cambia TODAS las contraseñas
docker compose up -d              # la primera instalación tarda 1-2 min
docker compose logs -f nextcloud nc-setup  # "[correducloud] listo: …", "… compartida en solo lectura …"
```

Después, en `http://localhost:8080` como administrador:

1. **Contraseña de aplicación del usuario de servicio** (recomendado): entra como `correducloud` → *Configuración personal › Seguridad › Crear nueva contraseña de aplicación*. Úsala como `NEXTCLOUD_PASSWORD` en lugar de la contraseña de inicio de sesión.
2. **Lectores:** crea los usuarios y añádelos al grupo `correduria`. Ven la carpeta `eiac` compartida en solo lectura. Para fijarles la raíz del wiki sin esperar al siguiente reinicio:

   ```bash
   docker compose exec -u www-data nextcloud sh /docker-entrypoint-hooks.d/before-starting/50-correducloud.sh
   ```

   (o cada usuario, en la app Markdown Wiki, elige `/eiac` como raíz).

## Replicar el vault

En el `.env` de CorreduCloud:

```bash
NEXTCLOUD_URL=http://localhost:8080
NEXTCLOUD_USER=correducloud
NEXTCLOUD_PASSWORD=<contraseña de aplicación>
NEXTCLOUD_DIR=eiac
```

```bash
correducloud publish-nextcloud              # una réplica y termina
correducloud publish-nextcloud -vigilar     # cada 5 min (-intervalo)
correducloud publish-nextcloud -forzar      # aunque borre más de la mitad del destino
correducloud worker                         # con NEXTCLOUD_URL, replica al arrancar y tras publicar
```

La réplica sube solo lo que cambió (compara el SHA-1 que Nextcloud guarda de cada fichero), crea las carpetas que faltan y borra de `eiac/` lo que ya no está en el vault. No toca nada fuera de esa carpeta (las rutas y `NEXTCLOUD_DIR` se validan). No replica un directorio sin `.obsidian/` y se detiene si fuese a borrar más de la mitad de los ficheros remotos, salvo con `-forzar`. Usa un solo proceso de réplica (el `worker` con `NEXTCLOUD_URL` o `publish-nextcloud -vigilar`, no los dos). Detalle en [docs/publicador.md](../../docs/publicador.md#réplica-en-nextcloud).

## Producción

- Pon un proxy TLS delante, fija `NC_TRUSTED_DOMAINS` (dominio público) y `NC_OVERWRITEPROTOCOL=https`, y usa `NEXTCLOUD_URL=https://…` (con `http` hacia un host no local, CorreduCloud avisa de que la contraseña viaja sin cifrar). El puerto `NC_PORT` se publica en todas las interfaces: limítalo (`127.0.0.1:8080:80`) si solo debe verlo el proxy.
- `CORREDU_NC_PASSWORD` es la contraseña de inicio de sesión del usuario de servicio y queda en el entorno de los contenedores `nextcloud` y `nc-setup`. CorreduCloud debe usar una contraseña de aplicación distinta (`NEXTCLOUD_PASSWORD`).
- El vault contiene datos de salud: comparte `eiac` solo con el grupo autorizado.
- Copias: volúmenes `nc-db` y `nextcloud`. La carpeta `eiac` se puede reconstruir desde el vault con `publish-nextcloud`.

## Limitaciones conocidas

- Markdown Wiki 0.1.x solo resuelve enlaces Markdown relativos: los `[[wikilinks]]`, las propiedades YAML y los paneles `.base` del vault se ven como texto. Obsidian sigue siendo la interfaz completa.
- La réplica es serie (un `PROPFIND` por carpeta): unos 30 s sin cambios para un vault de 240 ficheros y 190 carpetas.
- La versión mínima de Nextcloud para Markdown Wiki 0.1.2 es la 31.

## Bajar el entorno

```bash
docker compose down        # conserva los datos
docker compose down -v     # borra también los volúmenes
```
