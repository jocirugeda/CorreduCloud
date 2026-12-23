#!/bin/sh
# Arranca el MVP (make stack-up) y espera a que esté listo.
#
# No usa `docker compose up --wait`: falla en cuanto termina un servicio de un
# solo uso (corredu-migrate, corredu-seed, corredu-vault, nc-setup), aunque
# termine con 0. En su lugar, espera a que terminen, comprueba su código de
# salida y que la ingesta y el publicador queden en marcha.
#
#   scripts/stack-up.sh docker compose -f deploy/docker-compose.yml --env-file deploy/.env
set -eu

[ $# -gt 0 ] || { echo "uso: $0 <orden docker compose…>" >&2; exit 2; }

UNA_VEZ="corredu-migrate corredu-seed corredu-vault nc-setup"
EN_MARCHA="corredu-db corredu-ingest corredu-worker nextcloud"

"$@" up -d --build
# nc-setup espera a que Nextcloud esté sano: su fin marca que todo está listo.
"$@" wait $UNA_VEZ >/dev/null

fallo=0
for s in $UNA_VEZ; do
	codigo=$("$@" ps -a --format '{{.ExitCode}}' "$s")
	if [ "$codigo" != "0" ]; then
		echo "stack-up: $s terminó con código $codigo; mira: docker compose logs $s" >&2
		fallo=1
	fi
done
for s in $EN_MARCHA; do
	estado=$("$@" ps -a --format '{{.State}}' "$s")
	if [ "$estado" != "running" ]; then
		echo "stack-up: $s no está en marcha ($estado); mira: docker compose logs $s" >&2
		fallo=1
	fi
done
[ "$fallo" -eq 0 ] || exit 1
echo "stack-up: MVP en marcha"
