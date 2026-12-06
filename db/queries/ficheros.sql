-- name: InsertFicheroEIAC :one
-- Registra un fichero recibido. Si el SHA-256 ya existe no devuelve filas
-- (pgx.ErrNoRows): el fichero es un duplicado y no se procesa.
INSERT INTO fichero_eiac (nombre_original, sha256, version_eiac, tipo_mensaje, compania_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (sha256) DO NOTHING
RETURNING *;

-- name: GetFicheroEIAC :one
SELECT * FROM fichero_eiac
WHERE id = $1;

-- name: GetFicheroEIACBySHA256 :one
SELECT * FROM fichero_eiac
WHERE sha256 = $1;

-- name: UpdateFicheroEIACEstado :exec
UPDATE fichero_eiac
SET estado          = $2,
    registros_total = $3,
    registros_ok    = $4,
    procesado_en    = CASE WHEN $2 IN ('PROCESADO', 'CON_AVISOS', 'RECHAZADO')
                           THEN now() ELSE procesado_en END
WHERE id = $1;

-- name: ListFicherosEIAC :many
SELECT * FROM fichero_eiac
ORDER BY recibido_en DESC
LIMIT $1 OFFSET $2;

-- name: InsertIncidenciaIngesta :exec
INSERT INTO incidencia_ingesta (fichero_id, severidad, codigo, mensaje, xpath)
VALUES ($1, $2, $3, $4, $5);

-- name: ListIncidenciasByFichero :many
SELECT * FROM incidencia_ingesta
WHERE fichero_id = $1
ORDER BY id;
