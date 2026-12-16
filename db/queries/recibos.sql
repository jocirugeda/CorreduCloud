-- name: UpsertRecibo :one
-- fichero_id es el fichero en que llegó el recibo por primera vez: así una
-- reingesta con los mismos datos no cambia la fila (ni actualizado_en, ni
-- la auditoría). La liquidación con la compañía no se deshace: liquidado_cia
-- se queda a true y fecha_liquidacion conserva la última informada.
INSERT INTO recibo (
    poliza_id, numero_recibo, tipo, estado, fecha_efecto, fecha_vencimiento,
    prima_neta, impuestos, prima_total, comision, fichero_id,
    liquidado_cia, fecha_liquidacion, retenido_cia
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
ON CONFLICT (poliza_id, numero_recibo) DO UPDATE
    SET tipo              = EXCLUDED.tipo,
        estado            = EXCLUDED.estado,
        fecha_efecto      = EXCLUDED.fecha_efecto,
        fecha_vencimiento = EXCLUDED.fecha_vencimiento,
        prima_neta        = EXCLUDED.prima_neta,
        impuestos         = EXCLUDED.impuestos,
        prima_total       = EXCLUDED.prima_total,
        comision          = EXCLUDED.comision,
        fichero_id        = COALESCE(recibo.fichero_id, EXCLUDED.fichero_id),
        liquidado_cia     = recibo.liquidado_cia OR EXCLUDED.liquidado_cia,
        fecha_liquidacion = COALESCE(EXCLUDED.fecha_liquidacion, recibo.fecha_liquidacion),
        retenido_cia      = EXCLUDED.retenido_cia
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: GetReciboByNumero :one
SELECT * FROM recibo
WHERE poliza_id = $1 AND numero_recibo = $2;

-- name: GetRecibo :one
SELECT * FROM recibo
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
