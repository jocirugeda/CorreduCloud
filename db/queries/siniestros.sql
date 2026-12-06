-- name: UpsertSiniestro :one
INSERT INTO siniestro (
    poliza_id, numero_siniestro, fecha_ocurrencia, fecha_apertura, fecha_cierre,
    estado, descripcion, importe_reserva, importe_pagado
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (poliza_id, numero_siniestro) DO UPDATE
    SET fecha_ocurrencia = EXCLUDED.fecha_ocurrencia,
        fecha_apertura   = EXCLUDED.fecha_apertura,
        fecha_cierre     = EXCLUDED.fecha_cierre,
        estado           = EXCLUDED.estado,
        descripcion      = EXCLUDED.descripcion,
        importe_reserva  = EXCLUDED.importe_reserva,
        importe_pagado   = EXCLUDED.importe_pagado
RETURNING *, (xmax = 0)::boolean AS insertado;

-- name: GetSiniestro :one
SELECT * FROM siniestro
WHERE id = $1;

-- name: SetSiniestroVaultCarpeta :exec
UPDATE siniestro
SET vault_carpeta = $2
WHERE id = $1;

-- name: ListSiniestrosAbiertos :many
SELECT * FROM siniestro
WHERE estado IN ('ABIERTO', 'EN_TRAMITE')
ORDER BY fecha_ocurrencia;

-- name: CountSiniestrosAbiertosCliente :one
SELECT count(DISTINCT s.id)
FROM siniestro s
JOIN poliza_interviniente pi ON pi.poliza_id = s.poliza_id
WHERE pi.cliente_id = $1
  AND s.estado IN ('ABIERTO', 'EN_TRAMITE');

-- name: InsertNotaSiniestro :one
INSERT INTO nota_siniestro (siniestro_id, fecha, texto, origen)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListNotasSiniestro :many
SELECT * FROM nota_siniestro
WHERE siniestro_id = $1
ORDER BY fecha;
