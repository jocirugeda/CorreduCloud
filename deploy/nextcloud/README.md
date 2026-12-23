# Nextcloud: segundo canal de publicación del vault

Nextcloud 34 con la app [Markdown Wiki](https://github.com/JoaoMSacramento/markdown-wiki) (`markdown_wiki`), donde CorreduCloud replica por WebDAV el vault de Obsidian tal cual en `eiac` ([ADR 0003](../../docs/adr/0003-publicacion-nextcloud.md)) y su versión en Markdown puro, con enlaces relativos y sin sintaxis de Obsidian, en `markEiac` ([ADR 0004](../../docs/adr/0004-version-markdown-puro.md)). `markEiac` es la raíz del wiki por defecto.

| Servicio | Qué hace |
|---|---|
| `nextcloud` | Nextcloud (`nextcloud:${NEXTCLOUD_VERSION}-apache`) en `http://localhost:${NC_PORT}`. El *hook* [`hooks/correducloud.sh`](hooks/correducloud.sh) se ejecuta tras la instalación y en cada arranque. |
| `nc-db`, `nc-redis` | PostgreSQL 16 y Redis de Nextcloud (no los de CorreduCloud). |
| `nc-setup` | Al estar Nextcloud sano, comparte `eiac` y `markEiac` en solo lectura con el grupo de lectores, e `ia-local` solo con el grupo `correduria-ia` ([`hooks/compartir.sh`](hooks/compartir.sh)). Termina al acabar. |
| `nc-cron` | Tareas de fondo de Nextcloud (`cron.sh`). |

El *hook* es idempotente y hace, como `www-data` y con `occ`:

1. Instala `markdown_wiki` (`MARKDOWN_WIKI_VERSION`, por defecto 0.1.2) desde el *tarball* del tag de GitHub en `custom_apps/` si no está o cambió de versión, y la habilita. Comprueba el SHA-256 (`MARKDOWN_WIKI_SHA256`, fijado para 0.1.2; al cambiar de versión, cámbialo con `curl -fsSL <url> | sha256sum`). Solo sustituye la versión instalada si la descarga, la suma y el contenido son correctos; si falla y ya había una versión, sigue con ella.
2. Crea el grupo `CORREDU_NC_GROUP` y el usuario de servicio `CORREDU_NC_USER` con sus carpetas `CORREDU_NC_DIR` (vault, `eiac`), `CORREDU_NC_MD_DIR` (versión Markdown, `markEiac`; vacía: sin ella) y `CORREDU_NC_IA_DIR` (wiki para la IA local, `ia-local`, [ADR 0008](../../docs/adr/0008-ia-local-en-nextcloud.md); vacía: sin ella). Con esta última crea también el grupo `CORREDU_NC_IA_GROUP` (`correduria-ia`), vacío.
3. Fija la raíz del wiki (`occ user:setting <uid> markdown_wiki wiki_root /markEiac`) del usuario de servicio y de los miembros del grupo que no la tengan. Es `CORREDU_NC_WIKI_DIR`, por defecto la versión Markdown; debe ser una de las dos carpetas.
4. Limita la papelera y las versiones (`NC_RETENCION`, por defecto `auto, 7`). **Es un ajuste de toda la instancia**, no solo del usuario de servicio.

`CORREDU_NC_DIR`, `CORREDU_NC_MD_DIR` y `CORREDU_NC_IA_DIR` deben ser rutas relativas sencillas (letras ASCII, números, `.`, `_`, `-`, espacios y `/`, sin `.` ni `..` como segmento) y no estar una dentro de otra; el *hook* se niega a arrancar si no lo son. Deben coincidir con `NEXTCLOUD_DIR`, `NEXTCLOUD_MD_DIR` y `NEXTCLOUD_IA_DIR` de CorreduCloud. Si desactivas la versión Markdown en el *hook* (`CORREDU_NC_MD_DIR=`), quita también `markdown` de `NEXTCLOUD_CANALES`; si no, CorreduCloud crearía `markEiac` sin compartirla. Si `nc-setup` no encuentra una carpeta (por ejemplo, se añadió sin reiniciar `nextcloud`), avisa y sigue: reinicia `nextcloud` y relanza `nc-setup`.

## Puesta en marcha

```bash
cd deploy/nextcloud
cp .env.example .env              # cambia TODAS las contraseñas
docker compose up -d              # la primera instalación tarda 1-2 min
docker compose logs -f nextcloud nc-setup  # "[correducloud] listo: …", "… compartida en solo lectura …"
```

Después, en `http://localhost:8080` como administrador:

1. **Contraseña de aplicación del usuario de servicio** (recomendado): entra como `correducloud` → *Configuración personal › Seguridad › Crear nueva contraseña de aplicación*. Úsala como `NEXTCLOUD_PASSWORD` en lugar de la contraseña de inicio de sesión.
2. **Lectores:** crea los usuarios y añádelos al grupo `correduria`. Ven las carpetas `eiac` y `markEiac` compartidas en solo lectura. Para fijarles la raíz del wiki sin esperar al siguiente reinicio:

   ```bash
   docker compose exec -u www-data nextcloud sh /docker-entrypoint-hooks.d/before-starting/50-correducloud.sh
   ```

   (o cada usuario, en la app Markdown Wiki, elige `/markEiac` como raíz). Los lectores que ya tenían una raíz la conservan.
3. **Equipo de la IA local** (si se replica el canal `ia_local`): crea un usuario para ese equipo y añádelo **solo** a `correduria-ia`. En el equipo, el cliente de escritorio de Nextcloud sincroniza la carpeta `ia-local` ([ia-local.md](../../docs/ia-local.md#distribución-por-nextcloud)).

## Replicar el vault

En el `.env` de CorreduCloud:

```bash
NEXTCLOUD_URL=http://localhost:8080
NEXTCLOUD_USER=correducloud
NEXTCLOUD_PASSWORD=<contraseña de aplicación>
NEXTCLOUD_DIR=eiac
# Versión Markdown puro: se genera en MARKDOWN_DIR (fuera de VAULT_DIR) y se replica en NEXTCLOUD_MD_DIR
MARKDOWN_DIR=./data/markdown
NEXTCLOUD_MD_DIR=markEiac
# Agenda de contactos por CardDAV (necesita DB_DSN y la app Contactos; definir la libreta la activa)
NEXTCLOUD_CONTACTOS_LIBRETA=correducloud
# NEXTCLOUD_CONTACTOS_GRUPO=correduria   # comparte la libreta de solo lectura con este grupo
# NEXTCLOUD_CANALES=markdown   # solo algunos canales (obsidian, markdown, contactos)
```

```bash
correducloud publish-nextcloud              # una réplica de cada canal y termina
correducloud publish-nextcloud -canal markdown  # solo la versión Markdown
correducloud publish-nextcloud -canal contactos # solo la agenda CardDAV (ADR 0005)
correducloud export-markdown                # solo genera MARKDOWN_DIR, sin Nextcloud
correducloud publish-nextcloud -vigilar     # cada 5 min (-intervalo)
correducloud publish-nextcloud -forzar      # aunque borre más de la mitad del destino
correducloud worker                         # con NEXTCLOUD_URL, replica al arrancar y tras publicar (y genera MARKDOWN_DIR)
```

La réplica sube solo lo que cambió (compara el SHA-1 que Nextcloud guarda de cada fichero), crea las carpetas que faltan y borra de `eiac/` lo que ya no está en el vault. No toca nada fuera de esa carpeta (las rutas y `NEXTCLOUD_DIR` se validan). No replica un directorio sin `.obsidian/` y se detiene si fuese a borrar más de la mitad de los ficheros remotos, salvo con `-forzar`. La versión Markdown se regenera antes de replicarla y solo se escribe en un `MARKDOWN_DIR` vacío o generado por CorreduCloud (marca `.correducloud-markdown`). Usa un solo proceso de réplica (el `worker` con `NEXTCLOUD_URL` o `publish-nextcloud -vigilar`, no los dos). Detalle en [docs/publicador.md](../../docs/publicador.md#réplica-en-nextcloud) y guía de operación en [docs/nextcloud.md](../../docs/nextcloud.md).

La agenda CardDAV usa el servidor DAV de Nextcloud, que viene incluido. Para verla en el navegador hace falta la app Contactos: `docker compose exec -u www-data nextcloud php occ app:install contacts`. Con `NEXTCLOUD_CONTACTOS_GRUPO=correduria` la libreta se comparte en solo lectura con el mismo grupo de lectores.

## Producción

- Pon un proxy TLS delante, fija `NC_TRUSTED_DOMAINS` (dominio público) y `NC_OVERWRITEPROTOCOL=https`, y usa `NEXTCLOUD_URL=https://…` (con `http` hacia un host no local, CorreduCloud avisa de que la contraseña viaja sin cifrar). El puerto `NC_PORT` se publica en todas las interfaces: limítalo (`127.0.0.1:8080:80`) si solo debe verlo el proxy.
- `CORREDU_NC_PASSWORD` es la contraseña de inicio de sesión del usuario de servicio y queda en el entorno de los contenedores `nextcloud` y `nc-setup`. CorreduCloud debe usar una contraseña de aplicación distinta (`NEXTCLOUD_PASSWORD`).
- El vault contiene datos de salud: comparte `eiac` y `markEiac` solo con el grupo autorizado.
- Copias: volúmenes `nc-db` y `nextcloud`. Las carpetas `eiac` y `markEiac` se pueden reconstruir desde el vault con `publish-nextcloud`.

## Limitaciones conocidas

- Markdown Wiki 0.1.x solo resuelve enlaces Markdown relativos a ficheros `.md`.
  - En `eiac`, los `[[wikilinks]]`, las propiedades YAML y los paneles `.base` del vault se ven como texto. Por eso existe `markEiac`.
  - En `markEiac` todo navega y los paneles se ven como tablas (con sus datos en el momento de la generación, no como vistas dinámicas). La portada tiene índices de clientes e informes. Los enlaces a adjuntos (PDF) no se abren desde el wiki, sino desde la app Archivos.
  - Obsidian sigue siendo la interfaz completa.
- La réplica es serie (un `PROPFIND` por carpeta): unos 30 s sin cambios para un vault de 240 ficheros y 190 carpetas.
- La versión mínima de Nextcloud para Markdown Wiki 0.1.2 es la 31.

## Bajar el entorno

```bash
docker compose down        # conserva los datos
docker compose down -v     # borra también los volúmenes
```
