#!/bin/sh
# Comparte la carpeta del wiki del usuario de servicio, en solo lectura, con
# el grupo de lectores (ADR 0003). Lo ejecuta el servicio nc-setup cuando
# Nextcloud ya responde, porque los recursos compartidos se crean por la API
# OCS y no con occ. Idempotente: si el recurso ya existe, no hace nada.
set -eu

: "${CORREDU_NC_USER:?falta CORREDU_NC_USER}"
: "${CORREDU_NC_PASSWORD:?falta CORREDU_NC_PASSWORD}"
CORREDU_NC_DIR="${CORREDU_NC_DIR:-eiac}"
CORREDU_NC_GROUP="${CORREDU_NC_GROUP:-correduria}"
NC="${NC_INTERNAL_URL:-http://nextcloud}"
RAIZ="/$(echo "$CORREDU_NC_DIR" | sed 's#^/*##; s#/*$##')"
API="$NC/ocs/v2.php/apps/files_sharing/api/v1/shares"

ocs() { curl -fsS -u "$CORREDU_NC_USER:$CORREDU_NC_PASSWORD" -H "OCS-APIRequest: true" "$@"; }

# Sin jq en la imagen: cada recurso en una línea y se busca, como texto fijo,
# uno de grupo (share_type 1) con ese share_with.
compartidos=$(ocs -G "$API" --data-urlencode "path=$RAIZ" --data-urlencode "format=json")
if printf '%s' "$compartidos" | tr '{' '\n' | grep -F '"share_type":1,' |
    grep -qF "\"share_with\":\"$CORREDU_NC_GROUP\""; then
    echo "[correducloud] $RAIZ ya está compartida con $CORREDU_NC_GROUP"
    exit 0
fi
# shareType 1 = grupo; permissions 1 = solo lectura.
ocs -X POST "$API" --data-urlencode "path=$RAIZ" --data-urlencode "shareType=1" \
    --data-urlencode "shareWith=$CORREDU_NC_GROUP" --data-urlencode "permissions=1" \
    --data-urlencode "format=json" >/dev/null
echo "[correducloud] $RAIZ compartida en solo lectura con $CORREDU_NC_GROUP"
