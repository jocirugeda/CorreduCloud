-- name: SetAutorAuditoria :exec
-- Fija el autor de los cambios de la transacción en curso (trigger auditar).
-- Ejemplos: 'ingesta:<nombre del fichero>', 'usuario:<id del usuario de la API>'.
SELECT set_config('correducloud.autor', sqlc.arg(autor)::text, true);

-- name: ListAuditoriaRegistro :many
SELECT * FROM auditoria
WHERE tabla = $1 AND registro_id = $2
ORDER BY fecha, id;

-- name: ListAuditoriaCliente :many
-- Rastro de un cliente para el derecho de acceso (RGPD).
SELECT * FROM auditoria
WHERE cliente_id = $1
ORDER BY fecha, id;

-- name: DeleteAuditoriaCliente :execrows
-- Derecho de supresión (RGPD): borra el rastro de auditoría de un cliente.
DELETE FROM auditoria
WHERE cliente_id = $1;
