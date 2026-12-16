#!/bin/sh
# Configura Nextcloud para recibir la réplica del vault de CorreduCloud
# (ADR 0003, deploy/nextcloud/README.md). Lo ejecuta la imagen oficial como
# hook post-installation y before-starting, con el usuario www-data y antes de
# arrancar Apache. Es idempotente: cada paso comprueba si ya está hecho.
#
#   1. Instala la app Markdown Wiki (markdown_wiki) desde su release de GitHub,
#      en la versión MARKDOWN_WIKI_VERSION, comprobando su SHA-256
#      (MARKDOWN_WIKI_SHA256), y la activa.
#   2. Crea el grupo CORREDU_NC_GROUP (lectores del wiki) y el usuario de
#      servicio CORREDU_NC_USER, que es el que escribe por WebDAV.
#   3. Crea la carpeta CORREDU_NC_DIR en los ficheros del usuario de servicio y
#      la fija como raíz de su wiki (preferencia markdown_wiki/wiki_root).
#   4. Fija esa misma raíz a los miembros del grupo que aún no tengan una: es
#      donde ven la carpeta compartida (la comparte el servicio nc-setup).
#   5. Limita la papelera y las versiones, que la réplica haría crecer
#      (NC_RETENCION; es un ajuste de toda la instancia, no solo del servicio).
set -eu

: "${CORREDU_NC_USER:?falta CORREDU_NC_USER}"
: "${CORREDU_NC_PASSWORD:?falta CORREDU_NC_PASSWORD}"
CORREDU_NC_DIR="${CORREDU_NC_DIR:-eiac}"
CORREDU_NC_GROUP="${CORREDU_NC_GROUP:-correduria}"
MARKDOWN_WIKI_VERSION="${MARKDOWN_WIKI_VERSION:-0.1.2}"
MARKDOWN_WIKI_SHA256="${MARKDOWN_WIKI_SHA256:-}"
NC_RETENCION="${NC_RETENCION:-auto, 7}"
APP=markdown_wiki
RAIZ="/$(echo "$CORREDU_NC_DIR" | sed 's#^/*##; s#/*$##')"

# La carpeta va a rutas del disco y a la raíz del wiki: sin "..", ".", vacía
# ni caracteres raros (lo mismo que exige NEXTCLOUD_DIR en CorreduCloud).
case "$RAIZ" in
    / | */./* | */. | */../* | */.. | *//*)
        echo "[correducloud] ERROR: CORREDU_NC_DIR inválida: '$CORREDU_NC_DIR'" >&2
        exit 1 ;;
esac
if printf '%s' "$RAIZ" | grep -q '[^A-Za-z0-9._/ -]'; then
    echo "[correducloud] ERROR: CORREDU_NC_DIR solo admite letras ASCII, números, '.', '_', '-', espacios y '/'" >&2
    exit 1
fi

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
    trap 'rm -rf "$tmp"' EXIT
    # Se descarga y comprueba en un temporal; la app instalada solo se
    # sustituye si todo ha ido bien. Si falla y ya había una versión, se sigue
    # con ella para no impedir el arranque de Nextcloud.
    if curl -fsSL "$url" -o "$tmp/app.tar.gz" &&
        { [ -z "$MARKDOWN_WIKI_SHA256" ] ||
          echo "$MARKDOWN_WIKI_SHA256  $tmp/app.tar.gz" | sha256sum -c - >/dev/null; } &&
        mkdir "$tmp/app" &&
        tar -xzf "$tmp/app.tar.gz" -C "$tmp/app" --strip-components=1 &&
        [ -f "$tmp/app/appinfo/info.xml" ] && [ -f "$tmp/app/js/markdown_wiki.js" ]; then
        [ -n "$MARKDOWN_WIKI_SHA256" ] || log "AVISO: sin MARKDOWN_WIKI_SHA256 no se comprueba la descarga"
        rm -rf "$destino"
        mv "$tmp/app" "$destino"
    elif [ -n "$instalada" ] && [ -f "$destino/appinfo/info.xml" ]; then
        log "ERROR: no se pudo instalar $APP $MARKDOWN_WIKI_VERSION (descarga, SHA-256 o contenido); se mantiene la $instalada"
        MARKDOWN_WIKI_VERSION=$instalada
    else
        log "ERROR: no se pudo instalar $APP $MARKDOWN_WIKI_VERSION (descarga, SHA-256 o contenido)"
        exit 1
    fi
    rm -rf "$tmp"
    trap - EXIT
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
# Sin pipefail en sh: cada paso por separado, para que un fallo pare el script.
grupos=$(occ group:list --output=json)
miembros=$(printf '%s' "$grupos" | php -r '
    $g = json_decode(stream_get_contents(STDIN), true);
    if (!is_array($g)) { fwrite(STDERR, "group:list ilegible\n"); exit(1); }
    foreach ($g[$argv[1]] ?? [] as $uid) { echo $uid, "\n"; }' "$CORREDU_NC_GROUP")
printf '%s\n' "$miembros" | while read -r uid; do
    if [ -z "$uid" ] || [ "$uid" = "$CORREDU_NC_USER" ]; then
        continue
    fi
    # occ user:setting sale con error si la preferencia no existe (y lo dice
    # por la salida estándar, así que no vale mirar si imprime algo).
    if ! occ user:setting "$uid" "$APP" wiki_root >/dev/null 2>&1; then
        occ user:setting "$uid" "$APP" wiki_root "$RAIZ"
        log "raíz del wiki de $uid: $RAIZ"
    fi
done

# 5. Papelera y versiones: la réplica sustituye y borra ficheros a menudo --------
occ config:system:set trashbin_retention_obligation --value="$NC_RETENCION"
occ config:system:set versions_retention_obligation --value="$NC_RETENCION"

log "listo: $APP $MARKDOWN_WIKI_VERSION, usuario $CORREDU_NC_USER, wiki en $RAIZ"
