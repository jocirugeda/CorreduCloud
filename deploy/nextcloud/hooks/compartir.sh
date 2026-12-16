#!/bin/sh
# Comparte las carpetas de las réplicas del usuario de servicio, en solo
# lectura, con el grupo de lectores: CORREDU_NC_DIR (vault de Obsidian, ADR
# 0003) y CORREDU_NC_MD_DIR (versión Markdown puro, ADR 0004; vacía: sin
# ella). Lo ejecuta el servicio nc-setup cuando Nextcloud ya responde, porque
# los recursos compartidos se crean por la API OCS y no con occ. Idempotente:
# si un recurso ya existe, no hace nada. Las carpetas las crea y valida el
# hook correducloud.sh.
set -eu

: "${CORREDU_NC_USER:?falta CORREDU_NC_USER}"
: "${CORREDU_NC_PASSWORD:?falta CORREDU_NC_PASSWORD}"
CORREDU_NC_DIR="${CORREDU_NC_DIR:-eiac}"
CORREDU_NC_MD_DIR="${CORREDU_NC_MD_DIR-markEiac}"
CORREDU_NC_GROUP="${CORREDU_NC_GROUP:-correduria}"
NC="${NC_INTERNAL_URL:-http://nextcloud}"
API="$NC/ocs/v2.php/apps/files_sharing/api/v1/shares"

ocs() { curl -fsS -u "$CORREDU_NC_USER:$CORREDU_NC_PASSWORD" -H "OCS-APIRequest: true" "$@"; }

compartir() {
    raiz="/$(printf '%s' "$1" | sed 's#^/*##; s#/*$##')"
    # Misma validación que el hook correducloud.sh, por si nc-setup se lanza
    # solo.
    case "$raiz" in
        / | */./* | */. | */../* | */.. | *//*)
            echo "[correducloud] ERROR: carpeta inválida: '$1'" >&2
            exit 1 ;;
    esac
    if printf '%s' "$raiz" | grep -q '[^A-Za-z0-9._/ -]'; then
        echo "[correducloud] ERROR: carpeta con caracteres no admitidos: '$1'" >&2
        exit 1
    fi
    # Sin jq en la imagen: cada recurso en una línea y se busca, como texto
    # fijo, uno de grupo (share_type 1) con ese share_with. Si la carpeta aún
    # no existe (el hook no se ha ejecutado tras añadirla), se avisa y se sigue:
    # se compartirá al relanzar nc-setup.
    if ! compartidos=$(ocs -G "$API" --data-urlencode "path=$raiz" --data-urlencode "format=json"); then
        echo "[correducloud] AVISO: no se pudo consultar $raiz (¿no existe todavía? reinicia nextcloud y relanza nc-setup)" >&2
        return 0
    fi
    if printf '%s' "$compartidos" | tr '{' '\n' | grep -F '"share_type":1,' |
        grep -qF "\"share_with\":\"$CORREDU_NC_GROUP\""; then
        echo "[correducloud] $raiz ya está compartida con $CORREDU_NC_GROUP"
        return 0
    fi
    # shareType 1 = grupo; permissions 1 = solo lectura.
    ocs -X POST "$API" --data-urlencode "path=$raiz" --data-urlencode "shareType=1" \
        --data-urlencode "shareWith=$CORREDU_NC_GROUP" --data-urlencode "permissions=1" \
        --data-urlencode "format=json" >/dev/null
    echo "[correducloud] $raiz compartida en solo lectura con $CORREDU_NC_GROUP"
}

compartir "$CORREDU_NC_DIR"
if [ -n "$CORREDU_NC_MD_DIR" ]; then
    compartir "$CORREDU_NC_MD_DIR"
fi
