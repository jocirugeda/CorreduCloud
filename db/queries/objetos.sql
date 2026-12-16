-- Objetos EIAC completos de pólizas, recibos y siniestros (000013).

-- name: GetUltimoObjetoEIAC :one
-- Último objeto recibido de un agregado: el que publican póliza y recibo.
SELECT sqlc.embed(o), f.nombre_original AS fichero_nombre
FROM objeto_eiac o
JOIN fichero_eiac f ON f.id = o.fichero_id
WHERE o.agregado = $1 AND o.agregado_id = $2
ORDER BY o.recibido_en DESC, o.id DESC
LIMIT 1;

-- name: ListObjetosEIAC :many
-- Todos los objetos de un agregado por orden de llegada: los del siniestro.
SELECT sqlc.embed(o), f.nombre_original AS fichero_nombre
FROM objeto_eiac o
JOIN fichero_eiac f ON f.id = o.fichero_id
WHERE o.agregado = $1 AND o.agregado_id = $2
ORDER BY o.id;

-- name: InsertObjetoEIAC :execrows
-- Añade un objeto si el agregado no tenía ya uno idéntico (0 filas si lo tenía).
INSERT INTO objeto_eiac (agregado, agregado_id, elemento, fichero_id, huella, datos)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (agregado, agregado_id, huella) DO NOTHING;

-- name: UpsertObjetoEIAC :exec
-- Guarda un objeto como el último recibido del agregado: si ya tenía uno
-- idéntico, lo marca como recibido ahora en este fichero.
INSERT INTO objeto_eiac (agregado, agregado_id, elemento, fichero_id, huella, datos)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (agregado, agregado_id, huella) DO UPDATE
    SET recibido_en = clock_timestamp(),
        fichero_id  = EXCLUDED.fichero_id;
