#!/bin/sh
# Configura Nextcloud para recibir la réplica del vault de CorreduCloud
# (ADR 0003, deploy/nextcloud/README.md). Lo ejecuta la imagen oficial como
# hook post-installation y before-starting, con el usuario www-data y antes de
# arrancar Apache. Es idempotente: cada paso comprueba si ya está hecho.
#
#   1. Instala la app Markdown Wiki (markdown_wiki) desde su release de GitHub,
#      en la versión MARKDOWN_WIKI_VERSION, y la activa.
#   2. Crea el grupo CORREDU_NC_GROUP (lectores del wiki) y el usuario de
#      servicio CORREDU_NC_USER, que es el que escribe por WebDAV.
#   3. Crea la carpeta CORREDU_NC_DIR en los ficheros del usuario de servicio y
#      la fija como raíz de su wiki (preferencia markdown_wiki/wiki_root).
#   4. Fija esa misma raíz a los miembros del grupo que aún no tengan una: es
#      donde ven la carpeta compartida (la comparte el servicio nc-setup).
#   5. Limita la papelera y las versiones, que la réplica haría crecer.
set -eu

: "${CORREDU_NC_USER:?falta CORREDU_NC_USER}"
: "${CORREDU_NC_PASSWORD:?falta CORREDU_NC_PASSWORD}"
CORREDU_NC_DIR="${CORREDU_NC_DIR:-eiac}"
CORREDU_NC_GROUP="${CORREDU_NC_GROUP:-correduria}"
MARKDOWN_WIKI_VERSION="${MARKDOWN_WIKI_VERSION:-0.1.2}"
APP=markdown_wiki
RAIZ="/$(echo "$CORREDU_NC_DIR" | sed 's#^/*##; s#/*$##')"

occ() { php /var/www/html/occ --no-interaction "$@"; }
log() { echo "[correducloud] $*"; }

if ! occ status --output=json | grep -q '"installed":true'; then
    log "Nextcloud aún no está instalado: se configura en el siguiente arranque"
    exit 0
fi

# 1. Markdown Wiki --------------------------------------------------------------
instalada=$(occ config:app:get "$APP" installed_version 2>/dev/null || true)
if [ "$instalada" != "$MARKDOWN_WIKI_VERSION" ]; then
    destino=/var/www/html/custom_apps/$APP
    url="https://github.com/JoaoMSacramento/markdown-wiki/archive/refs/tags/v${MARKDOWN_WIKI_VERSION}.tar.gz"
    log "instalando $APP $MARKDOWN_WIKI_VERSION desde $url (había: ${instalada:-ninguna})"
    tmp=$(mktemp -d)
    curl -fsSL "$url" -o "$tmp/app.tar.gz"
    rm -rf "$destino"
    mkdir -p "$destino"
    tar -xzf "$tmp/app.tar.gz" -C "$destino" --strip-components=1
    rm -rf "$tmp"
    if [ ! -f "$destino/appinfo/info.xml" ] || [ ! -f "$destino/js/markdown_wiki.js" ]; then
        log "ERROR: el release de $APP no trae appinfo/info.xml o js/markdown_wiki.js"
        exit 1
    fi
fi
if ! occ app:list --enabled --output=json | grep -q "\"$APP\""; then
    occ app:enable "$APP"
fi
if [ -n "$instalada" ] && [ "$instalada" != "$MARKDOWN_WIKI_VERSION" ]; then
    occ upgrade # aplica las migraciones de la versión nueva, si las hay
fi

# 2. Grupo de lectores y usuario de servicio -------------------------------------
if ! occ group:info "$CORREDU_NC_GROUP" >/dev/null 2>&1; then
    occ group:add "$CORREDU_NC_GROUP"
fi
if ! occ user:info "$CORREDU_NC_USER" >/dev/null 2>&1; then
    log "creando el usuario de servicio $CORREDU_NC_USER"
    OC_PASS="$CORREDU_NC_PASSWORD" occ user:add --password-from-env \
        --display-name="CorreduCloud (réplica del vault)" "$CORREDU_NC_USER"
fi

# 3. Carpeta del wiki del usuario de servicio -------------------------------------
datos=$(occ config:system:get datadirectory)
carpeta="$datos/$CORREDU_NC_USER/files$RAIZ"
if [ ! -d "$carpeta" ]; then
    log "creando $RAIZ en los ficheros de $CORREDU_NC_USER"
    mkdir -p "$carpeta"
    occ files:scan --path="/$CORREDU_NC_USER/files" >/dev/null
fi
occ user:setting "$CORREDU_NC_USER" "$APP" wiki_root "$RAIZ"

# 4. Raíz del wiki de los lectores (la carpeta compartida aparece como $RAIZ) ----
occ group:list --output=json | php -r '
    $g = json_decode(stream_get_contents(STDIN), true)[$argv[1]] ?? [];
    foreach ($g as $uid) { echo $uid, "\n"; }' "$CORREDU_NC_GROUP" |
while read -r uid; do
    [ -z "$uid" ] || [ "$uid" = "$CORREDU_NC_USER" ] && continue
    # occ user:setting sale con error si la preferencia no existe (y lo dice
    # por la salida estándar, así que no vale mirar si imprime algo).
    if ! occ user:setting "$uid" "$APP" wiki_root >/dev/null 2>&1; then
        occ user:setting "$uid" "$APP" wiki_root "$RAIZ"
        log "raíz del wiki de $uid: $RAIZ"
    fi
done

# 5. Papelera y versiones: la réplica sustituye y borra ficheros a menudo --------
occ config:system:set trashbin_retention_obligation --value="auto, 7"
occ config:system:set versions_retention_obligation --value="auto, 7"

log "listo: $APP $MARKDOWN_WIKI_VERSION, usuario $CORREDU_NC_USER, wiki en $RAIZ"
