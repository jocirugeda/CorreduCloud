# Despliegue del MVP: motor EIAC + Nextcloud en un único compose

Guía de operación de [`deploy/docker-compose.yml`](../deploy/docker-compose.yml) ([ADR 0007](adr/0007-contenedores-y-ci.md)). Levanta, con un solo comando, el motor de procesamiento de ficheros EIAC y Nextcloud con Markdown Wiki: los ficheros que se dejan en el buzón aparecen publicados en Nextcloud sin más pasos.

## Servicios

| Servicio | Imagen | Qué hace |
|---|---|---|
| `corredu-db` | `postgres:16-alpine` | Repositorio unificado (fuente de verdad). Sin puerto publicado. |
| `corredu-migrate` | `migrate/migrate:v4.18.1` | Aplica `db/migrations` y termina. |
| `corredu-seed` | `postgres:16-alpine` | Carga `db/seed` (idempotente) y termina. |
| `corredu-vault` | `correducloud` | `bootstrap-vault`: prepara el vault y termina. |
| `corredu-ingest` | `correducloud` | `ingest -vigilar`: valida (XSD), lee y guarda cada fichero del buzón, y lo mueve a `procesados/AAAA-MM/` o `rechazados/`. |
| `corredu-worker` | `correducloud` | `worker`: vacía la outbox en el vault, genera la versión Markdown y la wiki para la IA local, y replica los canales `obsidian`, `markdown` e `ia_local` en Nextcloud por la red interna (`http://nextcloud`). |
| `nextcloud`, `nc-db`, `nc-redis`, `nc-cron`, `nc-setup` | | El compose de [deploy/nextcloud/](../deploy/nextcloud/README.md), incluido tal cual: crea el usuario de servicio, el grupo de lectores y las carpetas `eiac` y `markEiac`, y las comparte en solo lectura. También crea `ia-local` y el grupo `correduria-ia`, el único con el que se comparte esa carpeta ([ADR 0008](adr/0008-ia-local-en-nextcloud.md)). |

La imagen `correducloud` sale del [`Dockerfile`](../Dockerfile): `debian:bookworm-slim` con `xmllint`, usuario sin privilegios (uid 10001) y el binario compilado sin CGO.

Volúmenes con nombre: `corredu-db`, `corredu-inbox` (buzón), `corredu-vault`, `corredu-markdown`, `corredu-ia` (wiki para la IA local), más los de Nextcloud. Los XSD oficiales se montan desde el anfitrión en solo lectura (`CORREDU_XSD_DIR`, por defecto `xsd/` del repositorio).

## Requisitos

- Docker con Compose ≥ 2.20 (por `include:`).
- Los XSD oficiales EIAC en `xsd/v06` y `xsd/v07_1` (`make fetch-xsd` comprueba cuáles faltan y los instala desde la biblioteca de CIMA; ver [ci.md](ci.md#xsd-oficiales-make-fetch-xsd)). **Instálalos antes de dejar el primer fichero:** sin ellos, la ingesta rechaza cada fichero con `XSD_NO_DISPONIBLE` y lo mueve a `rechazados/`. Como queda registrado por su SHA-256, volver a dejarlo después cuenta como duplicado y no se procesa (el subcomando `reprocess` es V2, PENDIENTES 3.8).

## Puesta en marcha

```bash
cp deploy/.env.example deploy/.env   # cambia TODAS las contraseñas (openssl rand -hex 24)
make stack-up                        # comprueba los XSD, construye la imagen y espera a que todo esté listo (1-2 min la primera vez)
make stack-demo                      # deja la cartera de ejemplo (testdata/eiac/ejemplo) en el buzón
make stack-logs                      # sigue la ingesta y la publicación
```

Después, en `http://localhost:${NC_PORT}` (8080 por defecto), entra como el usuario de servicio (`CORREDU_NC_USER`) o como un lector del grupo `correduria`: la cartera está en `markEiac` (raíz de Markdown Wiki) y el vault de Obsidian en `eiac`. La réplica completa de la cartera de ejemplo (unos 500 ficheros) tarda 3 a 5 minutos.

Recomendado tras el primer arranque: crea una contraseña de aplicación para el usuario de servicio (*Configuración personal › Seguridad*), ponla en `NEXTCLOUD_PASSWORD` de `deploy/.env` y relanza el worker (`docker compose -f deploy/docker-compose.yml --env-file deploy/.env up -d corredu-worker`).

## Dejar ficheros en el buzón

El buzón es el volumen `corredu-inbox`. Para no procesar un fichero a medio copiar, cópialo a una carpeta oculta (el buzón ignora los nombres que empiezan por `.`) y muévelo después: es lo que hace `make stack-demo`.

```bash
C="docker compose -f deploy/docker-compose.yml --env-file deploy/.env"
$C exec -T corredu-ingest mkdir -p /data/inbox/.entrada
tar -C /ruta/a/ficheros -cf - . | $C exec -T corredu-ingest tar -C /data/inbox/.entrada -xf -
$C exec -T corredu-ingest sh -c 'mv /data/inbox/.entrada/*.xml /data/inbox/'
```

La entrada por una carpeta de Nextcloud, donde la correduría arrastra los XML, es la tarea D5 del [ajuste de alcance](ajuste_alcance_Pendientes.md#4-pendientes-para-cerrar-el-mvp).

## Configuración (`deploy/.env`)

Un único fichero para el motor y Nextcloud ([`deploy/.env.example`](../deploy/.env.example)):

| Variable | Para qué |
|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Base de datos del motor. La contraseña va dentro de la URL de conexión: solo letras, números, `-` y `_`. |
| `CORREDU_XSD_DIR` | Carpeta del anfitrión con `v06/` y `v07_1/` (relativa a `deploy/`). |
| `EIAC_MAX_MB`, `EIAC_INTERVALO` | Tamaño máximo de un fichero y espera entre pasadas sobre el buzón. |
| `NEXTCLOUD_CANALES` | Canales replicados (por defecto `obsidian,markdown,ia_local`; `contactos` exige además `NEXTCLOUD_CONTACTOS_LIBRETA`, que el compose no define). Sin `ia_local`, la wiki para la IA solo se genera en el volumen `corredu-ia`. |
| `IA_LOCAL_PRIVACIDAD` | `minimizada` (por defecto) o `seudonimizada` ([ia-local.md](ia-local.md)). |
| `CORREDU_NC_IA_DIR`, `CORREDU_NC_IA_GROUP` | Carpeta de Nextcloud de la wiki para la IA (`ia-local`) y grupo con el que se comparte (`correduria-ia`, vacío al crearse). |
| `NEXTCLOUD_PASSWORD` | Contraseña de aplicación del usuario de servicio. Vacía: se usa `CORREDU_NC_PASSWORD`. |
| `NC_*`, `CORREDU_NC_*`, `MARKDOWN_WIKI_*` | Nextcloud, igual que en [deploy/nextcloud/README.md](../deploy/nextcloud/README.md). `CORREDU_NC_DIR` y `CORREDU_NC_MD_DIR` son también las carpetas de destino del worker. |

`deploy/.env` está en `.gitignore`. Déjalo con permisos `600`.

Los objetivos `make stack-*` ejecutan `docker compose` con un entorno limpio. Así, ni el `.env` raíz (el de desarrollo, que el `Makefile` exporta) ni las variables de tu shell pisan los valores de `deploy/.env`. Si lanzas `docker compose` a mano, recuerda que **las variables del shell ganan a `--env-file`**.

La contraseña de PostgreSQL va en la URL de conexión del motor y de las migraciones, así que es visible con `docker inspect` para quien tenga acceso a Docker en el anfitrión. Admitir *Docker secrets* (`*_FILE`) queda pendiente (PENDIENTES 4.3).

## Operación

```bash
make stack-down                                          # para todo y conserva los volúmenes
docker compose -f deploy/docker-compose.yml --env-file deploy/.env ps -a   # estado (los de un solo uso salen «Exited (0)»)
docker compose -f deploy/docker-compose.yml --env-file deploy/.env exec corredu-ingest ls /data/inbox/rechazados
```

- **Actualizar el motor:** `make stack-up` reconstruye la imagen y vuelve a pasar las migraciones nuevas antes de arrancar la ingesta.
- **Regenerar lo publicado:** todo sale de PostgreSQL. Borrar los volúmenes del vault y de la versión Markdown y relanzar el worker lo vuelve a generar. Las salvaguardas de borrado masivo de la réplica siguen activas ([nextcloud.md](nextcloud.md)).
- **Copia de seguridad:** el volumen `corredu-db` (`pg_dump` desde `corredu-db`) y los de Nextcloud. El vault y la versión Markdown se regeneran.
- **Wiki para la IA local:** el worker la genera en `corredu-ia` y la replica en `ia-local`. Para que llegue a un equipo, añade su usuario de Nextcloud al grupo `correduria-ia` y sincroniza la carpeta con el cliente de escritorio ([ia-local.md](ia-local.md#distribución-por-nextcloud)).
- **Canal opcional:** la agenda CardDAV no está en el compose del MVP. Se ejecuta con `publish-nextcloud -canal contactos` contra la misma base de datos.

### Actualizar una instalación

`make stack-up` aplica la imagen, las migraciones y los servicios nuevos. `deploy/.env` no se toca, así que las variables nuevas toman su valor por defecto del compose, salvo las que ya estén definidas en él:

- **Wiki para la IA en Nextcloud (ADR 0008):** un `deploy/.env` copiado antes de esta versión tiene `NEXTCLOUD_CANALES=obsidian,markdown`. Con él, la wiki se genera, pero no se replica. Añade `ia_local` a la lista (o borra la línea para usar el valor por defecto) y relanza el worker. El *hook* crea la carpeta `ia-local` y el grupo en el siguiente arranque de `nextcloud`, y `nc-setup` la comparte.
- **Notas partidas (ADR 0009):** la migración `000015` encola la republicación de recibos, pólizas, siniestros y compañías, que cambian de ruta (`Recibos/<año>/`, `Compañías/<compañía>/`, `Movimientos/` y `Tramitación/`). `corredu-vault` pone al día los paneles fijos que nadie ha editado. Cuando el worker termina de publicar, la réplica de `obsidian` y la generación de `markdown` se detienen por la salvaguarda de borrado masivo: las rutas antiguas son más de la mitad de los ficheros. Es esperado. Se hace una sola pasada forzada con el worker parado:

  ```sh
  C="docker compose -f deploy/docker-compose.yml --env-file deploy/.env"
  $C stop corredu-worker
  $C run --rm --no-deps corredu-worker publish-nextcloud -forzar
  $C start corredu-worker
  ```

  Las siguientes pasadas ya no la necesitan. Los registros dan `bytes_escritos` y `bytes_subidos` para comprobar que, en adelante, se sube poco.

## Problemas frecuentes

| Síntoma | Causa |
|---|---|
| `corredu-migrate` termina con error de autenticación | La contraseña de `POSTGRES_PASSWORD` cambió después del primer arranque (el volumen conserva la antigua) o lleva caracteres especiales de URL. |
| Los ficheros acaban en `rechazados/` con `XSD_NO_DISPONIBLE` | Faltan los XSD en `CORREDU_XSD_DIR`. Instálalos; los ficheros ya rechazados necesitan `reprocess` (V2) o una base de datos nueva. |
| El worker repite «réplica del vault con errores» con 401 | `NEXTCLOUD_PASSWORD` o `CORREDU_NC_PASSWORD` no coinciden con la del usuario de servicio. |
| `include` no se reconoce | Compose anterior a la 2.20. |
| `corredu-ingest` no arranca: `bind source path does not exist` | No existe `CORREDU_XSD_DIR`. El compose no la crea a propósito (`create_host_path: false`) para no arrancar sin XSD. |
| `make stack-up` dice que un servicio «terminó con código» distinto de 0 | Mira `docker compose … logs <servicio>`. No se usa `up --wait` porque falla con los servicios de un solo uso, aunque terminen bien. |
