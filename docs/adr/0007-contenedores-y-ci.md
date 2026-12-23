# ADR 0007 · Imagen del motor, compose único del MVP y CI

- **Estado:** aceptada e implementada (`Dockerfile`, `deploy/docker-compose.yml`, `.github/workflows/`)
- **Fecha:** 2026-12-23
- **Completa a:** [ADR 0003](0003-publicacion-nextcloud.md) (réplica en Nextcloud) y el [ajuste de alcance](../ajuste_alcance_Pendientes.md) (D1 a D3)
- **Afecta a:** despliegue ([despliegue.md](../despliegue.md)), CI y calidad ([ci.md](../ci.md)), `Makefile`, tests de integración

## Contexto

El MVP es un único Docker Compose con el motor de procesamiento de ficheros
EIAC y Nextcloud. Hasta ahora el motor solo se ejecutaba con `go run` sobre
un PostgreSQL de desarrollo, el compose de Nextcloud vivía aparte, no había
CI y los tests de integración dependían de que quien los lanzara tuviera
`TEST_DB_DSN` apuntando a una base de datos migrada.

## Decisiones

1. **Imagen `debian:bookworm-slim` con `libxml2-utils`, no *distroless*.**
   El validador XSD ejecuta `xmllint`. *Distroless* no lo trae, y copiar el
   binario con sus bibliotecas compartidas a mano es frágil. La imagen es
   multi-etapa: compila con `CGO_ENABLED=0` y `-trimpath`, y la etapa final
   solo añade `xmllint`, certificados y `tzdata`. Se ejecuta como el usuario
   `corredu` (uid 10001, sin shell de inicio de sesión). Los XSD oficiales no
   se redistribuyen: se montan en `/app/xsd` en solo lectura.

2. **Un compose que *incluye* el de Nextcloud** (`include:` de Compose ≥ 2.20)
   en lugar de copiarlo. `deploy/nextcloud/docker-compose.yml` sigue
   funcionando solo (`make nc-up`) para quien ya tiene un motor. Las dos
   partes leen el mismo `deploy/.env`.

3. **Arranque por servicios de un solo uso encadenados**:
   `corredu-db` (sano) → `corredu-migrate` (imagen oficial de golang-migrate,
   la misma versión que el `Makefile`) → `corredu-seed` (`psql` de la imagen
   de PostgreSQL; las semillas son idempotentes) → `corredu-ingest`. En
   paralelo, `corredu-vault` ejecuta `bootstrap-vault`. `corredu-worker`
   espera, además, a que Nextcloud esté sano. Así no hace falta un
   subcomando `migrate` en el binario, ni la biblioteca de migraciones en
   la imagen.

4. **Volúmenes con nombre** para la base de datos, el buzón, el vault y la
   versión Markdown. Los crea Docker con el propietario de la imagen
   (uid 10001), sin problemas de permisos con el anfitrión. Para dejar
   ficheros en el buzón, `make stack-demo` los copia con
   `docker compose exec … tar` a una carpeta oculta y los mueve con `mv`. El
   buzón ignora los ficheros ocultos, así que nunca procesa uno a medio
   copiar. La entrada por una carpeta de Nextcloud llega con D5.

5. **La réplica va por la red interna** (`http://nextcloud`). El tráfico
   sin TLS no sale del anfitrión. El aviso del worker sobre `http` es el
   esperado. La contraseña del usuario de servicio llega por variable de
   entorno desde `deploy/.env` (mejor una contraseña de aplicación en
   `NEXTCLOUD_PASSWORD`) y nunca está escrita en el compose.

6. **Tests de integración con `testcontainers-go`.** Sin `TEST_DB_DSN`, el
   paquete `internal/adapters/postgres` levanta un `postgres:16-alpine`
   efímero y le aplica las mismas migraciones y semillas, leídas de `db/`.
   Con `TEST_DB_DSN` usa esa base de datos (es lo que hace la CI, que además
   prueba las migraciones arriba y abajo con la CLI). Sin Docker, o con
   `TEST_CONTAINERS=0` o `-short`, los tests se omiten como antes. Con
   `TEST_REQUIRE_DB=1` (la CI) no tener base de datos es un fallo. Un fallo
   al arrancar el contenedor o al migrar siempre hace fallar el paquete.

7. **CI en GitHub Actions** con trabajos independientes: formato y lint, tests
   con PostgreSQL de servicio, sqlc, seguridad (`govulncheck` y `gitleaks`) e
   imagen más `docker compose config`. Las herramientas van con la versión
   fijada en el `Makefile` y se ejecutan con los mismos objetivos `make` que
   en local. Go es `stable`, para que `govulncheck` no falle por avisos ya
   corregidos de la biblioteca estándar. El *fuzzing* va en un flujo nocturno
   aparte que conserva el corpus entre ejecuciones.

## Consecuencias

- `make stack-up` levanta todo el MVP. Probado en local: 12 ficheros de la
  cartera de ejemplo procesados y 504 notas replicadas en `eiac` y
  `markEiac` (8982 enlaces, ninguno sin resolver).
- La imagen ocupa unos 200 MB, frente a los 30 a 40 MB de una *distroless*.
  Es el precio de `xmllint` y de tener `sh` para depurar.
- `go test ./...` ejecuta los tests de integración en cualquier máquina con
  Docker. La primera vez descarga la imagen de PostgreSQL y la de Ryuk,
  que limpia los contenedores.
- En CI no están los XSD oficiales, así que se omiten los tests que los
  necesitan (`TestPublicacionVault` y los del validador XSD).
- Las contraseñas de `deploy/.env` van dentro de una URL de conexión: deben
  ser alfanuméricas (o con `-` y `_`). Queda pendiente admitir *Docker
  secrets* (`*_FILE`).
