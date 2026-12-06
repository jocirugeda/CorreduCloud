-- name: UpsertCliente :one
-- Alta o actualización idempotente por documento normalizado. Los datos que
-- llegan vacíos no borran los que ya había. La decisión de sobrescribir el
-- nombre cuando difiere mucho corresponde al servicio de unificación.
INSERT INTO cliente (
    tipo_documento, documento, tipo_persona, nombre, apellido1, apellido2, fecha_nacimiento
) VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (documento) DO UPDATE
    SET tipo_documento   = EXCLUDED.tipo_documento,
        tipo_persona     = EXCLUDED.tipo_persona,
        nombre           = EXCLUDED.nombre,
        apellido1        = COALESCE(EXCLUDED.apellido1, cliente.apellido1),
        apellido2        = COALESCE(EXCLUDED.apellido2, cliente.apellido2),
        fecha_nacimiento = COALESCE(EXCLUDED.fecha_nacimiento, cliente.fecha_nacimiento)
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: GetCliente :one
SELECT * FROM cliente
WHERE id = $1;

-- name: GetClienteByDocumento :one
SELECT * FROM cliente
WHERE documento = $1;

-- name: SearchClientes :many
-- Búsqueda de texto completo por nombre y apellidos.
SELECT * FROM cliente
WHERE fusionado_en IS NULL
  AND to_tsvector('spanish',
        nombre || ' ' || coalesce(apellido1, '') || ' ' || coalesce(apellido2, ''))
      @@ plainto_tsquery('spanish', sqlc.arg(texto))
ORDER BY nombre, apellido1, apellido2
LIMIT sqlc.arg(limite);

-- name: SetClienteNextcloud :exec
UPDATE cliente
SET nc_carpeta_path = $2,
    nc_contacto_uid = $3
WHERE id = $1;

-- name: FusionarCliente :exec
UPDATE cliente
SET fusionado_en = sqlc.arg(destino_id)
WHERE id = sqlc.arg(origen_id);

-- name: UpsertContactoCliente :one
INSERT INTO contacto_cliente (cliente_id, tipo, valor, principal, origen_fichero_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (cliente_id, tipo, valor) DO UPDATE
    SET origen_fichero_id = COALESCE(EXCLUDED.origen_fichero_id, contacto_cliente.origen_fichero_id)
RETURNING *;

-- name: ListContactosCliente :many
SELECT * FROM contacto_cliente
WHERE cliente_id = $1
ORDER BY tipo, principal DESC, valor;

-- name: InsertComunicacion :one
INSERT INTO comunicacion (cliente_id, canal, sentido, asunto, resumen, nc_referencia, fecha)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListComunicacionesCliente :many
SELECT * FROM comunicacion
WHERE cliente_id = $1
ORDER BY fecha DESC
LIMIT $2;
