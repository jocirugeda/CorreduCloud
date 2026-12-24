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

-- name: GetSiniestroByNumero :one
SELECT * FROM siniestro
WHERE poliza_id = $1 AND numero_siniestro = $2;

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
ORDER BY fecha, id;

-- name: ListSiniestrosByNumero :many
-- Siniestros de una compañía con un número dado (el número es único por
-- póliza, no por compañía).
SELECT s.id, s.numero_siniestro
FROM siniestro s
JOIN poliza p ON p.id = s.poliza_id
WHERE p.compania_id = $1
  AND s.numero_siniestro = $2
ORDER BY s.creado_en;

-- name: UpsertNotaMensaje :one
-- Nota de un mensaje EIAC V07.1. Solo devuelve fila si se inserta o cambia
-- algún dato (pgx.ErrNoRows si llega igual que estaba).
INSERT INTO nota_siniestro (
    siniestro_id, fecha, texto, origen, id_mensaje, sistema, ambito, titulo,
    titulo_entidad, origen_fichero_id
) VALUES ($1, $2, $3, 'EIAC', $4, $5, $6, $7, $8, $9)
ON CONFLICT (siniestro_id, id_mensaje) DO UPDATE
    SET fecha          = EXCLUDED.fecha,
        texto          = EXCLUDED.texto,
        sistema        = EXCLUDED.sistema,
        ambito         = EXCLUDED.ambito,
        titulo         = EXCLUDED.titulo,
        titulo_entidad = EXCLUDED.titulo_entidad
    WHERE (nota_siniestro.fecha, nota_siniestro.texto, nota_siniestro.sistema,
           nota_siniestro.ambito, nota_siniestro.titulo, nota_siniestro.titulo_entidad)
          IS DISTINCT FROM
          (EXCLUDED.fecha, EXCLUDED.texto, EXCLUDED.sistema,
           EXCLUDED.ambito, EXCLUDED.titulo, EXCLUDED.titulo_entidad)
RETURNING id;

-- name: GetNotaMensaje :one
SELECT * FROM nota_siniestro
WHERE siniestro_id = $1 AND id_mensaje = $2;
