# Publicador del vault de Obsidian

Cómo pasan los datos de PostgreSQL al vault de Obsidian (PENDIENTES 3.7, ticket CC-21, [ADR 0002](adr/0002-vault-obsidian.md)). Qué notas, nombres, propiedades y paneles se generan está en [obsidian-vault.md](obsidian-vault.md).

## Subcomandos

| Subcomando | Variables | Qué hace |
|---|---|---|
| `correducloud bootstrap-vault` | `VAULT_DIR` | Crea `Clientes/`, `Paneles/`, `_EIAC/Informes/` y `_EIAC/Adjuntos/`, escribe `Inicio.md` y los paneles `.base` si no existen y, solo si no hay `.obsidian/`, una configuración mínima. Comprueba que se puede escribir y renombrar en el vault. Idempotente: no sobrescribe nada. |
| `correducloud worker` | `DB_DSN`, `VAULT_DIR` | Consume la outbox sin parar: tras una pasada con el lote lleno sigue; si no, espera `-intervalo` (5 s por defecto). Termina con SIGINT/SIGTERM. |
| `correducloud worker -una-vez` | ídem | Vacía la outbox y termina (útil tras una carga o en cron). |

```bash
correducloud bootstrap-vault          # una vez, al preparar el vault
correducloud ingest -vigilar &        # buzón EIAC → BD + outbox
correducloud worker                   # outbox → vault
```

## Flujo

```
ingesta (misma transacción que los datos)          worker
  INSERT outbox (CLIENTE|POLIZA|RECIBO|SINIESTRO)    ReservarOutbox (lote, plazo 5 min, SKIP LOCKED)
  INSERT outbox (FICHERO) al cerrar el fichero  ──►  por evento: leer BD → render → vault → documento
                                                     MarkOutboxPublicado | MarkOutboxFallido (backoff)
```

1. **Reserva.** `ReservarOutbox` toma hasta 100 eventos pendientes (`FOR UPDATE SKIP LOCKED`) y los aplaza 5 minutos. No hay transacción abierta mientras se escriben ficheros: si el worker se cae, los eventos vuelven a estar disponibles al vencer el plazo. Varios workers pueden trabajar a la vez.
2. **Publicación.** Cada evento regenera la nota de su agregado y las que muestran sus datos:

   | Evento | Notas que regenera |
   |---|---|
   | `CLIENTE` | Ficha del cliente |
   | `POLIZA` | Nota de la póliza y fichas de todos sus intervinientes |
   | `RECIBO` | Nota del recibo, de su póliza y fichas de los intervinientes |
   | `SINIESTRO` | Nota del siniestro (con sus mensajes y adjuntos), de su póliza y fichas de los intervinientes |
   | `FICHERO` | Informe de ingesta en `_EIAC/Informes/` |
   | `DELETE`, o un agregado que ya no existe | Retira su nota (si un usuario la editó, la conserva como copia) |

   En una misma pasada cada nota se genera una sola vez: los datos se leen después de reservar los eventos.
3. **Resultado.** Si el evento se publica, `MarkOutboxPublicado`. Si falla, `MarkOutboxFallido` guarda el error y lo aplaza (`10 s · 2^intentos`, máximo 1 hora); el resto del lote sigue.

## Escritura de una nota

| Situación | Qué hace |
|---|---|
| El fichero ya tiene ese contenido | Nada: ni fichero temporal ni renombrado (la carpeta tampoco cambia de fecha). No se toca la BD. |
| No existe, o coincide con la última versión publicada (`documento.sha256`) | Escritura atómica: temporal `.correducloud-*.tmp` en la misma carpeta y `rename`. |
| Existe y no coincide con la publicada | Lo editó un usuario (o no es del publicador): se conserva como `<nombre> (editado AAAA-MM-DD).md` (con un número si ya hay otra ese día) y se escribe la nueva. Queda un aviso en el log. |
| La nota cambia de ruta (otro nombre o carpeta) | Se retira la anterior, con la misma regla de ediciones, y se escribe la nueva. |

La nota se registra en `documento` (`agregado`, `agregado_id`, `vault_path`, `sha256`, `generado = true`) con sus etiquetas en `documento_etiqueta` (las que faltan se crean en `etiqueta`), solo si cambia.

Republicar sin cambios no modifica ningún fichero ni fila: la propiedad `actualizado` de cada nota es la última modificación de los datos que muestra, no la hora de publicación, y fijar `vault_carpeta` no cambia `actualizado_en` (migración `000011`).

## Carpetas y renombrados

La carpeta de cada cliente, póliza y siniestro se calcula a partir de sus datos (`render.CarpetaCliente`, `CarpetaPoliza`, `CarpetaSiniestro`) y se compara con la guardada en `vault_carpeta`:

- Primera publicación: se guarda.
- Distinta (cambia el nombre del cliente, el tomador de una póliza…): `os.Rename` de la carpeta con todo su contenido, también `Documentación/` y `Documentos/` de los usuarios. Después `FijarCarpeta` actualiza en una transacción `vault_carpeta`, las rutas de `documento` (`MoverDocumentosCarpeta`) y las carpetas de las pólizas y siniestros que cuelgan de ella, y encola las notas que enlazan a la renombrada:
  - Cliente: sus pólizas y los recibos y siniestros de las que es tomador (`EncolarDependientesCliente`).
  - Póliza: sus recibos y siniestros (`EncolarDependientesPoliza`).
- Si la carpeta anterior ya no está en disco (p. ej. un reintento tras mover), solo se actualiza la BD. Si el destino ya existe, el evento falla y se reintenta.

Antes de escribir una póliza, recibo o siniestro se asegura la carpeta del tomador; antes de un recibo, la de su póliza.

`.obsidian/app.json` lleva `alwaysUpdateLinks: false`, para que Obsidian no reescriba enlaces en las notas generadas al ver un renombrado (los genera el publicador).

## Código

| Pieza | Dónde |
|---|---|
| Caso de uso (`Publicador`, `BootstrapVault`) | `internal/app/publicador.go` |
| Puertos (`PublicacionRepo`, `VaultNotas`, vistas `*Vault`) | `internal/ports/publicacion.go` |
| Nombres, rutas, etiquetas y plantillas | `internal/render` (`plantillas/*.md.tmpl`, `estaticos/`) |
| Repositorio | `internal/adapters/postgres/publicacion.go`, `db/queries/publicador.sql`, `ReservarOutbox` en `outbox.sql` |
| Escritura en el vault | `internal/adapters/vault/notas.go` |
| Subcomandos | `cmd/correducloud/main.go` |

## Tests

| Test | Qué cubre |
|---|---|
| `internal/render` | Golden de cada tipo de nota (`testdata/vault/*.md`; regenerar con `go test ./internal/render -update`), nombres y rutas, etiquetas, ficheros fijos. |
| `internal/adapters/vault` | Escritura sin cambios (sin tocar la carpeta), actualización, copias editadas, rutas fuera del vault, retirada, movimiento de carpetas, bootstrap. |
| `internal/app` | Regeneración en cascada sin repetir notas, republicación sin cambios, renombrado de cliente con sus documentos, evento fallido, retirada, bootstrap. |
| `internal/adapters/postgres` (`TestPublicacionVault`, con BD) | Ingesta de los ficheros de prueba, publicación y comparación del vault con `testdata/vault/integracion.golden`; republicar sin cambios no cambia ficheros ni auditoría; renombrado de la tomadora. |
