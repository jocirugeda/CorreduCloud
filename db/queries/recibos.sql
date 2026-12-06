-- name: UpsertRecibo :one
INSERT INTO recibo (
    poliza_id, numero_recibo, tipo, estado, fecha_efecto, fecha_vencimiento,
    prima_neta, impuestos, prima_total, comision, fichero_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (poliza_id, numero_recibo) DO UPDATE
    SET tipo              = EXCLUDED.tipo,
        estado            = EXCLUDED.estado,
        fecha_efecto      = EXCLUDED.fecha_efecto,
        fecha_vencimiento = EXCLUDED.fecha_vencimiento,
        prima_neta        = EXCLUDED.prima_neta,
        impuestos         = EXCLUDED.impuestos,
        prima_total       = EXCLUDED.prima_total,
        comision          = EXCLUDED.comision,
        fichero_id        = EXCLUDED.fichero_id
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: GetRecibo :one
SELECT * FROM recibo
WHERE id = $1;

-- name: SetReciboNCEvento :exec
UPDATE recibo
SET nc_evento_uid = $2
WHERE id = $1;

-- name: ListRecibosPoliza :many
SELECT * FROM recibo
WHERE poliza_id = $1
ORDER BY fecha_efecto DESC;

-- name: ListRecibosPendientes :many
SELECT * FROM recibo
WHERE estado IN ('PENDIENTE', 'DEVUELTO')
  AND fecha_vencimiento <= sqlc.arg(hasta)
ORDER BY fecha_vencimiento;

-- name: CountRecibosPendientesCliente :one
SELECT count(DISTINCT r.id)
FROM recibo r
JOIN poliza_interviniente pi ON pi.poliza_id = r.poliza_id
WHERE pi.cliente_id = $1
  AND r.estado IN ('PENDIENTE', 'DEVUELTO');
