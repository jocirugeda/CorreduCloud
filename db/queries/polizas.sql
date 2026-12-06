-- name: UpsertPoliza :one
-- Alta o actualización idempotente por (compania_id, numero_poliza, certificado).
-- certificado es '' en las pólizas individuales.
-- actualizado_en solo cambia si algún dato es distinto (trigger).
INSERT INTO poliza (
    compania_id, ramo_id, numero_poliza, certificado, estado, fecha_efecto,
    fecha_vencimiento, forma_pago, prima_total, producto, descripcion_riesgo
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (compania_id, numero_poliza, certificado) DO UPDATE
    SET ramo_id            = EXCLUDED.ramo_id,
        estado             = EXCLUDED.estado,
        fecha_efecto       = EXCLUDED.fecha_efecto,
        fecha_vencimiento  = EXCLUDED.fecha_vencimiento,
        forma_pago         = EXCLUDED.forma_pago,
        prima_total        = EXCLUDED.prima_total,
        producto           = EXCLUDED.producto,
        descripcion_riesgo = EXCLUDED.descripcion_riesgo
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: GetPoliza :one
SELECT * FROM poliza
WHERE id = $1;

-- name: GetPolizaByNumero :one
SELECT * FROM poliza
WHERE compania_id = $1 AND numero_poliza = $2 AND certificado = $3;

-- name: SetPolizaNCCarpeta :exec
UPDATE poliza
SET nc_carpeta_path = $2
WHERE id = $1;

-- name: UpsertInterviniente :exec
INSERT INTO poliza_interviniente (poliza_id, cliente_id, rol)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: DeleteIntervinientesPoliza :exec
-- Para reemplazar los intervinientes cuando llega un suplemento.
DELETE FROM poliza_interviniente
WHERE poliza_id = $1;

-- name: InsertMovimientoPoliza :one
INSERT INTO movimiento_poliza (poliza_id, fichero_id, tipo, fecha_movimiento, datos_origen)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: ListMovimientosPoliza :many
SELECT * FROM movimiento_poliza
WHERE poliza_id = $1
ORDER BY fecha_movimiento, id;

-- name: ListPolizasCliente :many
-- Pólizas de un cliente con cualquier rol, para la ficha 360º.
SELECT p.id, p.numero_poliza, p.certificado, p.estado, p.fecha_efecto, p.fecha_vencimiento,
       p.prima_total, p.nc_carpeta_path,
       c.nombre AS compania, r.nombre AS ramo, pi.rol
FROM poliza_interviniente pi
JOIN poliza   p ON p.id = pi.poliza_id
JOIN compania c ON c.id = p.compania_id
JOIN ramo     r ON r.id = p.ramo_id
WHERE pi.cliente_id = $1
ORDER BY p.estado, p.fecha_vencimiento NULLS LAST, c.nombre;

-- name: ListVencimientos :many
-- Pólizas vigentes que vencen en [desde, hasta]. Usa el índice parcial
-- poliza_vencimiento_vigente_idx.
SELECT * FROM poliza
WHERE estado = 'VIGENTE'
  AND fecha_vencimiento BETWEEN sqlc.arg(desde) AND sqlc.arg(hasta)
ORDER BY fecha_vencimiento;
