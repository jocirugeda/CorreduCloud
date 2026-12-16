-- name: UpsertCliente :one
-- Alta o actualización idempotente por documento normalizado. Los datos que
-- llegan vacíos no borran los que ya había. Si el nombre que llega es muy
-- distinto del guardado (domain.NombreMuyDistinto), el servicio de ingesta
-- pasa el nombre guardado y registra un aviso NOMBRE_DISCREPANTE (HU2).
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

-- name: SetClienteVaultCarpeta :exec
-- Carpeta del cliente, relativa a la raíz del vault de Obsidian.
UPDATE cliente
SET vault_carpeta = $2
WHERE id = $1;

-- name: FusionarCliente :exec
UPDATE cliente
SET fusionado_en = sqlc.arg(destino_id)
WHERE id = sqlc.arg(origen_id);

-- name: ClearContactoPrincipal :exec
-- Desmarca el principal anterior de un tipo antes de guardar uno nuevo con
-- principal = true (índice contacto_cliente_principal_uk). Regla: el contacto
-- principal es el que consta cuando el cliente actúa como tomador.
UPDATE contacto_cliente
SET principal = false
WHERE cliente_id = $1 AND tipo = $2 AND principal AND valor <> $3;

-- name: UpsertContactoCliente :one
-- Un contacto que llega como principal lo pasa a ser; uno que llega sin
-- marcar (de un asegurado, conductor...) no le quita la marca a uno existente.
-- origen_fichero_id es el fichero en que llegó por primera vez: no cambia al
-- reingerirlo, para que una reingesta sin cambios no deje rastro de auditoría.
INSERT INTO contacto_cliente (cliente_id, tipo, valor, principal, origen_fichero_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (cliente_id, tipo, valor) DO UPDATE
    SET principal         = contacto_cliente.principal OR EXCLUDED.principal,
        origen_fichero_id = COALESCE(contacto_cliente.origen_fichero_id, EXCLUDED.origen_fichero_id)
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: ListContactosCliente :many
SELECT * FROM contacto_cliente
WHERE cliente_id = $1
ORDER BY tipo, principal DESC, valor;

-- name: InsertComunicacion :one
INSERT INTO comunicacion (cliente_id, canal, sentido, asunto, resumen, referencia, fecha)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: ListComunicacionesCliente :many
SELECT * FROM comunicacion
WHERE cliente_id = $1
ORDER BY fecha DESC
LIMIT $2;
